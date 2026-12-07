package comment

import (
	"errors"
	"net/url"
	"strings"

	"github.com/vdibart/polis-cli/cli-go/pkg/postpath"
)

// ErrNotASource is an in_reply_to that names no post or comment.
var ErrNotASource = errors.New("in_reply_to must name a post or comment on a polis site")

const commentDir = "content/pub.polis.core/comment/"

// SourceAddress is the signed source a comment replies to, from any address
// it was given (Vincent, 2026-11-30: "a comment should only ever point to the
// signed source"):
//
//   - a post's or comment's signed source stays as it is (.html becomes .md);
//   - a legacy page-derived address (/posts/<date>/<slug>.md or .html, and
//     /comments/…) becomes its source on the same site;
//   - a post's custom page address (/writing/my-post) becomes its source
//     (content/pub.polis.core/post/writing/my-post.md).
//
// ⛔ No new comment may point at a page address: anything that is neither a
// source nor convertible to one is refused. Conversion is mechanical (the
// default bundle layout), so it needs no fetch.
func SourceAddress(addr string) (string, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "", nil
	}
	u, err := url.Parse(addr)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", ErrNotASource
	}
	p := strings.TrimPrefix(u.Path, "/")
	// ⛔ A source is a plain path: no empty or dot segments, no backslash.
	if !postpath.SafeAddress("/"+p) && p != "" {
		return "", ErrNotASource
	}
	base := u.Scheme + "://" + u.Host + "/"
	switch {
	case strings.HasPrefix(p, commentDir):
		return base + strings.TrimSuffix(strings.TrimSuffix(p, ".html"), ".md") + ".md", nil
	case strings.HasPrefix(p, "comments/"):
		stem := strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(p, "comments/"), ".html"), ".md")
		if stem == "" || strings.Contains(stem, "..") {
			return "", ErrNotASource
		}
		return base + commentDir + stem + ".md", nil
	}
	if key, ok := postpath.SourceKeyOf(u.Path); ok {
		return base + key, nil
	}
	return "", ErrNotASource
}
