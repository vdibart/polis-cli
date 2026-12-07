package server

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/dispatch"
)

type sinkRecorder struct {
	mu  sync.Mutex
	got []dispatch.Event
}

func (r *sinkRecorder) Deliver(_ context.Context, _ dispatch.Subscription, ev dispatch.Event) dispatch.Result {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = append(r.got, ev)
	return dispatch.Result{Status: 200}
}

func (r *sinkRecorder) events() []dispatch.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]dispatch.Event(nil), r.got...)
}

// A post published through /v1 is the site's own write: it lands in the
// site's event log (GET /v1/events) and is delivered to a subscription whose
// sentence it matches, from the after-write source, in seconds.
func TestAPostPublishedThroughTheAPIReachesTheEventLogAndASubscription(t *testing.T) {
	s, h := queryRoutes(t)
	rec := &sinkRecorder{}
	s.DispatchSinks = map[string]dispatch.Sink{dispatch.SinkWebhook: rec}
	if _, err := dispatch.AddSubscription(s.Site(), dispatch.Subscription{Sentence: "all posts from me", Target: "https://display.example/hook"}); err != nil {
		t.Fatal(err)
	}
	owner := mint(t, s)
	if code, body := apiCall(t, h, "POST", "/v1/content/post", owner, `{"markdown":"# Projected\n\nhello"}`); code != 201 && code != 200 {
		t.Fatalf("publish = %d %v", code, body)
	}

	code, body := apiCall(t, h, "GET", "/v1/events", mint(t, s, "read"), "")
	evs, _ := body["events"].([]any)
	if code != 200 || len(evs) != 1 {
		t.Fatalf("events = %d %v", code, body)
	}
	ev := evs[0].(map[string]any)
	obj := ev["object"].(map[string]any)
	if ev["event"] != dispatch.PostPublished || !strings.HasSuffix(obj["url"].(string), ".html") || !strings.HasSuffix(obj["source"].(string), ".md") {
		t.Errorf("event = %v", ev)
	}
	if code, body := apiCall(t, h, "GET", "/v1/events?since="+body["cursor"].(string), owner, ""); code != 200 || len(body["events"].([]any)) != 0 {
		t.Errorf("after the cursor = %d %v", code, body)
	}

	deadline := time.Now().Add(5 * time.Second)
	for len(rec.events()) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := rec.events(); len(got) != 1 || got[0].Name != dispatch.PostPublished {
		t.Fatalf("delivered %+v, want the one post", got)
	}
	// Nothing for an agent without read scope.
	if code, _ := apiCall(t, h, "GET", "/v1/events", "", ""); code == 200 {
		t.Error("the event log answered without a credential")
	}
}
