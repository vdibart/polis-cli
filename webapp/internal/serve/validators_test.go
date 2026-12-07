package serve

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// A site's own files are what another site built on it reads (a display site's
// server re-reading the posts and the index on every revalidation). Each one
// carries an ETag from the bytes served and answers a matching If-None-Match
// with 304 and no body, so a reader pays for a body only when the file changed.
func projectionFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"content/pub.polis.core/post/20261201/hello.md": "---\ntitle: Hello\n---\nHello.\n",
		"content/pub.polis.core/index.jsonl":            `{"type":"post","path":"content/pub.polis.core/post/20261201/hello.md"}` + "\n",
		"content/pub.polis.core/follow/following.json":  `{"following":[]}`,
		"posts/20261201/hello.html":                     "<html><body>Hello.</body></html>",
		".well-known/polis":                             `{"public_key":"ssh-ed25519 AAAA"}`,
		"robots.txt":                                    "User-agent: *\n",
	}
	for rel, body := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

var projectionPaths = []string{
	"/content/pub.polis.core/post/20261201/hello.md",
	"/content/pub.polis.core/index.jsonl",
	"/content/pub.polis.core/follow/following.json",
	"/posts/20261201/hello.html",
	"/.well-known/polis",
	"/robots.txt",
}

func TestASitesPublicFilesCarryAnETagAndAnswerAConditionalReadWith304(t *testing.T) {
	root := projectionFixture(t)
	for _, p := range projectionPaths {
		w := httptest.NewRecorder()
		ServeTenantPublic(w, httptest.NewRequest(http.MethodGet, p, nil), dirStorage{root}, "alice", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", p, w.Code)
		}
		tag := w.Header().Get("ETag")
		if tag == "" {
			t.Errorf("GET %s: no ETag", p)
			continue
		}
		for _, inm := range []string{tag, "W/" + tag, `"other", ` + tag, "*"} {
			req := httptest.NewRequest(http.MethodGet, p, nil)
			req.Header.Set("If-None-Match", inm)
			w2 := httptest.NewRecorder()
			ServeTenantPublic(w2, req, dirStorage{root}, "alice", nil)
			if w2.Code != http.StatusNotModified {
				t.Errorf("GET %s If-None-Match %s = %d, want 304", p, inm, w2.Code)
			}
			if w2.Body.Len() != 0 {
				t.Errorf("GET %s: a 304 carried a body", p)
			}
		}
		req := httptest.NewRequest(http.MethodGet, p, nil)
		req.Header.Set("If-None-Match", `"stale"`)
		w3 := httptest.NewRecorder()
		ServeTenantPublic(w3, req, dirStorage{root}, "alice", nil)
		if w3.Code != http.StatusOK || w3.Body.Len() == 0 {
			t.Errorf("GET %s with a stale tag = %d (%d bytes), want 200 with the body", p, w3.Code, w3.Body.Len())
		}
	}
}

// The tag follows the bytes: change the file and the old tag no longer matches.
func TestAnETagChangesWhenTheFileDoes(t *testing.T) {
	root := projectionFixture(t)
	p := "/content/pub.polis.core/index.jsonl"
	w := httptest.NewRecorder()
	ServeTenantPublic(w, httptest.NewRequest(http.MethodGet, p, nil), dirStorage{root}, "alice", nil)
	old := w.Header().Get("ETag")
	if err := os.WriteFile(filepath.Join(root, "content/pub.polis.core/index.jsonl"), []byte("{}\n{}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, p, nil)
	req.Header.Set("If-None-Match", old)
	w2 := httptest.NewRecorder()
	ServeTenantPublic(w2, req, dirStorage{root}, "alice", nil)
	if w2.Code != http.StatusOK {
		t.Fatalf("after a change the old tag answered %d, want 200", w2.Code)
	}
	if w2.Header().Get("ETag") == old {
		t.Error("the ETag did not change with the file")
	}
}

// A personalised page is one visitor's bytes and is never revalidated: no tag.
func TestAPersonalisedPageCarriesNoETag(t *testing.T) {
	root := projectionFixture(t)
	r := Personalised(httptest.NewRequest(http.MethodGet, "/posts/20261201/hello.html", nil))
	w := httptest.NewRecorder()
	ServeTenantPublic(w, r, dirStorage{root}, "alice", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("= %d", w.Code)
	}
	if got := w.Header().Get("ETag"); got != "" {
		t.Errorf("personalised page carried ETag %q", got)
	}
}

// Reading a site from another origin is a read of its PUBLIC files only: a
// private name answers 404 with no CORS header, whatever the request asks.
func TestNoPrivatePathGainsACrossOriginHeader(t *testing.T) {
	root := projectionFixture(t)
	for _, rel := range []string{".polis/keys/id_ed25519", ".polis/subscriptions/hooks.json", ".env"} {
		p := filepath.Join(root, rel)
		_ = os.MkdirAll(filepath.Dir(p), 0755)
		_ = os.WriteFile(p, []byte("secret"), 0600)
		for _, method := range []string{http.MethodGet, http.MethodOptions} {
			req := httptest.NewRequest(method, "/"+rel, nil)
			req.Header.Set("Origin", "https://display.example")
			w := httptest.NewRecorder()
			ServeTenantPublic(w, req, dirStorage{root}, "alice", nil)
			if w.Code != http.StatusNotFound {
				t.Errorf("%s /%s = %d, want 404", method, rel, w.Code)
			}
			if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
				t.Errorf("%s /%s carried Access-Control-Allow-Origin %q", method, rel, got)
			}
			if got := w.Header().Get("Access-Control-Allow-Credentials"); got != "" {
				t.Errorf("%s /%s carried Access-Control-Allow-Credentials", method, rel)
			}
		}
	}
	// And the public files never allow credentials.
	for _, p := range projectionPaths {
		w := httptest.NewRecorder()
		ServeTenantPublic(w, httptest.NewRequest(http.MethodGet, p, nil), dirStorage{root}, "alice", nil)
		if w.Header().Get("Access-Control-Allow-Credentials") != "" {
			t.Errorf("GET %s allowed credentials", p)
		}
		if p != "/robots.txt" && w.Header().Get("Access-Control-Allow-Origin") != "*" {
			t.Errorf("GET %s: Access-Control-Allow-Origin = %q, want *", p, w.Header().Get("Access-Control-Allow-Origin"))
		}
	}
}
