package postpath

import (
	"errors"
	"testing"
)

func TestNormalizeAcceptsAddresses(t *testing.T) {
	for in, want := range map[string]string{
		"/writing/boogie-woogier":  "/writing/boogie-woogier",
		"/writing/boogie-woogier/": "/writing/boogie-woogier",
		" /blog/2026/my_post ":     "/blog/2026/my_post",
		"/notes/v2.1":              "/notes/v2.1",
		"":                         "",
	} {
		got, err := Normalize(in)
		if err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestNormalizeRefuses(t *testing.T) {
	for _, in := range []string{
		"writing/x", "//evil.example/x", "/", "/../x", "/a/../b", "/a/./b", "/a//b",
		"/Writing/x", "/a b", "/a?b", "/a#b", "/a%2fb", `/a\b`,
		"/posts/x", "/comments/x", "/content/x", "/_/x", "/pql/x", "/about", "/.well-known/x", "/.hidden",
		"/v1/x", "/mcp", "/sitemap.xml", "/20261129/x", "/notes",
		"/x.md", "/x.html", "/x.json", "/x.js", "/x.svg",
		"/" + string(make([]byte, 0)) + "-x",
	} {
		if _, err := Normalize(in); !errors.Is(err, ErrInvalid) {
			t.Errorf("Normalize(%q) accepted, want refused", in)
		}
	}
	long := "/"
	for len(long) <= MaxLen {
		long += "abcdefghij/"
	}
	if _, err := Normalize(long + "x"); err == nil {
		t.Error("an over-long path was accepted")
	}
}

func TestSourceKeyAndFromSourceAreInverses(t *testing.T) {
	key := SourceKey("/writing/boogie-woogier")
	if key != "content/pub.polis.core/post/writing/boogie-woogier.md" {
		t.Fatalf("SourceKey = %q", key)
	}
	if p, custom := FromSource(key); !custom || p != "/writing/boogie-woogier" {
		t.Errorf("FromSource(%q) = %q, %v", key, p, custom)
	}
	if p, custom := FromSource("content/pub.polis.core/post/20261129/a-boogie-woogie-chorus.md"); custom || p != "" {
		t.Errorf("a date folder read as custom: %q", p)
	}
	if _, custom := FromSource("content/pub.polis.core/post/test-post.md"); custom {
		t.Error("a legacy undated post read as custom")
	}
	if _, custom := FromSource("content/pub.polis.core/comment/20261129/x.md"); custom {
		t.Error("a comment read as a custom post path")
	}
	if PageFile("/writing/boogie-woogier") != "writing/boogie-woogier.html" {
		t.Error("PageFile")
	}
}

func TestIsPostSource(t *testing.T) {
	for key, want := range map[string]bool{
		"content/pub.polis.core/post/20261129/a-boogie.md":      true,
		"content/pub.polis.core/post/writing/boogie-woogier.md": true,
		"content/pub.polis.core/post/posts/x.md":                false,
		"content/pub.polis.core/post/legacy-post.md":            true,
		"content/pub.polis.core/post/writing/../x.md":           false,
		"content/pub.polis.core/post/20261129/a/b.md":           false,
		"content/pub.polis.core/comment/20261129/x.md":          false,
		".polis/keys/id_ed25519":                                false,
	} {
		if got := IsPostSource(key); got != want {
			t.Errorf("IsPostSource(%q) = %v, want %v", key, got, want)
		}
	}
}

func TestLine(t *testing.T) {
	if Line("") != "" || Line("/writing/x") != "\npath: /writing/x" {
		t.Error("Line")
	}
}

func TestPageAddressAndSourceKeyOfRoundTrip(t *testing.T) {
	custom := "content/pub.polis.core/post/writing/boogie-woogier.md"
	def := "content/pub.polis.core/post/20261129/a-chorus.md"
	if PageAddress(custom) != "/writing/boogie-woogier" || PageAddress(def) != "/posts/20261129/a-chorus.html" {
		t.Errorf("PageAddress = %q, %q", PageAddress(custom), PageAddress(def))
	}
	if PageFileFor(custom) != "writing/boogie-woogier.html" || PageFileFor(def) != "posts/20261129/a-chorus.html" {
		t.Errorf("PageFileFor = %q, %q", PageFileFor(custom), PageFileFor(def))
	}
	for addr, want := range map[string]string{
		"https://a.polis.pub/content/pub.polis.core/post/20261129/a-chorus.md":      def,
		"https://a.polis.pub/posts/20261129/a-chorus.md":                            def, // legacy page-derived
		"https://a.polis.pub/posts/20261129/a-chorus.html":                          def,
		"/posts/20261129/a-chorus.html?x=1#c":                                       def,
		"https://a.polis.pub/writing/boogie-woogier":                                custom,
		"https://a.polis.pub/writing/boogie-woogier.md":                             custom,
		"https://a.polis.pub/content/pub.polis.core/post/writing/boogie-woogier.md": custom,
	} {
		if got, ok := SourceKeyOf(addr); !ok || got != want {
			t.Errorf("SourceKeyOf(%q) = %q, %v; want %q", addr, got, ok, want)
		}
	}
	for _, bad := range []string{"https://a.polis.pub/", "https://a.polis.pub/about", "https://a.polis.pub/_/write", "nonsense", "https://a.polis.pub/posts/../x.md"} {
		if got, ok := SourceKeyOf(bad); ok {
			t.Errorf("SourceKeyOf(%q) = %q, want refused", bad, got)
		}
	}
}

// ⛔ A key that would make an address another host or a way out has none: an
// address is a redirect's target.
func TestAPageAddressIsAlwaysAPathOnTheSite(t *testing.T) {
	for _, k := range []string{
		"content/pub.polis.core/post//evil.com/x.md",
		"content/pub.polis.core/post/\\evil.com/x.md",
		"content/pub.polis.core/post/a/../b.md",
		"content/pub.polis.core/post/./x/y.md",
	} {
		if a := PageAddress(k); a != "" {
			t.Errorf("PageAddress(%q) = %q", k, a)
		}
	}
	if a := PageAddress("content/pub.polis.core/post/20261129/My Post.md"); a != "/posts/20261129/My Post.html" {
		t.Errorf("a legacy name lost its address: %q", a)
	}
	for _, p := range []string{"/tags/x", "/attestations/x", "/actors/x", "/follow/x"} {
		if _, err := Normalize(p); err == nil {
			t.Errorf("%s is one of the bundle's mounts, yet accepted", p)
		}
	}
}
