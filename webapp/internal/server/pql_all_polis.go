package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/discovery"
	"github.com/vdibart/polis-cli/cli-go/pkg/feed"
	"github.com/vdibart/polis-cli/cli-go/pkg/netguard"
	"github.com/vdibart/polis-cli/cli-go/pkg/pql"
	"github.com/vdibart/polis-cli/cli-go/pkg/render"
)

// ⭐ "Latest from all polis": what was published and what happened across the
// whole network, newest first, as the discovery service records it. Gather's
// all-polis view reads these three sentences:
//
//	all posts from all polis       the content registry's posts, newest first
//	all comments from all polis    the content registry's comments, newest first
//	all activity from all polis    the public happenings (a site followed another,
//	                               a site joined polis, an attestation was made),
//	                               from the event stream read newest first
//
// ⚠️ Before this, an all-polis read came from a "global" feed cache that nothing
// had filled since its sync was removed, so it was really the owner's network.
// A search (search=) keeps its own path: it unions the caches with the
// discovery service's title search.
//
// ⭐ All polis includes the owner's own site: their posts, comments and
// happenings appear here as anyone else's do (my network leaves them out).
//
// The cards are the network view's: the same cached-item shape, through the
// same enrichment (each post's body, each comment's post and text, avatars).

// allPolisEventTypes are the public happenings "all activity from all polis"
// shows, and the card's event kind for each.
var allPolisEventTypes = map[string]string{
	"pub.polis.follow.announced":   "polis-follow",
	"pub.polis.site.registered":    "polis-joined",
	"pub.polis.attestation.issued": "polis-attestation",
}

// allPolisAttestations are the attestations "all activity from all polis"
// shows, each as the card's event kind that says it in a sentence. ⭐ Only
// claims a reader can take something from are shown. The rest are the
// network's own bookkeeping, nearly every attestation issued (2026-12-06:
// 138 of the latest 142 were grants and custody statements, most issued
// by polis.pub for each new site), and a card for one says nothing, so
// they are left out, as is any predicate with no sentence here.
var allPolisAttestations = map[string]string{
	"pub.polis.attestation.projection":       "polis-projection",
	"pub.polis.attestation.endorsement":      "polis-endorsement",
	"pub.polis.attestation.same-as":          "polis-same-as",
	"pub.polis.attestation.correction":       "polis-correction",
	"pub.polis.attestation.used-under-terms": "polis-used-under-terms",
	"pub.polis.attestation.integrity":        "polis-integrity",
}

// allPolisOverRead is how many events are read for each one shown: the
// bookkeeping left out would otherwise leave a page nearly empty.
const allPolisOverRead = 4

// allPolisMaxRead caps one read of the discovery service's events.
const allPolisMaxRead = 200

// latestAcrossPolis reports whether a read is "latest from all polis": all
// posts, comments or activity from all polis, by date or unsorted, with no search.
func latestAcrossPolis(f *pql.Filter, transport url.Values) bool {
	if f.Relation != "from" || f.Scope != "all-polis" || f.Qualifier != "all" {
		return false
	}
	if f.Modifier != "" && f.Modifier != "by-date" {
		return false
	}
	if strings.TrimSpace(transport.Get("search")) != "" {
		return false
	}
	return f.Type == "posts" || f.Type == "comments" || f.Type == "activity"
}

func (s *Server) allPolisLatest(r *http.Request, f *pql.Filter, transport url.Values) (pqlPage, int, []byte, http.Header) {
	limit := parseStreamLimit(transport.Get("limit"))
	cursor := transport.Get("cursor")
	myDomain := extractDomainFromURL(s.GetBaseURL())
	if s.DiscoveryURL == "" {
		return pqlPage{Items: json.RawMessage("[]")}, http.StatusOK, nil, nil
	}
	client := s.NewReadDSClient(r)

	if f.Type == "activity" {
		items, next := s.allPolisEvents(client, cursor, limit)
		b, _ := json.Marshal(items)
		return pqlPage{Items: b, NextCursor: next}, http.StatusOK, nil, nil
	}

	contentType, itemType := "pub.polis.post", "post"
	if f.Type == "comments" {
		contentType, itemType = "pub.polis.comment", "comment"
	}
	offset, _ := strconv.Atoi(cursor)
	if offset < 0 {
		offset = 0
	}
	// ⭐ per_site=1: one card per site (Vincent, 2026-11-26), for posts. One busy
	// site would otherwise fill the view: on polis.pub, 93 of the latest 100
	// posts were one site's. The latest perSiteWindow posts are read, each
	// site's newest is kept, and it says how many more that site has among them
	// (more_from_site). One window, no further pages: a later page would bring
	// the same sites back.
	perSite := itemType == "post" && transport.Get("per_site") == "1"
	ask := limit
	if perSite {
		ask, offset = perSiteWindow, 0
	}
	res, err := client.QueryContent(contentType, map[string]string{"limit": strconv.Itoa(ask), "offset": strconv.Itoa(offset)})
	if err != nil {
		s.LogWarn("all polis: the discovery service's %s could not be read: %v", contentType, err)
		return pqlPage{}, http.StatusBadGateway, []byte(`{"error":"the discovery service could not be reached"}`), http.Header{"Content-Type": {"application/json"}}
	}
	page := make([]feed.CachedFeedItem, 0, len(res.Records))
	more := map[string]int{}
	for _, rec := range res.Records {
		if perSite {
			actor := strings.ToLower(rec.Actor)
			if _, seen := more[actor]; seen {
				more[actor]++
				continue
			}
			more[actor] = 0
			if len(page) >= limit {
				continue // counted, not shown
			}
		}
		it := feed.ItemFromContentRecord(rec)
		if itemType == "comment" {
			it.Type, it.EventType = "comment", "pub.polis.comment.published"
			if to, _ := rec.Metadata["in_reply_to"].(string); to != "" {
				it.TargetURL = to
			}
			if ts, _ := rec.Metadata["timestamp"].(string); ts != "" && it.Published == "" {
				it.Published = ts
			}
		}
		page = append(page, it)
	}
	next := ""
	if !perSite && len(res.Records) >= limit {
		next = strconv.Itoa(offset + len(res.Records))
	}

	// The network view's enrichment, so the cards are the same.
	s.fillAllPolisExcerpts(page)
	if itemType == "post" && transport.Get("surface") == "spa" {
		s.populateCrossTenantCommentCounts(r, page, myDomain)
	}
	enrich := s.buildCommentThreadEnrichments(page)
	var postBodies map[string]string
	var titleRedundant map[string]bool
	if itemType == "post" {
		postBodies = s.buildPostBodies(page, myDomain, nil)
		titleRedundant = make(map[string]bool, len(page))
		for _, it := range page {
			if it.Title != "" && it.Excerpt != "" && render.TitleStartsFirstSentence(it.Title, it.Excerpt) {
				titleRedundant[it.URL] = true
			}
		}
	}
	out := toStreamItemResponses(page, enrich, nil, titleRedundant, nil, postBodies, s.buildAuthorAvatars(page))
	if perSite {
		for i := range out {
			out[i].MoreFromSite = more[strings.ToLower(page[i].AuthorDomain)]
		}
	}
	b, _ := json.Marshal(out)
	return pqlPage{Items: b, NextCursor: next}, http.StatusOK, nil, nil
}

// perSiteWindow is how many of the latest posts per_site=1 reads to find each
// site's newest: the discovery service's largest page.
const perSiteWindow = 100

// ⭐ The excerpt. The discovery service records a post's title (cut at sixty
// characters) and never its words, so a card built from the record alone reads
// as a truncated headline. The network view's cards carry an excerpt its sync
// fetched from each post; these get one the same way:
//
//  1. the owner's network cache, when it already holds the item (same id);
//  2. the excerpt memo, shared by every site this process serves, keyed by
//     the item's address and version (an edited post is a new version);
//  3. a fetch of the item's source, for what is left.
//
// ⛔ The fetch is for a stranger: any visitor can ask for this view, and the
// addresses come from other sites' registrations. So it goes through netguard
// (public addresses only, small bodies, a short timeout), only to an https
// address on the author's own domain, and a failure is remembered too, so a
// dead site is not asked again on every load. It waits at most
// allPolisExcerptWait; what lands later is in the memo for the next load.
var (
	allPolisExcerptWait    = 2500 * time.Millisecond
	allPolisExcerptTTL     = 6 * time.Hour
	allPolisExcerptMissTTL = 10 * time.Minute
	allPolisExcerptMax     = 4000 // entries; the oldest half goes when it fills
	allPolisExcerptClient  = func() *http.Client {
		return netguard.NewClient(netguard.Options{Timeout: 4 * time.Second, MaxBody: 1 << 20})
	}
)

type excerptMemoEntry struct {
	excerpt string
	until   time.Time
}

var excerptMemo = struct {
	sync.Mutex
	m map[string]excerptMemoEntry
}{m: map[string]excerptMemoEntry{}}

func excerptMemoGet(key string) (string, bool) {
	excerptMemo.Lock()
	defer excerptMemo.Unlock()
	e, ok := excerptMemo.m[key]
	if !ok || time.Now().After(e.until) {
		return "", false
	}
	return e.excerpt, true
}

func excerptMemoSet(key, excerpt string) {
	ttl := allPolisExcerptTTL
	if excerpt == "" {
		ttl = allPolisExcerptMissTTL
	}
	excerptMemo.Lock()
	defer excerptMemo.Unlock()
	if len(excerptMemo.m) >= allPolisExcerptMax {
		// Drop the entries closest to expiry until half is left.
		type kv struct {
			k string
			t time.Time
		}
		all := make([]kv, 0, len(excerptMemo.m))
		for k, e := range excerptMemo.m {
			all = append(all, kv{k, e.until})
		}
		sort.Slice(all, func(i, j int) bool { return all[i].t.Before(all[j].t) })
		for _, e := range all[:len(all)/2] {
			delete(excerptMemo.m, e.k)
		}
	}
	excerptMemo.m[key] = excerptMemoEntry{excerpt: excerpt, until: time.Now().Add(ttl)}
}

// excerptSourceURL is the address the excerpt is read from, or "" when the
// item's address may not be fetched: https, on the author's own domain.
func excerptSourceURL(it feed.CachedFeedItem) string {
	u, err := url.Parse(it.URL)
	if err != nil || u.Scheme != "https" || it.AuthorDomain == "" || !strings.EqualFold(u.Hostname(), it.AuthorDomain) || u.Port() != "" {
		return ""
	}
	if strings.HasSuffix(u.Path, ".html") {
		u.Path = strings.TrimSuffix(u.Path, ".html") + ".md"
	}
	if !strings.HasSuffix(u.Path, ".md") {
		return ""
	}
	return u.String()
}

func (s *Server) fillAllPolisExcerpts(page []feed.CachedFeedItem) {
	if len(page) == 0 {
		return
	}
	cached := map[string]string{}
	if items, err := s.feedCacheForScope("network").List(); err == nil {
		for _, it := range items {
			if it.Excerpt != "" {
				cached[it.ID] = it.Excerpt
			}
		}
	}
	var todo []int
	for i := range page {
		it := &page[i]
		if it.Excerpt != "" {
			continue
		}
		if ex := cached[it.ID]; ex != "" {
			it.Excerpt = ex
			continue
		}
		if ex, ok := excerptMemoGet(it.URL + "#" + it.Hash); ok {
			it.Excerpt = ex
			continue
		}
		if excerptSourceURL(*it) != "" {
			todo = append(todo, i)
		}
	}
	if len(todo) == 0 {
		return
	}

	client := allPolisExcerptClient()
	type found struct {
		i       int
		excerpt string
	}
	results := make(chan found, len(todo))
	sem := make(chan struct{}, 5)
	for _, i := range todo {
		go func(i int, it feed.CachedFeedItem) {
			sem <- struct{}{}
			defer func() { <-sem }()
			ex := ""
			defer func() {
				if r := recover(); r != nil {
					s.LogError("all polis: excerpt fetch panic for %s: %v", it.URL, r)
				}
				excerptMemoSet(it.URL+"#"+it.Hash, ex)
				results <- found{i, ex}
			}()
			resp, err := client.Get(excerptSourceURL(it))
			if err != nil {
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return
			}
			b, err := io.ReadAll(resp.Body)
			if err != nil || looksLikeHTML(string(b)) {
				return
			}
			ex = makeExcerpt(stripFrontmatter(string(b)), feed.ExcerptCharCap)
		}(i, page[i])
	}
	deadline := time.NewTimer(allPolisExcerptWait)
	defer deadline.Stop()
	for range todo {
		select {
		case f := <-results:
			if f.excerpt != "" {
				page[f.i].Excerpt = f.excerpt
			}
		case <-deadline.C:
			return // the rest land in the memo for the next load
		}
	}
}

// allPolisEvents reads the latest public happenings, newest first, as event
// items (the shape "all activity about me" gives).
func (s *Server) allPolisEvents(client *discovery.Client, before string, limit int) ([]map[string]interface{}, string) {
	types := make([]string, 0, len(allPolisEventTypes))
	for t := range allPolisEventTypes {
		types = append(types, t)
	}
	read := limit * allPolisOverRead
	if read > allPolisMaxRead {
		read = allPolisMaxRead
	}
	if read < limit {
		read = limit
	}
	res, err := client.StreamQueryNewest(types, before, read)
	if err != nil {
		s.LogWarn("all polis: the discovery service's events could not be read: %v", err)
		return []map[string]interface{}{}, ""
	}
	// ⚠️ A discovery service from before order=newest ignores it and answers
	// oldest first: months-old events shown as the latest. Show none instead.
	if len(res.Events) > 1 {
		first, _ := res.Events[0].ID.Int64()
		last, _ := res.Events[len(res.Events)-1].ID.Int64()
		if first < last {
			s.LogWarn("all polis: the discovery service answered events oldest first; it predates order=newest")
			return []map[string]interface{}{}, ""
		}
	}
	items := make([]map[string]interface{}, 0, len(res.Events))
	for _, e := range res.Events {
		kind, ok := allPolisEventTypes[e.Type]
		if !ok {
			continue
		}
		item := map[string]interface{}{
			"id":            "ds-event:" + e.ID.String(),
			"type":          "event",
			"event":         kind,
			"actor":         e.Actor,
			"author_domain": e.Actor,
		}
		if at := feed.ParsePublished(e.Timestamp); !at.IsZero() {
			item["published"] = at.UTC().Format("2006-01-02T15:04:05Z07:00")
		}
		switch kind {
		case "polis-follow":
			if d, _ := e.Payload["target_domain"].(string); d != "" {
				item["link"] = "https://" + d
			}
		case "polis-attestation":
			pred, _ := e.Payload["predicate"].(string)
			said, shown := allPolisAttestations[pred]
			if !shown {
				continue
			}
			item["event"] = said
			// What the claim is about, which the card's lead names; the record
			// itself is a JSON file, nothing to read.
			subject, _ := e.Payload["subject"].(string)
			if !strings.HasPrefix(subject, "https://") {
				continue
			}
			item["link"] = subject
		}
		items = append(items, item)
		if len(items) == limit {
			// The page is full: the next one starts after the last event shown.
			return items, e.ID.String()
		}
	}
	next := ""
	if res.HasMore {
		next = res.Cursor
	}
	return items, next
}
