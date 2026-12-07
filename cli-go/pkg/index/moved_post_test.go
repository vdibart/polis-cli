package index

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/discovery"
	"github.com/vdibart/polis-cli/cli-go/pkg/metadata"
	"github.com/vdibart/polis-cli/cli-go/pkg/publish"
	"github.com/vdibart/polis-cli/cli-go/pkg/site"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// ⭐ A moved post's earlier paths survive an index rebuild: the index is a
// projection of the post's own version history (MOVED_FROM), not the record.
func TestARebuiltIndexKeepsAMovedPostsEarlierPaths(t *testing.T) {
	dir := t.TempDir()
	if _, err := site.Init(storage.At(dir), site.InitOptions{BaseURL: "https://maya.example"}); err != nil {
		t.Fatal(err)
	}
	priv, err := os.ReadFile(filepath.Join(dir, ".polis", "keys", "id_ed25519"))
	if err != nil {
		t.Fatal(err)
	}
	s := storage.At(dir)
	cfg := &publish.Config{BaseURL: "https://maya.example", Generator: "polis-cli-go/test"}
	first, err := publish.PublishPostAtAs(s, "# Chorus\n\nOne.\n", "chorus", "", priv, discovery.AgentMarker{}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	to := "/writing/boogie-woogier"
	moved, err := publish.RepublishPostAtAs(s, first.Path, "# Chorus\n\nTwo.\n", &to, priv, discovery.AgentMarker{}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RebuildContentIndex(s, nil); err != nil {
		t.Fatal(err)
	}
	entries, _ := metadata.LoadPublicIndex(s)
	for _, e := range entries {
		if e.Path == moved.Path {
			if len(e.Previous) != 1 || e.Previous[0] != first.Path {
				t.Fatalf("rebuilt entry's earlier paths = %v, want [%s]", e.Previous, first.Path)
			}
			return
		}
	}
	t.Fatalf("the moved post is not in the rebuilt index: %+v", entries)
}
