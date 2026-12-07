package blessing

import (
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/discovery"
	"github.com/vdibart/polis-cli/cli-go/pkg/metadata"
	"github.com/vdibart/polis-cli/cli-go/pkg/signing"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// The owner runs `polis blessing sync`, so the list it writes is signed with
// the owner's key and still verifies afterwards. An entry a user agent added
// keeps its marker through the re-signed write.
func TestBlessingSyncSignsTheListAndKeepsAgentMarkers(t *testing.T) {
	privPEM, pubSSH, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatalf("GenerateKeypair: %v", err)
	}
	siteDir := t.TempDir()
	site := storage.At(siteDir)
	marked := &metadata.BlessedComments{Version: "test", Comments: []metadata.PostComments{{
		Post: "posts/20260101/first.md",
		Blessed: []metadata.BlessedComment{{
			URL:       "https://dana.com/comments/marked.md",
			BlessedAt: "2026-01-01T00:00:00Z",
			Agent:     "rosie",
			Grant:     "https://bob.com/attestations/grant.json",
		}},
	}}}
	if err := metadata.SaveBlessedCommentsSigned(site, marked, privPEM); err != nil {
		t.Fatalf("SaveBlessedCommentsSigned: %v", err)
	}

	server := newStreamServer(t, "bob.com", []discovery.StreamEvent{
		grantedEvent("1", "https://alice.com/comments/reply1.md", "https://bob.com/posts/20260127/hello.md", "bob.com", "2026-01-15T12:00:00Z"),
	})
	defer server.Close()

	result, err := SyncBlessedComments(siteDir, "bob.com", clientFor(server), privPEM)
	if err != nil {
		t.Fatalf("SyncBlessedComments: %v", err)
	}
	if result.Synced != 1 {
		t.Fatalf("Synced = %d, want 1", result.Synced)
	}

	bc, err := metadata.LoadBlessedComments(site)
	if err != nil {
		t.Fatalf("LoadBlessedComments: %v", err)
	}
	if bc.Signature == "" {
		t.Fatal("blessed.json was written unsigned; the owner's sync must sign it")
	}
	if status, err := metadata.VerifyBlessed(bc, pubSSH); status != metadata.StatusValid {
		t.Fatalf("blessed.json does not verify after sync: %s (%v)", status, err)
	}
	var found bool
	for _, pc := range bc.Comments {
		for _, c := range pc.Blessed {
			if c.URL == "https://dana.com/comments/marked.md" {
				found = true
				if c.Agent != "rosie" || c.Grant != "https://bob.com/attestations/grant.json" {
					t.Errorf("agent marker lost through the sync: %+v", c)
				}
			}
		}
	}
	if !found {
		t.Fatal("the marked entry is gone after the sync")
	}
}
