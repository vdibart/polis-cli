package projection

import (
	"encoding/json"
	"testing"
)

// The landing route may be set for every source or for one; the more specific
// wins (Vincent, 2026-11-28). A source is an address or an object.
func TestTheMoreSpecificLandingRouteWins(t *testing.T) {
	c, err := ParseConfirmation([]byte(`{"v":"pub.polis.projection.v1","posts":"/polis/post",
		"sources":["https://vdibart.polis.pub",{"site":"https://bob.polis.pub","posts":"/bob/post"},{"site":"https://carol.polis.pub"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for src, want := range map[string]string{
		"https://vdibart.polis.pub": "/polis/post", "https://bob.polis.pub": "/bob/post",
		"https://carol.polis.pub": "/polis/post",
	} {
		if got := c.PostsRoute(src); got != want {
			t.Errorf("%s: %q, want %q", src, got, want)
		}
	}
	if !c.Names("https://bob.polis.pub") || !c.Names("https://carol.polis.pub") {
		t.Error("an object source is not named")
	}
	src := "https://bob.polis.pub/content/pub.polis.core/post/20260908/x.md"
	if got := RedirectTarget("https://vdibart.com", c, "https://bob.polis.pub", src); got != "https://vdibart.com/bob/post?source="+"https%3A%2F%2Fbob.polis.pub%2Fcontent%2Fpub.polis.core%2Fpost%2F20260908%2Fx.md" {
		t.Errorf("redirect = %s", got)
	}
	none, _ := ParseConfirmation(ConfirmationFor("https://vdibart.polis.pub"))
	if got := RedirectTarget("https://vdibart.com", none, "https://vdibart.polis.pub", src); got != "https://vdibart.com/" {
		t.Errorf("no route: redirect = %s, want the home page", got)
	}
}

// A route is a path on the website: anything that could leave it is ignored.
func TestALandingRouteThatCouldLeaveTheWebsiteIsIgnored(t *testing.T) {
	for _, bad := range []string{"https://evil.example/x", "//evil.example/x", "post", "/a?b=c", "/a#b", `/a\b`} {
		c := &Confirmation{Posts: bad, Sources: []Source{{Site: "https://a.polis.pub"}}}
		if got := c.PostsRoute("https://a.polis.pub"); got != "" {
			t.Errorf("%q was accepted as %q", bad, got)
		}
		if got := RedirectTarget("https://vdibart.com", c, "https://a.polis.pub", "x"); got != "https://vdibart.com/" {
			t.Errorf("%q redirects to %s", bad, got)
		}
	}
}

// The short form is written when a source has no route of its own, so a file
// written before routes existed reads the same.
func TestASourceWithoutARouteIsWrittenAsItsAddress(t *testing.T) {
	b, _ := json.Marshal(Confirmation{V: ConfirmationVersion, Sources: []Source{{Site: "https://a"}, {Site: "https://b", Posts: "/p"}}})
	if string(b) != `{"v":"pub.polis.projection.v1","sources":["https://a",{"site":"https://b","posts":"/p"}]}` {
		t.Errorf("written as %s", b)
	}
}
