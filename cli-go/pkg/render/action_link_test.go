package render

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// tipJar is a third-party "button" as its maker hands it out: a link styled
// inline. polis draws it as a plain link unless it is marked as an action.
const tipJar = `<a href="https://example.com/tipjar.html?to=X:1&amp;amounts=5,10,25" target="_blank" rel="noopener" style="display:inline-block;position:fixed;inset:0;background:#2b2622;color:#f7f1e6">🌰 Tip me</a>`

// TestAnActionLinkKeepsItsClassAndLosesAnyStyle: class="action" reaches the
// page, so the shape can draw the pill, and style never does, so nothing a
// writer puts in a body can colour or place it.
func TestAnActionLinkKeepsItsClassAndLosesAnyStyle(t *testing.T) {
	in := strings.Replace(tipJar, `<a href`, `<a class="action" href`, 1)
	out, err := MarkdownToHTML(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `class="action"`) {
		t.Errorf("the action class was dropped: %s", out)
	}
	if !strings.Contains(out, `href="https://example.com/tipjar.html?to=X:1&amp;amounts=5,10,25"`) {
		t.Errorf("the link was not kept: %s", out)
	}
	if strings.Contains(out, "style=") || strings.Contains(out, "position:fixed") {
		t.Errorf("inline style reached the page: %s", out)
	}
}

// TestAStyledLinkIsAPlainLink: the maker's own markup, unmarked, is a link
// and nothing more.
func TestAStyledLinkIsAPlainLink(t *testing.T) {
	out, err := MarkdownToHTML(tipJar)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "style=") || strings.Contains(out, "#2b2622") {
		t.Errorf("inline style reached the page: %s", out)
	}
	if !strings.Contains(out, "🌰 Tip me</a>") {
		t.Errorf("the link's words were lost: %s", out)
	}
}

// TestTheShapeDrawsAnActionOnlyInsideABodyAndOnlyFromTokens: the pill is
// scoped to what people wrote (.ex) and names no colour of its own.
func TestTheShapeDrawsAnActionOnlyInsideABodyAndOnlyFromTokens(t *testing.T) {
	css, err := os.ReadFile("../bundle/fixtures/pub.polis.core/shapes/v5/v5.css")
	if err != nil {
		t.Fatal(err)
	}
	rules := regexp.MustCompile(`(?m)^([^{}\n]*\.action[^{}\n]*)\{([^}]*)\}`).FindAllStringSubmatch(string(css), -1)
	if len(rules) == 0 {
		t.Fatal("the shape draws no action link")
	}
	for _, r := range rules {
		sel, body := strings.TrimSpace(r[1]), r[2]
		if !strings.HasPrefix(sel, ".ex a.action") {
			t.Errorf("an action rule reaches outside a body: %s", sel)
		}
		if strings.Contains(body, "#") || regexp.MustCompile(`\b(rgb|hsl)a?\(`).MatchString(body) {
			t.Errorf("%s names a colour instead of a token: %s", sel, body)
		}
	}
	for _, tok := range []string{"var(--action)", "var(--action-ink)"} {
		if !strings.Contains(string(css), tok) {
			t.Errorf("the pill does not draw from %s", tok)
		}
	}
}
