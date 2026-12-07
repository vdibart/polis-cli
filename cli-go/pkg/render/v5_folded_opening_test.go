package render

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// ⭐ Every folded card the server draws carries V5FoldedOpening of its item's
// source, the same words a query's answer gives the v5 script (opening_html)
// for a card it loads as the reader scrolls: one definition, so the two
// cannot differ. A long post with a leading title heading checks both the
// cut and the heading.
func TestEveryFoldedV5CardCarriesV5FoldedOpening(t *testing.T) {
	long := "# Delta\n\n" + strings.Repeat("A sentence about the garden in winter. ", 20) + "\n\nA second paragraph nobody folded sees."
	dir := t.TempDir()
	renderV5SiteAt(t, dir, "daryl", func(dir string) {
		writeStreamPost(t, dir, "20260324", "delta", "Delta", long)
	})

	card := regexp.MustCompile(`(?s)<article class="item (post|comment)([^"]*)" data-path="([^"]+)"[^>]*>.*?<div class="ex">(.*?)</div>\s*<div class="ifoot">`)
	checked := map[string]bool{}
	for _, page := range []string{"index.html", "posts/20260325/charlie.html", "comments/20260327/still-waiting.html"} {
		html := mustReadFile(t, filepath.Join(dir, page))
		for _, m := range card.FindAllStringSubmatch(html, -1) {
			kind, classes, path, ex := m[1], m[2], m[3], m[4]
			if strings.Contains(classes, "open") {
				continue
			}
			src := strings.TrimSuffix(strings.TrimPrefix(path, "/"), ".html") + ".md"
			src = strings.Replace(strings.Replace(src, "posts/", "content/pub.polis.core/post/", 1), "comments/", "content/pub.polis.core/comment/", 1)
			raw, err := os.ReadFile(filepath.Join(dir, src))
			if err != nil {
				t.Fatalf("%s: folded card %s has no source %s: %v", page, path, src, err)
			}
			if want := V5FoldedOpening(string(raw), kind == "comment"); ex != want {
				t.Errorf("%s: folded card %s carries\n%s\nwant V5FoldedOpening's\n%s", page, path, ex, want)
			}
			checked[path] = true
		}
	}
	if !checked["/posts/20260324/delta.html"] {
		t.Fatalf("the long post's folded card was not found; checked %v", checked)
	}
	if len(checked) < 3 {
		t.Errorf("only %d folded cards checked: %v", len(checked), checked)
	}

	got := V5FoldedOpening("---\ntitle: Delta\n---\n"+long+"\n", false)
	if strings.Contains(got, "Delta") || strings.Contains(got, "second paragraph") || !strings.HasPrefix(got, "<p>A sentence") {
		t.Errorf("V5FoldedOpening = %q, want the opening lines without the title heading", got)
	}
}
