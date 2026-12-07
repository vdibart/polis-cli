package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/discovery"
	"github.com/vdibart/polis-cli/cli-go/pkg/signing"
)

// polisDS answers the content registry and the event stream as a discovery
// service does, signed, and records what it was asked.
func polisDS(t *testing.T, content map[string]string, events string) (*httptest.Server, func() []string) {
	t.Helper()
	priv, pub, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var asked []string
	signed := func(w http.ResponseWriter, raw string) {
		var body map[string]interface{}
		_ = json.Unmarshal([]byte(raw), &body)
		sig, _ := signing.SignContent([]byte(discovery.BuildCanonicalJSON(body)), priv)
		body["ds_signature"] = sig
		body["ds_key_id"] = "test-ds"
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
		switch r.URL.Path {
		case "/.well-known/polis":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"public_key": string(pub), "key_id": "test-ds"})
		case "/v1/content":
			if raw, ok := content[r.URL.Query().Get("type")]; ok {
				signed(w, raw)
				return
			}
			signed(w, `{"count":0,"records":[]}`)
		case "/v1/stream":
			signed(w, events)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), asked...) }
}

func readItems(t *testing.T, h http.Handler, path string) ([]map[string]any, map[string]any) {
	t.Helper()
	w := get(t, h, path, "")
	if w.Code != http.StatusOK {
		t.Fatalf("%s = %d %s", path, w.Code, w.Body.String())
	}
	var env struct {
		Items      []map[string]any `json:"items"`
		Pagination map[string]any   `json:"pagination"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &env)
	return env.Items, env.Pagination
}

// ⭐ "Latest from all polis" is what the discovery service records across the
// whole network, newest first: posts and comments from its content registry,
// and what happened (follows, sites joining, attestations) from its event
// stream read newest first. It is not the owner's network.
func TestLatestFromAllPolisReadsTheDiscoveryServiceNewestFirst(t *testing.T) {
	ds, asked := polisDS(t, map[string]string{
		"pub.polis.post": `{"count":2,"records":[
			{"id":"2","type":"pub.polis.post","url":"https://bob.invalid/posts/20261124/two.html","actor":"bob.invalid","version":"sha256:b","created_at":"2026-11-24T10:00:00Z","metadata":{"title":"Two","published_at":"2026-11-24T10:00:00Z"}},
			{"id":"1","type":"pub.polis.post","url":"https://carol.invalid/posts/20261123/one.html","actor":"carol.invalid","version":"sha256:a","created_at":"2026-11-23T10:00:00Z","metadata":{"title":"One","published_at":"2026-11-23T10:00:00Z"}}]}`,
		"pub.polis.comment": `{"count":1,"records":[
			{"id":"7","type":"pub.polis.comment","url":"https://dan.invalid/content/pub.polis.core/comment/20261124/c.md","actor":"dan.invalid","version":"sha256:c","created_at":"2026-11-24T11:00:00Z","metadata":{"in_reply_to":"https://bob.invalid/posts/20261124/two.md","timestamp":"2026-11-24T11:00:00Z"}}]}`,
	}, `{"events":[
		{"id":31,"type":"pub.polis.attestation.issued","created_at":"2026-11-24T13:00:00Z","actor":"polis.invalid","signature":"s","payload":{"url":"https://polis.invalid/content/pub.polis.core/attestation/g.json","predicate":"pub.polis.attestation.grant","subject":"https://erin.invalid","subject_type":"identity"}},
		{"id":30,"type":"pub.polis.attestation.issued","created_at":"2026-11-24T12:00:00Z","actor":"erin.invalid","signature":"s","payload":{"url":"https://erin.invalid/content/pub.polis.core/attestation/a.json","predicate":"pub.polis.attestation.projection","subject":"https://erin.example","subject_type":"uri"}},
		{"id":20,"type":"pub.polis.site.registered","created_at":"2026-11-24T09:00:00Z","actor":"fay.invalid","signature":"s","payload":{"domain":"fay.invalid"}},
		{"id":10,"type":"pub.polis.follow.announced","created_at":"2026-11-23T09:00:00Z","actor":"gus.invalid","signature":"s","payload":{"target_domain":"bob.invalid"}}],
		"cursor":"10","has_more":true}`)
	withFakeSites(t, nil)
	s, h := queryRoutes(t)
	s.DiscoveryURL = ds.URL

	posts, _ := readItems(t, h, "/v1/query?pql=all+posts+from+all+polis&limit=2")
	if len(posts) != 2 || posts[0]["title"] != "Two" || posts[1]["title"] != "One" || posts[0]["author_domain"] != "bob.invalid" {
		t.Fatalf("posts = %v, want the registry's, newest first", posts)
	}

	comments, _ := readItems(t, h, "/v1/query?pql=all+comments+from+all+polis")
	if len(comments) != 1 || comments[0]["type"] != "comment" || comments[0]["target_url"] != "https://bob.invalid/posts/20261124/two.html" {
		t.Fatalf("comments = %v, want dan's, on bob's post", comments)
	}

	events, page := readItems(t, h, "/v1/query?pql=all+activity+from+all+polis")
	want := []struct{ event, actor, link string }{
		// The grant above it is bookkeeping, left out; the projection is said as what it claims.
		{"polis-projection", "erin.invalid", "https://erin.example"},
		{"polis-joined", "fay.invalid", ""},
		{"polis-follow", "gus.invalid", "https://bob.invalid"},
	}
	if len(events) != len(want) {
		t.Fatalf("events = %v", events)
	}
	for i, w := range want {
		e := events[i]
		link, _ := e["link"].(string)
		if e["type"] != "event" || e["event"] != w.event || e["actor"] != w.actor || link != w.link || e["published"] == nil {
			t.Errorf("event %d = %v, want %+v", i, e, w)
		}
	}
	if page["next_cursor"] != "10" {
		t.Errorf("next_cursor = %v, want the oldest event's id", page["next_cursor"])
	}

	// The stream was read newest first, and only for the public happenings.
	var streamAsk string
	for _, a := range asked() {
		if len(a) > 10 && a[:10] == "/v1/stream" {
			streamAsk = a
		}
	}
	q := mustQuery(t, streamAsk)
	if q.Get("order") != "newest" || q.Get("type") == "" {
		t.Errorf("stream asked %q, want order=newest and the event types", streamAsk)
	}
}

// A discovery service from before order=newest answers oldest first; months-old
// events are not shown as the latest.
func TestLatestFromAllPolisShowsNoEventsFromAnOldDiscoveryService(t *testing.T) {
	ds, _ := polisDS(t, nil, `{"events":[
		{"id":1,"type":"pub.polis.site.registered","created_at":"2026-01-01T09:00:00Z","actor":"a.invalid","signature":"s","payload":{}},
		{"id":2,"type":"pub.polis.site.registered","created_at":"2026-01-02T09:00:00Z","actor":"b.invalid","signature":"s","payload":{}}],
		"cursor":"2","has_more":true}`)
	s, h := queryRoutes(t)
	s.DiscoveryURL = ds.URL
	events, page := readItems(t, h, "/v1/query?pql=all+activity+from+all+polis")
	if len(events) != 0 || page["has_more"] == true {
		t.Errorf("events = %v (page %v), want none", events, page)
	}
}

// fakeSites answers the excerpt fetch for the internet: each address's body, a
// 404 for any other, and a count of what it was asked.
type fakeSites struct {
	mu     sync.Mutex
	bodies map[string]string
	asked  []string
}

func (f *fakeSites) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.asked = append(f.asked, r.URL.String())
	f.mu.Unlock()
	body, ok := f.bodies[r.URL.String()]
	code := http.StatusOK
	if !ok {
		code = http.StatusNotFound
	}
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
}

func withFakeSites(t *testing.T, bodies map[string]string) *fakeSites {
	t.Helper()
	f := &fakeSites{bodies: bodies}
	prev := allPolisExcerptClient
	allPolisExcerptClient = func() *http.Client { return &http.Client{Transport: f} }
	excerptMemo.Lock()
	excerptMemo.m = map[string]excerptMemoEntry{}
	excerptMemo.Unlock()
	t.Cleanup(func() { allPolisExcerptClient = prev })
	return f
}

// ⭐ The discovery service records a post's title cut at sixty characters and
// none of its words. A card from all polis carries an excerpt read from the
// post's own source (as the network's do), and the cut title is marked
// redundant so the card shows the words, not a truncated headline. The fetch
// goes only to the author's own domain, and is remembered.
func TestLatestFromAllPolisCarriesEachPostsExcerpt(t *testing.T) {
	ds, _ := polisDS(t, map[string]string{
		"pub.polis.post": `{"count":2,"records":[
			{"id":"2","type":"pub.polis.post","url":"https://bob.invalid/content/pub.polis.core/post/20261124/imagine.md","actor":"bob.invalid","version":"sha256:b","created_at":"2026-11-24T10:00:00Z","metadata":{"title":"Imagine collaborative posts: two authors sign the same conte","published_at":"2026-11-24T10:00:00Z"}},
			{"id":"1","type":"pub.polis.post","url":"https://elsewhere.invalid/content/pub.polis.core/post/20261123/one.md","actor":"carol.invalid","version":"sha256:a","created_at":"2026-11-23T10:00:00Z","metadata":{"title":"One","published_at":"2026-11-23T10:00:00Z"}}]}`,
	}, `{"events":[]}`)
	sites := withFakeSites(t, map[string]string{
		"https://bob.invalid/content/pub.polis.core/post/20261124/imagine.md": "---\ntitle: x\n---\nImagine collaborative posts: two authors sign the same content. Dual signatures.\n",
	})
	s, h := queryRoutes(t)
	s.DiscoveryURL = ds.URL

	posts, _ := readItems(t, h, "/v1/query?pql=all+posts+from+all+polis")
	if len(posts) != 2 {
		t.Fatalf("posts = %v", posts)
	}
	if ex, _ := posts[0]["excerpt"].(string); !strings.HasPrefix(ex, "Imagine collaborative posts: two authors sign the same content.") {
		t.Errorf("excerpt = %q, want the post's own words", ex)
	}
	if posts[0]["title_redundant"] != true {
		t.Errorf("title_redundant = %v, want true: the title is the excerpt cut short", posts[0]["title_redundant"])
	}
	if ex, _ := posts[1]["excerpt"].(string); ex != "" {
		t.Errorf("an address off the author's domain was read: excerpt %q", ex)
	}
	if len(sites.asked) != 1 {
		t.Fatalf("fetched %v, want only bob's post", sites.asked)
	}

	readItems(t, h, "/v1/query?pql=all+posts+from+all+polis")
	if len(sites.asked) != 1 {
		t.Errorf("fetched again on the second load: %v", sites.asked)
	}
}

// ⭐ All polis includes the owner's own site: the latest view and a search
// both show the owner's posts (my network leaves them out).
func TestAllPolisIncludesTheOwnersOwnPosts(t *testing.T) {
	s, h := queryRoutes(t)
	me := extractDomainFromURL(s.GetBaseURL())
	ds, _ := polisDS(t, map[string]string{
		"pub.polis.post": `{"count":1,"records":[
			{"id":"9","type":"pub.polis.post","url":"https://` + me + `/content/pub.polis.core/post/20260828/this-post-carries-its-own-terms.md","actor":"` + me + `","version":"sha256:t","created_at":"2026-08-28T10:00:00Z","metadata":{"title":"This post carries its own terms","published_at":"2026-08-28T10:00:00Z"}}]}`,
	}, `{"events":[]}`)
	withFakeSites(t, nil)
	s.DiscoveryURL = ds.URL

	latest, _ := readItems(t, h, "/v1/query?pql=all+posts+from+all+polis")
	if len(latest) != 1 || latest[0]["author_domain"] != me {
		t.Errorf("latest = %v, want the owner's post", latest)
	}
	found, _ := readItems(t, h, "/v1/query?pql=all+posts+from+all+polis&search=terms")
	if len(found) != 1 || found[0]["title"] != "This post carries its own terms" {
		t.Errorf("search = %v, want the owner's post", found)
	}
}

func mustQuery(t *testing.T, pathAndQuery string) url.Values {
	t.Helper()
	u, err := url.Parse(pathAndQuery)
	if err != nil {
		t.Fatalf("%q: %v", pathAndQuery, err)
	}
	return u.Query()
}

// ⭐ per_site=1: one card per site, its newest post, with how many more it has
// among the latest read; a busy site no longer fills the view.
func TestLatestFromAllPolisOnePerSite(t *testing.T) {
	rec := func(id, actor, at string) string {
		return `{"id":"` + id + `","type":"pub.polis.post","url":"https://` + actor + `/posts/20261124/p` + id + `.html","actor":"` + actor + `","version":"sha256:` + id + `","created_at":"` + at + `","metadata":{"title":"Post ` + id + `","published_at":"` + at + `"}}`
	}
	ds, asked := polisDS(t, map[string]string{
		"pub.polis.post": `{"count":5,"records":[` + strings.Join([]string{
			rec("5", "busy.invalid", "2026-11-24T10:00:00Z"),
			rec("4", "busy.invalid", "2026-11-24T09:00:00Z"),
			rec("3", "quiet.invalid", "2026-11-24T08:00:00Z"),
			rec("2", "busy.invalid", "2026-11-24T07:00:00Z"),
			rec("1", "other.invalid", "2026-11-24T06:00:00Z"),
		}, ",") + `]}`,
	}, `{"events":[]}`)
	withFakeSites(t, nil)
	s, h := queryRoutes(t)
	s.DiscoveryURL = ds.URL

	posts, page := readItems(t, h, "/v1/query?pql=all+posts+from+all+polis&per_site=1&limit=2")
	if len(posts) != 2 || posts[0]["title"] != "Post 5" || posts[1]["title"] != "Post 3" {
		t.Fatalf("posts = %v, want busy's newest then quiet's (the limit caps the cards)", posts)
	}
	if posts[0]["more_from_site"] != float64(2) || posts[1]["more_from_site"] != nil {
		t.Errorf("more_from_site = %v, %v; want 2 for busy, none for quiet", posts[0]["more_from_site"], posts[1]["more_from_site"])
	}
	if page["next_cursor"] != nil && page["next_cursor"] != "" {
		t.Errorf("next_cursor = %v: one window, no further pages", page["next_cursor"])
	}
	var q url.Values
	for _, a := range asked() {
		if strings.HasPrefix(a, "/v1/content?") && strings.Contains(a, "pub.polis.post") {
			q = mustQuery(t, a)
		}
	}
	if q.Get("limit") != "100" {
		t.Errorf("read %v posts, want the latest 100", q.Get("limit"))
	}
}

// ⭐ Only attestations a reader can take something from are shown, each as
// what it claims; the network's bookkeeping (grants, custody, an agent's
// disclosure) and any predicate with no sentence are left out. The events are
// read over, so a page of bookkeeping does not come back nearly empty, and a
// full page ends at the last event shown.
func TestLatestFromAllPolisShowsOnlyAttestationsThatSaySomething(t *testing.T) {
	att := func(id int, pred, subject string) string {
		return fmt.Sprintf(`{"id":%d,"type":"pub.polis.attestation.issued","created_at":"2026-11-24T12:00:%02dZ","actor":"a.invalid","signature":"s","payload":{"url":"https://a.invalid/x.json","predicate":%q,"subject":%q}}`, id, 60-id, pred, subject)
	}
	events := []string{
		att(9, "pub.polis.attestation.grant", "https://a.invalid"),
		att(8, "pub.polis.attestation.endorsement", "https://b.invalid"),
		att(7, "pub.polis.attestation.custody", "https://a.invalid"),
		att(6, "pub.polis.attestation.agent-disclosure", "https://a.invalid"),
		att(5, "com.example.something-new", "https://c.invalid"),
		att(4, "pub.polis.attestation.correction", "https://b.invalid/posts/p.html"),
		att(3, "pub.polis.attestation.same-as", "did:web:b.invalid"),
		att(2, "pub.polis.attestation.integrity", "https://d.invalid"),
	}
	ds, asked := polisDS(t, nil, `{"events":[`+strings.Join(events, ",")+`],"cursor":"2","has_more":true}`)
	s, h := queryRoutes(t)
	s.DiscoveryURL = ds.URL

	got, page := readItems(t, h, "/v1/query?pql=all+activity+from+all+polis&limit=2")
	if len(got) != 2 || got[0]["event"] != "polis-endorsement" || got[0]["link"] != "https://b.invalid" ||
		got[1]["event"] != "polis-correction" || got[1]["link"] != "https://b.invalid/posts/p.html" {
		t.Fatalf("events = %v, want the endorsement and the correction", got)
	}
	if page["next_cursor"] != "4" {
		t.Errorf("next_cursor = %v, want the last event shown", page["next_cursor"])
	}
	var streamAsk string
	for _, a := range asked() {
		if strings.HasPrefix(a, "/v1/stream") {
			streamAsk = a
		}
	}
	if q := mustQuery(t, streamAsk); q.Get("limit") != "8" {
		t.Errorf("stream asked for limit %q, want 8 (four events read for each shown)", q.Get("limit"))
	}

	all, _ := readItems(t, h, "/v1/query?pql=all+activity+from+all+polis")
	var kinds []string
	for _, e := range all {
		kinds = append(kinds, e["event"].(string))
	}
	if strings.Join(kinds, ",") != "polis-endorsement,polis-correction,polis-integrity" {
		t.Errorf("shown = %v: a subject that is not an https address, bookkeeping and an unknown predicate are left out", kinds)
	}
}
