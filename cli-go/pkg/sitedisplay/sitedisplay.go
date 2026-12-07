// Package sitedisplay knows which polis sites have a display website, so a
// page that names a site can show it by its display domain
// (www.danawrites.com) instead of its polis domain
// (dana.polis.pub), and link its posts straight to their addresses there.
//
// ⭐ A DISPLAY DOMAIN IS SHOWN ONLY WHEN BOTH HALVES HOLD. The site signed a
// projection record naming the website (the discovery service witnessed it
// and lists it), AND the website's confirmation file names the site. The
// first half alone is the site's own claim: a site could name any domain
// (a newspaper's, another person's) and borrow its name on every page. The
// second half is fetched here, in the background, from the website itself.
//
// ⛔ NO READ FETCHES. Pages read the cache; only Refresh fetches: one list of
// every live claim from the discovery service per pass, and each website's
// confirmation at most once per ConfirmEvery, at most ConfirmCap per pass,
// through the caller's client (netguard's on any instance facing the
// internet), never following a redirect.
//
// A site's identity stays its polis domain (its key, its records): the
// display domain is how it is shown, and every surface keeps the polis domain
// reachable. A claim withdrawn, or a website whose file stops naming the site,
// is dropped at the next pass; a website that does not answer keeps its last
// answer.
package sitedisplay

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/attestation"
	"github.com/vdibart/polis-cli/cli-go/pkg/postpath"
	"github.com/vdibart/polis-cli/cli-go/pkg/projection"
)

const (
	// DefaultEvery is how often a pass runs.
	DefaultEvery = 10 * time.Minute
	// DefaultConfirmEvery is how often one website's confirmation is re-read.
	DefaultConfirmEvery = time.Hour
	// DefaultConfirmCap bounds the confirmations read in one pass.
	DefaultConfirmCap = 50
	maxList           = 1 << 20
)

// Claim is one live projection as the discovery service lists it.
type Claim struct {
	Source  string `json:"source"`
	Display string `json:"display"`
}

type confirmation struct {
	ok bool
	at time.Time
}

// Cache maps a site's domain to its confirmed display origin.
type Cache struct {
	// List reads every live claim (newest first). Nil: ListFrom(DS, DSClient).
	List func(ctx context.Context) ([]Claim, error)
	// Confirm reports whether origin's confirmation file names source. Nil:
	// projection.FetchConfirmation through Web.
	Confirm func(ctx context.Context, origin, source string) (bool, error)
	// DS is the discovery service's base URL, for the default List.
	DS string
	// DSClient and Web are the clients for the defaults.
	DSClient, Web *http.Client
	ConfirmEvery  time.Duration
	ConfirmCap    int
	Now           func() time.Time

	mu        sync.RWMutex
	shown     map[string]string
	confirmed map[string]confirmation // key: source + " " + origin
}

func (c *Cache) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Display is the confirmed display origin for a site's domain, "" when none.
func (c *Cache) Display(domain string) string {
	if c == nil {
		return ""
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.shown[strings.ToLower(strings.TrimSpace(domain))]
}

// Refresh runs one pass: the live claims, newest per site, each kept only
// while its website confirms it.
func (c *Cache) Refresh(ctx context.Context) error {
	list := c.List
	if list == nil {
		list = func(ctx context.Context) ([]Claim, error) { return ListFrom(ctx, c.DSClient, c.DS) }
	}
	claims, err := list(ctx)
	if err != nil {
		return err // the last answer stands
	}
	every := c.ConfirmEvery
	if every <= 0 {
		every = DefaultConfirmEvery
	}
	budget := c.ConfirmCap
	if budget <= 0 {
		budget = DefaultConfirmCap
	}
	c.mu.RLock()
	prior := make(map[string]confirmation, len(c.confirmed))
	for k, v := range c.confirmed {
		prior[k] = v
	}
	c.mu.RUnlock()

	shown := map[string]string{}
	kept := map[string]confirmation{}
	for _, cl := range claims {
		src := strings.ToLower(strings.TrimSpace(cl.Source))
		if src == "" || !attestation.IsDisplayOrigin(cl.Display) {
			continue
		}
		if _, done := shown[src]; done {
			continue // newest first: a site's newest confirmed claim wins
		}
		key := src + " " + cl.Display
		conf, had := prior[key]
		if !had || c.now().Sub(conf.at) >= every {
			if budget > 0 {
				budget--
				ok, err := c.confirm(ctx, cl.Display, "https://"+src)
				if err == nil {
					conf = confirmation{ok: ok, at: c.now()}
				} else if !had {
					conf = confirmation{ok: false, at: c.now()} // never confirmed: not shown, retried next interval
				} // else unreachable: keep the last answer
				had = true
			}
		}
		if had {
			kept[key] = conf
		}
		if had && conf.ok {
			shown[src] = cl.Display
		}
	}
	c.mu.Lock()
	c.shown, c.confirmed = shown, kept
	c.mu.Unlock()
	return nil
}

func (c *Cache) confirm(ctx context.Context, origin, source string) (bool, error) {
	if c.Confirm != nil {
		return c.Confirm(ctx, origin, source)
	}
	if c.Web == nil {
		return false, fmt.Errorf("sitedisplay: no client to read %s", origin)
	}
	cl := *c.Web
	cl.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	conf, err := projection.FetchConfirmation(ctx, &cl, origin)
	if err != nil {
		return false, err
	}
	return conf.Names(source), nil
}

// ListFrom reads every live claim from the discovery service at ds.
func ListFrom(ctx context.Context, client *http.Client, ds string) ([]Claim, error) {
	if ds == "" {
		return nil, nil
	}
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(ds, "/")+"/v1/projections?all=1", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("sitedisplay: the discovery service answered %d", resp.StatusCode)
	}
	var body struct {
		Projections []Claim `json:"projections"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxList)).Decode(&body); err != nil {
		return nil, err
	}
	return body.Projections, nil
}

// Run refreshes every interval until ctx ends; log hears each failed pass.
func (c *Cache) Run(ctx context.Context, every time.Duration, log func(error)) {
	if every <= 0 {
		every = DefaultEvery
	}
	pass := func() {
		pctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		if err := c.Refresh(pctx); err != nil && log != nil {
			log(err)
		}
	}
	pass()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			pass()
		}
	}
}

// PostURL is a post's address on its site's display website, from its
// address on the polis site (its page or its signed source), "" when the
// site has no display website or the address is no post's.
func (c *Cache) PostURL(addr string) string {
	u, err := url.Parse(strings.TrimSpace(addr))
	if err != nil || u.Host == "" {
		return ""
	}
	origin := c.Display(u.Hostname())
	if origin == "" {
		return ""
	}
	key, ok := postpath.SourceKeyOf(u.Path)
	if !ok {
		return ""
	}
	return origin + postpath.PageAddress(key)
}

// hostOf is a URL's host, lower case, "" when it has none.
func hostOf(s string) string {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// Annotate marks each item of a JSON answer that names a site with a display
// website: author_display (the origin) beside author_domain, display_url for
// a post's address there, target_display and target_display_url for the post
// a comment answers, and a profile's recent_post.display_url. Nothing else
// changes: author_domain and every polis address stay as they were, so the
// site's polis domain stays reachable.
func (c *Cache) Annotate(items []any) {
	if c == nil {
		return
	}
	for _, raw := range items {
		it, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		str := func(k string) string { s, _ := it[k].(string); return s }
		author := strings.ToLower(str("author_domain"))
		if author == "" {
			author = hostOf(str("author_url"))
		}
		if author == "" {
			author = strings.ToLower(str("actor"))
		}
		if d := c.Display(author); d != "" {
			it["author_display"] = d
			if t := str("type"); t == "" || t == "post" {
				if pu := c.PostURL(str("url")); pu != "" {
					it["display_url"] = pu
				}
			}
			if rp, ok := it["recent_post"].(map[string]any); ok {
				if s, _ := rp["url"].(string); s != "" {
					if pu := c.PostURL(s); pu != "" {
						rp["display_url"] = pu
					}
				}
			}
		}
		target := strings.ToLower(str("target_post_author_domain"))
		if target == "" {
			target = hostOf(str("target_url"))
		}
		if d := c.Display(target); d != "" {
			it["target_display"] = d
			if pu := c.PostURL(str("target_url")); pu != "" {
				it["target_display_url"] = pu
			}
		}
	}
}

// AnnotateJSON adds the display fields to a JSON answer's top-level "items",
// returning body unchanged when it is not such an answer or names no site
// with a display website.
func (c *Cache) AnnotateJSON(body []byte) []byte {
	if c == nil || len(body) == 0 || body[0] != '{' {
		return body
	}
	c.mu.RLock()
	empty := len(c.shown) == 0
	c.mu.RUnlock()
	if empty {
		return body
	}
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		return body
	}
	items, ok := doc["items"].([]any)
	if !ok || len(items) == 0 {
		return body
	}
	c.Annotate(items)
	out, err := json.Marshal(doc)
	if err != nil {
		return body
	}
	return out
}
