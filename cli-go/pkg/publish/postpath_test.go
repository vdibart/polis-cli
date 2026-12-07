package publish

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/discovery"
	"github.com/vdibart/polis-cli/cli-go/pkg/metadata"
	"github.com/vdibart/polis-cli/cli-go/pkg/postpath"
	"github.com/vdibart/polis-cli/cli-go/pkg/signing"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
	"github.com/vdibart/polis-cli/cli-go/pkg/version"
)

// ⭐ A post at a path its author chose: the source is written there, and the
// path is a signed frontmatter field the ordinary verifier checks.
func TestAPostPublishedAtAChosenPathLivesThereSigned(t *testing.T) {
	dir, priv, pub := licensedSite(t, "")
	site := storage.At(dir)
	res, err := PublishPostAtAs(site, "# Boogie woogier\n\nA chorus.\n", "", "/writing/boogie-woogier", priv, discovery.AgentMarker{}, cfg())
	if err != nil {
		t.Fatal(err)
	}
	if res.Path != "content/pub.polis.core/post/writing/boogie-woogier.md" || res.PostPath != "/writing/boogie-woogier" {
		t.Fatalf("result = %+v", res)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, res.Path))
	if ParseFrontmatter(string(raw))["path"] != "/writing/boogie-woogier" {
		t.Errorf("no signed path in:\n%s", raw)
	}
	verifyPost(t, filepath.Join(dir, res.Path), pub)
	// Tampering with the path breaks the signature: it is inside it.
	tampered := strings.Replace(string(raw), "path: /writing/boogie-woogier", "path: /elsewhere", 1)
	_ = os.WriteFile(filepath.Join(dir, res.Path), []byte(tampered), 0o644)
	base := signing.MarkdownSigningBase(tampered, signing.TypePost)
	if ok, _ := signing.VerifySignature([]byte(base), pub, sshSigPEM(ParseFrontmatter(tampered)["signature"])); ok {
		t.Error("a changed path still verified")
	}
	h, err := version.ParseHistoryFile(filepath.Join(dir, version.VersionsKey(res.Path, ".versions")))
	if err != nil || len(h.Versions) != 1 || h.Versions[0].Path != "/writing/boogie-woogier" {
		t.Errorf("history = %+v, %v", h, err)
	}
}

func TestAChosenPathIsRefusedWhenTakenOrInvalid(t *testing.T) {
	dir, priv, _ := licensedSite(t, "")
	site := storage.At(dir)
	if _, err := PublishPostAtAs(site, "# One\n", "", "/writing/x", priv, discovery.AgentMarker{}, cfg()); err != nil {
		t.Fatal(err)
	}
	if _, err := PublishPostAtAs(site, "# Two\n", "", "/writing/x", priv, discovery.AgentMarker{}, cfg()); !errors.Is(err, ErrPathTaken) {
		t.Errorf("a taken path = %v", err)
	}
	for _, p := range []string{"/posts/x", "/20261129/x", "/x.js", "../x"} {
		if _, err := PublishPostAtAs(site, "# Three\n", "", p, priv, discovery.AgentMarker{}, cfg()); err == nil {
			t.Errorf("%q accepted", p)
		}
	}
}

// ⭐ Changing a post's path is a republish: a new signed version at the new
// path, its history moved with it, each version recording its path, the old
// source gone and listed on the index entry (and so not takeable by another).
func TestARepublishToANewPathMovesThePost(t *testing.T) {
	dir, priv, pub := licensedSite(t, "")
	site := storage.At(dir)
	first, err := PublishPostAtAs(site, "# Chorus\n\nOne.\n", "chorus", "", priv, discovery.AgentMarker{}, cfg())
	if err != nil {
		t.Fatal(err)
	}
	// A page rendered at its old address, as a render would have left it.
	oldPage := filepath.Join(dir, filepath.FromSlash(postpath.PageFileFor(first.Path)))
	if err := os.MkdirAll(filepath.Dir(oldPage), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldPage, []byte("<p>One</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	to := "/writing/boogie-woogier"
	moved, err := RepublishPostAtAs(site, first.Path, "# Chorus\n\nTwo.\n", &to, priv, discovery.AgentMarker{}, cfg())
	if err != nil {
		t.Fatal(err)
	}
	if moved.Path != "content/pub.polis.core/post/writing/boogie-woogier.md" || moved.PreviousPath != first.Path || moved.PostPath != to {
		t.Fatalf("moved = %+v", moved)
	}
	if _, err := os.Stat(filepath.Join(dir, first.Path)); !os.IsNotExist(err) {
		t.Error("the old source is still there")
	}
	if _, err := os.Stat(oldPage); !os.IsNotExist(err) {
		t.Error("the old page is still there: its address would serve a stale copy")
	}
	verifyPost(t, filepath.Join(dir, moved.Path), pub)
	h, err := version.ParseHistoryFile(filepath.Join(dir, version.VersionsKey(moved.Path, ".versions")))
	if err != nil || len(h.Versions) != 2 || h.Versions[0].Path != "" || h.Versions[1].Path != to || h.CanonicalFile != moved.Path {
		t.Fatalf("history = %+v, %v", h, err)
	}
	if _, err := os.Stat(filepath.Join(dir, version.VersionsKey(first.Path, ".versions"))); !os.IsNotExist(err) {
		t.Error("the old history is still there")
	}
	entries, _ := metadata.LoadPublicIndex(site)
	var e *metadata.IndexEntry
	for i := range entries {
		if entries[i].Path == moved.Path {
			e = &entries[i]
		}
	}
	if e == nil || len(e.Previous) != 1 || e.Previous[0] != first.Path {
		t.Fatalf("index entry = %+v", e)
	}
	if metadata.CurrentPathFor(site, first.Path) != moved.Path {
		t.Error("the old source does not lead to the new one")
	}
	// The old address stays the moved post's: no other post may take it.
	if _, err := PublishPostAtAs(site, "# Squatter\n", "chorus", "", priv, discovery.AgentMarker{}, cfg()); err != nil {
		t.Fatal(err) // a default post gets a fresh name in its date folder, never the old key
	}
	// Republishing again without a path keeps it where it is.
	again, err := RepublishPostAtAs(site, moved.Path, "# Chorus\n\nThree.\n", nil, priv, discovery.AgentMarker{}, cfg())
	if err != nil || again.Path != moved.Path || again.PostPath != to || again.PreviousPath != "" {
		t.Fatalf("again = %+v, %v", again, err)
	}
	verifyPost(t, filepath.Join(dir, again.Path), pub)
	// And back to the system default: its date folder.
	none := ""
	back, err := RepublishPostAtAs(site, again.Path, "# Chorus\n\nFour.\n", &none, priv, discovery.AgentMarker{}, cfg())
	if err != nil || !strings.HasPrefix(back.Path, "content/pub.polis.core/post/") || back.PostPath != "" || back.PreviousPath != again.Path {
		t.Fatalf("back = %+v, %v", back, err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, back.Path))
	if strings.Contains(string(raw), "\npath:") {
		t.Error("a default post carries a path line")
	}
	verifyPost(t, filepath.Join(dir, back.Path), pub)
}
