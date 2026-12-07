package dispatch

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/ops"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
	polisurl "github.com/vdibart/polis-cli/cli-go/pkg/url"
)

// Dispatcher is one site's dispatcher.
type Dispatcher struct {
	Site storage.Site
	// BaseURL is the site's own address; its domain is "me".
	BaseURL string
	Queue   Queue
	// Sinks by kind (SinkWebhook, …). A subscription whose kind has no sink
	// here is skipped and stays queued, so a host that cannot deliver one
	// kind never drops it.
	Sinks map[string]Sink
	// Emit logs an event (the host's logger); nil logs nothing.
	Emit func(action string, fields map[string]any)
	// Now is the clock (tests).
	Now func() time.Time

	// drainMu keeps one Drain at a time on this dispatcher, so a drain kicked
	// off by a write and a host's loop never send the same delivery twice.
	// (A queue shared between processes claims what it hands out: Postgres.)
	drainMu sync.Mutex
}

func (d *Dispatcher) now() time.Time {
	if d.Now != nil {
		return d.Now().UTC()
	}
	return time.Now().UTC()
}

func (d *Dispatcher) emit(action string, f map[string]any) {
	if d.Emit != nil {
		d.Emit(action, f)
	}
}

func (d *Dispatcher) domain() string { return polisurl.ExtractDomain(d.BaseURL) }

// Record takes one event from a source: an own write goes into the site's
// event log, and every live subscription whose sentence it matches gets a
// delivery queued. It returns how many were queued.
//
// ⭐ Own writes come from the after-write source only. A stream source passes
// fromStream=true, and an event whose actor is this site is then skipped: the
// after-write source already delivered it, and the same post must not reach a
// receiver twice.
func (d *Dispatcher) Record(ctx context.Context, ev Event, fromStream bool) (int, error) {
	if ev.ID == "" {
		ev.ID = newID(eventIDPrefix)
	}
	if ev.At == "" {
		ev.At = formatTime(d.now())
	}
	if ev.Site == "" {
		ev.Site = strings.TrimRight(d.BaseURL, "/")
	}
	own := sameDomain(ev.Actor, d.domain())
	if fromStream && own {
		return 0, nil
	}
	if own {
		logged, err := AppendEvent(d.Site, ev)
		if err != nil {
			return 0, fmt.Errorf("event log: %w", err)
		}
		ev = logged
	}
	subs, err := ListSubscriptions(d.Site)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, sub := range subs {
		if sub.State != StateLive {
			continue
		}
		m, ok := matcherFor(sub.Sentence)
		if !ok || !m(ev, d.domain()) {
			continue
		}
		if err := d.enqueue(ctx, sub, ev, fromStream); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func (d *Dispatcher) enqueue(ctx context.Context, sub Subscription, ev Event, fromStream bool) error {
	now := formatTime(d.now())
	dl := Delivery{ID: newID(deliveryIDPrefix), Subscription: sub.ID, Event: ev, NextAt: now, CreatedAt: now}
	if m := ops.RequestMetaFrom(ctx); m != nil {
		dl.RequestID, dl.Op, dl.Surface = m.RequestID, m.Op, m.Surface
	}
	if fromStream {
		dl.Surface = "stream"
	}
	return d.Queue.Put(ctx, dl)
}

// Ping queues a ping for one subscription, so the owner can see a receiver
// answer before anything real is delivered.
func (d *Dispatcher) Ping(ctx context.Context, subscriptionID string) error {
	sub, ok, err := FindSubscription(d.Site, subscriptionID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNoSubscription
	}
	// A waiting subscription delivers nothing, a ping included: queueing one
	// would park it in the queue for good.
	if sub.State != StateLive {
		return ErrNotLive
	}
	ev := NewEvent(Ping, strings.TrimRight(d.BaseURL, "/"), Object{})
	return d.enqueue(ctx, sub, ev, false)
}

// DrainResult counts what one Drain did.
type DrainResult struct {
	Delivered int
	Retrying  int
	GivenUp   int
	Skipped   int
}

// Drain delivers what is due, up to max, and schedules retries for what
// failed. It is the only entry point a host calls.
func (d *Dispatcher) Drain(ctx context.Context, max int) (DrainResult, error) {
	d.drainMu.Lock()
	defer d.drainMu.Unlock()
	var res DrainResult
	if max <= 0 {
		max = 50
	}
	due, err := d.Queue.Due(ctx, d.now(), max)
	if err != nil {
		return res, err
	}
	for _, dl := range due {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		sub, ok, err := FindSubscription(d.Site, dl.Subscription)
		if err != nil {
			return res, err
		}
		var r Result
		switch {
		case !ok:
			r = Result{Err: errSubscriptionGone, Permanent: true}
		case sub.State != StateLive:
			// Never delivered, and never left parked at the head of the
			// queue, where it would hold back every live delivery behind it.
			r = Result{Err: errors.New("the subscription is waiting for the owner"), Permanent: true}
		default:
			sink, have := d.Sinks[sub.Sink]
			if !have {
				res.Skipped++
				continue
			}
			r = sink.Deliver(ctx, sub, dl.Event)
		}
		dl.Attempts++
		at := d.now()
		a := Attempt{Delivery: dl.ID, Subscription: dl.Subscription, Event: dl.Event.Name, EventID: dl.Event.ID,
			At: formatTime(at), Attempt: dl.Attempts, Status: r.Status}
		fields := map[string]any{"subscription": dl.Subscription, "delivery": dl.ID, "event_name": dl.Event.Name,
			"attempt": dl.Attempts, "status": r.Status, "site": d.domain(),
			"request_id": dl.RequestID, "op": dl.Op, "surface": dl.Surface}
		switch {
		case r.Err == nil:
			a.Outcome = "delivered"
			res.Delivered++
			_ = d.Queue.Done(ctx, dl.ID)
			d.emit("pub.polis.dispatch.delivered", fields)
		case r.Permanent || at.Sub(parseTime(dl.CreatedAt)) >= maxAttemptsWindow:
			a.Outcome, a.Error = "given_up", r.Err.Error()
			res.GivenUp++
			_ = d.Queue.Done(ctx, dl.ID)
			fields["error"] = r.Err.Error()
			d.emit("pub.polis.dispatch.given_up", fields)
		default:
			next := at.Add(backoff(dl.Attempts))
			dl.NextAt, dl.LastError = formatTime(next), r.Err.Error()
			a.Outcome, a.Error, a.NextAt = "retrying", r.Err.Error(), dl.NextAt
			res.Retrying++
			if err := d.Queue.Retry(ctx, dl); err != nil {
				return res, err
			}
			fields["error"] = r.Err.Error()
			d.emit("pub.polis.dispatch.retrying", fields)
		}
		_ = RecordAttempt(d.Site, a)
	}
	return res, nil
}

// Health is the dispatcher's state, for logs and monitors.
func (d *Dispatcher) Health(ctx context.Context) (map[string]any, error) {
	pending, oldest, err := d.Queue.Stats(ctx, d.now())
	if err != nil {
		return nil, err
	}
	return map[string]any{"pending": pending, "oldest_pending_seconds": int(oldest.Seconds())}, nil
}

// ErrNotLive is returned for a ping to a subscription that is not live.
var ErrNotLive = errors.New("the webhook is waiting for the owner to confirm it")

// ErrNoDispatcher is returned by a host that has none configured.
var ErrNoDispatcher = errors.New("this instance delivers no events")
