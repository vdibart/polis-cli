package dispatch

import "testing"

// A republish that moved a post names where it was, so a follower may update
// its link; any other event names none.
func TestARepublishThatMovesAPostNamesWhereItWas(t *testing.T) {
	ev, ok := FromWrite("https://d.example", TypePost, "update", "content/pub.polis.core/post/music/boogie.md", "B", "sha256:1",
		"content/pub.polis.core/post/writing/boogie-woogier.md")
	if !ok {
		t.Fatal("no event")
	}
	o := ev.Object
	if o.URL != "https://d.example/music/boogie" || o.PreviousURL != "https://d.example/writing/boogie-woogier" ||
		o.PreviousSource != "https://d.example/content/pub.polis.core/post/writing/boogie-woogier.md" {
		t.Errorf("object = %+v", o)
	}
	ev, _ = FromWrite("https://d.example", TypePost, "update", "content/pub.polis.core/post/music/boogie.md", "B", "sha256:2",
		"content/pub.polis.core/post/20261129/boogie.md")
	if ev.Object.PreviousURL != "https://d.example/posts/20261129/boogie.html" {
		t.Errorf("from a date folder: %+v", ev.Object)
	}
	ev, _ = FromWrite("https://d.example", TypePost, "create", "content/pub.polis.core/post/music/boogie.md", "B", "sha256:1", "x/y.md")
	if ev.Object.PreviousURL != "" || ev.Object.PreviousSource != "" {
		t.Errorf("a new post moved from nowhere: %+v", ev.Object)
	}
}
