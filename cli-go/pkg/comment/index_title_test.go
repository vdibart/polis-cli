package comment

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// quotedTitleComment is a pending comment whose title the frontmatter holds
// YAML-quoted, as escapeYAMLTitle writes any title containing ": ".
const quotedTitleComment = `---
title: "Re: hello-world"
type: comment
published: 2026-02-15T10:00:00Z
in-reply-to:
  url: https://alice.polis.pub/posts/20260215/hello-world.md
  root-post: https://alice.polis.pub/posts/20260215/hello-world.md
current-version: sha256:abc123
comment_url: https://bob.polis.pub/comments/20260215/c1.md
signature: fakesig
---

A comment.`

func seedQuotedPending(t *testing.T) string {
	t.Helper()
	dataDir := t.TempDir()
	pending := filepath.Join(dataDir, ".polis", "bundles", "pub.polis.core", "comments", "pending")
	if err := os.MkdirAll(pending, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pending, "c1.md"), []byte(quotedTitleComment), 0o644); err != nil {
		t.Fatal(err)
	}
	return dataDir
}

func indexedCommentTitle(t *testing.T, dataDir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dataDir, "content", "pub.polis.core", "index.jsonl"))
	if err != nil {
		t.Fatalf("read index: %v", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var e struct {
			Path  string `json:"path"`
			Title string `json:"title"`
		}
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("index line is not JSON: %s", line)
		}
		if strings.HasSuffix(e.Path, "/c1.md") {
			return e.Title
		}
	}
	t.Fatal("comment not in the index")
	return ""
}

// The index holds the title, not its YAML escaping, on both paths that index a
// comment: publishing it and its blessing moving it to blessed.
func TestCommentIndexEntryTitleHasNoYAMLQuotes(t *testing.T) {
	t.Run("publish", func(t *testing.T) {
		dataDir := seedQuotedPending(t)
		if err := PublishComment(storage.At(dataDir), "c1"); err != nil {
			t.Fatalf("PublishComment: %v", err)
		}
		if got := indexedCommentTitle(t, dataDir); got != "Re: hello-world" {
			t.Errorf("indexed title = %q, want %q", got, "Re: hello-world")
		}
	})
	t.Run("move to blessed", func(t *testing.T) {
		dataDir := seedQuotedPending(t)
		if err := MoveComment(storage.At(dataDir), "c1", StatusPending, StatusBlessed, nil); err != nil {
			t.Fatalf("MoveComment: %v", err)
		}
		if got := indexedCommentTitle(t, dataDir); got != "Re: hello-world" {
			t.Errorf("indexed title = %q, want %q", got, "Re: hello-world")
		}
		// The comment file itself is moved byte-for-byte: its signed
		// frontmatter keeps the quoted form.
		moved, err := os.ReadFile(filepath.Join(dataDir, "content", "pub.polis.core", "comment", "20260215", "c1.md"))
		if err != nil || string(moved) != quotedTitleComment {
			t.Errorf("the blessed comment file is not the pending file byte-for-byte")
		}
	})
}
