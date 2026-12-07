package dispatch

import (
	"testing"
	"time"
)

// finishesWithin runs fn and reports whether it finished within d.
func finishesWithin(d time.Duration, fn func()) (chan struct{}, bool) {
	done := make(chan struct{})
	go func() { fn(); close(done) }()
	select {
	case <-done:
		return done, true
	case <-time.After(d):
		return done, false
	}
}

// TestOneSitesLogLockDoesNotBlockAnother — the event-log and delivery-log lock
// is per site: a writer holding site A's does not hold site B's, and a second
// writer to site A still waits its turn.
func TestOneSitesLogLockDoesNotBlockAnother(t *testing.T) {
	a, b := testSite(t), testSite(t)
	unlockA := logLocks.lock(a)

	if _, ok := finishesWithin(2*time.Second, func() {
		if _, err := AppendEvent(b, Event{Name: PostPublished, Object: Object{Version: "b1"}}); err != nil {
			t.Errorf("AppendEvent(b): %v", err)
		}
		if err := RecordAttempt(b, Attempt{}); err != nil {
			t.Errorf("RecordAttempt(b): %v", err)
		}
	}); !ok {
		t.Fatal("a write to site B waited on site A's log lock")
	}

	done, ok := finishesWithin(100*time.Millisecond, func() {
		if _, err := AppendEvent(a, Event{Name: PostPublished, Object: Object{Version: "a1"}}); err != nil {
			t.Errorf("AppendEvent(a): %v", err)
		}
	})
	if ok {
		t.Fatal("a second write to site A did not wait for the first")
	}
	unlockA()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the waiting write to site A never ran after the lock was released")
	}
}

// TestOneSitesSubscriptionLockDoesNotBlockAnother — the same, for the
// subscriptions file.
func TestOneSitesSubscriptionLockDoesNotBlockAnother(t *testing.T) {
	a, b := testSite(t), testSite(t)
	unlockA := subsLocks.lock(a)

	if _, ok := finishesWithin(2*time.Second, func() {
		if _, err := AddSubscription(b, Subscription{Sentence: "all posts from me", Target: "https://b.example/h"}); err != nil {
			t.Errorf("AddSubscription(b): %v", err)
		}
	}); !ok {
		t.Fatal("a subscription change on site B waited on site A's lock")
	}

	done, ok := finishesWithin(100*time.Millisecond, func() {
		if _, err := AddSubscription(a, Subscription{Sentence: "all posts from me", Target: "https://a.example/h"}); err != nil {
			t.Errorf("AddSubscription(a): %v", err)
		}
	})
	if ok {
		t.Fatal("a second subscription change on site A did not wait for the first")
	}
	unlockA()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the waiting change on site A never ran after the lock was released")
	}
	if subs, _ := ListSubscriptions(a); len(subs) != 1 {
		t.Errorf("site A holds %d subscriptions, want 1", len(subs))
	}
}
