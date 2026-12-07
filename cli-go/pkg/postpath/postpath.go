// Package postpath is a post's PATH: the address its author chose for it, and
// where its signed source lives.
//
// ⭐ ONE PATH PER POST. A post's path is the author's custom path when they
// gave one (e.g. "/writing/boogie-woogier"), else the system default. The path
// is a signed frontmatter field (`path:`), the source lives at it under the
// post type's folder, and the post's page is at it:
//
//	custom   path:   /writing/boogie-woogier
//	         source: content/pub.polis.core/post/writing/boogie-woogier.md
//	         page:   writing/boogie-woogier.html, addressed /writing/boogie-woogier
//	default  source: content/pub.polis.core/post/20261129/a-boogie-woogie-chorus.md
//	         page:   posts/20261129/a-boogie-woogie-chorus.html (the post mount), as always
//
// ⭐ A custom path is told apart from a default one BY ITS FOLDER, with no
// lookup: a default post's source is in an 8-digit date folder (or, on a site
// from before date folders, directly under post/), so a custom path has AT
// LEAST TWO parts and may not begin with an 8-digit one. A single-part key is
// always a legacy undated post on its usual address.
//
// ⛔ The same rules for every writer: /v1, MCP, the Go CLI, the owner app; the
// bash CLI carries the same checks.
package postpath

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/vdibart/polis-cli/cli-go/pkg/publicfile"
)

// PostDir is where every post's signed source lives.
const PostDir = "content/pub.polis.core/post/"

// MaxLen bounds a path: an address people read and type.
const MaxLen = 200

// segmentRe is one segment of a path: lowercase letters, digits, dash,
// underscore and dot, starting with a letter or digit.
var segmentRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,99}$`)

var dateRe = regexp.MustCompile(`^[0-9]{8}$`)

// reserved are first segments a post may not take: the site's own pages and
// files, the post and comment mounts, and the owner's and the API's routes.
var reserved = map[string]bool{
	"_": true, "pql": true, "about": true, "posts": true, "comments": true, "content": true,
	"api": true, "v1": true, "mcp": true, "oauth": true, "assets": true, "site": true, "snippets": true,
	"license": true, "polis": true, "f": true, "gather": true, "index": true, "index.html": true,
	"drafts": true,
	// The core bundle's other mounts: a post never sits among a tag's,
	// an attestation's, an actor's or the follow list's pages.
	"follow": true, "tags": true, "attestations": true, "actors": true,
	"robots.txt": true, "sitemap.xml": true, "rsl.xml": true, "styles.css": true, "favicon.svg": true,
	"favicon.ico": true, "v5.js": true, "stream.js": true, "widget.js": true,
}

// ErrInvalid is a path no writer may take.
var ErrInvalid = errors.New("not a usable post path")

// Normalize checks a path an author asked for and returns it in its one form
// (leading "/", no trailing "/"). "" stays "" (the system default).
func Normalize(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", nil
	}
	if strings.ContainsAny(p, "?#\\ \t\n%") {
		return "", fmt.Errorf("%w: a path has no query, fragment, spaces, escapes or backslashes", ErrInvalid)
	}
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") {
		return "", fmt.Errorf("%w: a path starts with a single /, e.g. /writing/my-post", ErrInvalid)
	}
	p = strings.TrimSuffix(p, "/")
	if len(p) > MaxLen {
		return "", fmt.Errorf("%w: at most %d characters", ErrInvalid, MaxLen)
	}
	segs := strings.Split(strings.TrimPrefix(p, "/"), "/")
	if len(segs) == 0 || (len(segs) == 1 && segs[0] == "") {
		return "", fmt.Errorf("%w: a path names a page, not the site's home", ErrInvalid)
	}
	for _, s := range segs {
		if s == "." || s == ".." || !segmentRe.MatchString(s) {
			return "", fmt.Errorf("%w: %q: each part is lowercase letters, digits, dashes, underscores or dots, starting with a letter or digit", ErrInvalid, s)
		}
	}
	if reserved[segs[0]] || strings.HasPrefix(segs[0], ".") {
		return "", fmt.Errorf("%w: /%s is one of the site's own addresses", ErrInvalid, segs[0])
	}
	if len(segs) < 2 {
		return "", fmt.Errorf("%w: a path has at least two parts, e.g. /writing/my-post", ErrInvalid)
	}
	if dateRe.MatchString(segs[0]) {
		return "", fmt.Errorf("%w: a path may not begin with an 8-digit part (those are the default addresses' date folders)", ErrInvalid)
	}
	last := segs[len(segs)-1]
	switch ext := strings.ToLower(path.Ext(last)); {
	case ext == ".md" || ext == ".html" || ext == ".htm" || ext == ".json" || ext == ".jsonl":
		return "", fmt.Errorf("%w: a path is an address, without a file extension (%s)", ErrInvalid, ext)
	case publicfile.ScriptCapableExtensions[ext]:
		return "", fmt.Errorf("%w: %s is a script-capable extension", ErrInvalid, ext)
	}
	return p, nil
}

// SourceKey is where a post with this custom path keeps its signed source.
func SourceKey(p string) string {
	return PostDir + strings.TrimPrefix(p, "/") + ".md"
}

// FromSource reads a post's path from its source key: its custom path, and
// true; or "" and false for a default post (a date folder) or a key that is
// not a post's.
func FromSource(key string) (string, bool) {
	key = strings.TrimPrefix(key, "/")
	if !strings.HasPrefix(key, PostDir) || !strings.HasSuffix(key, ".md") {
		return "", false
	}
	rest := strings.TrimSuffix(strings.TrimPrefix(key, PostDir), ".md")
	first, _, nested := strings.Cut(rest, "/")
	if !nested || dateRe.MatchString(first) {
		return "", false
	}
	return "/" + rest, true
}

// IsPostSource reports whether key is a post's signed source: a date folder's,
// or a custom path's (any key under PostDir ending .md whose path is valid).
func IsPostSource(key string) bool {
	key = strings.TrimPrefix(key, "/")
	if !strings.HasPrefix(key, PostDir) || !strings.HasSuffix(key, ".md") {
		return false
	}
	if p, custom := FromSource(key); custom {
		n, err := Normalize(p)
		return err == nil && n == p
	}
	rest := strings.TrimSuffix(strings.TrimPrefix(key, PostDir), ".md")
	date, name, ok := strings.Cut(rest, "/")
	if !ok {
		// A legacy undated post, directly under post/.
		return segmentRe.MatchString(strings.ToLower(rest))
	}
	return dateRe.MatchString(date) && segmentRe.MatchString(strings.ToLower(name)) && !strings.Contains(name, "/")
}

// PageFile is the page a custom-path post renders to, relative to the site:
// "writing/boogie-woogier.html".
func PageFile(p string) string { return strings.TrimPrefix(p, "/") + ".html" }

// Line is the frontmatter line that carries a custom path, "" for none: the
// same string goes into the signing base and the signed file.
func Line(p string) string {
	if p == "" {
		return ""
	}
	return "\npath: " + p
}

// PageAddress is a post's page address on its site, from its source key:
// "/writing/boogie-woogier" for a custom path, "/posts/<date>/<slug>.html"
// (the post mount) otherwise. "" for a key that is not a post's.
func PageAddress(key string) string {
	key = strings.TrimPrefix(key, "/")
	a := ""
	if p, custom := FromSource(key); custom {
		a = p
	} else if strings.HasPrefix(key, PostDir) && strings.HasSuffix(key, ".md") {
		a = "/posts/" + strings.TrimSuffix(strings.TrimPrefix(key, PostDir), ".md") + ".html"
	}
	// ⛔ An address is a path on the site, never anything a browser could read
	// as another host or a way out (//host, a backslash, a .. segment): it is
	// a redirect's target. A key that would make one has no address.
	if !SafeAddress(a) {
		return ""
	}
	return a
}

// SafeAddress reports whether a is a plain path on a site: one leading slash,
// no empty or dot segments, no backslash, no query or fragment.
func SafeAddress(a string) bool {
	if !strings.HasPrefix(a, "/") || strings.HasPrefix(a, "//") || strings.ContainsAny(a, "\\?#\x00") {
		return false
	}
	for _, seg := range strings.Split(a[1:], "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// PageFileFor is the file a post's page is rendered to, from its source key
// ("" for a key that is not a post's).
func PageFileFor(key string) string {
	a := PageAddress(key)
	if a == "" {
		return ""
	}
	if strings.HasSuffix(a, ".html") {
		return strings.TrimPrefix(a, "/")
	}
	return PageFile(a)
}

// SourceKeyOf turns any address a post has been given (its signed source,
// with or without the site; a legacy page-derived address under /posts, as
// .md or .html; or a custom path's page) into its source key. ok is false for
// an address that is none of those. It is mechanical (no lookup): an address
// a post moved AWAY from still names the old key, which the site's index leads
// on from (metadata.CurrentPathFor).
func SourceKeyOf(addr string) (string, bool) {
	a := strings.TrimSpace(addr)
	if i := strings.Index(a, "://"); i >= 0 {
		rest := a[i+3:]
		if j := strings.Index(rest, "/"); j >= 0 {
			a = rest[j:]
		} else {
			return "", false
		}
	}
	if i := strings.IndexAny(a, "?#"); i >= 0 {
		a = a[:i]
	}
	a = strings.TrimPrefix(a, "/")
	switch {
	case strings.HasPrefix(a, PostDir):
		if strings.HasSuffix(a, ".html") {
			a = strings.TrimSuffix(a, ".html") + ".md"
		}
		if IsPostSource(a) {
			return a, true
		}
		return "", false
	case strings.HasPrefix(a, "posts/"):
		stem := strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(a, "posts/"), ".html"), ".md")
		key := PostDir + stem + ".md"
		if IsPostSource(key) {
			return key, true
		}
		return "", false
	}
	stem := strings.TrimSuffix(strings.TrimSuffix(a, ".html"), ".md")
	p, err := Normalize("/" + stem)
	if err != nil || p == "" {
		return "", false
	}
	return SourceKey(p), true
}
