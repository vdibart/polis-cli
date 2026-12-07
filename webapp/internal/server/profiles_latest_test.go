package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/following"
	"github.com/vdibart/polis-cli/cli-go/pkg/sitelatest"
	"github.com/vdibart/polis-cli/cli-go/pkg/stream"
	"net/http/httptest"
)

// answeringSites answers the internet for the sites asked for their latest
// post: each address's body (a 404 for any other), and a record of the asks.
type answeringSites struct {
	mu     sync.Mutex
	bodies map[string]string
	asked  []string
}

func (a *answeringSites) RoundTrip(r *http.Request) (*http.Response, error) {
	a.mu.Lock()
	a.asked = append(a.asked, r.URL.String())
	a.mu.Unlock()
	body, ok := a.bodies[r.URL.String()]
	code := http.StatusOK
	if !ok {
		code = http.StatusNotFound
	}
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
}

func (a *answeringSites) count() int { a.mu.Lock(); defer a.mu.Unlock(); return len(a.asked) }

func latestOf(site string) string {
	return "https://" + site + "/pql/all+posts+by+date?limit=1"
}

// noFetching fails the test on any request made through the default
// transport while it is installed: a read must not fetch.
type noFetching struct {
	mu    sync.Mutex
	asked []string
	// pass is a host the test's own fake service answers on.
	pass string
	prev http.RoundTripper
}

func (n *noFetching) RoundTrip(r *http.Request) (*http.Response, error) {
	if n.pass != "" && r.URL.Host == n.pass {
		return n.prev.RoundTrip(r)
	}
	n.mu.Lock()
	n.asked = append(n.asked, r.URL.String())
	n.mu.Unlock()
	return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}, Request: r}, nil
}

func forbidFetching(t *testing.T, pass ...string) *noFetching {
	t.Helper()
	prev := http.DefaultTransport
	n := &noFetching{prev: prev}
	if len(pass) > 0 {
		n.pass = pass[0]
	}
	http.DefaultTransport = n
	t.Cleanup(func() { http.DefaultTransport = prev })
	return n
}

// ⭐ The owner's network carries each site's latest post as THAT SITE says it
// (Vincent, 2026-11-26), from the cache the background filler keeps (the
// sites the owner follows, swept): a site with no post says so, one that never
// answered says nothing, a post's address on another site is not taken. ⛔ The
// read itself asks no one. Each card also wears its site's avatar.
func TestMyNetworksProfilesCarryEachSitesOwnLatestPost(t *testing.T) {
	sites := &answeringSites{bodies: map[string]string{
		latestOf("friend.example"): `{"items":[{"title":"Models of content discovery","url":"/posts/20260323/models.html","published":"2026-03-23T01:51:26Z"}]}`,
		latestOf("fan.example"):    `{"items":[]}`,
		latestOf("sly.example"):    `{"items":[{"title":"Elsewhere","url":"https://other.example/posts/x.html","published":"2026-11-01T00:00:00Z"}]}`,
	}}
	s, h := queryRoutes(t)
	f := &following.FollowingFile{}
	for _, d := range []string{"friend.example", "selfhosted.example", "sly.example", "fan.example"} {
		f.Add("https://" + d)
	}
	if err := following.SaveSigned(s.Site(), f, s.PrivateKey); err != nil {
		t.Fatal(err)
	}
	st := stream.NewStore(s.Site(), s.GetDiscoveryDomain(), "pub.polis.core")
	if err := st.SaveState("pub.polis.follow", stream.FollowerState{Followers: []string{"friend.example", "fan.example"}, Count: 2}); err != nil {
		t.Fatal(err)
	}
	// The background filler: the followed sites, swept, each asked once.
	filler := s.siteLatestFiller()
	filler.Client = &http.Client{Transport: sites}
	filler.Stream = nil
	if _, err := filler.Pass(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := sites.count(); n != 4 {
		t.Fatalf("the filler asked %d sites, want each followed site once", n)
	}

	type item struct {
		Domain       string `json:"author_domain"`
		Relationship string `json:"relationship"`
		NoPosts      bool   `json:"no_posts"`
		Avatar       *struct {
			BG string `json:"bg"`
		} `json:"author_avatar"`
		RecentPost *struct {
			Title, URL string
		} `json:"recent_post"`
	}
	read := func(path, token string) map[string]item {
		t.Helper()
		w := get(t, h, path, token)
		if w.Code != http.StatusOK {
			t.Fatalf("%s = %d %s", path, w.Code, w.Body.String())
		}
		var env struct{ Items []item }
		_ = json.Unmarshal(w.Body.Bytes(), &env)
		by := map[string]item{}
		for _, it := range env.Items {
			by[it.Domain] = it
		}
		return by
	}

	nf := forbidFetching(t)
	got := read("/v1/query?pql=all+profiles+from+my+network&latest=site", mint(t, s, "read"))
	if len(got) != 4 {
		t.Fatalf("items = %+v, want who I follow and who follows me", got)
	}
	if fr := got["friend.example"]; fr.Relationship != "mutual" || fr.RecentPost == nil || fr.RecentPost.Title != "Models of content discovery" ||
		fr.RecentPost.URL != "https://friend.example/posts/20260323/models.html" {
		t.Errorf("friend = %+v, want mutual with the post its own site names, on its page", fr)
	}
	if fan := got["fan.example"]; !fan.NoPosts || fan.RecentPost != nil {
		t.Errorf("fan = %+v, want no posts yet", fan)
	}
	if sh := got["selfhosted.example"]; sh.NoPosts || sh.RecentPost != nil {
		t.Errorf("selfhosted = %+v, want nothing said: it did not answer", sh)
	}
	if sly := got["sly.example"]; sly.RecentPost != nil {
		t.Errorf("sly = %+v: a post's address on another site was taken", sly)
	}
	for _, it := range got {
		if it.Avatar == nil || it.Avatar.BG == "" {
			t.Errorf("%s has no avatar", it.Domain)
		}
	}
	for _, u := range nf.asked {
		if strings.Contains(u, "/pql/") {
			t.Errorf("the read fetched %s", u)
		}
	}
	if n := sites.count(); n != 4 {
		t.Errorf("the read asked the sites again (%d asks)", n)
	}
}

// ⛔ A stranger's read never makes the server fetch, latest=site or not.
func TestAStrangersReadAsksNoSiteForItsLatestPost(t *testing.T) {
	s, h := queryRoutes(t)
	f := &following.FollowingFile{}
	f.Add("https://friend.example")
	if err := following.SaveSigned(s.Site(), f, s.PrivateKey); err != nil {
		t.Fatal(err)
	}
	nf := forbidFetching(t)
	me := extractDomainFromURL(s.GetBaseURL())
	w := get(t, h, "/pql/all+profiles+from+"+me+"%27s+network?latest=site", "")
	if w.Code != http.StatusOK {
		t.Fatalf("public following = %d %s", w.Code, w.Body.String())
	}
	for _, u := range nf.asked {
		if strings.Contains(u, "/pql/") {
			t.Errorf("a stranger's read fetched %s", u)
		}
	}
}

// ⭐ polis.pub/gather's people (all profiles from all polis) show each site's
// latest post as the site said it, from the cache, never the discovery
// service's record; a site the cache has not heard from shows none. ⛔ A
// stranger's read fetches nothing.
func TestAllPolisProfilesShowTheSitesOwnWordFromTheCache(t *testing.T) {
	ds := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/sites/list" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"rows": []map[string]string{
			{"domain": "alice.polis.pub", "recent_post_title": "The directory's idea", "recent_post_url": "https://alice.polis.pub/posts/1/old.html"},
			{"domain": "bob.polis.pub", "recent_post_title": "Also the directory's", "recent_post_url": "https://bob.polis.pub/posts/1/x.html"},
		}})
	}))
	defer ds.Close()
	s, h := queryRoutes(t)
	s.DiscoveryURL = ds.URL
	if err := s.siteLatestFile().Put(context.Background(), sitelatest.Row{Entry: sitelatest.Entry{
		Domain: "alice.polis.pub", Title: "Alice's own latest", URL: "https://alice.polis.pub/posts/2/new.html",
		Published: "2026-11-29T03:28:44Z", Filled: "2026-11-29T03:29:00Z",
	}}); err != nil {
		t.Fatal(err)
	}
	nf := forbidFetching(t, strings.TrimPrefix(ds.URL, "http://"))
	w := get(t, h, "/pql/all+profiles+from+all+polis+by+activity", "")
	if w.Code != http.StatusOK {
		t.Fatalf("all profiles = %d %s", w.Code, w.Body.String())
	}
	var env struct {
		Items []struct {
			Domain     string `json:"author_domain"`
			RecentPost *struct {
				Title, URL string
			} `json:"recent_post"`
		}
	}
	_ = json.Unmarshal(w.Body.Bytes(), &env)
	by := map[string]*struct{ Title, URL string }{}
	for _, it := range env.Items {
		by[it.Domain] = it.RecentPost
	}
	if a := by["alice.polis.pub"]; a == nil || a.Title != "Alice's own latest" || a.URL != "https://alice.polis.pub/posts/2/new.html" {
		t.Errorf("alice = %+v, want her own word from the cache", a)
	}
	if b, ok := by["bob.polis.pub"]; !ok || b != nil {
		t.Errorf("bob = %+v (listed %v), want listed with no latest post: the cache has not heard from him", b, ok)
	}
	for _, u := range nf.asked {
		if strings.Contains(u, "/pql/") {
			t.Errorf("a stranger's read fetched %s", u)
		}
	}
}
