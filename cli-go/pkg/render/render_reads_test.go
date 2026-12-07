package render

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/bundle"
	"github.com/vdibart/polis-cli/cli-go/pkg/metadata"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// countingStore counts the whole-value reads of each key.
type countingStore struct {
	storage.Store
	mu   sync.Mutex
	gets map[string]int
}

func (c *countingStore) Get(ctx context.Context, key string) ([]byte, error) {
	c.mu.Lock()
	c.gets[key]++
	c.mu.Unlock()
	return c.Store.Get(ctx, key)
}

func (c *countingStore) count(key string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.gets[key]
}

// buildReadsSite writes a site of n posts in the given shape. Every seventh
// post has blessed comments; every eleventh moved from an earlier source, and
// half of those carry their comments under the earlier source, so they match
// only through the index entry's previous paths.
func buildReadsSite(t *testing.T, dir, shape string, n int) {
	t.Helper()
	setupStreamTestSite(t, dir)
	if err := bundle.SetActiveShapeName(storage.At(dir), shape); err != nil {
		t.Fatal(err)
	}
	var index bytes.Buffer
	blessed := &metadata.BlessedComments{Version: "polis-cli-go/test"}
	base := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		day := base.AddDate(0, 0, i)
		date := day.Format("20060102")
		slug := fmt.Sprintf("post-%04d", i)
		src := "content/pub.polis.core/post/" + date + "/" + slug + ".md"
		title := fmt.Sprintf("Post %d", i)
		published := day.Format(time.RFC3339)
		md := "---\ntitle: " + title + "\npublished: " + published + "\n---\nBody of post " + fmt.Sprint(i) + ", with *some* words.\n"
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(src)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, src), []byte(md), 0o644); err != nil {
			t.Fatal(err)
		}
		entry := fmt.Sprintf(`{"type":"post","path":%q,"title":%q,"published":%q,"current_version":"v%d"`, src, title, published, i)
		commentsUnder := src
		if i%11 == 0 {
			old := "content/pub.polis.core/post/" + date + "/old-" + slug + ".md"
			entry += fmt.Sprintf(`,"previous":[%q]`, old)
			if i%22 == 0 {
				commentsUnder = old
			}
		}
		index.WriteString(entry + "}\n")
		if i%7 == 0 || i%11 == 0 {
			pc := metadata.PostComments{Post: commentsUnder}
			for k := 0; k <= i%3; k++ {
				pc.Blessed = append(pc.Blessed, metadata.BlessedComment{
					URL:       fmt.Sprintf("https://friend%d.example/comments/%s/re-%s.md", k, date, slug),
					Version:   fmt.Sprintf("sha256:%d-%d", i, k),
					BlessedAt: published,
				})
			}
			blessed.Comments = append(blessed.Comments, pc)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "content", "pub.polis.core", "index.jsonl"), index.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := metadata.SaveBlessedComments(storage.At(dir), blessed); err != nil {
		t.Fatal(err)
	}
	pinned := time.Date(2026, 3, 26, 9, 0, 0, 0, time.UTC)
	_ = filepath.WalkDir(filepath.Join(dir, "content"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			_ = os.Chtimes(p, pinned, pinned)
		}
		return nil
	})
}

func readsRenderer(t *testing.T, site storage.Site) *PageRenderer {
	t.Helper()
	r, err := NewPageRenderer(PageConfig{
		Site:              site,
		BaseURL:           "https://example.com",
		PostsSourceDir:    "content/pub.polis.core/post",
		PostsMountDir:     "posts",
		CommentsSourceDir: "content/pub.polis.core/comment",
		CommentsMountDir:  "comments",
		Offline:           true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestFullRenderReadsTheIndexAndBlessingsOnce: a whole-site render reads
// index.jsonl and blessed.json a small fixed number of times, however many
// posts the site has. Reading them per post made a 3,300-post render take 44
// minutes.
func TestFullRenderReadsTheIndexAndBlessingsOnce(t *testing.T) {
	for _, tc := range []struct {
		shape string
		posts int
	}{{"v5", 500}, {"v4", 200}, {"v3", 200}} {
		t.Run(tc.shape, func(t *testing.T) {
			dir := t.TempDir()
			buildReadsSite(t, dir, tc.shape, tc.posts)
			cs := &countingStore{Store: storage.NewSite(dir), gets: map[string]int{}}
			r := readsRenderer(t, storage.On(dir, cs))
			if r.shapeName != tc.shape {
				t.Fatalf("shape = %q, want %q", r.shapeName, tc.shape)
			}
			if _, err := r.RenderAll(true); err != nil {
				t.Fatal(err)
			}
			idx := cs.count("content/pub.polis.core/index.jsonl")
			bl := cs.count(metadata.BlessedKey)
			t.Logf("%s, %d posts: index.jsonl read %d times, blessed.json %d", tc.shape, tc.posts, idx, bl)
			if idx == 0 || idx > 3 {
				t.Errorf("index.jsonl read %d times, want 1 to 3", idx)
			}
			if bl == 0 || bl > 3 {
				t.Errorf("blessed.json read %d times, want 1 to 3", bl)
			}
		})
	}
}

// TestSharedReadsRenderWhatPerPageReadsDid: the render from one read of each
// file is byte-identical to the render that re-read both for every page,
// comments matched through a post's earlier source included.
func TestSharedReadsRenderWhatPerPageReadsDid(t *testing.T) {
	for _, shape := range []string{"v5", "v4", "v3"} {
		t.Run(shape, func(t *testing.T) {
			before, after := t.TempDir(), t.TempDir()
			buildReadsSite(t, before, shape, 40)
			buildReadsSite(t, after, shape, 40)

			rereadPerPage = true
			_, err := readsRenderer(t, storage.At(before)).RenderAll(true)
			rereadPerPage = false
			if err != nil {
				t.Fatal(err)
			}
			if _, err := readsRenderer(t, storage.At(after)).RenderAll(true); err != nil {
				t.Fatal(err)
			}

			want := renderedFiles(t, before)
			got := renderedFiles(t, after)
			if len(want) == 0 || len(got) != len(want) {
				t.Fatalf("rendered %d files, want %d", len(got), len(want))
			}
			for k, w := range want {
				if got[k] != w {
					t.Errorf("%s differs from the per-page render", k)
				}
			}

			// A comment blessed under post 22's earlier source shows on it.
			page := "posts/20240123/post-0022.html"
			if !strings.Contains(got[page], "friend0.example") {
				t.Errorf("%s does not show the comment blessed under its earlier source", page)
			}
		})
	}
}

// renderedFiles is every file a render wrote outside content/ and .polis/.
func renderedFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		if d.IsDir() {
			if rel == "content" || rel == ".polis" {
				return filepath.SkipDir
			}
			return nil
		}
		b, rerr := os.ReadFile(p)
		if rerr == nil {
			out[filepath.ToSlash(rel)] = string(b)
		}
		return nil
	})
	return out
}
