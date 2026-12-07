package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// ⭐ A PUBLIC DOC THAT NAMES CLOSED SOURCE SAYS SO.
//
// The trail markers in served pages lead into the docs, and the docs carry the
// route on (TestTrailMarkersLeadOnlyIntoThePublicTree is the first half). Some
// docs explain a mechanism by naming the file that implements it, and some of
// those files are closed source: they never ship (the release's private
// mapping, its `closed` entries: the discovery service, polis.pub's hosted service, the
// operator actors). A reader who follows such a path finds nothing, and without
// a word saying why, the route reads as broken.
//
// So a public page under docs/ that names a path under a closed entry carries a
// scope note, in one wording:
//
//	> **Scope note.** <what> is not in the public repository, so the files this
//	> page names under `<closed entry>` cannot be opened here. <the public
//	> contract that describes the same behaviour, where there is one>
//
// The note is a line beginning `**Scope note.**` (in a blockquote or not) that
// says `not in the public repository` and names every closed entry the page
// reaches into, as its private.map spells it.

var (
	scopeNoteLine = regexp.MustCompile(`^\s*(?:>\s*)?\*\*Scope note\.\*\*`)
	// A repo path a doc names: a top-level directory of this repo, then path segments.
	// A bare pkg/… is read as cli-go/pkg/…, the way the docs abbreviate it.
	docRepoPath = regexp.MustCompile(`(?:^|[^A-Za-z0-9_./-])((?:cli-go|cli-bash|webapp|discovery-service|pkg)/[A-Za-z0-9_./-]*[A-Za-z0-9_/])`)
)

// repoPathOf turns a path as a doc writes it into a repo path.
func repoPathOf(m string) string {
	m = strings.TrimRight(m, ".")
	if strings.HasPrefix(m, "pkg/") {
		return "cli-go/" + m
	}
	return m
}

// closedEntries returns private.map's `closed` paths (each a file, or a
// directory ending in /).
func closedEntries(t *testing.T) []string {
	data, err := os.ReadFile(filepath.Join(repoRoot, "scripts", "release", "private.map"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		if f := strings.Fields(line); len(f) >= 2 && f[0] == "closed" {
			out = append(out, f[1])
		}
	}
	return out
}

// closedEntryOf returns the closed entry a repo path is under, or "".
func closedEntryOf(p string, closed []string) string {
	best := ""
	for _, c := range closed {
		under := p == strings.TrimSuffix(c, "/") || (strings.HasSuffix(c, "/") && strings.HasPrefix(p, c)) || p == c
		if under && len(c) > len(best) {
			best = c
		}
	}
	return best
}

// closedNamed returns the closed entries a page's text names a path under.
func closedNamed(md string, closed []string) []string {
	seen := map[string]bool{}
	for _, line := range strings.Split(md, "\n") {
		line = githubPrefix.ReplaceAllString(line, " ")
		for _, m := range docRepoPath.FindAllStringSubmatch(line, -1) {
			if c := closedEntryOf(repoPathOf(m[1]), closed); c != "" {
				seen[c] = true
			}
		}
	}
	var out []string
	for c := range seen {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// scopeNote returns the page's scope note (its lines up to the next blank
// line or the blockquote's end), or "".
func scopeNote(md string) string {
	lines := strings.Split(md, "\n")
	for i, l := range lines {
		if !scopeNoteLine.MatchString(l) {
			continue
		}
		var b strings.Builder
		for j := i; j < len(lines) && strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[j]), ">")) != ""; j++ {
			b.WriteString(lines[j])
			b.WriteString("\n")
		}
		return b.String()
	}
	return ""
}

// missingFromNote returns the closed entries a page names that its scope note
// does not cover, or every one when the page has no note.
func missingFromNote(md string, closed []string) []string {
	named := closedNamed(md, closed)
	if len(named) == 0 {
		return nil
	}
	note := scopeNote(md)
	if !strings.Contains(note, "not in the public repository") {
		return named
	}
	var missing []string
	for _, c := range named {
		if !strings.Contains(note, "`"+c+"`") {
			missing = append(missing, c)
		}
	}
	return missing
}

func TestPublicDocsNamingClosedSourceSaySo(t *testing.T) {
	if !theTree().fromMap {
		t.Skip("the public repository: closed source is absent, and private.map with it")
	}
	closed := closedEntries(t)
	if len(closed) < 5 {
		t.Fatalf("only %d closed entries in private.map — the read is broken", len(closed))
	}
	naming := 0
	for _, rel := range publicDocs(t) {
		data, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		md := string(data)
		if len(closedNamed(md, closed)) > 0 {
			naming++
		}
		if missing := missingFromNote(md, closed); len(missing) > 0 {
			t.Errorf("%s names closed source under %s, which a reader cannot open; add a scope note (\"**Scope note.** … is not in the public repository, so the files this page names under `%s` cannot be opened here.\") naming each, or name the public contract instead",
				rel, strings.Join(missing, ", "), missing[0])
		}
	}
	if naming < 3 {
		t.Fatalf("only %d public docs name closed source — the scan is broken, not the tree clean", naming)
	}
}

// The check can fail: a page with no note, and a note that misses an entry.
func TestClosedSourceScopeNoteCheckCatchesBreaks(t *testing.T) {
	closed := []string{"discovery-service/", "webapp/internal/hosted/", "cli-go/pkg/medic/"}
	bare := "# Page\n\nSee `discovery-service/core/pql.ts` and cli-go/pkg/pql/.\n"
	if got := missingFromNote(bare, closed); len(got) != 1 || got[0] != "discovery-service/" {
		t.Errorf("a page with no note: missing = %v", got)
	}
	partial := "# Page\n\n> **Scope note.** The discovery service is not in the public repository, so the files this page\n> names under `discovery-service/` cannot be opened here.\n\nSee discovery-service/core/pql.ts and webapp/internal/hosted/hosted.go.\n"
	if got := missingFromNote(partial, closed); len(got) != 1 || got[0] != "webapp/internal/hosted/" {
		t.Errorf("a note missing an entry: missing = %v", got)
	}
	whole := strings.Replace(partial, "`discovery-service/`", "`discovery-service/` and `webapp/internal/hosted/`", 1)
	if got := missingFromNote(whole, closed); len(got) != 0 {
		t.Errorf("a complete note: missing = %v", got)
	}
	if got := missingFromNote("# Page\n\nSee pkg/medic/heal.go.\n", closed); len(got) != 1 || got[0] != "cli-go/pkg/medic/" {
		t.Errorf("a bare pkg/ path: missing = %v", got)
	}
	if got := missingFromNote("# Page\n\nSee cli-go/pkg/pql/ and https://github.com/vdibart/polis-cli/blob/main/webapp/internal/server/server.go.\n", closed); len(got) != 0 {
		t.Errorf("a page naming only public source: missing = %v", got)
	}
}
