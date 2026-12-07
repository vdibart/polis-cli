// Package publish provides post publishing logic compatible with the polis CLI.
package publish

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vdibart/polis-cli/cli-go/pkg/discovery"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/vdibart/polis-cli/cli-go/pkg/license"
	"github.com/vdibart/polis-cli/cli-go/pkg/metadata"
	"github.com/vdibart/polis-cli/cli-go/pkg/postpath"
	"github.com/vdibart/polis-cli/cli-go/pkg/signing"
	"github.com/vdibart/polis-cli/cli-go/pkg/version"

	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

var (
	frontmatterStripRe = regexp.MustCompile(`(?s)^---\n.*?\n---\n*`)
	frontmatterParseRe = regexp.MustCompile(`(?s)^---\n(.*?)\n---`)
	// An ATX heading of any level: one to six #s, then a space or tab.
	atxHeadingRe = regexp.MustCompile(`^#{1,6}[ \t]`)
	// An ATX heading's optional closing sequence: #s after a space or tab.
	atxClosingRe = regexp.MustCompile(`[ \t]+#+$`)
)

// titleFallbackRunes is how much of a first line that is not a heading
// becomes the title.
const titleFallbackRunes = 60

// Version is set at startup by the cmd package.
var Version = "dev"

// GetGenerator returns the generator identifier for frontmatter.
func GetGenerator() string {
	return "polis-cli-go/" + Version
}

// PublishResult contains the result of publishing a post
type PublishResult struct {
	Success   bool   `json:"success"`
	Path      string `json:"path"`
	Title     string `json:"title"`
	Version   string `json:"version"`
	Signature string `json:"signature"`
	URL       string `json:"url,omitempty"`
	// PostPath is the post's custom path ("" for the system default).
	PostPath string `json:"page_path,omitempty"`
	// PreviousPath is the source the post moved from, when a republish changed
	// its path ("" otherwise).
	PreviousPath string `json:"previous_path,omitempty"`
}

// ErrPathTaken is a path another post holds, or held.
var ErrPathTaken = errors.New("another post has that path")

// pathFree reports whether a post may take key: no file there, and no post
// lists it among its earlier paths (an old address keeps pointing at its post).
func pathFree(site storage.Site, key, except string) error {
	if key == except {
		return nil
	}
	if _, err := site.Store().Stat(context.Background(), key); err == nil {
		return ErrPathTaken
	} else if !errors.Is(err, storage.ErrNotFound) {
		return err
	}
	if held, err := metadata.PathHeldBefore(site, key); err != nil {
		return err
	} else if held != "" && held != except {
		return ErrPathTaken
	}
	return nil
}

// ManifestData contains the manifest.json structure
// Field order matches bash CLI for consistency
// Note: site_title is now stored in .well-known/polis, not manifest.json
type ManifestData struct {
	Version       string `json:"version"`
	LastPublished string `json:"last_published"`
	PostCount     int    `json:"post_count"`
	CommentCount  int    `json:"comment_count"`
	ActiveTheme   string `json:"active_theme,omitempty"`
}

// ExtractTitle extracts the title from markdown content.
// The first non-empty line decides: an ATX heading of any level gives its text
// (the #s, the one space or tab after them, and any closing #s removed), and
// any other line is the title itself, cut at 60 characters, never inside one.
// ⚠️ The title is inside a post's signature, so a change here changes only the
// titles of posts published after it; nothing already published is re-signed.
func ExtractTitle(markdown string) string {
	lines := strings.Split(markdown, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if m := atxHeadingRe.FindString(trimmed); m != "" {
			text := atxClosingRe.ReplaceAllString(trimmed[len(m):], "")
			if strings.TrimSpace(text) == "" {
				return "Untitled"
			}
			return text
		}
		if r := []rune(trimmed); len(r) > titleFallbackRunes {
			return string(r[:titleFallbackRunes])
		}
		return trimmed
	}
	return "Untitled"
}

// Slugify converts a title to a URL-safe filename.
func Slugify(title string) string {
	// Convert to lowercase
	slug := strings.ToLower(title)

	// Replace spaces and special chars with hyphens
	var result []rune
	lastWasHyphen := false
	for _, r := range slug {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			result = append(result, r)
			lastWasHyphen = false
		} else if !lastWasHyphen {
			result = append(result, '-')
			lastWasHyphen = true
		}
	}

	slug = string(result)

	// Trim leading/trailing hyphens
	slug = strings.Trim(slug, "-")

	// Limit length
	if len(slug) > 50 {
		slug = slug[:50]
		// Don't end with a hyphen
		slug = strings.TrimRight(slug, "-")
	}

	if slug == "" {
		slug = "untitled-" + randomSuffix(8)
	}

	return slug
}

// randomSuffix generates a short random hex string.
func randomSuffix(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		// Fallback to timestamp-based suffix if crypto/rand fails
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// CanonicalizeContent normalizes content for consistent hashing.
// Strips leading empty lines, removes trailing whitespace from lines,
// and ensures single trailing newline.
// This matches the validator's canonicalizeContent function.
func CanonicalizeContent(content string) string {
	// Normalize line endings to LF (remove any CR characters)
	content = strings.ReplaceAll(content, "\r\n", "\n")
	content = strings.ReplaceAll(content, "\r", "\n")

	// Strip leading empty lines (matches validator's .replace(/^\n+/, ''))
	content = strings.TrimLeft(content, "\n")

	lines := strings.Split(content, "\n")

	// Trim trailing whitespace from each line (including \r, space, tab)
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t\r")
	}

	// Remove trailing empty lines
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	// Join and ensure single trailing newline
	result := strings.Join(lines, "\n")
	if result != "" {
		result += "\n"
	}

	return result
}

// HashContent computes the SHA256 hash of content.
func HashContent(content []byte) string {
	hash := sha256.Sum256(content)
	return hex.EncodeToString(hash[:])
}

// buildFrontmatter creates the YAML frontmatter for a post with an explicit generator string.
//
// licenseYAML is the materialised `license:` block (already newline-prefixed)
// or "" — and it MUST be the same string that went into the unsigned
// frontmatter used as the signing base. See licenseFrontmatter.
func buildFrontmatter(title, hash, timestamp, signature, generator, licenseYAML string) string {
	// Note: signature is base64-encoded, single line for YAML
	return fmt.Sprintf(`---
title: %s
published: %s
generator: %s
current-version: sha256:%s
version-history:
  - sha256:%s (%s)%s
signature: %s
---`,
		escapeYAMLString(title),
		timestamp,
		generator,
		hash,
		hash,
		timestamp,
		licenseYAML,
		signature,
	)
}

// escapeYAMLString escapes a string for safe YAML inclusion: only quote when
// necessary.
//
// ⛔ It does NOT match the bash CLI, whatever this comment said before the
// Signet close-out. Bash interpolates `title: $title` raw and has no escaper at
// all, which is the whole reason UnquoteYAMLString below carries a warning about
// foreign content.
func escapeYAMLString(s string) string {
	// In YAML, single quotes (apostrophes) are fine in unquoted strings.
	// Only quote when truly necessary:
	// - Contains colon followed by space (could be key-value)
	// - Contains newline (multiline)
	// - Contains double quotes
	// - Starts/ends with whitespace (any, not only a space)
	// - Starts with special YAML chars: *, &, !, |, >, @, `, #
	needsQuoting := false

	// ANY leading or trailing whitespace, not only a space: a tab-led title
	// is reachable (`# <tab>Title` survives ExtractTitle), and the frontmatter
	// parser trims an unquoted value, so an unquoted tab was lost.
	if s != strings.TrimSpace(s) {
		needsQuoting = true
	} else if strings.Contains(s, ": ") || strings.HasSuffix(s, ":") {
		needsQuoting = true
	} else if strings.Contains(s, "\n") {
		needsQuoting = true
	} else if strings.Contains(s, "\"") {
		needsQuoting = true
	} else if len(s) > 0 {
		firstChar := s[0]
		if firstChar == '*' || firstChar == '&' || firstChar == '!' ||
			firstChar == '|' || firstChar == '>' || firstChar == '@' ||
			firstChar == '`' || firstChar == '#' {
			needsQuoting = true
		}
	}

	if needsQuoting {
		// Escape double quotes and wrap in double quotes
		escaped := strings.ReplaceAll(s, "\"", "\\\"")
		return fmt.Sprintf("\"%s\"", escaped)
	}
	return s
}

// UnquoteYAMLString is the exact inverse of escapeYAMLString: it returns the
// value a frontmatter field HOLDS, given the bytes a flat frontmatter parse
// read off the line.
//
// ⛔ Anything that puts a frontmatter title back into prose must call this.
// `ParseFrontmatter` returns the line verbatim, quoting included, and a title
// needs quoting far more often than it looks: the rule fires on ": ", a
// trailing ":", a newline, a quote, edge whitespace or a leading YAML sigil, so
// every `Re: <slug>` and every `Foo: Bar` is stored quoted. Prepending the raw
// value to a draft body re-publishes it as the title, and the quoting then
// compounds on every cycle — `Foo: Bar` → `"Foo: Bar"` → `"\"Foo: Bar\""` —
// while the leading-heading strip stops matching and stacks a heading each time
// (close-out R3-1).
//
// ⛔ IT UNDOES THIS PACKAGE'S WRITER, AND NOTHING ELSE. Only the double-quoted
// wrapper and the `\"` escape, because those are the only things
// escapeYAMLString produces. A tolerant YAML reader is a DIFFERENT JOB and a
// wrong fit here: the first version of this function also unwrapped `'…'` and
// collapsed `\\`, and since the escaper leaves apostrophes bare and never
// escapes a backslash, it silently rewrote the author's own characters —
// `'Foo'` → `Foo` — which renamed the post on the next publish (close-out
// R4-1). `TestUnquoteIsTheExactInverseOfEscape` holds the pairing as a
// property; a comment could not.
//
// ⭐ `render.yamlUnquote` is the tolerant reader, and IDENTICAL to that first
// version. It is correct where it lives, because it parses frontmatter anyone
// may have written. ⛔ These two must not be merged or made to share a lineage
// again: one asks *"what did OUR writer store?"*, the other *"what might this
// file mean?"*, and the answers differ exactly where it matters.
//
// ⚠️ It is NOT a no-op on foreign content. The bash CLI writes titles raw, so a
// bash post titled `"The Great Gatsby"` is stored byte-for-byte as a Go post
// titled `The Great Gatsby`, and this reads the quotes off.
//
// ⚠️ The `generator:` field does name the writer (`polis-cli/` vs
// `polis-cli-go/`) — deliberately not used here, because it records the LAST
// writer, so a bash-published file that any Go path has since rewritten would
// claim to be ours and be read the wrong way round. Guessing from the bytes is
// not better than the small, documented loss.
// See TestAForeignWritersQuotesAreReadAsOurEscaping.
func UnquoteYAMLString(s string) string {
	if len(s) >= 2 && strings.HasPrefix(s, `"`) && strings.HasSuffix(s, `"`) {
		return strings.ReplaceAll(s[1:len(s)-1], `\"`, `"`)
	}
	return s
}

// PublishPost publishes a markdown post and returns the result.
// If dsCfg is non-nil, it overrides package-level discovery globals for
// multi-tenant safety. Pass nil to use globals (single-tenant / CLI mode).
func PublishPost(site storage.Site, markdown, filename string, privateKey []byte, dsCfg ...*Config) (*PublishResult, error) {
	return PublishPostAs(site, markdown, filename, privateKey, discovery.AgentMarker{}, dsCfg...)
}

// PublishPostAs is PublishPost for an act made by a user agent: the marker's
// `agent:` and `grant:` lines go into the frontmatter INSIDE the signature.
// The zero marker is the owner's own act and writes exactly what PublishPost
// always has.
func PublishPostAs(site storage.Site, markdown, filename string, privateKey []byte, marker discovery.AgentMarker, dsCfg ...*Config) (*PublishResult, error) {
	return PublishPostAtAs(site, markdown, filename, "", privateKey, marker, dsCfg...)
}

// PublishPostAtAs is PublishPostAs for a post at a path its author chose
// (postpath): the source is written at that path, and the path is a signed
// frontmatter field. "" is the system default (a date folder), exactly as
// PublishPostAs always wrote.
func PublishPostAtAs(site storage.Site, markdown, filename, postPath string, privateKey []byte, marker discovery.AgentMarker, dsCfg ...*Config) (*PublishResult, error) {
	postPath, err := postpath.Normalize(postPath)
	if err != nil {
		return nil, err
	}
	// Resolve generator from config (or fall back to package global)
	var cfgForGen *Config
	if len(dsCfg) > 0 {
		cfgForGen = dsCfg[0]
	}
	gen := resolveGenerator(cfgForGen)

	// Extract title
	title := ExtractTitle(markdown)

	// Generate filename if not provided
	if filename == "" {
		filename = Slugify(title)
		// If the slug is generic (no meaningful title), add a random suffix
		if filename == "untitled" {
			filename = "untitled-" + randomSuffix(8)
		}
	} else {
		// Sanitize provided filename
		filename = Slugify(filename)
	}

	// Ensure .md extension is not duplicated
	filename = strings.TrimSuffix(filename, ".md")

	// Ensure unique filename (prevent collisions). A chosen path is the post's
	// own: taken is refused, never suffixed.
	dateDir := time.Now().UTC().Format("20060102")
	filename = ensureUniqueFilename(site, dateDir, filename)
	relativePath := postKey(dateDir, filename)
	if postPath != "" {
		relativePath = postpath.SourceKey(postPath)
		if err := pathFree(site, relativePath, ""); err != nil {
			return nil, fmt.Errorf("%s: %w", postPath, err)
		}
	}

	// Canonicalize the raw markdown for consistent hashing
	canonicalBody := CanonicalizeContent(markdown)

	// Compute hash of canonicalized body (validator strips leading newlines)
	hash := HashContent([]byte(canonicalBody))

	// Get timestamp
	timestamp := time.Now().UTC().Format("2006-01-02T15:04:05Z")

	// Materialise the licence ONCE. The same string is spliced into the
	// unsigned frontmatter below and into buildFrontmatter's output; they
	// differ only by the signature line, which is what the signing base removes to
	// recover the signed bytes.
	_, baseURLForLicense := resolveDiscoveryConfig(cfgForGen)
	authoredProfile := ""
	if cfgForGen != nil {
		authoredProfile = cfgForGen.LicenseProfile
	}
	licenseYAML, _, err := licenseFrontmatter(site, authoredProfile, baseURLForLicense)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve licence terms: %w", err)
	}
	// ⛔ The marker rides in the same spliced block as the licence, so it lands
	// in the unsigned frontmatter (the signing base) and the final file alike.
	markerYAML, err := marker.FrontmatterYAML()
	if err != nil {
		return nil, err
	}
	// ⛔ So does the post's path: inside the signature, one string in both.
	licenseYAML += markerYAML + postpath.Line(postPath)

	// Build content to sign (frontmatter without signature + content)
	unsignedFrontmatter := fmt.Sprintf(`---
title: %s
published: %s
generator: %s
current-version: sha256:%s
version-history:
  - sha256:%s (%s)%s
---`,
		escapeYAMLString(title),
		timestamp,
		gen,
		hash,
		hash,
		timestamp,
		licenseYAML,
	)

	// Build full unsigned content, then canonicalize the whole thing for signing
	// This matches the bash CLI which canonicalizes the full file before signing
	fullUnsignedContent := unsignedFrontmatter + "\n\n" + canonicalBody
	canonicalizedForSigning := CanonicalizeContent(fullUnsignedContent)

	// Sign the canonicalized content
	signature, err := signing.SignContent([]byte(canonicalizedForSigning), privateKey)
	if err != nil {
		return nil, fmt.Errorf("failed to sign content: %w", err)
	}

	// Extract just the base64 part of the signature for frontmatter
	sigBase64 := extractSignatureBase64(signature)

	// Build final frontmatter with signature
	finalFrontmatter := buildFrontmatter(title, hash, timestamp, sigBase64, gen, licenseYAML)

	// Build final content
	finalContent := finalFrontmatter + "\n\n" + canonicalBody

	// The post's key: content/pub.polis.core/post/YYYYMMDD/<name>.md, or its
	// chosen path's. It is also the index path and the result's Path: one key,
	// written once.
	if err := site.Store().Put(context.Background(), relativePath, []byte(finalContent)); err != nil {
		return nil, fmt.Errorf("failed to write post file: %w", err)
	}

	// Initialize version history side-car. Pass content WITHOUT frontmatter.
	if err := version.InitializeHistoryAt(site, version.VersionsKey(relativePath, ".versions"), relativePath, canonicalBody, hash, timestamp, postPath); err != nil {
		// Log but don't fail - version history is nice to have
		fmt.Printf("[warning] Failed to initialize version history: %v\n", err)
	}
	meta := &metadata.IndexEntry{
		Type:           "post",
		Path:           relativePath,
		Title:          title,
		Published:      timestamp,
		CurrentVersion: "sha256:" + hash,
	}
	if err := AppendToIndex(site, meta); err != nil {
		fmt.Printf("[warning] Failed to update index: %v\n", err)
	}

	// Update manifest
	if err := UpdateManifest(site); err != nil {
		fmt.Printf("[warning] Failed to update manifest: %v\n", err)
	}

	result := &PublishResult{
		Success:   true,
		Path:      relativePath,
		Title:     title,
		Version:   "sha256:" + hash,
		Signature: signature,
		PostPath:  postPath,
	}

	// Register with discovery service (non-fatal)
	var cfg *Config
	if len(dsCfg) > 0 {
		cfg = dsCfg[0]
	}
	// The registration request carries the same marker the post's frontmatter
	// does: the agent's act reaches the discovery service marked (delegation §7).
	if err := registerPost(site, result, privateKey, cfg, marker); err != nil {
		fmt.Printf("[!] Discovery registration skipped: %v\n", err)
		fmt.Println("[i] If your site is newly deployed, run: polis register")
	}

	return result, nil
}

// postKey is a post's key: content/pub.polis.core/post/<dateDir>/<name>.md.
func postKey(dateDir, name string) string {
	return "content/pub.polis.core/post/" + dateDir + "/" + name + ".md"
}

// ensureUniqueFilename checks for filename collisions and appends -2, -3, etc. if needed.
func ensureUniqueFilename(site storage.Site, dateDir, filename string) string {
	candidate := filename
	suffix := 2
	for {
		// A name is taken if anything answers for it. Any error, absence
		// included, leaves it free, as the path form did.
		if _, err := site.Store().Stat(context.Background(), postKey(dateDir, candidate)); err == nil {
			candidate = fmt.Sprintf("%s-%d", filename, suffix)
			suffix++
			continue
		}

		// Check drafts directory
		draftKey := ".polis/bundles/pub.polis.core/posts/drafts/" + candidate + ".md"
		if _, err := site.Store().Stat(context.Background(), draftKey); err == nil {
			candidate = fmt.Sprintf("%s-%d", filename, suffix)
			suffix++
			continue
		}

		break
	}
	return candidate
}

// extractSignatureBase64 extracts the base64 content from an SSH signature.
func extractSignatureBase64(sig string) string {
	// Remove PEM headers and join lines
	lines := strings.Split(sig, "\n")
	var base64Lines []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "-----") {
			continue
		}
		base64Lines = append(base64Lines, line)
	}
	return strings.Join(base64Lines, "")
}

// AppendToIndex appends a post entry to index.jsonl.
// Delegates to metadata.AppendPostToIndex for deduplication support.
//
// ⚠️ The entry type is metadata.IndexEntry and there is deliberately no local
// one. A struct that models a SUBSET of an index line is a struct that will
// eventually be used to rewrite one, and rewriting through a subset drops
// every field it does not know about — which is exactly what UpdateIndexEntry
// was doing to `license` and `in_reply_to` before Signet epic 25.
func AppendToIndex(site storage.Site, meta *metadata.IndexEntry) error {
	// ⚠️ storage.At at the boundary: this package has not converted yet, so it
	// still holds a path. ⭐ When publish takes a Site, this becomes passing
	// the handle straight through — the migration's normal shape.
	return metadata.AppendPostToIndex(site, meta.Path, meta.Title, meta.Published, meta.CurrentVersion)
}

// UpdateManifest is a no-op — manifest.json has been absorbed into .well-known/polis.
// Post/comment counts are computed on-the-fly by the webapp from the content directories.
func UpdateManifest(site storage.Site) error {
	return nil
}

// HasFrontmatter checks if content already has YAML frontmatter.
func HasFrontmatter(content string) bool {
	return strings.HasPrefix(strings.TrimSpace(content), "---")
}

// StripFrontmatter removes existing frontmatter from content.
func StripFrontmatter(content string) string {
	// Only trim leading whitespace, preserve trailing content
	// (TrimSpace was removing trailing newlines, causing diff inconsistencies)
	content = strings.TrimLeft(content, " \t\r\n")
	if !strings.HasPrefix(content, "---") {
		return content
	}

	// Find the closing ---
	result := frontmatterStripRe.ReplaceAllString(content, "")
	// Canonicalize the result to ensure consistent format for diffs
	return CanonicalizeContent(result)
}

// ParseFrontmatter extracts frontmatter fields from content.
func ParseFrontmatter(content string) map[string]string {
	result := make(map[string]string)
	content = strings.TrimSpace(content)
	if !strings.HasPrefix(content, "---") {
		return result
	}

	// Find frontmatter block
	matches := frontmatterParseRe.FindStringSubmatch(content)
	if len(matches) < 2 {
		return result
	}

	// Parse simple key: value pairs
	lines := strings.Split(matches[1], "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "\t") {
			continue // Skip nested items like version-history entries
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			value := strings.TrimSpace(parts[1])
			result[key] = value
		}
	}

	return result
}

// ExtractVersionHistory extracts the version history entries from frontmatter.
func ExtractVersionHistory(content string) []string {
	var history []string
	content = strings.TrimSpace(content)
	if !strings.HasPrefix(content, "---") {
		return history
	}

	// Find frontmatter block
	matches := frontmatterParseRe.FindStringSubmatch(content)
	if len(matches) < 2 {
		return history
	}

	// Find version-history entries
	lines := strings.Split(matches[1], "\n")
	inVersionHistory := false
	for _, line := range lines {
		if strings.HasPrefix(line, "version-history:") {
			inVersionHistory = true
			continue
		}
		if inVersionHistory {
			if strings.HasPrefix(line, "  - ") {
				entry := strings.TrimPrefix(line, "  - ")
				history = append(history, entry)
			} else if !strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "\t") && line != "" {
				break // End of version-history
			}
		}
	}

	return history
}

// RepublishPost updates an existing published post.
func RepublishPost(site storage.Site, postPath, markdown string, privateKey []byte, dsCfg ...*Config) (*PublishResult, error) {
	return RepublishPostAs(site, postPath, markdown, privateKey, discovery.AgentMarker{}, dsCfg...)
}

// RepublishPostAs is RepublishPost for an act made by a user agent, marked as
// PublishPostAs marks it.
func RepublishPostAs(site storage.Site, postPath, markdown string, privateKey []byte, marker discovery.AgentMarker, dsCfg ...*Config) (*PublishResult, error) {
	return RepublishPostAtAs(site, postPath, markdown, nil, privateKey, marker, dsCfg...)
}

// RepublishPostAtAs is RepublishPostAs that may change the post's path:
// newPath nil keeps the path it has; a pointer to "" returns it to the system
// default (its date folder); any other path moves it there.
//
// ⭐ A move is a republish like any other (a new signed version, carrying its
// path), then the source and its version history move to the new key, the old
// key is recorded on the index entry (it redirects there, and a comment made
// against it belongs to this post), and the result names it (PreviousPath),
// so the events this write causes can carry it.
func RepublishPostAtAs(site storage.Site, postPath, markdown string, newPath *string, privateKey []byte, marker discovery.AgentMarker, dsCfg ...*Config) (*PublishResult, error) {
	// Resolve generator from config (or fall back to package global)
	var cfgForGen *Config
	if len(dsCfg) > 0 {
		cfgForGen = dsCfg[0]
	}
	gen := resolveGenerator(cfgForGen)

	// Read existing post to get original metadata
	existingContent, err := site.Store().Get(context.Background(), postPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read existing post: %w", err)
	}

	// Parse existing frontmatter
	existingFM := ParseFrontmatter(string(existingContent))
	originalPublished := existingFM["published"]
	if originalPublished == "" {
		originalPublished = time.Now().UTC().Format("2006-01-02T15:04:05Z")
	}

	// The path it has, and the one it will have.
	curPath, _ := postpath.FromSource(postPath)
	if fmPath := strings.TrimSpace(existingFM["path"]); fmPath != "" {
		curPath = fmPath
	}
	targetPath := curPath
	if newPath != nil {
		if targetPath, err = postpath.Normalize(*newPath); err != nil {
			return nil, err
		}
	}
	targetKey := postPath
	switch {
	case targetPath == curPath:
	case targetPath != "":
		targetKey = postpath.SourceKey(targetPath)
	default:
		// Back to the system default: a date folder, by the day it was first published.
		dateDir := strings.ReplaceAll(originalPublished, "-", "")
		if len(dateDir) >= 8 {
			dateDir = dateDir[:8]
		}
		name := strings.TrimSuffix(path.Base(postPath), ".md")
		targetKey = postKey(dateDir, ensureUniqueFilename(site, dateDir, name))
	}
	if targetKey != postPath {
		if err := pathFree(site, targetKey, postPath); err != nil {
			return nil, fmt.Errorf("%s: %w", targetPath, err)
		}
	}

	// Get the old hash (without sha256: prefix) for version history
	oldCurrentVersion := existingFM["current-version"]
	oldHash := strings.TrimPrefix(oldCurrentVersion, "sha256:")

	// Get old content without frontmatter for diff computation
	oldContentWithoutFrontmatter := StripFrontmatter(string(existingContent))

	// Get existing version history
	versionHistory := ExtractVersionHistory(string(existingContent))

	// Extract title from new content
	title := ExtractTitle(markdown)

	// Canonicalize the raw markdown for consistent hashing
	canonicalBody := CanonicalizeContent(markdown)

	// Compute hash of canonicalized body (validator strips leading newlines)
	hash := HashContent([]byte(canonicalBody))

	// Get update timestamp
	updateTimestamp := time.Now().UTC().Format("2006-01-02T15:04:05Z")

	// Build version history string
	versionHistory = append(versionHistory, fmt.Sprintf("sha256:%s (%s)", hash, updateTimestamp))
	var versionHistoryYAML string
	for _, v := range versionHistory {
		versionHistoryYAML += fmt.Sprintf("\n  - %s", v)
	}

	// Re-materialise the licence. Republishing with new terms creates a NEW
	// version carrying those terms; copies already made keep the old ones,
	// provably. Terms are not retroactive, and that is honest rather than a
	// limitation — the old signature still verifies over the old terms.
	_, baseURLForLicense := resolveDiscoveryConfig(cfgForGen)
	authoredProfile := ""
	if cfgForGen != nil {
		authoredProfile = cfgForGen.LicenseProfile
	}
	licenseYAML, _, err := licenseFrontmatter(site, authoredProfile, baseURLForLicense)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve licence terms: %w", err)
	}
	// ⛔ The marker rides in the same spliced block as the licence, so it lands
	// in the unsigned frontmatter (the signing base) and the final file alike.
	markerYAML, err := marker.FrontmatterYAML()
	if err != nil {
		return nil, err
	}
	// ⛔ The path rides in the same spliced block: signed, one string in both.
	licenseYAML += markerYAML + postpath.Line(targetPath)

	// Build content to sign (frontmatter without signature + content)
	unsignedFrontmatter := fmt.Sprintf(`---
title: %s
published: %s
updated: %s
generator: %s
current-version: sha256:%s
version-history:%s%s
---`,
		escapeYAMLString(title),
		originalPublished,
		updateTimestamp,
		gen,
		hash,
		versionHistoryYAML,
		licenseYAML,
	)

	// Build full unsigned content, then canonicalize the whole thing for signing
	// This matches the bash CLI which canonicalizes the full file before signing
	fullUnsignedContent := unsignedFrontmatter + "\n\n" + canonicalBody
	canonicalizedForSigning := CanonicalizeContent(fullUnsignedContent)

	// Sign the canonicalized content
	signature, err := signing.SignContent([]byte(canonicalizedForSigning), privateKey)
	if err != nil {
		return nil, fmt.Errorf("failed to sign content: %w", err)
	}

	// Extract just the base64 part of the signature for frontmatter
	sigBase64 := extractSignatureBase64(signature)

	// Build final frontmatter with signature
	finalFrontmatter := fmt.Sprintf(`---
title: %s
published: %s
updated: %s
generator: %s
current-version: sha256:%s
version-history:%s%s
signature: %s
---`,
		escapeYAMLString(title),
		originalPublished,
		updateTimestamp,
		gen,
		hash,
		versionHistoryYAML,
		licenseYAML,
		sigBase64,
	)

	// Build final content
	finalContent := finalFrontmatter + "\n\n" + canonicalBody

	// Write updated post file (at its new key, when it moved)
	if err := site.Store().Put(context.Background(), targetKey, []byte(finalContent)); err != nil {
		return nil, fmt.Errorf("failed to write post file: %w", err)
	}
	moved := targetKey != postPath
	if moved {
		// Its history moves with it; the old source goes (the old address
		// redirects to the new one, from the index entry's earlier paths).
		if err := version.MoveHistory(site, version.VersionsKey(postPath, ".versions"), version.VersionsKey(targetKey, ".versions"), targetKey); err != nil {
			fmt.Printf("[warning] Failed to move version history: %v\n", err)
		}
		if err := site.Store().Delete(context.Background(), postPath, storage.IgnoreMissing()); err != nil {
			return nil, fmt.Errorf("failed to remove the post's old source: %w", err)
		}
		// Its old page goes too: the render writes the new one, and the old
		// address answers a redirect, never a stale copy.
		if page := postpath.PageFileFor(postPath); page != "" {
			if err := site.Store().Delete(context.Background(), page, storage.IgnoreMissing()); err != nil {
				fmt.Printf("[warning] Failed to remove the post's old page: %v\n", err)
			}
		}
	}

	// Append to the version history side-car (pass content WITHOUT frontmatter
	// for diff computation).
	movedFrom := ""
	if moved {
		movedFrom = postPath
	}
	if err := version.AppendHistoryAt(site, version.VersionsKey(targetKey, ".versions"), targetKey, oldHash, hash, updateTimestamp, oldContentWithoutFrontmatter, canonicalBody, targetPath, movedFrom); err != nil {
		fmt.Printf("[warning] Failed to update version history: %v\n", err)
	}

	// Update index entry
	if err := UpdateIndexEntryMoved(site, postPath, targetKey, title, "sha256:"+hash); err != nil {
		fmt.Printf("[warning] Failed to update index: %v\n", err)
	}

	// Update manifest
	if err := UpdateManifest(site); err != nil {
		fmt.Printf("[warning] Failed to update manifest: %v\n", err)
	}

	result := &PublishResult{
		Success:   true,
		Path:      targetKey,
		Title:     title,
		Version:   "sha256:" + hash,
		Signature: signature,
		PostPath:  targetPath,
	}
	if moved {
		result.PreviousPath = postPath
	}

	// Register with discovery service (non-fatal)
	var cfg *Config
	if len(dsCfg) > 0 {
		cfg = dsCfg[0]
	}
	// The registration request carries the same marker the post's frontmatter
	// does: the agent's act reaches the discovery service marked (delegation §7).
	if err := registerPost(site, result, privateKey, cfg, marker); err != nil {
		fmt.Printf("[!] Discovery registration skipped: %v\n", err)
		fmt.Println("[i] If your site is newly deployed, run: polis register")
	}

	return result, nil
}

// UpdateIndexEntry updates an existing entry in the index.
//
// It holds the index's key lock for the whole read-modify-write, the same lock
// pkg/metadata takes to append or rewrite the index, so a publish landing in
// between is not lost.
//
// ⚠️ The write is IN PLACE (Store.Put), deliberately not atomicfile.Write. A
// temp-and-rename creates a new file, so the umask applies to it: under umask
// 077 the public index came back 0600 after every republish, where an
// overwrite keeps the file's existing 0644. The refactor differential caught
// it; a web server running as another user would have stopped serving it.
func UpdateIndexEntry(site storage.Site, postPath, newTitle, newVersion string) error {
	return UpdateIndexEntryMoved(site, postPath, postPath, newTitle, newVersion)
}

// UpdateIndexEntryMoved is UpdateIndexEntry for a post that may have moved
// from postPath to newPath: the entry takes the new path and lists the old one
// among its earlier paths.
func UpdateIndexEntryMoved(site storage.Site, postPath, newPath, newTitle, newVersion string) error {
	indexKey := metadata.BundleContentDir + "/" + metadata.PublicIndexFilename
	return storage.WithKeyLock(site.Store(), indexKey, func() error {
		return updateIndexEntryLocked(site, indexKey, postPath, newPath, newTitle, newVersion)
	})
}

func updateIndexEntryLocked(site storage.Site, indexKey, postPath, newPath, newTitle, newVersion string) error {
	ctx := context.Background()
	data, err := site.Store().Get(ctx, indexKey)
	if err != nil {
		return err
	}

	var newLines []string
	lines := strings.Split(string(data), "\n")
	found := false

	// ⛔ Every line but the matched one is written back AS ITS ORIGINAL BYTES,
	// parsed or not: the index is unsigned, and what this build does not
	// understand is not its to rewrite. The matched line keeps its unmodelled
	// members through metadata.IndexEntry.Extra.
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}

		// ⚠️ Decoded as metadata.IndexEntry, NOT PostMeta. PostMeta models
		// only type/path/title/published/current_version, so re-marshalling a
		// matched line through it silently dropped the entry's `license` and
		// (for a comment) its `in_reply_to` — republishing a work quietly
		// erased the terms the index published for it. A line is only ever
		// re-marshalled through a struct that models every field it can carry.
		var entry metadata.IndexEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			newLines = append(newLines, raw)
			continue
		}

		if entry.Path == postPath {
			if newPath != postPath {
				entry.Previous = appendOnce(entry.Previous, postPath)
				entry.Path = newPath
			}
			entry.Title = newTitle
			entry.CurrentVersion = newVersion
			// Refresh the terms from the SIGNED FILE, which republish has just
			// rewritten. The index's licence block is a projection of the
			// work's frontmatter, so it follows the bytes rather than lagging
			// them.
			if raw, rErr := site.Store().Get(ctx, entry.Path); rErr == nil {
				entry.License = license.ParseBlock(string(raw))
			}
			updated, _ := json.Marshal(entry)
			newLines = append(newLines, string(updated))
			found = true
		} else {
			newLines = append(newLines, raw)
		}
	}

	if !found {
		return fmt.Errorf("post not found in index: %s", postPath)
	}

	return site.Store().Put(ctx, indexKey, []byte(strings.Join(newLines, "\n")+"\n"))
}

func appendOnce(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}
