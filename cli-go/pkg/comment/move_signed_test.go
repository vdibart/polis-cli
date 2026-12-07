package comment

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/metadata"
	"github.com/vdibart/polis-cli/cli-go/pkg/signing"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// A comment moved to blessed on the owner's own site writes blessed.json with
// the owner's key: the list verifies after the move instead of losing its
// signature, and an agent's marker survives the signed rewrite.
func TestMoveCommentToBlessedSignsTheBlessingList(t *testing.T) {
	privPEM, pubSSH, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatalf("GenerateKeypair: %v", err)
	}
	dataDir := t.TempDir()
	site := storage.At(dataDir)
	pendingDir := filepath.Join(dataDir, ".polis", "bundles", "pub.polis.core", "comments", "pending")
	if err := os.MkdirAll(pendingDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// An already-signed list with a marked entry, as a user agent leaves it.
	existing := &metadata.BlessedComments{Version: "test", Comments: []metadata.PostComments{{
		Post: "posts/20260101/other.md",
		Blessed: []metadata.BlessedComment{{
			URL: "https://dana.com/comments/marked.md", BlessedAt: "2026-01-01T00:00:00Z",
			Agent: "rosie", Grant: "https://bob.polis.pub/attestations/grant.json",
		}},
	}}}
	if err := metadata.SaveBlessedCommentsSigned(site, existing, privPEM); err != nil {
		t.Fatal(err)
	}

	content := `---
title: Re: hello-world
type: comment
published: 2026-01-02T10:00:00Z
in-reply-to:
  url: https://alice.polis.pub/posts/20260101/hello-world.md
  root-post: https://alice.polis.pub/posts/20260101/hello-world.md
current-version: sha256:abc123
comment_url: https://bob.polis.pub/comments/20260102/c1.md
signature: fakesig
---

A comment.`
	if err := os.WriteFile(filepath.Join(pendingDir, "c1.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := MoveComment(site, "c1", StatusPending, StatusBlessed, privPEM); err != nil {
		t.Fatalf("MoveComment: %v", err)
	}

	bc, err := metadata.LoadBlessedComments(site)
	if err != nil {
		t.Fatal(err)
	}
	if status, err := metadata.VerifyBlessed(bc, pubSSH); status != metadata.StatusValid {
		t.Fatalf("blessed.json does not verify after the move: %s (%v)", status, err)
	}
	var marker, added bool
	for _, pc := range bc.Comments {
		for _, c := range pc.Blessed {
			if c.URL == "https://dana.com/comments/marked.md" && c.Agent == "rosie" && c.Grant != "" {
				marker = true
			}
			if c.URL == "https://bob.polis.pub/comments/20260102/c1.md" {
				added = true
			}
		}
	}
	if !marker {
		t.Fatal("the agent marker did not survive the signed rewrite")
	}
	if !added {
		t.Fatal("the moved comment is not in the list")
	}
}
