package metadata

import "testing"

// A comment belongs to its post whichever address form it named: the source,
// a legacy page-derived .md, a custom path's page, or a source the post moved
// away from.
func TestACommentMatchesItsPostByEveryAddress(t *testing.T) {
	current := "content/pub.polis.core/post/writing/boogie-woogier.md"
	previous := []string{"content/pub.polis.core/post/20261129/a-chorus.md"}
	for _, stored := range []string{
		"https://d.polis.pub/content/pub.polis.core/post/writing/boogie-woogier.md",
		"https://d.polis.pub/writing/boogie-woogier",
		"https://d.polis.pub/content/pub.polis.core/post/20261129/a-chorus.md",
		"https://d.polis.pub/posts/20261129/a-chorus.md", // legacy, before the move
	} {
		if !MatchesAnyPostPath(stored, current, previous) {
			t.Errorf("%s did not match its post", stored)
		}
	}
	if MatchesAnyPostPath("https://d.polis.pub/content/pub.polis.core/post/20261129/other.md", current, previous) {
		t.Error("another post's comment matched")
	}
}
