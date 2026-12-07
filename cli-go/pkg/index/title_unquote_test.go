package index

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// A title the frontmatter holds YAML-quoted (`title: "Re: hello-world"`) is
// indexed as the title itself. The rebuild used to copy the raw value, quotes
// included, so every reader of index.jsonl showed them. The source files are
// read, never rewritten: nothing signed changes.
func TestRebuildIndexesAQuotedTitleWithoutItsQuotes(t *testing.T) {
	dataDir := t.TempDir()
	core := filepath.Join(dataDir, "content", "pub.polis.core")
	postPath := filepath.Join(core, "post", "20260101", "notes.md")
	post := `---
title: "Recent developer notes: \"v2\""
published: 2026-01-01T00:00:00Z
current-version: sha256:aaaa
---

Notes.
`
	write(t, postPath, post)
	commentPath := filepath.Join(core, "comment", "20260102", "reply.md")
	comment := `---
type: comment
title: "Re: hello-world"
published: 2026-01-02T00:00:00Z
current-version: sha256:bbbb
in-reply-to:
  url: https://alice.polis.pub/posts/20260101/hello-world.html
---

Nice.
`
	write(t, commentPath, comment)
	write(t, filepath.Join(core, "post", "20260103", "plain.md"), `---
title: Plain title
published: 2026-01-03T00:00:00Z
current-version: sha256:cccc
---

Plain.
`)

	if _, err := RebuildContentIndex(storage.At(dataDir), nil); err != nil {
		t.Fatalf("rebuild: %v", err)
	}

	want := map[string]string{
		"content/pub.polis.core/post/20260101/notes.md":    `Recent developer notes: "v2"`,
		"content/pub.polis.core/comment/20260102/reply.md": "Re: hello-world",
		"content/pub.polis.core/post/20260103/plain.md":    "Plain title",
	}
	for _, e := range indexEntries(t, dataDir) {
		path, _ := e["path"].(string)
		if w, ok := want[path]; ok {
			if got, _ := e["title"].(string); got != w {
				t.Errorf("%s: title = %q, want %q", path, got, w)
			}
			delete(want, path)
		}
	}
	for path := range want {
		t.Errorf("%s: not indexed", path)
	}

	for path, body := range map[string]string{postPath: post, commentPath: comment} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != body {
			t.Errorf("%s was changed by the rebuild", path)
		}
	}
}
