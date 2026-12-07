// Package dispatch is a site's event dispatcher: it records what happened on
// the site, matches it against the site's subscriptions, and delivers it to
// their sinks, at least once, retrying with backoff.
//
// ⭐ IT LIVES IN THE INSTANCE (Vincent, 2026-11-26: "If the dispatcher is a
// polis.pub handler it's going to be harder to get that to work for
// self-hosters"). It is library code with three interfaces, and each host
// supplies only what drives it:
//
//   - SOURCES hand it events: the after-write module for the owner's own
//     writes (immediate), and DSSource for what other sites did (a discovery
//     service's stream, read with a cursor);
//   - SINKS deliver an event somewhere: a signed webhook, a host's own cache;
//   - a QUEUE holds deliveries until they succeed or are given up: files on a
//     self-hosted site (FileQueue), Postgres on polis.pub.
//
// One entry point does the work: Drain. polis.pub calls it from one loop over
// the tenants with pending deliveries, `polis serve` from a ticker, a remote
// instance from a scheduled function, and the CLI right after its own write.
//
// ⛔ A discovery service only witnesses and offers its stream. Delivery is
// always an instance's, never the discovery service's.
package dispatch

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

// Event names.
const (
	PostPublished     = "post.published"
	PostUpdated       = "post.updated"
	PostUnpublished   = "post.unpublished"
	CommentPublished  = "comment.published"
	CommentRemoved    = "comment.unpublished"
	Ping              = "ping"
	TypePost          = "pub.polis.post"
	TypeComment       = "pub.polis.comment"
	eventIDPrefix     = "evt_"
	deliveryIDPrefix  = "dlv_"
	timeFormat        = "2006-01-02T15:04:05Z"
	maxAttemptsWindow = 24 * time.Hour
)

// Object is what an event is about.
type Object struct {
	// Type is the content type, e.g. pub.polis.post.
	Type string `json:"type"`
	// URL is the page readers see; Source is the signed markdown.
	URL    string `json:"url,omitempty"`
	Source string `json:"source,omitempty"`
	// Version is the signed bytes' hash, "sha256:…", when known.
	Version string `json:"version,omitempty"`
	Title   string `json:"title,omitempty"`
	// PreviousURL and PreviousSource are where a post was before this version
	// moved it (post.updated only): its old page and signed source. A
	// receiver may follow the move (replace its link); nothing makes it.
	PreviousURL    string `json:"previous_url,omitempty"`
	PreviousSource string `json:"previous_source,omitempty"`
}

// Event is one thing that happened. It carries no content: a receiver reads
// the site's files for that.
type Event struct {
	ID   string `json:"id"`
	Name string `json:"event"`
	// Site is the base URL of the site the event is delivered for.
	Site string `json:"site"`
	// Actor is the domain whose act it was; Target the domain it was about
	// (a comment's post's site), when there is one.
	Actor  string `json:"actor,omitempty"`
	Target string `json:"target,omitempty"`
	Object Object `json:"object"`
	At     string `json:"at"`
	// Seq is the event's place in the site's own log (GET /v1/events).
	Seq int64 `json:"seq,omitempty"`
}

// Key identifies an event across sources: the same post version published is
// one event whether it arrived from the after-write module or a stream.
func (e Event) Key() string {
	return e.Name + "\x00" + e.Object.URL + "\x00" + e.Object.Source + "\x00" + e.Object.Version
}

func newID(prefix string) string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

// NewEvent stamps an event with an id and the time.
func NewEvent(name, site string, obj Object) Event {
	return Event{ID: newID(eventIDPrefix), Name: name, Site: site, Object: obj, At: time.Now().UTC().Format(timeFormat)}
}

// Delivery is one event owed to one subscription.
type Delivery struct {
	ID           string `json:"id"`
	Subscription string `json:"subscription"`
	Event        Event  `json:"event"`
	Attempts     int    `json:"attempts"`
	// NextAt is when it is next due, RFC 3339 with a Z.
	NextAt    string `json:"next_at"`
	CreatedAt string `json:"created_at"`
	LastError string `json:"last_error,omitempty"`
	// The request that caused it (its id, operation and surface), so every
	// event its delivery logs, later and off the request path, still traces
	// back to the write. A stream-sourced event has surface "stream" and no id.
	RequestID string `json:"request_id,omitempty"`
	Op        string `json:"op,omitempty"`
	Surface   string `json:"surface,omitempty"`
}

// Result is what a sink reports for one attempt.
type Result struct {
	// Status is the receiver's HTTP status, when there was one.
	Status int
	// Err is why it failed; nil is a success.
	Err error
	// Permanent says retrying cannot help (a 4xx, a subscription gone).
	Permanent bool
}

// Sink delivers one event for one subscription.
type Sink interface {
	Deliver(ctx context.Context, sub Subscription, ev Event) Result
}

// SinkFunc adapts a function.
type SinkFunc func(ctx context.Context, sub Subscription, ev Event) Result

func (f SinkFunc) Deliver(ctx context.Context, sub Subscription, ev Event) Result {
	return f(ctx, sub, ev)
}

// Queue holds deliveries until they are done. Implementations must make Put
// durable before returning: a restart between a write and its delivery must
// lose nothing.
type Queue interface {
	// Put adds a delivery. A delivery whose (subscription, event key) is
	// already queued or was already delivered is not added twice.
	Put(ctx context.Context, d Delivery) error
	// Due returns up to n deliveries due at or before now, oldest first.
	Due(ctx context.Context, now time.Time, n int) ([]Delivery, error)
	// Done removes a delivery that succeeded or was given up.
	Done(ctx context.Context, id string) error
	// Retry records a failed attempt and when to try again.
	Retry(ctx context.Context, d Delivery) error
	// Stats is the queue's depth and its oldest pending delivery's age.
	Stats(ctx context.Context, now time.Time) (pending int, oldest time.Duration, err error)
}

// Attempt is one line of the delivery log the owner reads.
type Attempt struct {
	Delivery     string `json:"delivery"`
	Subscription string `json:"subscription"`
	Event        string `json:"event"`
	EventID      string `json:"event_id"`
	At           string `json:"at"`
	Attempt      int    `json:"attempt"`
	// Outcome is delivered | retrying | given_up.
	Outcome string `json:"outcome"`
	Status  int    `json:"status,omitempty"`
	Error   string `json:"error,omitempty"`
	NextAt  string `json:"next_at,omitempty"`
}

// backoff is the wait before attempt n+1 (n attempts made): about 1 minute,
// 5, 30, then hourly, until a day after the delivery was created.
func backoff(n int) time.Duration {
	switch n {
	case 1:
		return time.Minute
	case 2:
		return 5 * time.Minute
	case 3:
		return 30 * time.Minute
	default:
		return time.Hour
	}
}

func parseTime(s string) time.Time {
	t, err := time.Parse(timeFormat, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

func formatTime(t time.Time) string { return t.UTC().Format(timeFormat) }

// errSubscriptionGone is a permanent failure: the subscription was removed
// after the delivery was queued.
var errSubscriptionGone = fmt.Errorf("the subscription no longer exists")
