package comment

import (
	"errors"
	"testing"
)

// ⭐ A comment only ever points at a signed source: page-derived addresses are
// converted, and anything else is refused.
func TestACommentRepliesToTheSignedSource(t *testing.T) {
	for in, want := range map[string]string{
		"https://d.polis.pub/content/pub.polis.core/post/20261129/a.md":      "https://d.polis.pub/content/pub.polis.core/post/20261129/a.md",
		"https://d.polis.pub/posts/20261129/a.html":                          "https://d.polis.pub/content/pub.polis.core/post/20261129/a.md",
		"https://d.polis.pub/posts/20261129/a.md":                            "https://d.polis.pub/content/pub.polis.core/post/20261129/a.md",
		"https://d.polis.pub/writing/boogie-woogier":                         "https://d.polis.pub/content/pub.polis.core/post/writing/boogie-woogier.md",
		"https://d.polis.pub/comments/20261129/c.md":                         "https://d.polis.pub/content/pub.polis.core/comment/20261129/c.md",
		"https://d.polis.pub/content/pub.polis.core/comment/20261129/c.html": "https://d.polis.pub/content/pub.polis.core/comment/20261129/c.md",
		"": "",
	} {
		got, err := SourceAddress(in)
		if err != nil || got != want {
			t.Errorf("SourceAddress(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"https://d.polis.pub/", "https://d.polis.pub/about", "ftp://d.polis.pub/posts/1/a.md", "not a url", "https://d.polis.pub/_/write"} {
		if _, err := SourceAddress(bad); !errors.Is(err, ErrNotASource) {
			t.Errorf("SourceAddress(%q) accepted", bad)
		}
	}
}

func TestACommentSourceIsAPlainPath(t *testing.T) {
	for _, bad := range []string{
		"https://x.example/content/pub.polis.core/comment/../../../etc/passwd",
		"https://x.example/content/pub.polis.core/comment//c.md",
	} {
		if _, err := SourceAddress(bad); err == nil {
			t.Errorf("SourceAddress(%q) accepted", bad)
		}
	}
}
