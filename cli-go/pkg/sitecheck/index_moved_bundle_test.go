package sitecheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// polis validate checks the index the core bundle's pointer names, as Patrol
// does (patrol's TestCheckIndexJSONLFollowsAMovedBundle). It used to look only
// at the default path, so a site whose bundle had moved, with a broken line in
// its index and nothing at the default path, was reported not_applicable:
// "the site has published nothing".
func TestValidateChecksTheIndexAMovedBundleNames(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".well-known/polis", `{"public_key":"ssh-ed25519 AAAA","bundles":{"pub.polis.core":{"path":"content/moved/bundle.json"}}}`)
	write("content/moved/bundle.json", `{"name":"pub.polis.core","version":"1.0.0","handler":{"type":"builtin"},"types":{"pub.polis.post":{"dir":"post"}}}`)
	write("content/moved/index.jsonl", "{not json\n")

	c := checkByID(t, RunLocal(dir), "index.consistency")
	if c.Outcome != OutcomeFailed {
		t.Fatalf("index.consistency = %s (%q), want failed: validate did not read the index the bundle pointer names", c.Outcome, c.Detail)
	}
	for _, want := range []string{"content/moved/index.jsonl", "malformed"} {
		if !strings.Contains(c.Detail, want) {
			t.Errorf("detail %q does not mention %q", c.Detail, want)
		}
	}
}

// A moved bundle is not itself a finding: a clean index at the declared path
// passes.
func TestValidatePassesACleanIndexAtAMovedBundlesPath(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".well-known/polis", `{"public_key":"ssh-ed25519 AAAA","bundles":{"pub.polis.core":{"path":"content/moved/bundle.json"}}}`)
	write("content/moved/bundle.json", `{"name":"pub.polis.core","version":"1.0.0","handler":{"type":"builtin"},"types":{"pub.polis.post":{"dir":"post"}}}`)
	write("content/moved/index.jsonl", "")

	c := checkByID(t, RunLocal(dir), "index.consistency")
	if c.Outcome != OutcomePassed {
		t.Fatalf("index.consistency = %s (%q), want passed", c.Outcome, c.Detail)
	}
}
