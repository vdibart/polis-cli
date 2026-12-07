package server

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/metadata"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// sourceCountingStore counts reads of post and comment sources (.md under
// content/), the reads the own-content cache exists to avoid. noModTime makes
// Stat report no modification time, as a store that cannot say would.
type sourceCountingStore struct {
	storage.Store
	sourceReads atomic.Int64
	noModTime   bool
}

func (c *sourceCountingStore) Get(ctx context.Context, key string) ([]byte, error) {
	if strings.HasPrefix(key, "content/pub.polis.core/") && strings.HasSuffix(key, ".md") {
		c.sourceReads.Add(1)
	}
	return c.Store.Get(ctx, key)
}

func (c *sourceCountingStore) Stat(ctx context.Context, key string) (storage.Info, error) {
	info, err := c.Store.Stat(ctx, key)
	if c.noModTime {
		info.ModTime = time.Time{}
	}
	return info, err
}

// ownContentSite is a configured server whose store counts source reads, with
// posts posts and one comment in its public index.
func ownContentSite(t *testing.T, posts int, noModTime bool) (*Server, *sourceCountingStore) {
	t.Helper()
	s := newConfiguredServer(t)
	store := &sourceCountingStore{Store: storage.NewSite(s.DataDir), noModTime: noModTime}
	if err := s.UseBackend(storage.Backend{Store: store}); err != nil {
		t.Fatalf("UseBackend: %v", err)
	}
	for i := 0; i < posts; i++ {
		writeOwnSource(t, s, fmt.Sprintf("content/pub.polis.core/post/20261201/p%d.md", i), fmt.Sprintf("Post %d", i), "post")
	}
	writeOwnSource(t, s, "content/pub.polis.core/comment/20261201/c0.md", "Re: something", "comment")
	settleIndex(t, s)
	store.sourceReads.Store(0) // seeding the index reads sources too; count only what follows
	return s, store
}

func writeOwnSource(t *testing.T, s *Server, path, title, kind string) {
	t.Helper()
	full := filepath.Join(s.DataDir, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\ntitle: " + title + "\npublished: 2026-12-01T10:00:00Z\n---\n" + title + " body, long enough to excerpt."
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var err error
	if kind == "comment" {
		err = metadata.AppendCommentToIndex(s.Site(), path, title, "2026-12-01T10:00:00Z", "sha256:"+title, "https://other.pub/posts/x.html")
	} else {
		err = metadata.AppendPostToIndex(s.Site(), path, title, "2026-12-01T10:00:00Z", "sha256:"+title)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// settleIndex moves the index's modification time past ownContentSettle, as
// the passing of time would, so the cache may be used.
func settleIndex(t *testing.T, s *Server) {
	t.Helper()
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(filepath.Join(s.DataDir, filepath.FromSlash(ownIndexKey)), old, old); err != nil {
		t.Fatal(err)
	}
}

// ⭐ With the index unchanged, a second read of the site's own content reads no
// source file, and answers exactly what the first did.
func TestOwnContentIsReadOnceWhileTheIndexIsUnchanged(t *testing.T) {
	s, store := ownContentSite(t, 5, false)
	first, firstPaths, err := s.loadOwnContentAsFeedItems("")
	if err != nil {
		t.Fatal(err)
	}
	if got := store.sourceReads.Load(); got != 6 {
		t.Fatalf("first read: %d source reads, want 6 (5 posts, 1 comment)", got)
	}
	second, secondPaths, err := s.loadOwnContentAsFeedItems("")
	if err != nil {
		t.Fatal(err)
	}
	if got := store.sourceReads.Load(); got != 6 {
		t.Errorf("second read with the index unchanged read %d more sources, want 0", got-6)
	}
	if !reflect.DeepEqual(first, second) || !reflect.DeepEqual(firstPaths, secondPaths) {
		t.Error("the cached answer differs from the first")
	}
}

// ⭐ The cached answer is the uncached one, for every feed type.
func TestOwnContentCachedAnswerIsTheUncachedOne(t *testing.T) {
	s, _ := ownContentSite(t, 4, false)
	for _, ft := range []string{"", "post", "comment"} {
		for pass := 0; pass < 2; pass++ { // the second pass is served from the cache
			got, gotPaths, err := s.loadOwnContentAsFeedItems(ft)
			if err != nil {
				t.Fatal(err)
			}
			want, wantPaths, err := s.buildOwnContentFeedItems(ft)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(gotPaths, wantPaths) {
				t.Errorf("feed type %q, pass %d: cached answer differs from uncached", ft, pass)
			}
		}
	}
}

// ⭐ A write that changes the index is seen by the very next read: an added
// post, a removed one, and a comment.
func TestOwnContentFollowsEveryWriteToTheIndex(t *testing.T) {
	s, _ := ownContentSite(t, 3, false)
	titles := func() []string {
		items, _, err := s.loadOwnContentAsFeedItems("")
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, it := range items {
			out = append(out, it.Title)
		}
		return out
	}
	has := func(list []string, title string) bool {
		for _, x := range list {
			if x == title {
				return true
			}
		}
		return false
	}
	titles() // fills the cache

	writeOwnSource(t, s, "content/pub.polis.core/post/20261202/new.md", "New post", "post")
	if got := titles(); !has(got, "New post") {
		t.Errorf("after a publish, the next read is missing it: %v", got)
	}
	settleIndex(t, s)
	titles() // cached again, under the new index

	if err := metadata.RemoveIndexEntry(s.Site(), "content/pub.polis.core/post/20261201/p0.md"); err != nil {
		t.Fatal(err)
	}
	if got := titles(); has(got, "Post 0") {
		t.Errorf("after an unpublish, the next read still has it: %v", got)
	}
	settleIndex(t, s)
	titles()

	writeOwnSource(t, s, "content/pub.polis.core/comment/20261202/c1.md", "Re: new", "comment")
	if got := titles(); !has(got, "Re: new") {
		t.Errorf("after a comment, the next read is missing it: %v", got)
	}
}

// ⭐ An index changed within the settle window is read afresh every time: its
// time cannot yet tell it from the next write's.
func TestOwnContentIsNotCachedWhileTheIndexIsFresh(t *testing.T) {
	s, store := ownContentSite(t, 2, false)
	now := time.Now()
	if err := os.Chtimes(filepath.Join(s.DataDir, filepath.FromSlash(ownIndexKey)), now, now); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, _, err := s.loadOwnContentAsFeedItems(""); err != nil {
			t.Fatal(err)
		}
	}
	if got := store.sourceReads.Load(); got != 6 {
		t.Errorf("two reads of a fresh index made %d source reads, want 6 (3 each)", got)
	}
}

// ⭐ Where the store cannot say when the index changed, nothing is cached.
func TestOwnContentIsNotCachedWithoutAModificationTime(t *testing.T) {
	s, store := ownContentSite(t, 2, true)
	for i := 0; i < 2; i++ {
		if _, _, err := s.loadOwnContentAsFeedItems(""); err != nil {
			t.Fatal(err)
		}
	}
	if got := store.sourceReads.Load(); got != 6 {
		t.Errorf("two reads without a modification time made %d source reads, want 6 (3 each)", got)
	}
}

// ⭐ A caller that edits what it was given does not change what the next
// caller gets.
func TestOwnContentCallersGetTheirOwnCopies(t *testing.T) {
	s, _ := ownContentSite(t, 2, false)
	items, paths, err := s.loadOwnContentAsFeedItems("")
	if err != nil {
		t.Fatal(err)
	}
	items[0].Title = "edited by a caller"
	for k := range paths {
		delete(paths, k)
	}
	again, againPaths, err := s.loadOwnContentAsFeedItems("")
	if err != nil {
		t.Fatal(err)
	}
	if again[0].Title == "edited by a caller" || len(againPaths) == 0 {
		t.Error("a caller's edit reached the cache")
	}
}

// BenchmarkOwnContentOnALargeSite is the read the public pages' own /pql/
// sentences make, on a site of posts posts: uncached, then cached.
func BenchmarkOwnContentOnALargeSite(b *testing.B) {
	for _, n := range []int{3300} {
		s := benchOwnContentSite(b, n)
		b.Run(fmt.Sprintf("uncached/%d", n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				if _, _, err := s.buildOwnContentFeedItems("post"); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(fmt.Sprintf("cached/%d", n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				if _, _, err := s.loadOwnContentAsFeedItems("post"); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func benchOwnContentSite(b *testing.B, posts int) *Server {
	b.Helper()
	dir := b.TempDir()
	s := &Server{DataDir: dir}
	var lines strings.Builder
	for i := 0; i < posts; i++ {
		path := fmt.Sprintf("content/pub.polis.core/post/2026%02d%02d/post-%d.md", 1+i%12, 1+i%28, i)
		full := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			b.Fatal(err)
		}
		body := fmt.Sprintf("---\ntitle: Post %d\npublished: 2026-12-01T10:00:00Z\n---\n%s", i, strings.Repeat("A sentence of a post. ", 60))
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			b.Fatal(err)
		}
		fmt.Fprintf(&lines, `{"type":"post","path":%q,"title":"Post %d","published":"2026-12-01T10:00:00Z","current_version":"sha256:%d"}`+"\n", path, i, i)
	}
	idx := filepath.Join(dir, filepath.FromSlash(ownIndexKey))
	if err := os.MkdirAll(filepath.Dir(idx), 0o755); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(idx, []byte(lines.String()), 0o644); err != nil {
		b.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(idx, old, old); err != nil {
		b.Fatal(err)
	}
	return s
}
