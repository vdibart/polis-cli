package render

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/attestation"
	"github.com/vdibart/polis-cli/cli-go/pkg/signing"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

func postPages(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	_ = filepath.Walk(filepath.Join(dir, "posts"), func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.HasSuffix(p, ".html") {
			out = append(out, p)
		}
		return nil
	})
	return out
}

// ⭐ While a site has authorised a display website, its post pages live there
// (plan S33): a render writes none, removes those written before, and leaves
// them out of the sitemap; the front page stays. Withdrawn, they come back.
func TestAProjectedSitesPostPagesAreNotRenderedHere(t *testing.T) {
	dir, r := incrementalSite(t, 3)
	if n := len(postPages(t, dir)); n != 3 {
		t.Fatalf("before: %d post pages", n)
	}
	priv, pub, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	wkPath := filepath.Join(dir, ".well-known", "polis")
	wk := map[string]any{}
	if b, err := os.ReadFile(wkPath); err == nil {
		_ = json.Unmarshal(b, &wk)
	}
	wk["public_key"] = string(pub)
	b, _ := json.Marshal(wk)
	_ = os.MkdirAll(filepath.Dir(wkPath), 0o755)
	_ = os.WriteFile(wkPath, b, 0o644)
	site := storage.At(dir)
	id, err := attestation.Issue(site, &attestation.Record{
		Issuer: "https://example.com", Predicate: attestation.PredicateProjection,
		Subject: attestation.Subject{Type: attestation.SubjectURI, ID: "https://display.example"},
		Payload: map[string]string{attestation.ProjectionKeyScope: attestation.ProjectionScopeDomain},
	}, priv)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := r.RenderAll(true); err != nil {
		t.Fatal(err)
	}
	if pages := postPages(t, dir); len(pages) != 0 {
		t.Errorf("projected: post pages still here: %v", pages)
	}
	front, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Error("the front page went too")
	}
	// Its script must know, so it never fills a card from a redirected post page.
	if !strings.Contains(string(front), `data-posts-elsewhere="1"`) {
		t.Error("the projected front page does not say its post pages live elsewhere")
	}
	sm, _ := os.ReadFile(filepath.Join(dir, "sitemap.xml"))
	if strings.Contains(string(sm), "/posts/") {
		t.Errorf("the sitemap still lists post pages:\n%s", sm)
	}
	// A post published while projected gets no page either.
	writeStreamPost(t, dir, "20260310", "p20260310", "Post 20260310", "Body.")
	if _, _, err := r.RenderV5Change("content/pub.polis.core/post/20260310/p20260310.md"); err != nil {
		t.Fatal(err)
	}
	if pages := postPages(t, dir); len(pages) != 0 {
		t.Errorf("an incremental render wrote a post page: %v", pages)
	}

	if _, err := attestation.Withdraw(site, id, priv); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RenderAll(true); err != nil {
		t.Fatal(err)
	}
	if n := len(postPages(t, dir)); n != 4 {
		t.Errorf("withdrawn: %d post pages, want all 4 back", n)
	}
	if front, _ := os.ReadFile(filepath.Join(dir, "index.html")); strings.Contains(string(front), "data-posts-elsewhere") {
		t.Error("withdrawn: the front page still says its post pages live elsewhere")
	}
}
