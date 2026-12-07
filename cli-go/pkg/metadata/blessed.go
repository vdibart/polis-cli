// Package metadata provides management for polis public metadata files.
package metadata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vdibart/polis-cli/cli-go/pkg/postpath"
	"io/fs"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/atomicfile"
	"github.com/vdibart/polis-cli/cli-go/pkg/signing"

	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// Version is set at startup by the cmd package.
var Version = "dev"

// GetGenerator returns the generator identifier for metadata files.
func GetGenerator() string {
	return "polis-cli-go/" + Version
}

const (
	// BlessedCommentsFilename is the name of the blessed comments index file.
	BlessedCommentsFilename = "blessed.json"
)

// blessedMu serializes load + modify + save of blessed.json across all
// entry points in this package. Without it, AddBlessedComment,
// RemoveBlessedComment, and SaveBlessedComments callers race on the
// shared on-disk file: each reads the same snapshot, modifies its
// copy, and writes back — last writer wins, dropping the other's
// entries. Same shape as the reply-context cache race.
//
// All public mutators (Add, Remove, Save) take this lock. Internal
// helpers that already hold it use the saveLocked variant to avoid
// re-entrancy.
var blessedMu sync.Mutex

// BlessedComments represents the blessed-comments.json file structure.
// This file is the public index of comments that the site owner has blessed,
// grouped by the post they're replying to.
//
// SIGNET epic 14 — the blessing list is signed. It is AUTHORED by the user (the
// blesser decides; the DS learns afterward), so it is a source, not a projection
// of DS state, and signing it is exactly right under Law 1. See epic 14, D1/D2.
//
// ⚠️ `Version` is NOT a version. It holds the GENERATOR string
// ("polis-cli-go/0.67.0") — the same misnomer as following.json's field, kept
// for the same reason: the field is published and several packages read this
// file, so renaming it breaks old readers for no functional gain.
//
// It is re-stamped by stampBlessedGenerator on every write, BEFORE signing.
// Until this epic it was written only when the file was CREATED, so a
// long-lived file's generator was frozen at whichever CLI first blessed
// anything — the same defect epic 02 found in following.json.
type BlessedComments struct {
	Version  string         `json:"version"`
	Comments []PostComments `json:"comments"`

	// Signature is an SSH signature (ssh-keygen -Y compatible) over
	// canonicalBlessedJSON(bc) — the {version, comments} pair, with Signature
	// itself excluded. Empty means UNSIGNED, which is a FACT, not a defect:
	// files written before epic 14, or by a path with no key, legitimately
	// have none. Never treat absence as invalid (Signet Law 2).
	Signature string `json:"signature,omitempty"`

	// unrecognised are the JSON members of the parsed document that this build
	// does not declare — captured by ParseBlessed, consulted by VerifyBlessed
	// (SIGNET epic 47, tolerant verifiers).
	//
	// ⚠️ Nil for a list this process built in memory, and that is correct
	// rather than a gap: there were no foreign bytes to meet.
	//
	// ⛔ It is NOT written back out. Round-tripping an unknown member would mean
	// this build re-signing a claim it cannot read — saveBlessedLocked rebuilds
	// the file from the declared struct, which is exactly why the epic-11 marker
	// fields had to be DECLARED here rather than tolerated (epic 46 R6).
	unrecognised []string
}

// UnrecognisedFields returns the JSON members this build does not declare, for
// a list that came from ParseBlessed or a load path. Nil for anything built in
// memory.
//
// A caller that reports a `valid` status MUST also report this when it is
// non-empty: the signature verified over the fields this build knows, and these
// are NOT covered by it (SIGNET epic 47, row 2 of the table).
func (bc *BlessedComments) UnrecognisedFields() []string {
	if bc == nil {
		return nil
	}
	return bc.unrecognised
}

// ParseBlessed reads a blessing list from raw JSON bytes, recording any members
// this build does not declare.
//
// ⭐ EVERY PATH THAT TURNS FOREIGN BYTES INTO A BlessedComments MUST COME
// THROUGH HERE — the local load path, and sitecheck for a file fetched over
// HTTP. A plain json.Unmarshal silently drops the unknown members, and then
// VerifyBlessed cannot tell "this signature is wrong" from "this file was
// written by something newer than me".
func ParseBlessed(raw []byte) (*BlessedComments, error) {
	var bc BlessedComments
	if err := json.Unmarshal(raw, &bc); err != nil {
		return nil, err
	}
	bc.unrecognised = signing.UnrecognisedFields(raw, BlessedComments{})
	return &bc, nil
}

// stampBlessedGenerator records the writer into bc.Version.
//
// ⚠️ CALL THIS BEFORE SignBlessed, NEVER AFTER. `version` is the FIRST field in
// the signing base (see canonicalBlessedJSON), so stamping after signing
// produces a file whose signature covers a different version string than the one
// on disk — it writes cleanly and then fails to verify forever.
func stampBlessedGenerator(bc *BlessedComments, generator string) {
	if generator == "" {
		generator = GetGenerator()
	}
	bc.Version = generator
}

// PostComments groups blessed comments for a single post.
type PostComments struct {
	Post    string           `json:"post"`
	Blessed []BlessedComment `json:"blessed"`
}

// BlessedComment represents a single blessed comment entry.
type BlessedComment struct {
	URL       string `json:"url"`
	Version   string `json:"version"`
	BlessedAt string `json:"blessed_at"`

	// Agent and Grant are the MARKER (Signet epic 11): set only on an entry a
	// user agent added under the user's live grant. Agent is the user's name for
	// it ("rosie"); Grant is the grant record's source URL, never a page.
	//
	// ⛔ BOTH ARE `omitempty`, AND THAT IS WHAT KEEPS EVERY EXISTING SIGNATURE
	// VALID: canonicalBlessedJSON marshals this struct, so an unmarked entry
	// produces exactly the bytes it did before these fields existed.
	//
	// ⛔ DECLARED HERE ON PURPOSE. Every Go writer reloads and rewrites the whole
	// list through this struct, so a writer built without these fields drops
	// every marker and then SIGNS the list with the user's key — turning an
	// agent's blessings into the user's own (epic 46 R6).
	// TestMarkedBlessedListRoundTripsThroughTheGoWriter.
	Agent string `json:"agent,omitempty"`
	Grant string `json:"grant,omitempty"`
}

// LoadBlessedComments reads the blessed-comments.json file from the metadata directory.
// Returns an error if the file doesn't exist.
//
// Reads are not synchronized against concurrent writers — the file is
// updated atomically via rename in saveBlessedCommentsLocked, so a
// reader observes either the pre-write or post-write contents but
// never a partial write. For load+modify+save callers, use
// AddBlessedComment / RemoveBlessedComment to get the right
// serialization; direct LoadBlessedComments is for read-only paths.
func LoadBlessedComments(site storage.Site) (*BlessedComments, error) {
	return loadBlessedCommentsRaw(site)
}

// loadBlessedCommentsRaw is the unsynchronized read path; reused from
// inside the locked Add/Remove flows.
func loadBlessedCommentsRaw(site storage.Site) (*BlessedComments, error) {
	data, err := site.Store().Get(context.Background(), BlessedKey)
	if err != nil {
		return nil, fmt.Errorf("failed to read blessed-comments.json: %w", err)
	}

	bc, err := ParseBlessed(data)
	if err != nil {
		return nil, fmt.Errorf("failed to parse blessed-comments.json: %w", err)
	}

	return bc, nil
}

// BlessedKey is the blessing list relative to the site root.
//
// ⭐ A KEY, so every reader and writer addresses it the same way on any
// backend — and the per-key lock they share names one thing.
const BlessedKey = BundleContentDir + "/comment/" + BlessedCommentsFilename

// RewriteBlessedUnsigned is the ESCAPE HATCH for a user stranded by the refusal
// in saveBlessedLocked: it rewrites blessed.json from the members this build
// declares, WITHOUT a signature, and returns what it dropped.
//
// ⛔ It never signs. A signature must not cover content the signer's software
// could not read, and this write exists precisely because it could not. The
// next ordinary bless or unbless signs the list again — by then the list holds
// nothing this build cannot read.
//
// A list with nothing unrecognised is left untouched, and nil is returned.
func RewriteBlessedUnsigned(site storage.Site) ([]string, error) {
	blessedMu.Lock()
	defer blessedMu.Unlock()
	bc, err := loadBlessedCommentsRaw(site)
	if err != nil {
		return nil, err
	}
	dropped := bc.UnrecognisedFields()
	if len(dropped) == 0 {
		return nil, nil
	}
	stampBlessedGenerator(bc, "")
	bc.Signature = ""
	if err := writeBlessedFile(site, bc); err != nil {
		return nil, err
	}
	return dropped, nil
}

// ResignBlessedAfterRotation re-signs the blessing list with newPrivateKeyPEM,
// but only when it is present, signed, and verifies under oldPublicKey. Every
// other list is left exactly as it was; the outcome says why. See
// signing.ResignOutcome for the rule and the reason for the old-key gate.
//
// ⚠️ Load, verify and save happen under ONE hold of blessedMu. Loading first and
// then calling SaveBlessedCommentsSigned would silently drop a bless that landed
// in between (Rosie or sync).
//
// Entries — agent markers included — pass through the struct unchanged; only
// the generator is restamped, as on every signed write. Re-signing the list is
// not an agent act, so it carries no marker of its own.
func ResignBlessedAfterRotation(site storage.Site, oldPublicKey, newPrivateKeyPEM []byte) (signing.ResignOutcome, error) {
	blessedMu.Lock()
	defer blessedMu.Unlock()
	bc, err := loadBlessedCommentsRaw(site)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return signing.ResignAbsent, nil
		}
		return "", err
	}
	if bc.Signature == "" {
		return signing.ResignUnsigned, nil
	}
	if status, _ := VerifyBlessed(bc, oldPublicKey); status != StatusValid {
		return signing.ResignNotValid, nil
	}
	if err := saveBlessedLocked(site, bc, "", newPrivateKeyPEM); err != nil {
		var refused *signing.RewriteRefusedError
		if errors.As(err, &refused) {
			return signing.ResignRefused, err
		}
		return "", err
	}
	return signing.ResignDone, nil
}

// SaveBlessedComments writes the blessing list UNSIGNED, atomically.
//
// ⚠️ It CLEARS any existing signature rather than carrying it over. A signature
// covers the bytes it was made for; re-writing possibly-changed content under the
// old one produces a file that loads and does not verify — a finding a human has
// to chase. Degrading to "unsigned" is honest and costs nobody anything;
// degrading to "invalid" is a false alarm. Callers holding a key want
// SaveBlessedCommentsSigned.
//
// Takes blessedMu so callers doing their own load+modify+save sequence are
// serialized against AddBlessedComment / RemoveBlessedComment.
func SaveBlessedComments(site storage.Site, bc *BlessedComments) error {
	blessedMu.Lock()
	defer blessedMu.Unlock()
	return saveBlessedCommentsLocked(site, bc)
}

// SaveBlessedCommentsSigned signs the blessing list with privateKeyPEM and
// writes it. An empty key falls through to the unsigned path — the safe
// direction (see SaveBlessedComments).
func SaveBlessedCommentsSigned(site storage.Site, bc *BlessedComments, privateKeyPEM []byte) error {
	blessedMu.Lock()
	defer blessedMu.Unlock()
	return saveBlessedLocked(site, bc, "", privateKeyPEM)
}

// saveBlessedCommentsLocked is the unsigned write path. Caller must hold
// blessedMu.
func saveBlessedCommentsLocked(site storage.Site, bc *BlessedComments) error {
	return saveBlessedLocked(site, bc, "", nil)
}

// saveBlessedLocked is THE single write point for blessed.json. Every path that
// puts bytes on disk goes through here, which is what makes "every write signs,
// and an unsigned write clears a stale signature" a property of the file rather
// than a habit of its callers. Caller must hold blessedMu.
//
// A nil/empty key writes UNSIGNED and clears the signature field. That is
// deliberate and is the safe direction — see SaveBlessedComments.
//
// ⛔ IT REFUSES to rewrite a file carrying members this build does not declare
// (signing.GuardRewriteAt, which reads what is stored), signed or not: either write would drop them. The one
// way past is RewriteBlessedUnsigned, which the user asks for by name.
func saveBlessedLocked(site storage.Site, bc *BlessedComments, generator string, privateKeyPEM []byte) error {
	if err := signing.GuardRewriteAt(BlessedCommentsFilename, site, BlessedKey, BlessedComments{}); err != nil {
		return err
	}
	// BEFORE signing, so the signature covers the version string that lands on
	// disk. See stampBlessedGenerator.
	stampBlessedGenerator(bc, generator)

	if len(privateKeyPEM) == 0 {
		bc.Signature = ""
		return writeBlessedFile(site, bc)
	}
	if err := SignBlessed(bc, privateKeyPEM); err != nil {
		return err
	}
	return writeBlessedFile(site, bc)
}

// writeBlessedFile marshals and atomically writes the blessing list as-is,
// signature field included if set.
func writeBlessedFile(site storage.Site, bc *BlessedComments) error {
	data, err := json.MarshalIndent(bc, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal blessed comments: %w", err)
	}
	// ⛔ ATOMIC: this is the file Rosie's cache reads, where a truncated write
	// is worse than no write. atomicfile.Write keeps temp-and-rename on a
	// filesystem (its shared temp name is safe under blessedMu, which the
	// caller holds) and is a single all-or-nothing Put on a store without one.
	if err := atomicfile.Write(context.Background(), site, BlessedKey, data, 0o644); err != nil {
		return fmt.Errorf("failed to write blessed comments: %w", err)
	}
	return nil
}

// AddBlessedComment adds a comment to the blessing list, writing it UNSIGNED.
// Creates the post entry if it doesn't exist.
//
// Holds blessedMu for the full load+modify+save cycle to prevent
// concurrent callers from losing each other's entries.
//
// ⚠️ Callers holding the site's private key want AddBlessedCommentSigned. This
// one clears any existing signature — see SaveBlessedComments for why that is
// the safe direction rather than an omission.
func AddBlessedComment(site storage.Site, postPath string, comment BlessedComment, generator ...string) error {
	gen := ""
	if len(generator) > 0 {
		gen = generator[0]
	}
	return addBlessedComment(site, postPath, comment, gen, nil)
}

// AddBlessedCommentSigned adds a comment to the blessing list and signs the
// result with the site's identity key. This is the path a user-initiated
// blessing takes, which is why epic 14 needs no migration: anything the author
// touches after this ships is signed BECAUSE THE AUTHOR ACTED.
func AddBlessedCommentSigned(site storage.Site, postPath string, comment BlessedComment, privateKeyPEM []byte) error {
	return addBlessedComment(site, postPath, comment, "", privateKeyPEM)
}

func addBlessedComment(site storage.Site, postPath string, comment BlessedComment, generator string, privateKeyPEM []byte) error {
	blessedMu.Lock()
	defer blessedMu.Unlock()

	gen := GetGenerator()
	if generator != "" {
		gen = generator
	}
	// Load current state. loadBlessedCommentsRaw bypasses the mutex
	// since we already hold it.
	bc, err := loadBlessedCommentsRaw(site)
	if err != nil {
		// If file doesn't exist, create new structure
		if errors.Is(err, os.ErrNotExist) {
			bc = &BlessedComments{
				Version:  gen,
				Comments: []PostComments{},
			}
		} else {
			return err
		}
	}

	// Set blessed_at if not provided
	if comment.BlessedAt == "" {
		comment.BlessedAt = time.Now().UTC().Format("2006-01-02T15:04:05Z")
	}

	// Find or create post entry
	found := false
	for i, pc := range bc.Comments {
		if pc.Post == postPath {
			// Check if comment already exists (by URL or version)
			for _, existing := range pc.Blessed {
				if existing.URL == comment.URL || (comment.Version != "" && existing.Version == comment.Version) {
					// Already blessed, nothing to do
					return nil
				}
			}
			// Add to existing post entry
			bc.Comments[i].Blessed = append(bc.Comments[i].Blessed, comment)
			found = true
			break
		}
	}

	if !found {
		// Create new post entry
		bc.Comments = append(bc.Comments, PostComments{
			Post:    postPath,
			Blessed: []BlessedComment{comment},
		})
	}

	return saveBlessedLocked(site, bc, gen, privateKeyPEM)
}

// RemoveBlessedComment removes a comment from the blessing list, writing the
// result UNSIGNED. Matches by URL.
//
// Holds blessedMu for the full load+modify+save cycle.
//
// ⚠️ Callers holding the site's private key want RemoveBlessedCommentSigned.
func RemoveBlessedComment(site storage.Site, commentURL string) error {
	return removeBlessedComment(site, commentURL, nil)
}

// RemoveBlessedCommentSigned removes a comment from the blessing list and signs
// the result. An unbless is as much an authored act as a bless.
func RemoveBlessedCommentSigned(site storage.Site, commentURL string, privateKeyPEM []byte) error {
	return removeBlessedComment(site, commentURL, privateKeyPEM)
}

func removeBlessedComment(site storage.Site, commentURL string, privateKeyPEM []byte) error {
	blessedMu.Lock()
	defer blessedMu.Unlock()

	bc, err := loadBlessedCommentsRaw(site)
	if errors.Is(err, fs.ErrNotExist) {
		// No blessed list at all: the comment is not blessed, nothing to do.
		return nil
	}
	if err != nil {
		return err
	}

	// Find and remove the comment
	for i, pc := range bc.Comments {
		for j, c := range pc.Blessed {
			if c.URL == commentURL {
				// Remove this comment
				bc.Comments[i].Blessed = append(pc.Blessed[:j], pc.Blessed[j+1:]...)

				// If post has no more blessed comments, remove the post entry
				if len(bc.Comments[i].Blessed) == 0 {
					bc.Comments = append(bc.Comments[:i], bc.Comments[i+1:]...)
				}

				return saveBlessedLocked(site, bc, "", privateKeyPEM)
			}
		}
	}

	// Comment not found, nothing to do
	return nil
}

// GetBlessedCommentsForPost returns all blessed comments for a specific post.
// Uses flexible path matching: tries exact match, .md/.html swap, and URL-to-path extraction.
func GetBlessedCommentsForPost(site storage.Site, postPath string) ([]BlessedComment, error) {
	bc, err := LoadBlessedComments(site)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []BlessedComment{}, nil
		}
		return nil, err
	}

	return BlessedCommentsFor(bc, postPath, previousPathsOf(site, postPath)), nil
}

// BlessedCommentsFor is GetBlessedCommentsForPost over a blessing list the
// caller already holds, for a post whose earlier sources (its index entry's
// Previous) the caller already knows. The matching is the same.
//
// ⭐ This is what a whole-site render uses: it reads the list and the index
// once and asks per post. GetBlessedCommentsForPost reads both files on every
// call, which is fine for one post and quadratic across a site of thousands.
func BlessedCommentsFor(bc *BlessedComments, postPath string, previous []string) []BlessedComment {
	if bc == nil {
		return []BlessedComment{}
	}
	for _, pc := range bc.Comments {
		if MatchesAnyPostPath(pc.Post, postPath, previous) {
			return pc.Blessed
		}
	}
	return []BlessedComment{}
}

// MatchesPostPath checks if two post paths refer to the same post.
// Handles exact match, .md/.html extension swaps, full URL vs relative path,
// and source content path (singular /post/) vs mount path (plural /posts/).
func MatchesPostPath(stored, query string) bool {
	if stored == query {
		return true
	}
	// ⭐ Both name the same signed source, whichever address form each is in
	// (the source, a legacy page-derived .md under /posts, a custom path's page).
	if ks, ok := postpath.SourceKeyOf(stored); ok {
		if kq, ok := postpath.SourceKeyOf(query); ok && ks == kq {
			return true
		}
	}

	// Try .md <-> .html swap
	storedBase := strings.TrimSuffix(strings.TrimSuffix(stored, ".md"), ".html")
	queryBase := strings.TrimSuffix(strings.TrimSuffix(query, ".md"), ".html")
	if storedBase == queryBase {
		return true
	}

	// Try extracting relative path from full URL or source content path
	// e.g., "https://alice.polis.pub/posts/20260101/hello.md" matches "posts/20260101/hello.md"
	// e.g., "content/pub.polis.core/post/20260101/hello.md" matches "posts/20260101/hello.md"
	extractPath := func(s string) string {
		if idx := strings.Index(s, "/posts/"); idx >= 0 {
			return s[idx+1:] // "posts/20260101/hello.md"
		}
		// Also match source content path: .../post/YYYYMMDD/slug.md → posts/YYYYMMDD/slug.md
		if idx := strings.Index(s, "/post/"); idx >= 0 {
			return "posts/" + s[idx+len("/post/"):]
		}
		return s
	}
	storedRel := extractPath(stored)
	queryRel := extractPath(query)
	if storedRel == queryRel {
		return true
	}

	// Compare without extensions after extraction
	storedRelBase := strings.TrimSuffix(strings.TrimSuffix(storedRel, ".md"), ".html")
	queryRelBase := strings.TrimSuffix(strings.TrimSuffix(queryRel, ".md"), ".html")
	return storedRelBase == queryRelBase
}

// MatchesAnyPostPath is MatchesPostPath against a post's current source and
// every source it moved from: a comment made against an earlier address
// belongs to the post.
func MatchesAnyPostPath(stored, current string, previous []string) bool {
	if MatchesPostPath(stored, current) {
		return true
	}
	for _, p := range previous {
		if MatchesPostPath(stored, p) {
			return true
		}
	}
	return false
}

// previousPathsOf is a post's earlier source paths, from the site's index.
func previousPathsOf(site storage.Site, postPath string) []string {
	entries, err := LoadPublicIndex(site)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		if e.Path == postPath {
			return e.Previous
		}
	}
	return nil
}
