package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/metadata"
	"github.com/vdibart/polis-cli/cli-go/pkg/render"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// ⭐ A query's answer gives each of the site's own posts and comments the
// words its folded v5 card shows (opening_html), render.V5FoldedOpening of its
// source: what the server draws in a folded card, so a card the v5 script
// loads as the reader scrolls shows the same opening lines, never the full
// body. Asked as the script asks: /pql/, as JSON, with no credential.
func TestPQLAnswerCarriesTheFoldedCardsOpening(t *testing.T) {
	s, h := queryRoutes(t)
	now := time.Now().UTC()
	body := "# Long\n\n" + strings.Repeat("A sentence about the garden in winter. ", 20) + "\n\nA second paragraph a folded card never shows."
	postPath := "content/pub.polis.core/post/20261201/long.md"
	postSrc := "---\ntitle: Long\npublished: " + now.Add(-2*time.Hour).Format(time.RFC3339) + "\n---\n" + body + "\n"
	commentPath := "content/pub.polis.core/comment/20261201/mine.md"
	commentSrc := "---\ntitle: Mine\n---\nA reply, *briefly*.\n"
	for p, src := range map[string]string{postPath: postSrc, commentPath: commentSrc} {
		full := filepath.Join(s.DataDir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	site := storage.At(s.DataDir)
	if err := metadata.AppendPostToIndex(site, postPath, "Long", now.Add(-2*time.Hour).Format(time.RFC3339), "sha256:long"); err != nil {
		t.Fatal(err)
	}
	if err := metadata.AppendCommentToIndex(site, commentPath, "Mine", now.Add(-time.Hour).Format(time.RFC3339), "sha256:mine", "https://other.example/posts/x.md"); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct{ sentence, url, src string }{
		{"all+posts+by+date", "/posts/20261201/long.html", postSrc},
		{"all+comments+by+date", "/comments/20261201/mine.html", commentSrc},
	} {
		// A reader of its own (the public routes' limiter is per address,
		// and shared by every test in the package).
		req := httptest.NewRequest(http.MethodGet, "/pql/"+c.sentence, nil)
		req.Header.Set("Accept", "application/json")
		req.RemoteAddr = "198.51.100.19:4100"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", c.sentence, w.Code, w.Body.String())
		}
		var ans struct {
			Items []map[string]any `json:"items"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &ans); err != nil {
			t.Fatal(err)
		}
		var found map[string]any
		for _, it := range ans.Items {
			if it["url"] == c.url {
				found = it
			}
		}
		if found == nil {
			t.Fatalf("%s: no item %s in %v", c.sentence, c.url, ans.Items)
		}
		want := render.V5FoldedOpening(c.src, strings.HasPrefix(c.url, "/comments/"))
		if got, _ := found["opening_html"].(string); got != want {
			t.Errorf("%s: opening_html = %q, want the folded card's %q", c.sentence, got, want)
		}
	}
	if got := render.V5FoldedOpening(postSrc, false); strings.Contains(got, "second paragraph") {
		t.Errorf("the post's opening carries its full body: %q", got)
	}
}
