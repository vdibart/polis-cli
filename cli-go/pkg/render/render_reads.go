package render

import (
	"errors"
	"io/fs"

	"github.com/vdibart/polis-cli/cli-go/pkg/metadata"
	"github.com/vdibart/polis-cli/cli-go/pkg/template"
)

// renderReads is what a whole-site render reads ONCE and every page consults:
// the public index and the blessing list.
//
// ⛔ WITHOUT IT A FULL RENDER IS QUADRATIC. Each post's card asks for its
// blessed comments, and asking metadata.GetBlessedCommentsForPost re-reads and
// parses both index.jsonl (for the post's earlier sources) and blessed.json.
// On a site of 3,300 posts that was ~6,600 full index parses and took 44
// minutes of CPU instead of seconds. The v3 per-post page also re-loaded the
// whole index, with every post's excerpt, for its "more from this site" list.
//
// Nothing a render does writes either file, so one read at the start of the
// render answers every page in it.
type renderReads struct {
	entries    []metadata.IndexEntry
	entriesErr error
	previous   map[string][]string // an index path → the sources that post moved from

	blessed    *metadata.BlessedComments // nil: no list
	blessedErr error                     // a failure other than "no list"

	// loadPublicIndex's answer, built on first use.
	indexPosts    []template.PostData
	indexComments []template.CommentData
	indexErr      error
	indexBuilt    bool
}

// rereadPerPage turns the shared reads off, so every page reads both files
// afresh as it did before. Tests only: it is the reference the shared reads
// must render identically to.
var rereadPerPage = false

// beginRender reads the index and the blessing list for one whole-site render
// and returns what ends it. A render already begun is left as it is (a full
// render reached from an incremental one shares its reads).
func (r *PageRenderer) beginRender() (end func()) {
	if r.reads != nil || rereadPerPage {
		return func() {}
	}
	rr := &renderReads{previous: map[string][]string{}}
	rr.entries, rr.entriesErr = metadata.LoadPublicIndex(r.config.Site)
	for _, e := range rr.entries {
		if _, seen := rr.previous[e.Path]; !seen {
			rr.previous[e.Path] = e.Previous
		}
	}
	bc, err := metadata.LoadBlessedComments(r.config.Site)
	switch {
	case err == nil:
		rr.blessed = bc
	case errors.Is(err, fs.ErrNotExist):
	default:
		rr.blessedErr = err
	}
	r.reads = rr
	return func() { r.reads = nil }
}

// publicIndexEntries is the site's index: the render's copy during a
// whole-site render, read afresh otherwise.
func (r *PageRenderer) publicIndexEntries() ([]metadata.IndexEntry, error) {
	if r.reads != nil {
		return r.reads.entries, r.reads.entriesErr
	}
	return metadata.LoadPublicIndex(r.config.Site)
}

// blessingList is the site's blessing list: the render's copy during a
// whole-site render, read afresh otherwise. No list is (nil, nil).
func (r *PageRenderer) blessingList() (*metadata.BlessedComments, error) {
	if r.reads != nil {
		return r.reads.blessed, r.reads.blessedErr
	}
	bc, err := metadata.LoadBlessedComments(r.config.Site)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return bc, err
}

// blessedCommentsOf is metadata.GetBlessedCommentsForPost, answered from the
// render's reads during a whole-site render.
func (r *PageRenderer) blessedCommentsOf(postPath string) ([]metadata.BlessedComment, error) {
	if r.reads == nil {
		return metadata.GetBlessedCommentsForPost(r.config.Site, postPath)
	}
	if r.reads.blessedErr != nil {
		return nil, r.reads.blessedErr
	}
	return metadata.BlessedCommentsFor(r.reads.blessed, postPath, r.reads.previous[postPath]), nil
}
