package sitecheck

import (
	"encoding/json"
	"net/url"
	"path"
	"sort"
	"strings"

	"github.com/vdibart/polis-cli/cli-go/pkg/remote"
)

// SourceFor returns the signed source a page was rendered from, and a sentence
// saying so, or the address unchanged and "" when it already names a source
// (or names nothing this can resolve).
//
// People share a post's PAGE (https://alice.example/posts/20260317/hello.html),
// but what is signed is its SOURCE (…/content/pub.polis.core/post/20260317/hello.md).
// The way from one to the other is the site's own, by pointer, never assumed:
// .well-known/polis names each bundle's manifest, the manifest names each
// type's dir (where its sources live) and mount (where its pages are served),
// and the page's path under a mount is the source's path under the dir.
func (rr *Remote) SourceFor(pageURL string) (string, string) {
	u, err := url.Parse(pageURL)
	if err != nil || u.Host == "" {
		return pageURL, ""
	}
	if ext := path.Ext(u.Path); ext != ".html" && ext != "" {
		return pageURL, "" // a .md or .json is already a source
	}
	base := strings.TrimRight(remote.ExtractBaseURL(pageURL), "/")
	wkBody, err := rr.client.FetchContent(base + "/.well-known/polis")
	if err != nil {
		return pageURL, ""
	}
	var wk struct {
		Bundles map[string]struct {
			Path string `json:"path"`
		} `json:"bundles"`
	}
	if json.Unmarshal([]byte(wkBody), &wk) != nil {
		return pageURL, ""
	}
	names := make([]string, 0, len(wk.Bundles))
	for n := range wk.Bundles {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		manifest := strings.TrimPrefix(wk.Bundles[n].Path, "/")
		if manifest == "" || strings.Contains(manifest, "://") || strings.Contains(manifest, "..") {
			continue
		}
		body, err := rr.client.FetchContent(base + "/" + manifest)
		if err != nil {
			continue
		}
		var b struct {
			Types map[string]struct {
				Dir   string `json:"dir"`
				Mount string `json:"mount"`
			} `json:"types"`
		}
		if json.Unmarshal([]byte(body), &b) != nil {
			continue
		}
		bundleDir := path.Dir(manifest)
		tnames := make([]string, 0, len(b.Types))
		for t := range b.Types {
			tnames = append(tnames, t)
		}
		sort.Strings(tnames)
		for _, t := range tnames {
			ty := b.Types[t]
			mount := "/" + strings.Trim(ty.Mount, "/")
			if ty.Dir == "" || mount == "/" || !strings.HasPrefix(u.Path, mount+"/") {
				continue
			}
			rest := strings.TrimPrefix(u.Path, mount+"/")
			if rest == "" || strings.Contains(rest, "..") {
				continue
			}
			if strings.HasSuffix(rest, ".html") {
				rest = strings.TrimSuffix(rest, ".html") + ".md"
			}
			src := base + "/" + path.Join(bundleDir, ty.Dir, rest)
			return src, "The page " + pageURL + " was checked as the signed source it is rendered from, " + src +
				" (found through the site's own bundle: type " + t + ", served at " + mount + ")."
		}
	}
	return pageURL, ""
}
