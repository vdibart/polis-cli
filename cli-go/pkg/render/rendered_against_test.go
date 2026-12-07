package render

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/bundle"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

func payloadSite(t *testing.T) (string, storage.Site) {
	t.Helper()
	dir := t.TempDir()
	setupStreamTestSite(t, dir)
	site := storage.At(dir)
	if err := bundle.SetActiveShapeName(site, "v5"); err != nil {
		t.Fatal(err)
	}
	if err := bundle.SetActiveThemeName(site, "vice"); err != nil {
		t.Fatal(err)
	}
	return dir, site
}

func touchInstalled(t *testing.T, dir, rel string) {
	t.Helper()
	p := filepath.Join(dir, ".polis/bundles/pub.polis.core", rel)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// ⭐ The digest follows the bytes of the active shape and theme, not a version:
// a file changed without a version bump changes it, and a file the site's
// pages are not drawn from does not.
func TestPayloadDigestFollowsTheActiveShapeAndThemeBytes(t *testing.T) {
	for name, tc := range map[string]struct {
		change  func(t *testing.T, dir string, site storage.Site)
		changes bool
	}{
		"nothing":                {func(*testing.T, string, storage.Site) {}, false},
		"the shape's stylesheet": {func(t *testing.T, dir string, _ storage.Site) { touchInstalled(t, dir, "shapes/v5/v5.css") }, true},
		"the shape's controller": {func(t *testing.T, dir string, _ storage.Site) { touchInstalled(t, dir, "shapes/v5/v5.js") }, true},
		"a shape template":       {func(t *testing.T, dir string, _ storage.Site) { touchInstalled(t, dir, "shapes/v5/person.html") }, true},
		"the theme's tokens":     {func(t *testing.T, dir string, _ storage.Site) { touchInstalled(t, dir, "themes/vice/v5.json") }, true},
		"the shared theme files": {func(t *testing.T, dir string, _ storage.Site) { touchInstalled(t, dir, "themes/_shared/base.css") }, true},
		"another shape's file":   {func(t *testing.T, dir string, _ storage.Site) { touchInstalled(t, dir, "shapes/v4/stream.js") }, false},
		"another theme's file":   {func(t *testing.T, dir string, _ storage.Site) { touchInstalled(t, dir, "themes/zane/v5.json") }, false},
		"the active theme":       {func(t *testing.T, _ string, site storage.Site) { _ = bundle.SetActiveThemeName(site, "zane") }, true},
		"a missing installed file": {func(t *testing.T, dir string, _ storage.Site) {
			_ = os.Remove(filepath.Join(dir, ".polis/bundles/pub.polis.core/shapes/v5/v5.js"))
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			dir, site := payloadSite(t)
			before := PayloadDigest(site)
			tc.change(t, dir, site)
			after := PayloadDigest(site)
			if (before != after) != tc.changes {
				t.Errorf("digest changed = %v, want %v", before != after, tc.changes)
			}
		})
	}
}

// A site with no record owes a render; recorded against the current payload
// it owes none; after the payload changes it owes one again.
func TestRenderOwedFollowsTheRecord(t *testing.T) {
	dir, site := payloadSite(t)
	if !RenderOwed(site) {
		t.Fatal("a site never recorded does not owe a render")
	}
	if err := RecordRenderedAgainst(site, PayloadDigest(site)); err != nil {
		t.Fatal(err)
	}
	if RenderOwed(site) {
		t.Fatal("a site recorded against the current payload owes a render")
	}
	if got, ok := RenderedAgainst(site); !ok || got != PayloadDigest(site) {
		t.Fatalf("record = %q, %v", got, ok)
	}
	touchInstalled(t, dir, "shapes/v5/v5.css")
	if !RenderOwed(site) {
		t.Fatal("a changed payload does not owe a render")
	}
	// The record is private: it lives under .polis, which the site store keeps 0700.
	info, err := os.Stat(filepath.Join(dir, ".polis", "render"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Errorf(".polis/render is %v, want private", info.Mode().Perm())
	}
}
