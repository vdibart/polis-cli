package ops

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/bundle"
	"github.com/vdibart/polis-cli/cli-go/pkg/render"
	"github.com/vdibart/polis-cli/cli-go/pkg/site"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// themeRenderer records whole-site renders.
type themeRenderer struct {
	full int
	err  error
}

func (f *themeRenderer) PublishStream(string) error { return nil }
func (f *themeRenderer) RenderV5Change(string) (*render.RenderStats, bool, error) {
	return nil, false, nil
}
func (f *themeRenderer) RenderAll(bool) (*render.RenderStats, error) {
	f.full++
	return &render.RenderStats{}, f.err
}

type themeEvent struct {
	action string
	fields map[string]any
}

func themeSite(t *testing.T) (ThemeSite, string, *themeRenderer, *[]themeEvent) {
	t.Helper()
	dir := t.TempDir()
	if _, err := site.Init(storage.At(dir), site.InitOptions{BaseURL: "https://maya.example"}); err != nil {
		t.Fatal(err)
	}
	r := &themeRenderer{}
	var events []themeEvent
	return ThemeSite{
		Site:        storage.At(dir),
		NewRenderer: func() (SiteRenderer, error) { return r, nil },
		Emit:        func(a string, f map[string]any) { events = append(events, themeEvent{a, f}) },
	}, dir, r, &events
}

func registryOf(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, ".polis", "bundles", "registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// otherTheme is a selectable theme the site is not on.
func otherTheme(t *testing.T, c ThemeSite) string {
	t.Helper()
	active, _ := bundle.GetActiveThemeName(c.Site)
	choices, err := SelectableThemes(c.Site, "")
	if err != nil || len(choices) < 2 {
		t.Fatalf("selectable themes = %v, %v; want at least two", choices, err)
	}
	for _, n := range choices {
		if n != strings.TrimPrefix(active, "pub.polis.themes.") {
			return n
		}
	}
	t.Fatal("no other theme")
	return ""
}

// ⭐ A switch sets the registry, writes the stylesheet, renders the whole site
// and logs the write under its operation, whoever asks for it.
func TestSetThemeSwitchesRendersAndLogs(t *testing.T) {
	c, dir, r, events := themeSite(t)
	name := otherTheme(t, c)
	ctx := WithRequestMeta(context.Background(), &RequestMeta{RequestID: "req-1", Surface: SurfaceCLI})

	got, err := SetTheme(ctx, c, name)
	if err != nil {
		t.Fatal(err)
	}
	if got.Theme != name || !got.Rendered {
		t.Errorf("answer = %+v, want %s rendered", got, name)
	}
	if !strings.Contains(registryOf(t, dir), `"pub.polis.themes.`+name+`"`) {
		t.Errorf("registry does not name %s: %s", name, registryOf(t, dir))
	}
	if _, err := os.Stat(filepath.Join(dir, "styles.css")); err != nil {
		t.Errorf("styles.css not written: %v", err)
	}
	if r.full != 1 {
		t.Errorf("whole-site renders = %d, want 1", r.full)
	}
	if len(*events) == 0 || (*events)[0].action != "pub.polis.site.theme_switch" {
		t.Fatalf("events = %v, want pub.polis.site.theme_switch first", *events)
	}
	f := (*events)[0].fields
	if f["theme"] != name || f["op"] != "pub.polis.site.set_theme" || f["surface"] != SurfaceCLI || f["request_id"] != "req-1" {
		t.Errorf("event fields = %v", f)
	}
}

// ⛔ A reserved theme, an unknown one and one the shape cannot draw are refused
// before anything changes, and the refusal names the themes that may be chosen.
func TestSetThemeRefusesAndNamesTheChoices(t *testing.T) {
	c, dir, r, events := themeSite(t)

	if err := bundle.SetActiveShapeName(c.Site, "v4"); err != nil {
		t.Fatal(err)
	}
	v4Choices, _ := SelectableThemes(c.Site, "")
	before := registryOf(t, dir)
	for _, tc := range []struct{ name, says string }{
		{"sols", "reserved"},
		{"pub.polis.themes.stardust", "reserved"},
		{"nonexistent", "Unknown theme"},
		{"daryl", "not offered for this site's shape"}, // v5-only, on a v4 site
		{"", "theme is required"},
	} {
		_, err := SetTheme(context.Background(), c, tc.name)
		if !errors.Is(err, ErrThemeRefused) || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%q: err = %v, want a refusal saying %q", tc.name, err, tc.says)
			continue
		}
		if tc.name != "" && (len(v4Choices) == 0 || !strings.Contains(err.Error(), "choose one of: "+strings.Join(v4Choices, ", "))) {
			t.Errorf("%q: refusal %q does not name the choices %v", tc.name, err, v4Choices)
		}
	}
	for _, n := range v4Choices {
		if n == "sols" || n == "stardust" || n == "daryl" {
			t.Errorf("choices %v include %s", v4Choices, n)
		}
	}

	if after := registryOf(t, dir); after != before {
		t.Errorf("a refused switch changed the registry:\n%s\n→\n%s", before, after)
	}
	if r.full != 0 || len(*events) != 0 {
		t.Errorf("a refused switch rendered (%d) or logged (%v)", r.full, *events)
	}
}

// A failed render never undoes the switch: the next render uses the theme.
func TestSetThemeKeepsTheSwitchWhenTheRenderFails(t *testing.T) {
	c, dir, r, _ := themeSite(t)
	r.err = errors.New("boom")
	var warned string
	c.Warn = func(f string, a ...any) { warned = f }
	name := otherTheme(t, c)
	got, err := SetTheme(context.Background(), c, name)
	if err != nil {
		t.Fatal(err)
	}
	if got.Rendered || warned == "" {
		t.Errorf("rendered = %v, warned = %q; want an unrendered switch, reported", got.Rendered, warned)
	}
	if !strings.Contains(registryOf(t, dir), `"pub.polis.themes.`+name+`"`) {
		t.Error("the switch was undone by a failed render")
	}
}

// ⭐ A v5 theme defined by its tokens alone (daryl) is offered on a v5 site
// and the switch accepts it: what theme.list offers, the switch takes.
func TestSetThemeAcceptsAV5ThemeDefinedByItsTokensAlone(t *testing.T) {
	c, dir, _, _ := themeSite(t)
	if shape, _ := bundle.GetActiveShapeName(c.Site); shape != "v5" {
		t.Fatalf("a new site is on %s, want v5", shape)
	}
	choices, _ := SelectableThemes(c.Site, "")
	if !strings.Contains(strings.Join(choices, ","), "daryl") {
		t.Fatalf("choices %v do not offer daryl on a v5 site", choices)
	}
	if _, err := SetTheme(context.Background(), c, "daryl"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(registryOf(t, dir), `"pub.polis.themes.daryl"`) {
		t.Error("registry does not name daryl")
	}
	if _, err := os.Stat(filepath.Join(dir, "styles.css")); err != nil {
		t.Errorf("styles.css not written: %v", err)
	}
}
