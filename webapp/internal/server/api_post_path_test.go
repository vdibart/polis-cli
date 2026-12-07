package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ⭐ A post's address, chosen by its author, through /v1 (and so MCP): set
// when publishing, shown in the list, read back for editing, changed by an
// edit (the source moves; the answer names where it came from), and refused
// when invalid or taken.
func TestAPostsPagePathThroughTheAPI(t *testing.T) {
	s, h := queryRoutes(t)
	tok := mint(t, s, "publish", "read")
	code, made := apiCall(t, h, "POST", "/v1/content/post", tok, `{"markdown":"# Boogie\n\nA chorus.","page_path":"/writing/boogie-woogier"}`)
	if code != http.StatusCreated {
		t.Fatalf("create = %d %v", code, made)
	}
	if made["path"] != "content/pub.polis.core/post/writing/boogie-woogier.md" || made["page_path"] != "/writing/boogie-woogier" {
		t.Fatalf("create answered %v", made)
	}
	src, _ := os.ReadFile(filepath.Join(s.DataDir, made["path"].(string)))
	if !strings.Contains(string(src), "\npath: /writing/boogie-woogier\n") {
		t.Errorf("no signed path in the source:\n%s", src)
	}

	code, list := apiCall(t, h, "GET", "/v1/content/post", tok, "")
	posts, _ := list["posts"].([]any)
	if code != http.StatusOK || len(posts) != 1 || posts[0].(map[string]any)["page_path"] != "/writing/boogie-woogier" {
		t.Errorf("list = %d %v", code, list)
	}
	if code, got := apiCall(t, h, "GET", "/v1/content/post/source?path="+made["path"].(string), tok, ""); code != http.StatusOK {
		t.Errorf("reading a custom-path post back for editing = %d %v", code, got)
	}

	// An edit moves it; the answer names where it came from.
	body, _ := json.Marshal(map[string]string{"path": made["path"].(string), "markdown": "# Boogie\n\nTwo.", "page_path": "/music/boogie-woogier"})
	code, moved := apiCall(t, h, "PUT", "/v1/content/post/x", tok, string(body))
	if code != http.StatusOK || moved["path"] != "content/pub.polis.core/post/music/boogie-woogier.md" ||
		moved["previous_path"] != made["path"] || moved["page_path"] != "/music/boogie-woogier" {
		t.Fatalf("move = %d %v", code, moved)
	}
	// An edit without page_path keeps it there.
	body, _ = json.Marshal(map[string]string{"path": moved["path"].(string), "markdown": "# Boogie\n\nThree."})
	if code, kept := apiCall(t, h, "PUT", "/v1/content/post/x", tok, string(body)); code != http.StatusOK || kept["path"] != moved["path"] || kept["previous_path"] != nil {
		t.Errorf("an edit without page_path = %d %v", code, kept)
	}

	// Refused: invalid, a site address, a date-folder lookalike, and the one it moved from.
	for _, bad := range []string{"/posts/x/y", "/writing", "/20261129/x", "/_/write/x", "/writing/x.js", "/writing/boogie-woogier"} {
		b, _ := json.Marshal(map[string]string{"markdown": "# Other", "page_path": bad})
		if code, out := apiCall(t, h, "POST", "/v1/content/post", tok, string(b)); code != http.StatusBadRequest {
			t.Errorf("page_path %q = %d %v, want 400", bad, code, out)
		}
	}
}
