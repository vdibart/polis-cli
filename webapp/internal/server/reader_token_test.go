package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vdibart/polis-cli/webapp/internal/api"
)

func originCall(h http.Handler, method, path, token, origin, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

// ⭐ A reader's widget token acts at /v1 as the reader's own credential:
// comment and follow alone, from the origin it is bound to, unmarked, and
// answered cross-origin with that origin (never with credentials).
func TestAReadersTokenFollowsFromItsOwnOriginAndNothingMore(t *testing.T) {
	f := newFollowFixture(t)
	s, h := f.s, f.h
	s.ReaderTokens = func(r *http.Request, token string) (api.ReaderToken, bool) {
		if token != "reader-tok" || r.Header.Get("Origin") != "https://vdibart.com" {
			return api.ReaderToken{}, false
		}
		return api.ReaderToken{ID: "r1", Origin: "https://vdibart.com"}, true
	}

	pre := originCall(h, http.MethodOptions, "/v1/content/follow", "", "https://vdibart.com", "")
	if pre.Code != http.StatusNoContent || pre.Header().Get("Access-Control-Allow-Origin") != "https://vdibart.com" ||
		!strings.Contains(pre.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Fatalf("preflight = %d %v", pre.Code, pre.Header())
	}
	if pre.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Error("credentials allowed cross-origin")
	}

	w := originCall(h, http.MethodPost, "/v1/content/follow", "reader-tok", "https://vdibart.com", `{"url":"https://bob.example"}`)
	if w.Code != http.StatusOK || w.Header().Get("Access-Control-Allow-Origin") != "https://vdibart.com" {
		t.Fatalf("follow from its origin = %d %s %v", w.Code, w.Body.String(), w.Header())
	}
	// The act is the owner's own: recorded, never under a grant.
	acts, _ := os.ReadFile(filepath.Join(s.DataDir, ".polis", "connections", "acts.jsonl"))
	var last map[string]any
	lines := strings.Split(strings.TrimSpace(string(acts)), "\n")
	_ = json.Unmarshal([]byte(lines[len(lines)-1]), &last)
	if last["surface"] != "widget" || (last["agent"] != nil && last["agent"] != "") || (last["grant"] != nil && last["grant"] != "") {
		t.Errorf("act = %v, want the widget surface with no agent or grant", last)
	}
	// The signed follow file carries no agent marker for it.
	follow, _ := os.ReadFile(filepath.Join(s.DataDir, "content", "pub.polis.core", "follow", "following.json"))
	if !strings.Contains(string(follow), "bob.example") || strings.Contains(string(follow), `"agent"`) || strings.Contains(string(follow), `"grant"`) {
		t.Errorf("the follow file does not hold an unmarked follow of bob: %s", follow)
	}
	for _, wr := range f.writes() {
		if wr.Agent != "" || wr.Grant != "" {
			t.Errorf("a request the follow caused is marked as an agent's: %+v", wr)
		}
	}

	// Another origin, or no origin: no such credential.
	if w := originCall(h, http.MethodPost, "/v1/content/follow", "reader-tok", "https://elsewhere.example", `{"url":"https://carol.polis.pub"}`); w.Code < 400 {
		t.Errorf("from another origin = %d", w.Code)
	}
	if w := originCall(h, http.MethodPost, "/v1/content/follow", "reader-tok", "", `{"url":"https://carol.polis.pub"}`); w.Code < 400 {
		t.Errorf("with no origin = %d", w.Code)
	}
	// Nothing outside comment and follow.
	if w := originCall(h, http.MethodPost, "/v1/content/post", "reader-tok", "https://vdibart.com", `{"markdown":"# No"}`); w.Code != http.StatusForbidden {
		t.Errorf("a reader token published: %d", w.Code)
	}
	// Not even within its scopes: comment.update would rewrite the reader's
	// earlier signed comments, and a read is no reader action.
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPut, "/v1/content/comment/abc", `{"markdown":"rewritten"}`},
		{http.MethodGet, "/v1/content/follow", ""},
	} {
		if w := originCall(h, c.method, c.path, "reader-tok", "https://vdibart.com", c.body); w.Code < 400 {
			t.Errorf("a reader token reached %s %s: %d", c.method, c.path, w.Code)
		}
	}
	if w := originCall(h, http.MethodPost, "/v1/content/post", "", "https://vdibart.com", `{}`); w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("a non-reader operation answered cross-origin")
	}
}
