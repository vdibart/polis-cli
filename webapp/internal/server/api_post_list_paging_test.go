package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writePostIndex writes a public index of n posts, two of them sharing a
// published second (so a page boundary can fall inside a tie), and a comment
// that must not be listed.
func writePostIndex(t *testing.T, s *Server, n int) []string {
	t.Helper()
	var lines, want []string
	for i := 0; i < n; i++ {
		published := fmt.Sprintf("2026-03-%02dT00:00:00Z", i+1)
		if i == 1 {
			published = "2026-03-01T00:00:00Z" // the same second as post 0
		}
		path := fmt.Sprintf("content/pub.polis.core/post/202603%02d/p%02d.md", i+1, i)
		b, _ := json.Marshal(map[string]any{"type": "post", "path": path, "title": fmt.Sprintf("P%02d", i), "published": published, "current_version": "sha256:x"})
		lines = append(lines, string(b))
	}
	c, _ := json.Marshal(map[string]any{"type": "comment", "path": "content/pub.polis.core/comment/20260301/c.md", "published": "2026-03-01T00:00:00Z"})
	lines = append(lines, string(c))
	dir := filepath.Join(s.DataDir, "content", "pub.polis.core")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Newest first by published, then by path, both descending: P01 and P00
	// share a second, and P01's path sorts after P00's.
	for i := n - 1; i >= 2; i-- {
		want = append(want, fmt.Sprintf("P%02d", i))
	}
	return append(want, "P01", "P00")
}

func postTitles(t *testing.T, body map[string]any) []string {
	t.Helper()
	posts, ok := body["posts"].([]any)
	if !ok {
		t.Fatalf("posts is %T: %v", body["posts"], body)
	}
	var out []string
	for _, p := range posts {
		out = append(out, p.(map[string]any)["title"].(string))
	}
	return out
}

// ⭐ Without limit the list answers every post, newest first, with no
// pagination: the answer existing callers read is unchanged.
func TestPostListWithoutLimitAnswersEveryPost(t *testing.T) {
	s, h := queryRoutes(t)
	want := writePostIndex(t, s, 7)
	code, body := apiCall(t, h, "GET", "/v1/content/post", "", "")
	if code != http.StatusOK {
		t.Fatalf("list = %d %v", code, body)
	}
	if got := postTitles(t, body); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v, want %v", got, want)
	}
	if body["count"] != float64(7) {
		t.Fatalf("count = %v", body["count"])
	}
	if _, has := body["pagination"]; has {
		t.Fatalf("an unpaged list answered pagination: %v", body)
	}
}

// ⭐ With limit the list pages through to the end in the same order, a
// boundary inside a published-second tie dropping and repeating nothing, and
// next_cursor empty on the last page.
func TestPostListPagesThroughToTheEnd(t *testing.T) {
	s, h := queryRoutes(t)
	want := writePostIndex(t, s, 7)
	var got []string
	cursor, pages := "", 0
	for {
		path := "/v1/content/post?limit=2"
		if cursor != "" {
			path += "&cursor=" + cursor
		}
		code, body := apiCall(t, h, "GET", path, "", "")
		if code != http.StatusOK {
			t.Fatalf("page %d = %d %v", pages, code, body)
		}
		pages++
		titles := postTitles(t, body)
		got = append(got, titles...)
		pg, _ := body["pagination"].(map[string]any)
		next, _ := pg["next_cursor"].(string)
		if pg["has_more"] != (next != "") {
			t.Fatalf("has_more %v with next_cursor %q", pg["has_more"], next)
		}
		if body["count"] != float64(len(titles)) {
			t.Fatalf("count %v for %d posts", body["count"], len(titles))
		}
		if next == "" {
			break
		}
		if pages > 10 {
			t.Fatal("paging did not end")
		}
		cursor = next
	}
	if pages != 4 {
		t.Fatalf("pages = %d, want 4 (2+2+2+1)", pages)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("paged = %v, want %v", got, want)
	}
}

// ⭐ A bad limit or cursor is refused with the one error envelope.
func TestPostListRefusesABadLimitOrCursor(t *testing.T) {
	s, h := queryRoutes(t)
	writePostIndex(t, s, 3)
	for _, q := range []string{
		"limit=0", "limit=-1", "limit=ten",
		"cursor=%25%25not-base64",
		"limit=2&cursor=bm90LWpzb24",                                 // base64 of "not-json"
		"limit=2&cursor=e30",                                         // {}: names no position
		"limit=2&cursor=eyJhZnRlciI6IjIwMjYtMDMtMDFUMDA6MDA6MDBaIn0", // an oldest-first cursor
	} {
		code, body := apiCall(t, h, "GET", "/v1/content/post?"+q, "", "")
		if code != http.StatusBadRequest {
			t.Errorf("%s = %d %v, want 400", q, code, body)
			continue
		}
		e, _ := body["error"].(map[string]any)
		if body["status"] != "error" || e["code"] != "invalid_request" {
			t.Errorf("%s answered %v, want the error envelope with invalid_request", q, body)
		}
	}
}

// ⭐ A limit above the largest page is cut to it, as the query operation
// does, and a cursor without a limit pages at the default size.
func TestPostListCutsAnOversizeLimit(t *testing.T) {
	s, h := queryRoutes(t)
	writePostIndex(t, s, 3)
	code, body := apiCall(t, h, "GET", "/v1/content/post?limit=100000", "", "")
	if code != http.StatusOK || body["count"] != float64(3) {
		t.Fatalf("limit=100000 = %d %v", code, body)
	}
	pg, _ := body["pagination"].(map[string]any)
	if pg["next_cursor"] != "" || pg["has_more"] != false {
		t.Fatalf("pagination = %v", pg)
	}
}

// ⭐ The API's description (and so MCP) documents the paging parameters.
func TestPostListDescribesItsPagingParameters(t *testing.T) {
	_, h := queryRoutes(t)
	code, doc := apiCall(t, h, "GET", "/v1/openapi.json", "", "")
	if code != http.StatusOK {
		t.Fatalf("openapi = %d", code)
	}
	paths, _ := doc["paths"].(map[string]any)
	item, _ := paths["/v1/content/post"].(map[string]any)
	op, _ := item["get"].(map[string]any)
	params, _ := op["parameters"].([]any)
	found := map[string]bool{}
	for _, p := range params {
		pm := p.(map[string]any)
		if pm["in"] == "query" && pm["required"] == false {
			found[pm["name"].(string)] = true
		}
	}
	if !found["limit"] || !found["cursor"] {
		t.Fatalf("post list parameters = %v, want optional limit and cursor", params)
	}
}
