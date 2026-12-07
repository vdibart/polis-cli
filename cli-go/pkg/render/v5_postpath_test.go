package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/metadata"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// ⭐ A post at a path its author chose has its page at that path, addressed
// exactly as they wrote it: the front page's card links there, its canonical
// address and the sitemap name it, and nothing is written under /posts.
func TestAPostAtItsAuthorsPathRendersThere(t *testing.T) {
	dir, r := incrementalSite(t, 1)
	src := filepath.Join(dir, "content", "pub.polis.core", "post", "writing", "boogie-woogier.md")
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	md := "---\ntitle: Boogie woogier\npublished: 2026-03-05T12:00:00Z\npath: /writing/boogie-woogier\n---\nA chorus.\n"
	if err := os.WriteFile(src, []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := metadata.AppendToPublicIndex(storage.At(dir), &metadata.IndexEntry{
		Type: "post", Path: "content/pub.polis.core/post/writing/boogie-woogier.md", Title: "Boogie woogier", Published: "2026-03-05T12:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RenderAll(true); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(dir, "writing", "boogie-woogier.html"))
	if err != nil {
		t.Fatalf("no page at the post's path: %v", err)
	}
	if !strings.Contains(string(page), `<link rel="canonical" href="https://example.com/writing/boogie-woogier">`) {
		t.Error("the page's canonical address is not the author's path")
	}
	if _, err := os.Stat(filepath.Join(dir, "posts", "writing")); !os.IsNotExist(err) {
		t.Error("a custom-path post was also written under /posts")
	}
	front, _ := os.ReadFile(filepath.Join(dir, "index.html"))
	if !strings.Contains(string(front), `href="/writing/boogie-woogier"`) || strings.Contains(string(front), `href="/writing/boogie-woogier.html"`) {
		t.Error("the front page does not link to the author's exact path")
	}
	sm, _ := os.ReadFile(filepath.Join(dir, "sitemap.xml"))
	if !strings.Contains(string(sm), "https://example.com/writing/boogie-woogier<") {
		t.Errorf("the sitemap does not name the author's path:\n%s", sm)
	}
	// A default post keeps its address.
	if !strings.Contains(string(front), `href="/posts/20260301/p20260301.html"`) {
		t.Error("a default post's address changed")
	}
}
