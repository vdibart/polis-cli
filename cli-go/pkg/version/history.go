// Package version provides version history parsing and reconstruction.
package version

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// VersionEntry represents a version in the history file.
type VersionEntry struct {
	Hash      string
	Timestamp string
	Parent    string
	// Path is the post's custom path at this version ("" for the system
	// default): a post that moves keeps every address it has had.
	Path string
	// MovedFrom is the source this version moved the post from ("" when it
	// did not move): the durable record a rebuilt index reads its earlier
	// paths from.
	MovedFrom   string
	FullContent string // Only for base version
	Diff        string // Only for non-base versions
}

// HistoryFile represents a parsed .versions file.
type HistoryFile struct {
	FormatVersion string
	CanonicalFile string
	CurrentHash   string
	Versions      []VersionEntry
}

// GetVersionsFilePath returns the path to the versions file for a given canonical file.
func GetVersionsFilePath(canonicalFile, versionsDir string) string {
	dir := filepath.Dir(canonicalFile)
	filename := filepath.Base(canonicalFile)
	return filepath.Join(dir, versionsDir, filename)
}

// ParseHistoryFile parses a versions file.
func ParseHistoryFile(path string) (*HistoryFile, error) {
	// NOT the storage interface: this STREAMS a versions file line by line, and a
	// version history grows without bound.
	file, err := os.Open(path) //nolint:gosec // G304: a versions file under the site, named by its post
	if err != nil {
		return nil, fmt.Errorf("failed to open versions file: %w", err)
	}
	defer file.Close()

	h := &HistoryFile{}
	var currentVersion *VersionEntry
	var inDiff, inFullContent bool
	var contentLines []string

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()

		// Parse header lines
		if strings.HasPrefix(line, "# VERSION_FILE_FORMAT=") {
			h.FormatVersion = strings.TrimPrefix(line, "# VERSION_FILE_FORMAT=")
			continue
		}
		if strings.HasPrefix(line, "# CANONICAL_FILE=") {
			h.CanonicalFile = strings.TrimPrefix(line, "# CANONICAL_FILE=")
			continue
		}
		if strings.HasPrefix(line, "# CURRENT_HASH=") {
			h.CurrentHash = strings.TrimPrefix(line, "# CURRENT_HASH=")
			continue
		}

		// Parse version headers
		if strings.HasPrefix(line, "[VERSION ") && strings.HasSuffix(line, "]") {
			// Save previous version if any
			if currentVersion != nil {
				if inDiff {
					currentVersion.Diff = strings.Join(contentLines, "\n")
				} else if inFullContent {
					currentVersion.FullContent = strings.Join(contentLines, "\n")
				}
				h.Versions = append(h.Versions, *currentVersion)
			}

			hash := strings.TrimSuffix(strings.TrimPrefix(line, "[VERSION "), "]")
			currentVersion = &VersionEntry{Hash: hash}
			inDiff = false
			inFullContent = false
			contentLines = nil
			continue
		}

		if currentVersion != nil {
			if strings.HasPrefix(line, "TIMESTAMP=") {
				currentVersion.Timestamp = strings.TrimPrefix(line, "TIMESTAMP=")
				continue
			}
			if strings.HasPrefix(line, "PATH=") && !inDiff && !inFullContent {
				currentVersion.Path = strings.TrimPrefix(line, "PATH=")
				continue
			}
			if strings.HasPrefix(line, "MOVED_FROM=") && !inDiff && !inFullContent {
				currentVersion.MovedFrom = strings.TrimPrefix(line, "MOVED_FROM=")
				continue
			}
			if strings.HasPrefix(line, "PARENT=") {
				currentVersion.Parent = strings.TrimPrefix(line, "PARENT=")
				continue
			}
			if line == "DIFF_START" {
				inDiff = true
				contentLines = nil
				continue
			}
			if line == "DIFF_END" {
				currentVersion.Diff = strings.Join(contentLines, "\n")
				inDiff = false
				continue
			}
			if line == "FULL_CONTENT_START" {
				inFullContent = true
				contentLines = nil
				continue
			}
			if line == "FULL_CONTENT_END" {
				currentVersion.FullContent = strings.Join(contentLines, "\n")
				inFullContent = false
				continue
			}
			if inDiff || inFullContent {
				contentLines = append(contentLines, line)
			}
		}
	}

	// Save last version
	if currentVersion != nil {
		if inDiff {
			currentVersion.Diff = strings.Join(contentLines, "\n")
		} else if inFullContent {
			currentVersion.FullContent = strings.Join(contentLines, "\n")
		}
		h.Versions = append(h.Versions, *currentVersion)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("failed to read versions file: %w", err)
	}

	return h, nil
}

// GetVersion retrieves a specific version entry by hash.
func (h *HistoryFile) GetVersion(hash string) *VersionEntry {
	for i := range h.Versions {
		if h.Versions[i].Hash == hash {
			return &h.Versions[i]
		}
	}
	return nil
}

// ReconstructVersion reconstructs the content of a specific version.
func ReconstructVersion(canonicalFile, targetHash, versionsDir string) (string, error) {
	versionsPath := GetVersionsFilePath(canonicalFile, versionsDir)

	history, err := ParseHistoryFile(versionsPath)
	if err != nil {
		return "", err
	}

	version := history.GetVersion(targetHash)
	if version == nil {
		return "", fmt.Errorf("version %s not found in history", targetHash)
	}

	// If it's the base version, return full content
	if version.Parent == "none" && version.FullContent != "" {
		return version.FullContent, nil
	}

	// Try backward reconstruction from current canonical file
	content, err := reconstructBackward(canonicalFile, targetHash, history)
	if err == nil {
		return content, nil
	}

	// Fallback to forward reconstruction from base
	return reconstructForward(targetHash, history)
}

// reconstructBackward reconstructs by applying reverse patches from current.
func reconstructBackward(canonicalFile, targetHash string, history *HistoryFile) (string, error) {
	// Read current canonical file content (without frontmatter)
	data, err := storage.ReadAtPath(canonicalFile)
	if err != nil {
		return "", err
	}

	content := extractBodyContent(string(data))
	content = canonicalizeContent(content)

	// Walk backward through versions
	currentHash := history.CurrentHash
	for currentHash != targetHash {
		version := history.GetVersion(currentHash)
		if version == nil {
			return "", fmt.Errorf("version %s not found", currentHash)
		}

		if version.Parent == "none" {
			return "", fmt.Errorf("reached base without finding target")
		}

		// Apply reverse patch
		content, err = applyReversePatch(content, version.Diff)
		if err != nil {
			return "", err
		}

		currentHash = version.Parent
	}

	return content, nil
}

// reconstructForward reconstructs from the base version forward.
func reconstructForward(targetHash string, history *HistoryFile) (string, error) {
	// Find base version
	var baseVersion *VersionEntry
	for i := range history.Versions {
		if history.Versions[i].Parent == "none" {
			baseVersion = &history.Versions[i]
			break
		}
	}

	if baseVersion == nil {
		return "", fmt.Errorf("no base version found")
	}

	if baseVersion.Hash == targetHash {
		return baseVersion.FullContent, nil
	}

	// Build path from base to target
	path := buildVersionPath(baseVersion.Hash, targetHash, history)
	if path == nil {
		return "", fmt.Errorf("no path from base to target")
	}

	content := baseVersion.FullContent
	for i := 1; i < len(path); i++ {
		version := history.GetVersion(path[i])
		if version == nil {
			return "", fmt.Errorf("version %s not found", path[i])
		}

		// Apply forward patch
		var err error
		content, err = applyForwardPatch(content, version.Diff)
		if err != nil {
			return "", err
		}
	}

	return content, nil
}

// buildVersionPath builds a path from start to end hash.
func buildVersionPath(start, end string, history *HistoryFile) []string {
	// Build child map
	children := make(map[string][]string)
	for _, v := range history.Versions {
		if v.Parent != "none" {
			children[v.Parent] = append(children[v.Parent], v.Hash)
		}
	}

	// BFS from start to end
	queue := [][]string{{start}}
	visited := make(map[string]bool)

	for len(queue) > 0 {
		path := queue[0]
		queue = queue[1:]

		current := path[len(path)-1]
		if current == end {
			return path
		}

		if visited[current] {
			continue
		}
		visited[current] = true

		for _, child := range children[current] {
			newPath := make([]string, len(path)+1)
			copy(newPath, path)
			newPath[len(path)] = child
			queue = append(queue, newPath)
		}
	}

	return nil
}

// applyReversePatch applies a unified diff in reverse.
func applyReversePatch(content, diff string) (string, error) {
	if diff == "" {
		return content, nil
	}

	// Write content to temp file
	// NOT the storage interface: a temp file outside the site, for diff/patch.
	tempContent, err := os.CreateTemp("", "polis-content-*")
	if err != nil {
		return "", err
	}
	// NOT the storage interface: a TEMP FILE from os.CreateTemp, outside the site.
	defer os.Remove(tempContent.Name())

	if _, err := tempContent.WriteString(content); err != nil {
		_ = tempContent.Close() // the write already failed; that error is the one returned
		return "", err
	}
	if err := tempContent.Close(); err != nil {
		return "", err
	}

	// Write diff to temp file
	tempDiff, err := os.CreateTemp("", "polis-diff-*")
	if err != nil {
		return "", err
	}
	// NOT the storage interface: a TEMP FILE from os.CreateTemp, outside the site.
	defer os.Remove(tempDiff.Name())

	if _, err := tempDiff.WriteString(diff); err != nil {
		_ = tempDiff.Close() // the write already failed; that error is the one returned
		return "", err
	}
	if err := tempDiff.Close(); err != nil {
		return "", err
	}

	// Apply reverse patch
	tempOutput, err := os.CreateTemp("", "polis-output-*")
	if err != nil {
		return "", err
	}
	// NOT the storage interface: a TEMP FILE from os.CreateTemp, outside the site.
	defer os.Remove(tempOutput.Name())
	_ = tempOutput.Close() // empty: patch writes it by name

	cmd := exec.Command("patch", "-R", "-s", "-o", tempOutput.Name(), tempContent.Name(), tempDiff.Name()) //nolint:gosec // G204: diff/patch over temp files this function created; no shell
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("failed to apply reverse patch: %w", err)
	}

	result, err := storage.ReadAtPath(tempOutput.Name())
	if err != nil {
		return "", err
	}

	return string(result), nil
}

// applyForwardPatch applies a unified diff forward.
func applyForwardPatch(content, diff string) (string, error) {
	if diff == "" {
		return content, nil
	}

	// Write content to temp file
	// NOT the storage interface: a temp file outside the site, for diff/patch.
	tempContent, err := os.CreateTemp("", "polis-content-*")
	if err != nil {
		return "", err
	}
	// NOT the storage interface: a TEMP FILE from os.CreateTemp, outside the site.
	defer os.Remove(tempContent.Name())

	if _, err := tempContent.WriteString(content); err != nil {
		_ = tempContent.Close() // the write already failed; that error is the one returned
		return "", err
	}
	if err := tempContent.Close(); err != nil {
		return "", err
	}

	// Write diff to temp file
	tempDiff, err := os.CreateTemp("", "polis-diff-*")
	if err != nil {
		return "", err
	}
	// NOT the storage interface: a TEMP FILE from os.CreateTemp, outside the site.
	defer os.Remove(tempDiff.Name())

	if _, err := tempDiff.WriteString(diff); err != nil {
		_ = tempDiff.Close() // the write already failed; that error is the one returned
		return "", err
	}
	if err := tempDiff.Close(); err != nil {
		return "", err
	}

	// Apply forward patch
	tempOutput, err := os.CreateTemp("", "polis-output-*")
	if err != nil {
		return "", err
	}
	// NOT the storage interface: a TEMP FILE from os.CreateTemp, outside the site.
	defer os.Remove(tempOutput.Name())
	_ = tempOutput.Close() // empty: patch writes it by name

	cmd := exec.Command("patch", "-s", "-o", tempOutput.Name(), tempContent.Name(), tempDiff.Name()) //nolint:gosec // G204: diff/patch over temp files this function created; no shell
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("failed to apply forward patch: %w", err)
	}

	result, err := storage.ReadAtPath(tempOutput.Name())
	if err != nil {
		return "", err
	}

	return string(result), nil
}

// extractBodyContent extracts content without frontmatter.
func extractBodyContent(content string) string {
	lines := strings.Split(content, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return content
	}

	inFrontmatter := true
	dashCount := 1
	var bodyLines []string

	for i := 1; i < len(lines); i++ {
		if inFrontmatter && strings.TrimSpace(lines[i]) == "---" {
			dashCount++
			if dashCount == 2 {
				inFrontmatter = false
				continue
			}
		}
		if !inFrontmatter {
			bodyLines = append(bodyLines, lines[i])
		}
	}

	return strings.Join(bodyLines, "\n")
}

// canonicalizeContent normalizes content for consistent hashing.
func canonicalizeContent(content string) string {
	content = strings.TrimLeft(content, "\n")
	lines := strings.Split(content, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n") + "\n"
}

// VersionsKey returns the key of the versions side-car for a canonical file's
// key: the side-car sits in versionsDir beside the file, under its name.
//
// ⚠️ It is PUBLIC content, like the file it records: a .versions directory
// sits in content, not under .polis, so on a remote instance it lands in the
// public store with the post or comment it belongs to.
func VersionsKey(canonicalKey, versionsDir string) string {
	return path.Join(path.Dir(canonicalKey), versionsDir, path.Base(canonicalKey))
}

// InitializeHistory writes the initial version history side-car at versionsKey,
// recording the base (parent=none) version as full content. canonicalPath is the
// site-relative path stored in the header; body is the content without frontmatter;
// hash is the sha256 hex (no "sha256:" prefix); timestamp is RFC3339.
//
// This is content-type agnostic: posts and comments both call it with the
// side-car's key derived via VersionsKey(canonicalKey, ".versions").
//
// ⭐ The store creates the side-car's directory, at 0755: a .versions
// directory sits in content, not under .polis. On a filesystem the write lands
// in place, as it did when it was addressed by path.
func InitializeHistory(site storage.Site, versionsKey, canonicalPath, body, hash, timestamp string) error {
	return InitializeHistoryAt(site, versionsKey, canonicalPath, body, hash, timestamp, "")
}

// pathLine is a version entry's PATH line, "" for the system default. Readers
// match lines by prefix, so one that does not know PATH= skips it.
func pathLine(p string) string {
	if p == "" {
		return ""
	}
	return "PATH=" + p + "\n"
}

func movedLine(from string) string {
	if from == "" {
		return ""
	}
	return "MOVED_FROM=" + from + "\n"
}

// InitializeHistoryAt is InitializeHistory for a post with a custom path,
// recorded on the base version.
func InitializeHistoryAt(site storage.Site, versionsKey, canonicalPath, body, hash, timestamp, postPath string) error {
	if !site.Valid() {
		return fmt.Errorf("initialize version history: site handle is not usable")
	}
	content := fmt.Sprintf(`# VERSION_FILE_FORMAT=1.0
# CANONICAL_FILE=%s
# CURRENT_HASH=sha256:%s

[VERSION sha256:%s]
TIMESTAMP=%s
PARENT=none
%sFULL_CONTENT_START
%sFULL_CONTENT_END

`, canonicalPath, hash, hash, timestamp, pathLine(postPath), body)

	return site.Store().Put(context.Background(), versionsKey, []byte(content))
}

// AppendHistory appends a new version entry — a unified diff of newBody against
// oldBody — to the side-car at versionsKey and advances the CURRENT_HASH header.
// previousHash and newHash are sha256 hex (no prefix). If the side-car does not
// exist yet, it is created with a header (but no base version); callers that need
// the prior content to be reconstructable should InitializeHistory with the old
// content first (see comment republish lazy-init).
func AppendHistory(site storage.Site, versionsKey, canonicalPath, previousHash, newHash, timestamp, oldBody, newBody string) error {
	return AppendHistoryAt(site, versionsKey, canonicalPath, previousHash, newHash, timestamp, oldBody, newBody, "", "")
}

// AppendHistoryAt is AppendHistory for a post with a custom path, recorded on
// the new version.
// movedFrom is the source the post moved from at this version ("" if none).
func AppendHistoryAt(site storage.Site, versionsKey, canonicalPath, previousHash, newHash, timestamp, oldBody, newBody, postPath, movedFrom string) error {
	if !site.Valid() {
		return fmt.Errorf("append version history: site handle is not usable")
	}
	st := site.Store()
	ctx := context.Background()

	// ⭐ THREE ARMS, deliberately: genuinely absent, could-not-tell, and present.
	// This site made that distinction with os.Stat and errors.Is, and then with
	// PathAbsent; Stat through the store draws the same line, since its absence
	// is ErrNotFound and any other failure is "could not tell".
	_, statErr := st.Stat(ctx, versionsKey)
	switch {
	case errors.Is(statErr, storage.ErrNotFound):
		header := fmt.Sprintf(`# VERSION_FILE_FORMAT=1.0
# CANONICAL_FILE=%s
# CURRENT_HASH=sha256:%s

`, canonicalPath, newHash)
		if err := st.Put(ctx, versionsKey, []byte(header)); err != nil {
			return err
		}
	case statErr != nil:
		return statErr
	default:
		if err := updateCurrentHash(st, versionsKey, newHash); err != nil {
			return err
		}
	}

	diffContent, err := computeUnifiedDiff(oldBody, newBody)
	if err != nil {
		return fmt.Errorf("failed to compute diff: %w", err)
	}

	entry := fmt.Sprintf(`[VERSION sha256:%s]
TIMESTAMP=%s
PARENT=sha256:%s
%sDIFF_START
%sDIFF_END

`, newHash, timestamp, previousHash, pathLine(postPath)+movedLine(movedFrom), diffContent)

	// ⭐ A version entry is appended to the side-car. The comment that stood
	// here argued against read-modify-write because it would turn "the kernel
	// appends" into "last writer wins".
	//
	// ⛔ But this file has the same two-writer shape as the public index:
	// updateCurrentHash below REWRITES IT WHOLE to change the CURRENT_HASH
	// header. So the kernel's append was never atomic against the other
	// writer, and the story was already last-writer-wins. ⭐⭐ Both now take
	// the same per-key lock, which is what actually makes it safe.
	return storage.Append(ctx, st, versionsKey, []byte(entry), storage.WithMode(0644))
}

// updateCurrentHash rewrites the CURRENT_HASH header line in a side-car file.
func updateCurrentHash(st storage.Store, versionsKey, newHash string) error {
	// ⛔ THE SAME LOCK AppendHistory TAKES. This replaces the whole side-car to
	// change one header line, so without it a concurrent append is clobbered —
	// losing a version entry, which is the record that makes an edit auditable.
	return storage.WithKeyLock(st, versionsKey, func() error {
		return updateCurrentHashLocked(st, versionsKey, newHash)
	})
}

func updateCurrentHashLocked(st storage.Store, versionsKey, newHash string) error {
	ctx := context.Background()
	content, err := st.Get(ctx, versionsKey)
	if err != nil {
		return err
	}

	lines := strings.Split(string(content), "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "# CURRENT_HASH=") {
			lines[i] = "# CURRENT_HASH=sha256:" + newHash
			break
		}
	}

	return st.Put(ctx, versionsKey, []byte(strings.Join(lines, "\n")))
}

// computeUnifiedDiff computes a unified diff between old and new content via the
// system `diff -u`. Returns the diff output, or empty string if identical.
func computeUnifiedDiff(oldContent, newContent string) (string, error) {
	// NOT the storage interface: a temp file or directory outside the site.
	tmpDir, err := os.MkdirTemp("", "polis-diff-*")
	if err != nil {
		return "", fmt.Errorf("failed to create temp dir: %w", err)
	}
	// NOT the storage interface: a temp DIRECTORY outside the site.
	defer os.RemoveAll(tmpDir)
	_ = os.Chmod(tmpDir, 0700) //nolint:gosec // G302: a directory: 0700 is owner-only; MkdirTemp already made it 0700; this only restates it

	oldFile, err := os.CreateTemp(tmpDir, "old-*.txt")
	if err != nil {
		return "", fmt.Errorf("failed to create temp file for old content: %w", err)
	}
	defer oldFile.Close()

	newFile, err := os.CreateTemp(tmpDir, "new-*.txt")
	if err != nil {
		return "", fmt.Errorf("failed to create temp file for new content: %w", err)
	}
	defer newFile.Close()

	if _, err := oldFile.WriteString(oldContent); err != nil {
		return "", fmt.Errorf("failed to write old content: %w", err)
	}
	if err := oldFile.Close(); err != nil {
		return "", fmt.Errorf("failed to close old content file: %w", err)
	}

	if _, err := newFile.WriteString(newContent); err != nil {
		return "", fmt.Errorf("failed to write new content: %w", err)
	}
	if err := newFile.Close(); err != nil {
		return "", fmt.Errorf("failed to close new content file: %w", err)
	}

	cmd := exec.Command("diff", "-u", oldFile.Name(), newFile.Name()) //nolint:gosec // G204: diff/patch over temp files this function created; no shell
	output, err := cmd.Output()

	// diff returns exit code 1 when files differ, which is expected.
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			if exitErr.ExitCode() == 1 {
				return string(output), nil
			}
		}
		return "", fmt.Errorf("diff command failed: %w", err)
	}

	return string(output), nil
}

// MoveHistory moves a post's version history with the post (its path
// changed): the side-car is written at its new key, naming its new canonical
// file, and the old side-car removed. Absent history is not an error.
func MoveHistory(site storage.Site, oldVersionsKey, newVersionsKey, newCanonical string) error {
	if !site.Valid() {
		return fmt.Errorf("move version history: site handle is not usable")
	}
	st := site.Store()
	ctx := context.Background()
	data, err := st.Get(ctx, oldVersionsKey)
	if errors.Is(err, storage.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "# CANONICAL_FILE=") {
			lines[i] = "# CANONICAL_FILE=" + newCanonical
			break
		}
	}
	if err := st.Put(ctx, newVersionsKey, []byte(strings.Join(lines, "\n")), storage.WithMode(0644)); err != nil {
		return err
	}
	return st.Delete(ctx, oldVersionsKey, storage.IgnoreMissing())
}

// MovedFrom is every source the post at canonicalKey moved from, oldest
// first, read from its version history: what a rebuilt index lists as its
// earlier paths. Nil when it never moved or has no history.
func MovedFrom(site storage.Site, canonicalKey string) []string {
	data, err := site.Store().Get(context.Background(), VersionsKey(canonicalKey, ".versions"))
	if err != nil {
		return nil
	}
	var out []string
	inBody := false
	for _, line := range strings.Split(string(data), "\n") {
		switch {
		case line == "DIFF_START" || line == "FULL_CONTENT_START":
			inBody = true
		case line == "DIFF_END" || line == "FULL_CONTENT_END":
			inBody = false
		case !inBody && strings.HasPrefix(line, "MOVED_FROM="):
			out = append(out, strings.TrimPrefix(line, "MOVED_FROM="))
		}
	}
	return out
}
