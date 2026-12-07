package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/bundle"
	"github.com/vdibart/polis-cli/cli-go/pkg/ops"
	"github.com/vdibart/polis-cli/cli-go/pkg/site"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// ⭐ `polis site set theme` is the action layer's theme switch, in-process: the
// registry names the theme and the site is rendered with it (the next render
// uses it too, since it reads the registry).
func TestSiteSetThemeSwitchesAndRendersTheSite(t *testing.T) {
	dir := t.TempDir()
	if _, err := site.Init(storage.At(dir), site.InitOptions{BaseURL: "https://alice.polis.pub", SiteTitle: "alice"}); err != nil {
		t.Fatal(err)
	}
	active, _ := bundle.GetActiveThemeName(storage.At(dir))
	choices, err := ops.SelectableThemes(storage.At(dir), "")
	if err != nil || len(choices) < 2 {
		t.Fatalf("choices = %v, %v", choices, err)
	}
	name := choices[0]
	if strings.HasSuffix(active, "."+name) || active == name {
		name = choices[1]
	}
	_ = os.Remove(filepath.Join(dir, "index.html"))

	prevDataDir, prevJSON := dataDir, jsonOutput
	t.Cleanup(func() { dataDir, jsonOutput = prevDataDir, prevJSON })
	dataDir, jsonOutput = dir, false
	handleSite([]string{"set", "theme", name})

	got, _ := bundle.GetActiveThemeName(storage.At(dir))
	if strings.TrimPrefix(got, "pub.polis.themes.") != name {
		t.Fatalf("active theme = %q, want %s", got, name)
	}
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
		t.Errorf("the site was not rendered: %v", err)
	}
	styles, err := os.ReadFile(filepath.Join(dir, "styles.css"))
	if err != nil || !strings.Contains(string(styles), name) {
		t.Errorf("styles.css does not draw %s (%v)", name, err)
	}
}
