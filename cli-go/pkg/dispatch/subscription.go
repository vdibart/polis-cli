package dispatch

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// SubscriptionsKey is where a site's subscriptions live: its private config,
// so they move with the site. ⛔ Under .polis, which is never served.
const SubscriptionsKey = ".polis/subscriptions/subscriptions.json"

// Subscription states.
const (
	// StateLive delivers.
	StateLive = "live"
	// StateWaiting was made by an agent for a target the owner has not
	// confirmed; it delivers nothing until the owner does.
	StateWaiting = "waiting"
)

// Sink kinds.
const (
	SinkWebhook = "webhook"
)

// Subscription is one standing question with somewhere to send the answer's
// changes.
type Subscription struct {
	ID string `json:"id"`
	// Sentence is a PQL sentence from the fixed table (Sentences).
	Sentence string `json:"sentence"`
	// Sink is the kind of sink; Target is its address (a webhook's URL).
	Sink   string `json:"sink"`
	Target string `json:"target"`
	// Secret signs what is delivered. A reference secret: shown to the owner
	// once, at creation, and never in a listing, a log or an event.
	Secret    string `json:"secret,omitempty"`
	State     string `json:"state"`
	CreatedAt string `json:"created_at"`
	// CreatedBy is "owner" or the agent's name.
	CreatedBy string `json:"created_by"`
	// Grant is the grant an agent made it under ("" for the owner's): an agent
	// may remove or test only the subscriptions its own grant made.
	Grant string `json:"grant,omitempty"`
}

// Public is the subscription as a listing shows it: no secret.
func (s Subscription) Public() Subscription {
	s.Secret = ""
	return s
}

type subscriptionsFile struct {
	Subscriptions []Subscription `json:"subscriptions"`
}

// ListSubscriptions returns the site's subscriptions, secrets included (the
// caller decides what to show).
func ListSubscriptions(site storage.Site) ([]Subscription, error) {
	data, err := site.Store().Get(context.Background(), SubscriptionsKey)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f subscriptionsFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("subscriptions file: %w", err)
	}
	return f.Subscriptions, nil
}

func writeSubscriptions(site storage.Site, subs []Subscription) error {
	if subs == nil {
		subs = []Subscription{}
	}
	data, err := json.MarshalIndent(subscriptionsFile{Subscriptions: subs}, "", "  ")
	if err != nil {
		return err
	}
	return site.Store().Put(context.Background(), SubscriptionsKey, append(data, '\n'), storage.WithMode(0o600))
}

// NewSecret makes a subscription's signing secret.
func NewSecret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return "whsec_" + base64.RawURLEncoding.EncodeToString(b)
}

// MaxSubscriptions bounds a site's subscriptions: each is an outbound call on
// every matching event, so an unbounded list is one site's way to slow every
// other site's deliveries on a shared host.
const MaxSubscriptions = 20

// ErrTooManySubscriptions is returned past MaxSubscriptions.
var ErrTooManySubscriptions = fmt.Errorf("a site may have at most %d webhooks", MaxSubscriptions)

// ErrUnknownSentence is returned for a sentence outside the fixed table.
var ErrUnknownSentence = errors.New("not a sentence a subscription may use")

// AddSubscription validates and stores a new subscription, giving it an id,
// a secret and a creation time. It returns the stored subscription (with
// its secret, for the caller to show once).
func AddSubscription(site storage.Site, sub Subscription) (Subscription, error) {
	sentence, ok := Canonical(sub.Sentence)
	if !ok {
		return Subscription{}, fmt.Errorf("%w: %q (one of: %s)", ErrUnknownSentence, sub.Sentence, sentenceList())
	}
	sub.Sentence = sentence
	if sub.Sink == "" {
		sub.Sink = SinkWebhook
	}
	if sub.State != StateWaiting {
		sub.State = StateLive
	}
	sub.ID = newID("sub_")
	sub.Secret = NewSecret()
	sub.CreatedAt = formatTime(time.Now())
	defer subsLocks.lock(site)()
	subs, err := ListSubscriptions(site)
	if err != nil {
		return Subscription{}, err
	}
	if len(subs) >= MaxSubscriptions {
		return Subscription{}, ErrTooManySubscriptions
	}
	subs = append(subs, sub)
	if err := writeSubscriptions(site, subs); err != nil {
		return Subscription{}, err
	}
	return sub, nil
}

// ErrNoSubscription is returned for an id the site does not hold.
var ErrNoSubscription = errors.New("no such subscription")

// RemoveSubscription deletes one. Deliveries already queued for it are
// dropped when they come due (the sink is never called for them).
func RemoveSubscription(site storage.Site, id string) error {
	defer subsLocks.lock(site)()
	subs, err := ListSubscriptions(site)
	if err != nil {
		return err
	}
	out := subs[:0]
	found := false
	for _, s := range subs {
		if s.ID == id {
			found = true
			continue
		}
		out = append(out, s)
	}
	if !found {
		return ErrNoSubscription
	}
	return writeSubscriptions(site, out)
}

// SetState changes a subscription's state (the owner confirming one an agent
// made waiting).
func SetState(site storage.Site, id, state string) (Subscription, error) {
	defer subsLocks.lock(site)()
	subs, err := ListSubscriptions(site)
	if err != nil {
		return Subscription{}, err
	}
	for i := range subs {
		if subs[i].ID == id {
			subs[i].State = state
			return subs[i], writeSubscriptions(site, subs)
		}
	}
	return Subscription{}, ErrNoSubscription
}

// FindSubscription returns one by id.
func FindSubscription(site storage.Site, id string) (Subscription, bool, error) {
	subs, err := ListSubscriptions(site)
	if err != nil {
		return Subscription{}, false, err
	}
	for _, s := range subs {
		if s.ID == id {
			return s, true, nil
		}
	}
	return Subscription{}, false, nil
}
