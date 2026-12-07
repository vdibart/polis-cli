package serve

import (
	"bufio"
	"bytes"
	"encoding/json"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/postpath"
)

// publicIndex is the site's public content index, which names every earlier
// path of a post its author moved.
const publicIndex = "content/pub.polis.core/index.jsonl"

// PostKeyForRequest is the signed source a request for a post names, and
// whether it asked for the source itself rather than the post's page: a page
// is posts/<date>/<slug>(.html) or a post's own address (/writing/my-post(.html));
// a source is content/pub.polis.core/post/….md. "" when it names no post (an
// asset, the front page, anything else).
func PostKeyForRequest(clean string) (key string, source bool) {
	clean = strings.TrimPrefix(path.Clean("/"+clean), "/")
	if strings.Contains(clean, "..") {
		return "", false
	}
	if strings.HasPrefix(clean, "content/") {
		if strings.HasSuffix(clean, ".md") && postpath.IsPostSource(clean) {
			return clean, true
		}
		return "", false
	}
	if ext := path.Ext(clean); ext != "" && ext != ".html" {
		return "", false
	}
	k, ok := postpath.SourceKeyOf("/" + clean)
	if !ok {
		return "", false
	}
	return k, false
}

// MovedTo is the source a post has now when key is an address it moved away
// from, "" otherwise (the post is there, or no post ever was). The index lists
// every earlier path of each post against its current one, so the answer is
// always the current address: one hop, never a chain.
//
// ⭐ Any request for a post-like path that is not there asks this, so the
// index's moves are read once per version of the index (its modification time
// and size), not once per request.
func MovedTo(st Storage, handle, key string) string {
	if _, err := st.StatPublicFile(handle, key); err == nil {
		return ""
	}
	info, err := st.StatPublicFile(handle, publicIndex)
	if err != nil {
		return ""
	}
	movesCache.Lock()
	e, ok := movesCache.m[handle]
	movesCache.Unlock()
	if !ok || !e.mod.Equal(info.ModTime()) || e.size != info.Size() {
		data, err := st.ReadPublicFile(handle, publicIndex)
		if err != nil {
			return ""
		}
		e = movesEntry{mod: info.ModTime(), size: info.Size(), moves: movesIn(data)}
		movesCache.Lock()
		if len(movesCache.m) >= movesCacheMax {
			movesCache.m = map[string]movesEntry{}
		}
		movesCache.m[handle] = e
		movesCache.Unlock()
	}
	if cur := e.moves[key]; cur != "" && cur != key {
		return cur
	}
	return ""
}

type movesEntry struct {
	mod   time.Time
	size  int64
	moves map[string]string // earlier source key -> current source key
}

// movesCacheMax bounds the cache (one entry per site).
const movesCacheMax = 4096

var movesCache = struct {
	sync.Mutex
	m map[string]movesEntry
}{m: map[string]movesEntry{}}

// movesIn reads an index's moves: each post's earlier paths against its
// current one.
func movesIn(data []byte) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		line := sc.Bytes()
		if !bytes.Contains(line, []byte(`"previous"`)) {
			continue
		}
		var e struct {
			Path     string   `json:"path"`
			Previous []string `json:"previous"`
		}
		if json.Unmarshal(line, &e) != nil || !postpath.IsPostSource(e.Path) {
			continue
		}
		for _, p := range e.Previous {
			if p != e.Path {
				out[p] = e.Path
			}
		}
	}
	return out
}

// movedTarget is where a request for an address a post moved away from goes:
// its current page for a page, its current source for a source.
func movedTarget(st Storage, handle, clean string) string {
	key, source := PostKeyForRequest(clean)
	if key == "" {
		return ""
	}
	cur := MovedTo(st, handle, key)
	if cur == "" {
		return ""
	}
	if source {
		return "/" + cur
	}
	return postpath.PageAddress(cur)
}
