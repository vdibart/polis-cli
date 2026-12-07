package sitelatest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// sites answers https://<domain>/pql/... with each site's body (a 503 for a
// site that is down), and counts the asks.
type sites struct {
	mu     sync.Mutex
	bodies map[string]string
	asks   map[string]int
}

func (s *sites) RoundTrip(r *http.Request) (*http.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asks[r.URL.Hostname()]++
	body, ok := s.bodies[r.URL.Hostname()]
	code := http.StatusOK
	if !ok {
		code = http.StatusServiceUnavailable
	}
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
}

func (s *sites) set(d, body string) { s.mu.Lock(); s.bodies[d] = body; s.mu.Unlock() }
func (s *sites) down(d string)      { s.mu.Lock(); delete(s.bodies, d); s.mu.Unlock() }
func (s *sites) asked(d string) int { s.mu.Lock(); defer s.mu.Unlock(); return s.asks[d] }

func latest(title, path string) string {
	b, _ := json.Marshal(map[string]any{"items": []map[string]string{{"title": title, "url": path, "published": "2026-11-29T03:28:44Z"}}})
	return string(b)
}

// stream hands out the events queued since the last read.
type stream struct {
	mu     sync.Mutex
	events []StreamEvent
	n      int
}

func (s *stream) push(evs ...StreamEvent) {
	s.mu.Lock()
	s.events = append(s.events, evs...)
	s.mu.Unlock()
}
func (s *stream) read(_ context.Context, cursor string) (StreamPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	from := 0
	_, _ = fmt.Sscanf(cursor, "%d", &from)
	return StreamPage{Events: append([]StreamEvent(nil), s.events[from:]...), Cursor: fmt.Sprint(len(s.events))}, nil
}

type rig struct {
	f     *Filler
	sites *sites
	st    *stream
	now   time.Time
}

func newRig(t *testing.T, allSites bool) *rig {
	t.Helper()
	r := &rig{sites: &sites{bodies: map[string]string{}, asks: map[string]int{}}, st: &stream{}, now: time.Date(2026, 11, 29, 6, 0, 0, 0, time.UTC)}
	r.f = &Filler{
		Store: &FileStore{Site: storage.At(t.TempDir())}, Stream: r.st.read, AllSites: allSites,
		Client: &http.Client{Transport: r.sites}, Now: func() time.Time { return r.now },
	}
	return r
}

func (r *rig) pass(t *testing.T) Result {
	t.Helper()
	res, err := r.f.Pass(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (r *rig) entry(t *testing.T, d string) Entry {
	t.Helper()
	got, err := r.f.Store.Get(context.Background(), []string{d})
	if err != nil {
		t.Fatal(err)
	}
	return got[d]
}

func published(d string) StreamEvent { return StreamEvent{Type: "pub.polis.post.published", Actor: d} }

func TestAPostEventFillsTheSitesOwnLatestPost(t *testing.T) {
	r := newRig(t, true)
	r.sites.set("alice.polis.pub", latest("Hello", "/posts/20261129/hello.html"))
	r.st.push(published("alice.polis.pub"))
	r.pass(t)
	e := r.entry(t, "alice.polis.pub")
	if !e.Known() || e.Title != "Hello" || e.URL != "https://alice.polis.pub/posts/20261129/hello.html" {
		t.Fatalf("entry = %+v", e)
	}
}

// ⛔ However many events a site emits, it is fetched at most once a minute.
func TestASiteIsFetchedAtMostOnceAMinute(t *testing.T) {
	r := newRig(t, true)
	r.sites.set("alice.polis.pub", latest("One", "/posts/1/one.html"))
	r.st.push(published("alice.polis.pub"))
	r.pass(t)
	r.now = r.now.Add(10 * time.Second)
	r.st.push(published("alice.polis.pub"), published("alice.polis.pub"))
	r.pass(t)
	if n := r.sites.asked("alice.polis.pub"); n != 1 {
		t.Fatalf("asked %d times within a minute, want 1", n)
	}
	r.now = r.now.Add(time.Minute)
	r.sites.set("alice.polis.pub", latest("Two", "/posts/2/two.html"))
	r.pass(t)
	if n := r.sites.asked("alice.polis.pub"); n != 2 || r.entry(t, "alice.polis.pub").Title != "Two" {
		t.Fatalf("after the minute: asked %d, entry %+v", n, r.entry(t, "alice.polis.pub"))
	}
}

// ⛔ Unreachability is never eviction: the last good entry stays, and the
// site is tried again later, with backoff.
func TestASiteThatDoesNotAnswerKeepsItsLastGoodEntry(t *testing.T) {
	r := newRig(t, true)
	r.sites.set("alice.polis.pub", latest("Kept", "/posts/1/kept.html"))
	r.st.push(published("alice.polis.pub"))
	r.pass(t)
	r.now = r.now.Add(2 * time.Minute)
	r.sites.down("alice.polis.pub")
	r.st.push(published("alice.polis.pub"))
	if res := r.pass(t); res.Failed != 1 {
		t.Fatalf("pass = %+v", res)
	}
	if e := r.entry(t, "alice.polis.pub"); e.Title != "Kept" {
		t.Fatalf("a site that did not answer lost its entry: %+v", e)
	}
	// Not again for its backoff (a minute after the first failure), then again.
	r.now = r.now.Add(30 * time.Second)
	r.pass(t)
	if n := r.sites.asked("alice.polis.pub"); n != 2 {
		t.Errorf("retried within its backoff: asked %d", n)
	}
	r.now = r.now.Add(time.Minute)
	r.sites.set("alice.polis.pub", latest("Back", "/posts/2/back.html"))
	r.pass(t)
	if e := r.entry(t, "alice.polis.pub"); e.Title != "Back" {
		t.Errorf("after the backoff: %+v", e)
	}
}

// An unpublished latest post is replaced by the site's newest remaining one,
// and a site with none left says so.
func TestAnUnpublishedPostIsReplacedByTheSitesNext(t *testing.T) {
	r := newRig(t, true)
	r.sites.set("alice.polis.pub", latest("Newest", "/posts/2/newest.html"))
	r.st.push(published("alice.polis.pub"))
	r.pass(t)
	r.now = r.now.Add(2 * time.Minute)
	r.sites.set("alice.polis.pub", latest("Older", "/posts/1/older.html"))
	r.st.push(StreamEvent{Type: "pub.polis.post.unpublished", Actor: "alice.polis.pub"})
	r.pass(t)
	if e := r.entry(t, "alice.polis.pub"); e.Title != "Older" {
		t.Fatalf("after an unpublish: %+v", e)
	}
	r.now = r.now.Add(2 * time.Minute)
	r.sites.set("alice.polis.pub", `{"items":[]}`)
	r.st.push(StreamEvent{Type: "pub.polis.post.unpublished", Actor: "alice.polis.pub"})
	r.pass(t)
	if e := r.entry(t, "alice.polis.pub"); !e.None || e.Title != "" {
		t.Fatalf("a site with no posts left: %+v", e)
	}
}

// The sweep fills sites the cache should hold and has never fetched, a few
// per pass; without AllSites, a stranger's events are ignored.
func TestTheSweepFillsWantedSitesAndNothingElse(t *testing.T) {
	r := newRig(t, false)
	var wanted []string
	for i := 0; i < SweepCap+10; i++ {
		d := fmt.Sprintf("s%d.polis.pub", i)
		wanted = append(wanted, d)
		r.sites.set(d, latest("Post "+d, "/posts/1/p.html"))
	}
	r.f.Wanted = func(context.Context) ([]string, error) { return wanted, nil }
	r.sites.set("stranger.example", latest("No", "/posts/1/no.html"))
	r.st.push(published("stranger.example"))
	res := r.pass(t)
	if res.Wanted != SweepCap || res.Filled != FetchCap {
		t.Errorf("first pass = %+v, want %d marked and %d fetched", res, SweepCap, FetchCap)
	}
	if r.sites.asked("stranger.example") != 0 {
		t.Error("a site nobody wants was fetched")
	}
	for i := 0; i < 5; i++ {
		r.now = r.now.Add(time.Minute)
		r.pass(t)
	}
	got, _ := r.f.Store.Get(context.Background(), wanted)
	if len(got) != len(wanted) {
		t.Errorf("after a few passes %d of %d wanted sites are held", len(got), len(wanted))
	}
}

// A site's answer is taken only for its own address: a post "on" another
// site is not believed.
func TestAnAnswerNamingAnotherSiteIsRefused(t *testing.T) {
	for _, u := range []string{"https://evil.example/posts/1/x.html", "//evil.example/x", "http://alice.polis.pub/posts/1/x.html", "https://alice.polis.pub:8443/x.html"} {
		if p := PageOn("alice.polis.pub", u); p != "" {
			t.Errorf("PageOn(%q) = %q, want refused", u, p)
		}
	}
	if p := PageOn("alice.polis.pub", "/content/pub.polis.core/post/1/x.md"); p != "https://alice.polis.pub/content/pub.polis.core/post/1/x.html" {
		t.Errorf("own path = %q", p)
	}
	r := newRig(t, true)
	r.sites.set("alice.polis.pub", latest("Elsewhere", "https://evil.example/posts/1/x.html"))
	r.st.push(published("alice.polis.pub"))
	r.pass(t)
	if e := r.entry(t, "alice.polis.pub"); e.Known() {
		t.Errorf("an answer naming another site was kept: %+v", e)
	}
}

func TestDomain(t *testing.T) {
	for in, want := range map[string]string{
		"Alice.Polis.Pub": "alice.polis.pub", "https://alice.polis.pub/": "alice.polis.pub",
		"https://alice.polis.pub/posts/x": "alice.polis.pub", "localhost": "", "": "", "a b.com": "",
	} {
		if got := Domain(in); got != want {
			t.Errorf("Domain(%q) = %q, want %q", in, got, want)
		}
	}
}
