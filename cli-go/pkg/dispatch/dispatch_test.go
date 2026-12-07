package dispatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/discovery"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

const me = "alice.polis.pub"

func testSite(t *testing.T) storage.Site {
	t.Helper()
	return storage.At(t.TempDir())
}

func TestEveryTableSentenceCompilesAndOrderedOnesAreRefused(t *testing.T) {
	for _, s := range Sentences() {
		if _, err := Compile(s); err != nil {
			t.Errorf("%q: %v", s, err)
		}
	}
	for _, s := range []string{
		"all posts from me by date", "all profiles from all polis by activity", "all posts from my network",
		"all posts from all polis", "all activity from me", "new posts from me",
	} {
		if _, err := Compile(s); err == nil {
			t.Errorf("%q compiled; a sentence with order, ranking, another scope or type must be refused", s)
		}
	}
	if _, ok := Canonical("  All  POSTS from ME "); !ok {
		t.Error("Canonical does not fold case and spacing")
	}
	if _, ok := Canonical("all posts from me by date"); ok {
		t.Error("a sentence outside the table was accepted")
	}
}

// ⭐ The property: for every table sentence, an event matches EXACTLY when
// answering the sentence before and after it gives different results. The
// answer is modelled the way the sentence reads (a set of items by URL, each
// at a version), and a random history of events by this site and others is
// applied to it.
func TestAMatcherMatchesExactlyWhenTheSentencesAnswerChanges(t *testing.T) {
	type item struct{ ctype, actor, target, version string }
	answer := func(sentence string, items map[string]item) string {
		m := map[string]string{}
		for url, it := range items {
			switch sentence {
			case "all posts from me":
				if it.ctype == TypePost && it.actor == me {
					m[url] = it.version
				}
			case "all comments about me":
				if it.ctype == TypeComment && it.target == me && it.actor != me {
					m[url] = it.version
				}
			default:
				t.Fatalf("no model for table sentence %q: add one", sentence)
			}
		}
		b, _ := json.Marshal(m)
		return string(b)
	}
	rng := rand.New(rand.NewSource(7))
	actors := []string{me, "bob.polis.pub", "carol.example"}
	for _, sentence := range Sentences() {
		match, _ := matcherFor(sentence)
		items := map[string]item{}
		for step := 0; step < 3000; step++ {
			ctype := []string{TypePost, TypeComment}[rng.Intn(2)]
			actor := actors[rng.Intn(len(actors))]
			target := actors[rng.Intn(len(actors))]
			url := fmt.Sprintf("https://%s/%s/%d", actor, ctype, rng.Intn(6))
			existing, exists := items[url]
			var name string
			switch {
			case !exists:
				name = map[string]string{TypePost: PostPublished, TypeComment: CommentPublished}[ctype]
			case rng.Intn(3) == 0:
				name = map[string]string{TypePost: PostUnpublished, TypeComment: CommentRemoved}[existing.ctype]
				ctype, target = existing.ctype, existing.target
			default:
				name = map[string]string{TypePost: PostUpdated, TypeComment: CommentPublished}[existing.ctype]
				ctype, target = existing.ctype, existing.target
			}
			ev := Event{Name: name, Actor: actor, Target: target, Object: Object{Type: ctype, URL: url, Version: fmt.Sprint(step)}}
			before := answer(sentence, items)
			switch name {
			case PostUnpublished, CommentRemoved:
				delete(items, url)
			default:
				items[url] = item{ctype, actor, target, ev.Object.Version}
			}
			changed := before != answer(sentence, items)
			if got := match(ev, me); got != changed {
				t.Fatalf("%q, step %d: matcher=%v but the answer changed=%v for %+v", sentence, step, got, changed, ev)
			}
		}
	}
}

// recorder is a sink that answers what it is told.
type recorder struct {
	got    []Event
	answer func(n int) Result
}

func (r *recorder) Deliver(_ context.Context, _ Subscription, ev Event) Result {
	r.got = append(r.got, ev)
	if r.answer == nil {
		return Result{Status: 200}
	}
	return r.answer(len(r.got))
}

func newDispatcher(t *testing.T, sink Sink, now *time.Time) *Dispatcher {
	site := testSite(t)
	return &Dispatcher{Site: site, BaseURL: "https://" + me, Queue: &FileQueue{Site: site},
		Sinks: map[string]Sink{SinkWebhook: sink}, Now: func() time.Time { return *now }}
}

func post(name string) Event {
	return Event{Name: name, Actor: me, Object: Object{Type: TypePost, URL: "https://" + me + "/posts/1.html", Source: "https://" + me + "/content/1.md", Version: "sha256:1"}}
}

func TestARecordedWriteIsDeliveredOnceAndLoggedForEvents(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	rec := &recorder{}
	d := newDispatcher(t, rec, &now)
	sub, err := AddSubscription(d.Site, Subscription{Sentence: "all posts from me", Target: "https://vdibart.com/hook"})
	if err != nil || sub.Secret == "" {
		t.Fatalf("AddSubscription = %+v, %v", sub, err)
	}
	if _, err := AddSubscription(d.Site, Subscription{Sentence: "all posts by date", Target: "x"}); !errors.Is(err, ErrUnknownSentence) {
		t.Errorf("a sentence outside the table was stored: %v", err)
	}
	ctx := context.Background()
	if n, _ := d.Record(ctx, post(PostPublished), false); n != 1 {
		t.Fatalf("queued %d, want 1", n)
	}
	// The same post version again, and from a stream: nothing new queued.
	_, _ = d.Record(ctx, post(PostPublished), false)
	_, _ = d.Record(ctx, post(PostPublished), true)
	// Another site's post: no match.
	other := post(PostPublished)
	other.Actor, other.Object.URL = "bob.polis.pub", "https://bob.polis.pub/p.html"
	_, _ = d.Record(ctx, other, true)

	res, err := d.Drain(ctx, 10)
	if err != nil || res.Delivered != 1 || len(rec.got) != 1 {
		t.Fatalf("Drain = %+v, %v; delivered %d events, want 1", res, err, len(rec.got))
	}
	evs, cursor, _ := EventsSince(d.Site, 0, 10)
	if len(evs) != 1 || evs[0].Seq != 1 || cursor != 1 {
		t.Fatalf("event log = %+v cursor %d; want the own write only", evs, cursor)
	}
	if more, c2, _ := EventsSince(d.Site, cursor, 10); len(more) != 0 || c2 != cursor {
		t.Errorf("after the cursor: %+v %d", more, c2)
	}
	att, _ := Attempts(d.Site, sub.ID, 10)
	if len(att) != 1 || att[0].Outcome != "delivered" {
		t.Errorf("attempts = %+v", att)
	}
}

func TestAFailedDeliveryIsRetriedWithBackoffThenGivenUpAfterADay(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	rec := &recorder{answer: func(int) Result { return Result{Status: 503, Err: errors.New("503")} }}
	d := newDispatcher(t, rec, &now)
	_, _ = AddSubscription(d.Site, Subscription{Sentence: "all posts from me", Target: "https://x.example/h"})
	ctx := context.Background()
	_, _ = d.Record(ctx, post(PostPublished), false)

	if r, _ := d.Drain(ctx, 10); r.Retrying != 1 {
		t.Fatalf("first attempt: %+v", r)
	}
	if r, _ := d.Drain(ctx, 10); r.Retrying+r.Delivered+r.GivenUp != 0 {
		t.Fatalf("retried before its backoff: %+v", r)
	}
	waits := []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, time.Hour}
	for i, w := range waits {
		now = now.Add(w)
		if r, _ := d.Drain(ctx, 10); r.Retrying != 1 {
			t.Fatalf("attempt %d after %s: %+v", i+2, w, r)
		}
	}
	for i := 0; i < 30; i++ {
		now = now.Add(time.Hour)
		r, _ := d.Drain(ctx, 10)
		if r.GivenUp == 1 {
			if pending, _, _ := d.Queue.Stats(ctx, now); pending != 0 {
				t.Fatal("given up but still queued")
			}
			return
		}
	}
	t.Fatal("never given up within a day")
}

func TestAPermanentFailureAndARemovedSubscriptionAreNotRetried(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	rec := &recorder{answer: func(int) Result { return Result{Status: 410, Err: errors.New("gone"), Permanent: true} }}
	d := newDispatcher(t, rec, &now)
	_, _ = AddSubscription(d.Site, Subscription{Sentence: "all posts from me", Target: "https://x.example/h"})
	ctx := context.Background()
	_, _ = d.Record(ctx, post(PostPublished), false)
	if r, _ := d.Drain(ctx, 10); r.GivenUp != 1 {
		t.Errorf("a 4xx: %+v, want given up", r)
	}

	rec2 := &recorder{}
	d2 := newDispatcher(t, rec2, &now)
	sub, _ := AddSubscription(d2.Site, Subscription{Sentence: "all posts from me", Target: "https://x.example/h"})
	_, _ = d2.Record(ctx, post(PostPublished), false)
	_ = RemoveSubscription(d2.Site, sub.ID)
	if r, _ := d2.Drain(ctx, 10); r.GivenUp != 1 || len(rec2.got) != 0 {
		t.Errorf("a removed subscription: %+v, sink called %d times", r, len(rec2.got))
	}
}

func TestAWaitingSubscriptionDeliversNothingUntilConfirmed(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	rec := &recorder{}
	d := newDispatcher(t, rec, &now)
	sub, _ := AddSubscription(d.Site, Subscription{Sentence: "all posts from me", Target: "https://x.example/h", State: StateWaiting})
	ctx := context.Background()
	if n, _ := d.Record(ctx, post(PostPublished), false); n != 0 {
		t.Errorf("a waiting subscription queued %d", n)
	}
	if _, err := SetState(d.Site, sub.ID, StateLive); err != nil {
		t.Fatal(err)
	}
	if n, _ := d.Record(ctx, post(PostUpdated), false); n != 1 {
		t.Errorf("once live: queued %d", n)
	}
}

// A restart between a write and its delivery loses nothing: a fresh queue
// over the same site sees the pending delivery.
func TestAQueuedDeliverySurvivesARestart(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	d := newDispatcher(t, &recorder{}, &now)
	_, _ = AddSubscription(d.Site, Subscription{Sentence: "all posts from me", Target: "https://x.example/h"})
	_, _ = d.Record(context.Background(), post(PostPublished), false)
	rec := &recorder{}
	again := &Dispatcher{Site: d.Site, BaseURL: d.BaseURL, Queue: &FileQueue{Site: d.Site}, Sinks: map[string]Sink{SinkWebhook: rec}, Now: d.Now}
	if r, _ := again.Drain(context.Background(), 10); r.Delivered != 1 {
		t.Errorf("after a restart: %+v", r)
	}
}

func TestTheEventLogKeepsCountingAcrossATrim(t *testing.T) {
	site := testSite(t)
	for i := 0; i < keepMax+5; i++ {
		if _, err := AppendEvent(site, Event{Name: PostPublished, Object: Object{Version: fmt.Sprint(i)}}); err != nil {
			t.Fatal(err)
		}
	}
	evs, _, _ := EventsSince(site, 0, 1)
	if len(evs) != 1 || evs[0].Seq <= 1 {
		t.Fatalf("oldest kept = %+v; the log should have been cut back", evs)
	}
	last, _ := AppendEvent(site, Event{Name: PostPublished, Object: Object{Version: "last"}})
	if last.Seq != int64(keepMax+6) {
		t.Errorf("seq after a trim = %d, want %d", last.Seq, keepMax+6)
	}
}

// The stream source records other sites' events, never this site's own, and
// its cursor advances past events it cannot use and past an empty page that
// moved the cursor (a pruned gap).
func TestTheStreamSourceAdvancesPastWhatItSkips(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	rec := &recorder{}
	d := newDispatcher(t, rec, &now)
	_, _ = AddSubscription(d.Site, Subscription{Sentence: "all comments about me", Target: "https://x.example/h"})
	ev := func(id, typ, actor string, payload map[string]any) discovery.StreamEvent {
		return discovery.StreamEvent{ID: json.Number(id), Type: typ, Actor: actor, Payload: payload}
	}
	pages := []StreamPage{
		{Events: []discovery.StreamEvent{
			ev("1", "pub.polis.follow.announced", "bob.polis.pub", nil),
			ev("2", "pub.polis.comment.published", "bob.polis.pub", map[string]any{"url": "https://bob.polis.pub/c.md", "in_reply_to": "https://" + me + "/p.md", "version": "v1"}),
			ev("3", "pub.polis.comment.published", me, map[string]any{"url": "https://" + me + "/c.md", "in_reply_to": "https://" + me + "/p.md"}),
		}, Cursor: "3", HasMore: true},
		{Events: nil, Cursor: "90", HasMore: false},
	}
	call := 0
	src := &DSSource{Site: d.Site, DSDomain: "discover.polis.pub", Read: func(_ context.Context, cursor string) (StreamPage, error) {
		p := pages[call]
		call++
		return p, nil
	}}
	n, cursor, err := src.Poll(context.Background(), d, 5)
	if err != nil || n != 3 || cursor != "90" || src.Cursor() != "90" {
		t.Fatalf("Poll = %d, %q, %v; stored %q", n, cursor, err, src.Cursor())
	}
	if r, _ := d.Drain(context.Background(), 10); r.Delivered != 1 || rec.got[0].Actor != "bob.polis.pub" {
		t.Fatalf("delivered %+v: want bob's comment about me only", rec.got)
	}
}

// A waiting subscription takes no ping, and a delivery for one never parks at
// the head of the queue: it is given up, and the live one behind it goes.
func TestAWaitingSubscriptionCannotStallTheQueue(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	rec := &recorder{}
	d := newDispatcher(t, rec, &now)
	waiting, _ := AddSubscription(d.Site, Subscription{Sentence: "all posts from me", Target: "https://x.example/w", State: StateWaiting})
	live, _ := AddSubscription(d.Site, Subscription{Sentence: "all posts from me", Target: "https://x.example/l"})
	if err := d.Ping(context.Background(), waiting.ID); !errors.Is(err, ErrNotLive) {
		t.Fatalf("a ping to a waiting subscription = %v, want ErrNotLive", err)
	}
	// One parked the old way, ahead of a live delivery.
	_ = d.Queue.Put(context.Background(), Delivery{ID: "dlv_old", Subscription: waiting.ID, Event: Event{Name: Ping, ID: "e0"}, NextAt: formatTime(now.Add(-time.Hour)), CreatedAt: formatTime(now.Add(-time.Hour))})
	_ = d.Ping(context.Background(), live.ID)
	r, _ := d.Drain(context.Background(), 1)
	r2, _ := d.Drain(context.Background(), 1)
	if r.GivenUp+r2.GivenUp != 1 || r.Delivered+r2.Delivered != 1 || len(rec.got) != 1 {
		t.Errorf("drains = %+v %+v, sink got %d: want the parked one given up and the live one delivered", r, r2, len(rec.got))
	}
}

func TestASiteHasAtMostSoManyWebhooks(t *testing.T) {
	site := testSite(t)
	for i := 0; i < MaxSubscriptions; i++ {
		if _, err := AddSubscription(site, Subscription{Sentence: "all posts from me", Target: fmt.Sprintf("https://x.example/%d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := AddSubscription(site, Subscription{Sentence: "all posts from me", Target: "https://x.example/over"}); !errors.Is(err, ErrTooManySubscriptions) {
		t.Errorf("one past the cap = %v", err)
	}
}
