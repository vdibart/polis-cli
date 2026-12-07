package serve

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// ⭐ An address a post moved away from leads to where it is now, in ONE
// permanent redirect, on every host (this is the shared public handler).
func TestAMovedPostsOldAddressesLeadToItsCurrentOne(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("content/pub.polis.core/post/music/boogie.md", "---\ntitle: B\n---\n")
	write("music/boogie.html", "<p>B</p>")
	write("content/pub.polis.core/post/20261129/plain.md", "---\ntitle: P\n---\n")
	write("posts/20261129/plain.html", "<p>P</p>")
	write("content/pub.polis.core/index.jsonl",
		`{"type":"post","path":"content/pub.polis.core/post/music/boogie.md","previous":["content/pub.polis.core/post/writing/boogie-woogier.md","content/pub.polis.core/post/20261128/boogie.md"]}`+"\n"+
			`{"type":"post","path":"content/pub.polis.core/post/20261129/plain.md"}`+"\n")
	get := func(p string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		ServeTenantPublic(w, httptest.NewRequest(http.MethodGet, p, nil), dirStorage{root}, "", nil)
		return w
	}
	for p, want := range map[string]string{
		"/writing/boogie-woogier":                                "/music/boogie",
		"/writing/boogie-woogier.html":                           "/music/boogie",
		"/posts/20261128/boogie.html":                            "/music/boogie", // two moves back: still one hop
		"/content/pub.polis.core/post/writing/boogie-woogier.md": "/content/pub.polis.core/post/music/boogie.md",
	} {
		if w := get(p); w.Code != http.StatusPermanentRedirect || w.Header().Get("Location") != want {
			t.Errorf("%s: %d %q, want 308 %q", p, w.Code, w.Header().Get("Location"), want)
		}
	}
	for _, p := range []string{"/music/boogie", "/posts/20261129/plain.html", "/content/pub.polis.core/post/music/boogie.md", "/writing/never-was"} {
		if w := get(p); w.Code == http.StatusPermanentRedirect {
			t.Errorf("%s redirected to %q", p, w.Header().Get("Location"))
		}
	}
	if w := get("/music/boogie"); w.Code != http.StatusOK {
		t.Errorf("the post at its own address: %d", w.Code)
	}
}
