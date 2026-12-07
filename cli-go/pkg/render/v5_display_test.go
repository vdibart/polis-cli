package render

import (
	"strings"
	"testing"
)

// A commenter with a confirmed display website is shown by it, its polis site
// one click away; without a host's lookup, or without one, by its polis domain.
func TestACommenterIsShownByItsDisplayWebsite(t *testing.T) {
	if got := v5CommentAuthor("bob.polis.pub"); got != `<a href="https://bob.polis.pub" rel="noopener">bob.polis.pub</a>` {
		t.Errorf("no lookup: %s", got)
	}
	DisplayOf = func(d string) string {
		switch d {
		case "dana.polis.pub":
			return "https://www.danawrites.com"
		case "evil.polis.pub":
			return `https://x.example/"><script>`
		}
		return ""
	}
	t.Cleanup(func() { DisplayOf = nil })
	got := v5CommentAuthor("dana.polis.pub")
	if !strings.Contains(got, `href="https://www.danawrites.com"`) || !strings.Contains(got, `>www.danawrites.com</a>`) ||
		!strings.Contains(got, `href="https://dana.polis.pub"`) {
		t.Errorf("display: %s", got)
	}
	if got := v5CommentAuthor("evil.polis.pub"); strings.Contains(got, "script") || !strings.Contains(got, ">evil.polis.pub</a>") {
		t.Errorf("a malformed origin was used: %s", got)
	}
}
