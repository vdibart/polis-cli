package server

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/discovery"
	"github.com/vdibart/polis-cli/cli-go/pkg/following"
	"github.com/vdibart/polis-cli/cli-go/pkg/netguard"
	"github.com/vdibart/polis-cli/cli-go/pkg/sitelatest"
	"github.com/vdibart/polis-cli/cli-go/pkg/template"
)

// ⭐ EACH SITE'S LATEST POST, AS THAT SITE SAYS, FROM A CACHE (sitelatest).
// Pages listing sites (gather's people, the owner's manage-my-network) show
// each site's own latest post (Vincent, 2026-11-26: "use the site itself as the
// source"), never the discovery service's record, and ⛔ a read never fetches:
// the cache is filled in the background, from the sites' post events on the
// discovery service's stream and a sweep, and the read only reads it.
//
// polis.pub sets SiteLatest to its shared Postgres cache (one filler for every
// tenant); a self-hosted instance keeps its own in the site's private state,
// filled by StartSiteLatestTicker.

// siteLatestFile is a self-hosted instance's cache: one per Server, so the
// filler and the reads share its lock.
func (s *Server) siteLatestFile() *sitelatest.FileStore {
	s.siteLatestOnce.Do(func() { s.siteLatestStore = &sitelatest.FileStore{Site: s.Site()} })
	return s.siteLatestStore
}

func (s *Server) siteLatestReader() sitelatest.Reader {
	if s.SiteLatest != nil {
		return s.SiteLatest
	}
	return s.siteLatestFile()
}

// withSitesLatestPosts gives each profile its site's latest post from the
// cache: the site's own word, or that it has none. A site the cache has never
// heard from shows no latest post (never the discovery service's).
func (s *Server) withSitesLatestPosts(ctx context.Context, items []profileItem) {
	if len(items) == 0 {
		return
	}
	domains := make([]string, 0, len(items))
	for _, it := range items {
		if d := sitelatest.Domain(it.AuthorDomain); d != "" {
			domains = append(domains, d)
		}
	}
	got, _ := s.siteLatestReader().Get(ctx, domains)
	for i := range items {
		items[i].RecentPost, items[i].NoPosts = nil, false
		e, ok := got[sitelatest.Domain(items[i].AuthorDomain)]
		if !ok || !e.Known() {
			continue
		}
		if e.None {
			items[i].NoPosts = true
			continue
		}
		rp := &profileRecentPost{Title: e.Title, URL: e.URL, Published: e.Published}
		if rp.Published != "" {
			rp.PublishedHuman = template.FormatHumanDateTime(rp.Published)
		}
		items[i].RecentPost = rp
	}
}

// asksSitesLatest reports whether a profiles read shows each site's own latest
// post (latest=site, which the app's people views ask for). Reading the cache
// costs nothing and fetches nothing, so it is anyone's to ask.
func asksSitesLatest(r *http.Request) bool {
	return r.URL.Query().Get("latest") == "site"
}

// siteLatestFiller fills a self-hosted instance's cache: its owner's network
// (the sites it follows), from the discovery service's stream of their posts.
func (s *Server) siteLatestFiller() *sitelatest.Filler {
	f := &sitelatest.Filler{
		Store:  s.siteLatestFile(),
		Client: netguard.NewClient(netguard.Options{Timeout: 5 * time.Second, MaxBody: sitelatest.MaxBody}),
		Wanted: func(context.Context) ([]string, error) {
			ff, err := following.LoadSite(s.Site())
			if err != nil || ff == nil {
				return nil, err
			}
			out := make([]string, 0, len(ff.Following))
			for _, e := range ff.Following {
				out = append(out, e.URL)
			}
			return out, nil
		},
		Log: func(action string, fields map[string]any) { s.LogEvent(action, fields) },
	}
	if s.DiscoveryURL != "" {
		client := s.NewAuthDSClient(nil, discovery.ExtractDomainFromURL(s.GetBaseURL()))
		f.Stream = func(_ context.Context, cursor string) (sitelatest.StreamPage, error) {
			return readPostStream(client, cursor)
		}
	}
	return f
}

// readPostStream reads one page of the discovery service's post events.
func readPostStream(client *discovery.Client, cursor string) (sitelatest.StreamPage, error) {
	resp, err := client.StreamQuery(cursor, 200, strings.Join(sitelatest.PostEvents, ","), "", "")
	if err != nil {
		return sitelatest.StreamPage{}, err
	}
	page := sitelatest.StreamPage{Cursor: resp.Cursor, HasMore: resp.HasMore}
	for _, ev := range resp.Events {
		page.Events = append(page.Events, sitelatest.StreamEvent{Type: ev.Type, Actor: ev.Actor})
	}
	return page, nil
}

// ReadPostStream is readPostStream for a host that fills its own cache.
func ReadPostStream(client *discovery.Client, cursor string) (sitelatest.StreamPage, error) {
	return readPostStream(client, cursor)
}

// StartSiteLatestTicker fills a self-hosted instance's cache each minute.
// `polis serve` starts it; polis.pub does not (one filler serves every tenant).
func (s *Server) StartSiteLatestTicker() {
	f := s.siteLatestFiller()
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-s.dispatchDone():
				return
			case <-t.C:
				ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
				_, _ = f.Pass(ctx)
				cancel()
			}
		}
	}()
}
