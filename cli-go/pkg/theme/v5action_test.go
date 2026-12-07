package theme

import (
	"os"
	"strings"
	"testing"
)

// TestTheActionTokensDefaultToTheFilledButton: a theme that sets neither
// writes nothing for them, and the shape's default is the filled-button pair
// the contrast check already covers.
func TestTheActionTokensDefaultToTheFilledButton(t *testing.T) {
	th, err := ParseV5Theme([]byte(`{"tokens":{"site":"#397f84"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if css := V5ThemeCSS("t", th); strings.Contains(css, "--action") {
		t.Errorf("a theme that sets no action token wrote one: %s", css)
	}
	shape, err := os.ReadFile("../bundle/fixtures/pub.polis.core/shapes/v5/v5.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--action: var(--site-text);", "--action-ink: var(--ink);"} {
		if !strings.Contains(string(shape), want) {
			t.Errorf("the shape does not declare %s", want)
		}
	}
	if th.colour("action") != th.SiteText() || th.colour("action-ink") != th.Get("ink") {
		t.Errorf("site and ink do not resolve to the filled button: %s on %s", th.colour("action-ink"), th.colour("action"))
	}
}

// TestASetActionTokenIsWritten: a colour a theme (or a site) sets is the
// custom property the pill draws from.
func TestASetActionTokenIsWritten(t *testing.T) {
	th, err := ParseV5Theme([]byte(`{"tokens":{"action":"#2b2622","action-ink":"#f7f1e6"}}`))
	if err != nil {
		t.Fatal(err)
	}
	css := V5ThemeCSS("t", th)
	for _, want := range []string{"--action: #2b2622;", "--action-ink: #f7f1e6;"} {
		if !strings.Contains(css, want) {
			t.Errorf("want %s in %s", want, css)
		}
	}
	if p := CheckV5Contrast(th); len(p) != 0 {
		t.Errorf("a readable pair was refused: %v", p)
	}
}

// TestTheActionTokensTakeOnlyTheirChoicesOrAColour: the contract refuses
// anything else, naming the token.
func TestTheActionTokensTakeOnlyTheirChoicesOrAColour(t *testing.T) {
	for _, bad := range []string{
		`{"tokens":{"action":"ink"}}`,
		`{"tokens":{"action":"red"}}`,
		`{"tokens":{"action-ink":"site"}}`,
		`{"tokens":{"action-ink":"#2b2622; position: fixed"}}`,
	} {
		if _, err := ParseV5Theme([]byte(bad)); err == nil || !strings.Contains(err.Error(), "action") {
			t.Errorf("%s: want a refusal naming the token, got %v", bad, err)
		}
	}
}

// TestAnUnreadableActionIsRefused: text that does not reach 4.5:1 on its
// fill is refused, whichever of the two is set, for a theme and for a site's
// own values over it.
func TestAnUnreadableActionIsRefused(t *testing.T) {
	for _, def := range []string{
		`{"tokens":{"action":"#f0f0f0"}}`,                        // a pale fill under the default ink
		`{"tokens":{"action-ink":"#3a8a90"}}`,                    // a mid ink on the default fill
		`{"tokens":{"action":"#777777","action-ink":"#888888"}}`, // both set, too close
	} {
		th, err := ParseV5Theme([]byte(def))
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, p := range CheckV5Contrast(th) {
			if p.Pair == "action-ink on action" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: the unreadable pair was not refused: %v", def, CheckV5Contrast(th))
		}
	}

	dir, site := v5SiteWithTheme(t)
	if _, err := SetSiteTokens(site, "base", map[string]string{"action": "#f0f0f0"}, false); err == nil || !strings.Contains(err.Error(), "action-ink on action") {
		t.Errorf("a site's unreadable action was written: %v", err)
	}
	// And a readable one is, and reaches the stylesheet.
	if _, err := SetSiteTokens(site, "base", map[string]string{"action": "#2b2622", "action-ink": "#f7f1e6"}, false); err != nil {
		t.Fatalf("a readable action was refused: %v", err)
	}
	if css := styles(t, dir, site); !strings.Contains(css, "--action: #2b2622;") {
		t.Error("the site's action colour did not reach styles.css")
	}
}
