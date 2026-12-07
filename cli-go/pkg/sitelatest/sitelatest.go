// Package sitelatest keeps each polis site's latest post AS THE SITE SAYS, in a
// cache that strangers' reads come from.
//
// ⭐ WHY A CACHE, AND WHY THIS SHAPE. The discovery service's idea of a site's
// latest post can differ from the site's own, so a page listing sites (polis.pub's
// gather people, an owner's "manage my network") asks each site itself. A page
// strangers read cannot fetch on their behalf: that would let anyone make the
// instance call any number of sites. So the fetches happen here, in the
// background, and every read only reads the cache.
//
// What fills it:
//   - a site's post events on the discovery service's stream (published,
//     republished, unpublished): that site is wanted, once, soon;
//   - a sweep for the sites the instance should hold but has never fetched
//     (Wanted), a few per pass.
//
// ⛔ BOUNDED. A site is fetched at most once per MinInterval, at most FetchCap
// sites per pass, each through the caller's client (netguard's on any instance
// that faces the internet), each answer capped and read only from the site's
// own address (never a post address on another site).
//
// ⛔ UNREACHABILITY IS NEVER EVICTION. A site that does not answer keeps its
// last good entry and is retried with backoff; only the site's own answer
// (a newer post, or none) replaces it.
package sitelatest

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Entry is a site's latest post as it last said, or that it has none.
type Entry struct {
	Domain    string `json:"domain"`
	Title     string `json:"title,omitempty"`
	URL       string `json:"url,omitempty"`
	Published string `json:"published,omitempty"`
	// None: the site answered, and has no post.
	None bool `json:"none,omitempty"`
	// Filled is when the site last answered (RFC 3339); "" never.
	Filled string `json:"filled,omitempty"`
}

// Known reports whether the site has ever answered.
func (e Entry) Known() bool { return e.Filled != "" }

// Row is an Entry with its fetch bookkeeping.
type Row struct {
	Entry
	// Want: a fetch is owed (an event arrived, or the sweep found it missing).
	Want bool `json:"want,omitempty"`
	// NextAt is the earliest the owed fetch may run.
	NextAt time.Time `json:"next_at,omitempty"`
	// Tries counts failed fetches since the last answer.
	Tries   int       `json:"tries,omitempty"`
	LastTry time.Time `json:"last_try,omitempty"`
}

// Reader is what a page reads: entries for the domains it shows, never a fetch.
type Reader interface {
	Get(ctx context.Context, domains []string) (map[string]Entry, error)
}

// Store keeps the rows and the stream cursor.
type Store interface {
	Reader
	Rows(ctx context.Context, domains []string) (map[string]Row, error)
	Put(ctx context.Context, r Row) error
	// Due claims up to n rows owed a fetch at now (Want, NextAt <= now). A
	// store shared by several machines claims each row for one of them.
	Due(ctx context.Context, now time.Time, n int) ([]Row, error)
	Cursor(ctx context.Context) (string, error)
	SetCursor(ctx context.Context, cursor string) error
}

// StreamEvent is the part of a discovery-service event the filler reads.
type StreamEvent struct {
	Type  string
	Actor string
}

// StreamPage is one page of the stream.
type StreamPage struct {
	Events  []StreamEvent
	Cursor  string
	HasMore bool
}

// PostEvents are the stream's event types that change a site's latest post.
var PostEvents = []string{"pub.polis.post.published", "pub.polis.post.republished", "pub.polis.post.unpublished"}

// The bounds, and their reasons.
const (
	// MinInterval: a site is fetched at most once a minute, however many
	// events it emits.
	MinInterval = time.Minute
	// FetchCap: sites fetched in one pass (a pass runs each minute).
	FetchCap = 20
	// SweepCap: sites the sweep marks wanted in one pass.
	SweepCap = 50
	// StreamPages: pages of the stream read in one pass.
	StreamPages = 5
	// AtOnce: fetches in flight at once.
	AtOnce = 4
	// MaxBody: a site's answer is a page of one item.
	MaxBody = 256 << 10
)

// backoff is the wait after the n-th failed fetch in a row.
func backoff(n int) time.Duration {
	steps := []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour}
	if n < 1 {
		n = 1
	}
	if n > len(steps) {
		n = len(steps)
	}
	return steps[n-1]
}

// Filler fills a Store.
type Filler struct {
	Store Store
	// Stream reads the discovery service's stream of PostEvents after cursor.
	// nil skips it.
	Stream func(ctx context.Context, cursor string) (StreamPage, error)
	// Wanted is the sites the cache should hold (polis.pub: the most active;
	// a self-hosted site: its owner's network). nil skips the sweep.
	Wanted func(ctx context.Context) ([]string, error)
	// AllSites: every site with a post event is wanted (polis.pub's gather
	// shows any site); otherwise only those Wanted lists or the cache holds.
	AllSites bool
	// Client fetches the sites. ⛔ netguard's wherever the instance faces the
	// internet.
	Client *http.Client
	// Log records one event (name, fields). nil logs nothing.
	Log func(action string, fields map[string]any)
	// Now is the clock (tests).
	Now func() time.Time

	mu sync.Mutex
}

func (f *Filler) now() time.Time {
	if f.Now != nil {
		return f.Now().UTC()
	}
	return time.Now().UTC()
}

func (f *Filler) log(action string, fields map[string]any) {
	if f.Log != nil {
		f.Log(action, fields)
	}
}

// Result is what one pass did.
type Result struct {
	Events, Wanted, Filled, Failed int
}

// Pass runs one round: the stream, the sweep, then the fetches due. One pass
// at a time per Filler.
func (f *Filler) Pass(ctx context.Context) (Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var res Result
	now := f.now()
	var wanted map[string]bool
	if f.Wanted != nil {
		list, err := f.Wanted(ctx)
		if err == nil {
			wanted = map[string]bool{}
			for _, d := range list {
				if d = Domain(d); d != "" {
					wanted[d] = true
				}
			}
		}
	}

	// 1. The stream: a site that posted is wanted.
	if f.Stream != nil {
		n, m, err := f.readStream(ctx, now, wanted)
		res.Events, res.Wanted = n, m
		if err != nil {
			f.log("pub.polis.sitelatest.stream_failed", map[string]any{"error": err.Error()})
		}
	}

	// 2. The sweep: a site it should hold and has never fetched.
	if len(wanted) > 0 {
		var list []string
		for d := range wanted {
			list = append(list, d)
		}
		rows, err := f.Store.Rows(ctx, list)
		if err == nil {
			marked := 0
			for _, d := range list {
				if marked >= SweepCap {
					break
				}
				if _, ok := rows[d]; ok {
					continue
				}
				if f.want(ctx, Row{Entry: Entry{Domain: d}}, now) == nil {
					marked++
				}
			}
			res.Wanted += marked
		}
	}

	// 3. The fetches due.
	due, err := f.Store.Due(ctx, now, FetchCap)
	if err != nil {
		return res, err
	}
	type done struct {
		r  Row
		e  Entry
		ok bool
	}
	out := make(chan done, len(due))
	sem := make(chan struct{}, AtOnce)
	for _, r := range due {
		go func(r Row) {
			sem <- struct{}{}
			defer func() { <-sem }()
			e, ok := Fetch(ctx, f.Client, r.Domain)
			out <- done{r, e, ok}
		}(r)
	}
	for range due {
		d := <-out
		r := d.r
		r.LastTry = now
		if d.ok {
			d.e.Filled = now.Format(time.RFC3339)
			r.Entry, r.Want, r.Tries, r.NextAt = d.e, false, 0, time.Time{}
			res.Filled++
			f.log("pub.polis.sitelatest.filled", map[string]any{"target": r.Domain, "none": d.e.None})
		} else {
			// ⛔ Keep the last good entry; try again later.
			r.Tries++
			r.NextAt = now.Add(backoff(r.Tries))
			res.Failed++
			f.log("pub.polis.sitelatest.fill_failed", map[string]any{"target": r.Domain, "tries": r.Tries, "kept": r.Known()})
		}
		_ = f.Store.Put(ctx, r)
	}
	if res.Events+res.Wanted+res.Filled+res.Failed > 0 {
		f.log("pub.polis.sitelatest.pass", map[string]any{"events": res.Events, "wanted": res.Wanted, "filled": res.Filled, "failed": res.Failed})
	}
	return res, nil
}

func (f *Filler) readStream(ctx context.Context, now time.Time, wanted map[string]bool) (int, int, error) {
	cursor, err := f.Store.Cursor(ctx)
	if err != nil {
		return 0, 0, err
	}
	seen := map[string]bool{}
	events := 0
	for i := 0; i < StreamPages; i++ {
		page, err := f.Stream(ctx, cursor)
		if err != nil {
			return events, len(seen), err
		}
		for _, ev := range page.Events {
			events++
			if !isPostEvent(ev.Type) {
				continue
			}
			if d := Domain(ev.Actor); d != "" {
				seen[d] = true
			}
		}
		if page.Cursor != "" {
			cursor = page.Cursor
			if err := f.Store.SetCursor(ctx, cursor); err != nil {
				return events, len(seen), err
			}
		}
		if !page.HasMore {
			break
		}
	}
	if len(seen) == 0 {
		return events, 0, nil
	}
	var list []string
	for d := range seen {
		list = append(list, d)
	}
	rows, err := f.Store.Rows(ctx, list)
	if err != nil {
		return events, 0, err
	}
	marked := 0
	for _, d := range list {
		r, held := rows[d]
		if !f.AllSites && !held && !wanted[d] {
			continue
		}
		if !held {
			r = Row{Entry: Entry{Domain: d}}
		}
		if f.want(ctx, r, now) == nil {
			marked++
		}
	}
	return events, marked, nil
}

// want marks a row owed a fetch, no sooner than MinInterval after its last.
func (f *Filler) want(ctx context.Context, r Row, now time.Time) error {
	if r.Want {
		return nil
	}
	r.Want = true
	r.NextAt = now
	if !r.LastTry.IsZero() && r.LastTry.Add(MinInterval).After(now) {
		r.NextAt = r.LastTry.Add(MinInterval)
	}
	return f.Store.Put(ctx, r)
}

func isPostEvent(t string) bool {
	for _, e := range PostEvents {
		if t == e {
			return true
		}
	}
	return false
}

// Domain is a site's domain from a domain or an address ("" when neither).
func Domain(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil {
			return ""
		}
		s = u.Hostname()
	}
	s = strings.TrimSuffix(strings.Trim(s, "/"), ".")
	if s == "" || strings.ContainsAny(s, "/:@ ") || !strings.Contains(s, ".") {
		return ""
	}
	return s
}

// ErrNoClient is a Fetch with no client.
var ErrNoClient = errors.New("no client")

// Fetch asks one site for its latest post, the question its own public pages
// ask it: GET https://<domain>/pql/all+posts+by+date?limit=1. ok is false when
// the site did not answer usefully (keep what is held).
func Fetch(ctx context.Context, client *http.Client, domain string) (Entry, bool) {
	d := Domain(domain)
	if d == "" || client == nil {
		return Entry{}, false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+d+"/pql/all+posts+by+date?limit=1", nil)
	if err != nil {
		return Entry{}, false
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req) //nolint:gosec // G704: the host is a site's own domain (Domain), and the client is netguard's wherever the instance faces the internet
	if err != nil {
		return Entry{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Entry{}, false
	}
	var body struct {
		Items []struct {
			Title     string `json:"title"`
			URL       string `json:"url"`
			Published string `json:"published"`
		} `json:"items"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, MaxBody)).Decode(&body); err != nil {
		return Entry{}, false
	}
	if len(body.Items) == 0 {
		return Entry{Domain: d, None: true}, true
	}
	it := body.Items[0]
	page := PageOn(d, it.URL)
	if page == "" {
		return Entry{}, false
	}
	return Entry{Domain: d, Title: it.Title, URL: page, Published: it.Published}, true
}

// PageOn is a post's page, only on the site that answered: its own path, or a
// full https address on that site, ending .html; "" otherwise.
func PageOn(d, raw string) string {
	var u *url.URL
	var err error
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		u, err = url.Parse("https://" + d + raw)
	} else {
		u, err = url.Parse(raw)
	}
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Hostname(), d) || u.Port() != "" || u.User != nil {
		return ""
	}
	u.RawQuery, u.Fragment = "", ""
	if strings.HasSuffix(u.Path, ".md") {
		u.Path = strings.TrimSuffix(u.Path, ".md") + ".html"
	}
	return u.String()
}
