package sitecheck

import (
	"encoding/json"
	"strings"
	"testing"
)

// withBundle gives a test site a manifest the way a real site publishes one:
// .well-known/polis points at it, and it names each type's dir and mount.
func withBundle(s *remoteSite, mount string) {
	var wk map[string]interface{}
	_ = json.Unmarshal([]byte(s.files["/.well-known/polis"]), &wk)
	wk["bundles"] = map[string]interface{}{"pub.polis.core": map[string]string{"path": "content/pub.polis.core/bundle.json"}}
	s.files["/.well-known/polis"] = string(mustJSON(wk))
	s.files["/content/pub.polis.core/bundle.json"] = `{"name":"pub.polis.core","types":{` +
		`"pub.polis.post":{"dir":"post","mount":"` + mount + `"},` +
		`"pub.polis.comment":{"dir":"comment","mount":"/comments"}}}`
}

// People share a post's page; what is signed is its source. A page address is
// checked as the source it is rendered from, found through the site's own
// bundle, and the report says it did that.
func TestAPostsPageIsCheckedAsItsSignedSource(t *testing.T) {
	site, _ := signedRemoteSite(t, 1)
	withBundle(site, "/posts")
	ts := site.serve(t)

	r := NewRemote().RunArtifact(ts.URL + "/posts/20260101/p0.html")
	if !r.OK() || r.Totals.Passed == 0 {
		t.Fatalf("the page's source should verify: %+v %s", r.Checks, r.FatalError)
	}
	if want := ts.URL + "/content/pub.polis.core/post/20260101/p0.md"; r.Target != want {
		t.Errorf("target = %q, want the source %q", r.Target, want)
	}
	if !strings.Contains(r.Note, "checked as the signed source") {
		t.Errorf("the note must say a page was resolved to its source: %q", r.Note)
	}
}

// The mount is the site's to choose, so the mapping follows the manifest, not
// a convention.
func TestAPageIsResolvedThroughTheSitesOwnMount(t *testing.T) {
	site, _ := signedRemoteSite(t, 1)
	withBundle(site, "/writing")
	ts := site.serve(t)
	rr := NewRemote()
	if got, _ := rr.SourceFor(ts.URL + "/writing/20260101/p0.html"); got != ts.URL+"/content/pub.polis.core/post/20260101/p0.md" {
		t.Errorf("custom mount: got %q", got)
	}
	if got, note := rr.SourceFor(ts.URL + "/posts/20260101/p0.html"); got != ts.URL+"/posts/20260101/p0.html" || note != "" {
		t.Errorf("an address under no mount is left alone: got %q %q", got, note)
	}
}

// A source address is used as given, at no extra cost.
func TestASourceAddressIsUsedAsGiven(t *testing.T) {
	site, _ := signedRemoteSite(t, 1)
	withBundle(site, "/posts")
	ts := site.serve(t)
	src := ts.URL + "/content/pub.polis.core/post/20260101/p0.md"
	if got, note := NewRemote().SourceFor(src); got != src || note != "" {
		t.Errorf("got %q %q", got, note)
	}
	if site.hitCount("/content/pub.polis.core/bundle.json") != 0 {
		t.Error("a source address should not fetch the bundle")
	}
}

// A site-only run checks the site and leaves each item to its own address:
// the per-item checks are present, not applicable, and say why.
func TestASiteOnlyRunLeavesEachItemToItsOwnAddress(t *testing.T) {
	site, _ := signedRemoteSite(t, 2)
	ts := site.serve(t)
	rr := NewRemote()
	rr.SiteOnly = true
	r := rr.RunSite(ts.URL)
	for _, id := range siteOnlyChecks {
		var found *Check
		for i := range r.Checks {
			if r.Checks[i].ID == id {
				found = &r.Checks[i]
			}
		}
		if found == nil || found.Outcome != OutcomeNotApplicable || !strings.Contains(found.Reason, "its own address") {
			t.Errorf("%s: want not applicable with the reason, got %+v", id, found)
		}
	}
	if site.hitCount("/content/pub.polis.core/post/20260101/p0.md") != 0 {
		t.Error("a site-only run fetched a post")
	}
	for _, c := range r.Checks {
		if c.ID == "index.consistency" && (c.Outcome != OutcomeNotApplicable || !strings.Contains(c.Reason, "listing 2 entries (post 2)")) {
			t.Errorf("index.consistency: want not applicable with the index's census, got %+v", c)
		}
	}
	// The full run still checks every item.
	full := NewRemote().RunSite(ts.URL)
	for _, c := range full.Checks {
		if c.ID == "content.posts" && c.Outcome != OutcomePassed {
			t.Errorf("a full run checks the posts: %+v", c)
		}
	}
}
