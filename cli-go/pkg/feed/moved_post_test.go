package feed

import (
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// A post its author moved stays one item in a follower's feed, at its new
// address, keeping whether it was read.
func TestAMovedPostStaysOneFeedItem(t *testing.T) {
	cm := NewCacheManager(storage.At(t.TempDir()), testDiscoveryDomain)
	const author = "https://d.example"
	old := author + "/content/pub.polis.core/post/writing/boogie-woogier.md"
	moved := author + "/content/pub.polis.core/post/music/boogie.md"
	if _, err := cm.MergeItems([]FeedItem{{Type: "post", Title: "B", URL: old, Published: "2026-11-29T12:00:00Z", AuthorURL: author, AuthorDomain: "d.example"}}); err != nil {
		t.Fatal(err)
	}
	if err := cm.MarkRead(ComputeItemID(author, old)); err != nil {
		t.Fatal(err)
	}
	n, err := cm.MergeItems([]FeedItem{{Type: "post", Title: "Boogie", URL: moved, PreviousURL: old, Published: "2026-11-30T12:00:00Z", AuthorURL: author, AuthorDomain: "d.example"}})
	if err != nil || n != 0 {
		t.Fatalf("added %d, %v; want the item moved, none added", n, err)
	}
	items, err := cm.List()
	if err != nil || len(items) != 1 {
		t.Fatalf("items = %+v, %v", items, err)
	}
	it := items[0]
	if it.URL != moved || it.ID != ComputeItemID(author, moved) || it.Title != "Boogie" || it.ReadAt == "" {
		t.Errorf("item = %+v", it)
	}
}
