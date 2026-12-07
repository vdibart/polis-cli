// Package displaycheck validates a display website: an origin that is not a
// polis site but shows one, authorised by the site and confirmed by the
// origin (pkg/projection).
//
// ⭐ BOTH HALVES, OR IT PROVES NOTHING. The website's
// /.well-known/polis-projection is unsigned: anyone can publish one naming any
// site. What makes a website provably a site's display is the site's own
// signed, unwithdrawn projection record naming the website
// (projection.VerifyDisplay). A confirmation file with no such record fails.
//
// It lives apart from pkg/sitecheck because pkg/projection already depends on
// pkg/sitecheck; each named site is still validated by sitecheck, as a whole.
package displaycheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/attestation"
	"github.com/vdibart/polis-cli/cli-go/pkg/postpath"
	"github.com/vdibart/polis-cli/cli-go/pkg/projection"
	"github.com/vdibart/polis-cli/cli-go/pkg/remote"
	"github.com/vdibart/polis-cli/cli-go/pkg/sitecheck"
)

// Defaults.
const (
	DefaultDiscoveryURL = "https://ds.polis.pub"
	// MaxSources caps how many named sites one run validates: a confirmation
	// file names a few, and each costs a whole-site validation.
	MaxSources = 5
	// PostsToCheck is how many of a site's newest posts are looked for on the
	// website.
	PostsToCheck = 3
	maxBody      = 1 << 20
	maxHops      = 5
)

// Checker validates display websites.
type Checker struct {
	// HTTP makes every request. Nil is a client with a 15-second timeout.
	HTTP *http.Client
	// Sites validates each named polis site as a whole. Nil is
	// sitecheck.NewRemoteWithClient(HTTP).
	Sites *sitecheck.Remote
	// DiscoveryURL is the discovery service asked which projections it
	// witnesses. Empty is DefaultDiscoveryURL.
	DiscoveryURL string
	// Lookup, when set, replaces asking DiscoveryURL: a host that reaches its
	// discovery service at an internal address the guarded client refuses.
	Lookup projection.ClaimLookup
	// MaxSources caps how many named sites are validated as a whole and
	// spot-checked; 0 is MaxSources. A server checking for strangers sets it
	// lower: each costs a whole-site validation of an address someone chose.
	MaxSources int
	// Deadline bounds the display checks; 0 is two minutes. A server sets its
	// own run deadline.
	Deadline time.Duration
}

// ErrNotADisplay is returned when origin serves no confirmation file.
var ErrNotADisplay = errors.New("no /.well-known/polis-projection")

func (c *Checker) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// noRedirect is c's client refusing redirects: a confirmation file is read
// where it is served, as polis.pub reads it, so another host cannot confirm in
// the website's name.
func (c *Checker) noRedirect() *http.Client {
	cl := *c.http()
	cl.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &cl
}

// RedirectError says origin's confirmation file is answered by a redirect the
// check did not end at: to another domain (not followed), or to the same
// domain's www twin that is no display either. It is an ErrNotADisplay.
type RedirectError struct {
	From, To string
	// Followed: the redirect was to the twin and was followed; To serves no
	// confirmation file either.
	Followed bool
}

func (e *RedirectError) Error() string {
	if e.Followed {
		return e.From + " redirects to " + e.To + ", which serves no " + projection.ConfirmationPath + " either"
	}
	return e.From + " redirects to " + e.To + ", another domain, which was not followed: validate " + strings.TrimPrefix(e.To, "https://") + " itself"
}

func (e *RedirectError) Unwrap() error { return ErrNotADisplay }

// Run validates the display website at origin ("https://example.com"). It
// returns ErrNotADisplay, and no report, when origin serves no confirmation
// file: the caller then says it is neither a polis site nor a display.
//
// ⭐ ONE REDIRECT, TO THE SAME DOMAIN'S WWW TWIN, IS FOLLOWED, AND SAID. People
// type the bare domain of a website that lives at www (or the reverse), and
// the bare one answers with a redirect. The check then validates the twin
// and the report names it (RedirectedFrom, the note): the verdict is about
// the origin that serves the file, never the address asked, because a
// projection names one exact origin. A redirect anywhere else is not
// followed (RedirectError). ⛔ This is the validator finding what to check;
// polis.pub's own confirmation read follows no redirect at all.
//
// The two halves are projection.VerifyDisplay's (the one check, shared with
// validate.polis.pub): the confirmation file, and each named site's signed,
// unwithdrawn projection record naming the website, found through the
// discovery service or, failing that, the site's own index.
func (c *Checker) Run(origin string) (*sitecheck.Report, error) {
	origin = strings.TrimRight(strings.ToLower(origin), "/")
	to := c.redirectOf(origin)
	if to == "" {
		return c.run(origin)
	}
	if !wwwTwins(origin, to) {
		return nil, &RedirectError{From: origin, To: to}
	}
	r, err := c.run(to)
	if err != nil {
		return nil, &RedirectError{From: origin, To: to, Followed: true}
	}
	r.RedirectedFrom = origin
	r.Note = origin + " redirects to " + to + ", so " + to + " was checked: this result is about " + to + ", the address the website's file is served at. " + r.Note
	return r, nil
}

// redirectOf is where origin's confirmation file redirects to, as an origin
// ("" when it does not redirect, or the target is not an https origin).
func (c *Checker) redirectOf(origin string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	u := origin + projection.ConfirmationPath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return ""
	}
	resp, err := c.noRedirect().Do(req)
	if err != nil {
		return ""
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody))
	_ = resp.Body.Close() // drained and done; a failed close changes nothing here
	if resp.StatusCode < 300 || resp.StatusCode >= 400 || resp.Header.Get("Location") == "" {
		return ""
	}
	base, err := url.Parse(u)
	if err != nil {
		return ""
	}
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		return ""
	}
	to := originOf(base.ResolveReference(loc).String())
	if !strings.HasPrefix(to, "https://") || to == origin {
		return ""
	}
	return to
}

// wwwTwins reports whether a and b are one domain with and without "www."
// (the rule lives in pkg/projection, which the projection and register
// checks share).
func wwwTwins(a, b string) bool { return projection.WWWTwins(a, b) }

// run validates the display website at exactly origin, following nothing.
func (c *Checker) run(origin string) (*sitecheck.Report, error) {
	deadline := c.Deadline
	if deadline <= 0 {
		deadline = 2 * time.Minute
	}
	maxSources := c.MaxSources
	if maxSources <= 0 {
		maxSources = MaxSources
	}
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()

	lookup := c.Lookup
	if lookup == nil {
		lookup = c.witnessed
	}
	v := projection.VerifyDisplay(ctx, c.http(), origin, lookup)
	if !v.Confirmed {
		if raw, status, err := c.get(ctx, c.noRedirect(), origin+projection.ConfirmationPath); err != nil || status != http.StatusOK || len(raw) == 0 {
			return nil, ErrNotADisplay
		}
	}
	r := &sitecheck.Report{
		Target: origin,
		Form:   sitecheck.FormRemote,
		Scope:  sitecheck.ScopeSite,
		Note: "A display website: not a polis site, but one showing a polis site's content. Checked: its confirmation " +
			"file, the signed record each site it names issued for it, and its posts at their addresses; then each site " +
			"it names, as a whole (below). Checked over public HTTP, storing nothing.",
	}
	if !v.Confirmed || len(v.Sources) == 0 {
		r.Add(fail("display.confirmation", v.Problem))
		return r, nil
	}
	var names []string
	for _, sv := range v.Sources {
		names = append(names, sv.Source)
	}
	var capped []string
	if len(v.Sources) > maxSources {
		capped = []string{fmt.Sprintf("names %d sites; the first %d are validated as a whole", len(v.Sources), maxSources)}
	}
	r.Add(sitecheck.Check{ID: "display.confirmation", Family: sitecheck.FamilyDisplay, Outcome: sitecheck.OutcomePassed,
		Detail: "the confirmation file names " + strings.Join(names, ", "), Examined: 1, Findings: capped})

	for i, sv := range v.Sources {
		c.addAuthorised(r, origin, sv)
		if i >= maxSources || ctx.Err() != nil {
			continue
		}
		c.checkPosts(ctx, r, origin, sv.Source)
		sites := c.Sites
		if sites == nil {
			sites = sitecheck.NewRemoteWithClient(c.http())
		}
		r.Sources = append(r.Sources, sites.RunSite(sv.Source))
	}
	return r, nil
}

// witnessed asks the discovery service which projections name origin
// (projection.VerifyDisplay falls back to each site's own index without it).
func (c *Checker) witnessed(ctx context.Context, origin string) ([]projection.Claim, error) {
	ds := strings.TrimRight(c.DiscoveryURL, "/")
	if ds == "" {
		ds = DefaultDiscoveryURL
	}
	raw, status, err := c.get(ctx, c.http(), ds+"/v1/projections?display="+url.QueryEscape(origin))
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("the discovery service answered %d", status)
	}
	var body struct {
		Projections []struct {
			Source string `json:"source"`
			URL    string `json:"url"`
		} `json:"projections"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, fmt.Errorf("the discovery service's answer does not parse: %w", err)
	}
	out := make([]projection.Claim, 0, len(body.Projections))
	for _, p := range body.Projections {
		out = append(out, projection.Claim{Source: p.Source, RecordURL: p.URL})
	}
	return out, nil
}

// addAuthorised reports one named site's half, as projection.VerifyDisplay
// found it.
func (c *Checker) addAuthorised(r *sitecheck.Report, origin string, sv projection.SourceVerdict) {
	id := "display.authorised"
	switch {
	case sv.Authorised:
		key := ""
		if sv.KeyUsed != nil && sv.KeyUsed.Source == sitecheck.KeyRetired {
			key = ", with a key it has since retired"
		}
		r.Add(sitecheck.Check{ID: id, Family: sitecheck.FamilyDisplay, Outcome: sitecheck.OutcomePassed, Examined: 1,
			Detail: sv.Source + " authorised " + origin + ": its signed record verifies against its key" + key + " (" + sv.RecordURL + ")"})
	case sv.Status == attestation.StatusUnknown:
		r.Add(sitecheck.Check{ID: id, Family: sitecheck.FamilyDisplay, Outcome: sitecheck.OutcomeNotApplicable,
			Reason: sv.Source + "'s projection record could not be checked against its key: " + sv.Problem})
	default:
		detail := sv.Source + ": " + sv.Problem + ". The confirmation file alone proves nothing (anyone can publish one): " +
			"the site's owner authorises the website in the owner app (Enhance › Your own website) or with polis projection add " +
			strings.TrimPrefix(origin, "https://")
		if sv.Withdrawn {
			detail = sv.Source + " has withdrawn its authorisation of " + origin
		}
		r.Add(fail(id, detail))
	}
}

// checkPosts looks for the site's newest posts at their addresses on the
// website, following redirects only while they stay on it.
func (c *Checker) checkPosts(ctx context.Context, r *sitecheck.Report, origin, src string) {
	id := "display.posts"
	entries, err := remote.NewClientWithHTTP(c.http()).FetchPublicIndex(src)
	if err != nil {
		r.Add(sitecheck.Check{ID: id, Family: sitecheck.FamilyDisplay, Outcome: sitecheck.OutcomeNotApplicable,
			Reason: "could not read " + src + "'s index, so no post was looked for on the website: " + err.Error()})
		return
	}
	var posts []remote.PublicIndexEntry
	for _, e := range entries {
		if postpath.IsPostSource(e.GetPath()) {
			posts = append(posts, e)
		}
	}
	if len(posts) == 0 {
		r.Add(sitecheck.Check{ID: id, Family: sitecheck.FamilyDisplay, Outcome: sitecheck.OutcomeNotApplicable,
			Reason: src + " has published no post to look for"})
		return
	}
	sort.SliceStable(posts, func(i, j int) bool { return posts[i].Published > posts[j].Published })
	if len(posts) > PostsToCheck {
		posts = posts[:PostsToCheck]
	}
	var missing []string
	for _, p := range posts {
		addr := postpath.PageAddress(p.GetPath())
		if addr == "" {
			continue
		}
		if st, where := c.follow(ctx, origin, origin+addr); st != http.StatusOK {
			missing = append(missing, fmt.Sprintf("%s answers %s", addr, where))
		}
	}
	if len(missing) > 0 {
		r.Add(fail(id, fmt.Sprintf("%d of %s's %d newest posts are not served at their addresses on %s; polis.pub sends readers there. "+
			"A site built with the polis SDK serves them with a catch-all page through polis.route", len(missing), src, len(posts), origin), missing...))
		return
	}
	r.Add(sitecheck.Check{ID: id, Family: sitecheck.FamilyDisplay, Outcome: sitecheck.OutcomePassed, Examined: len(posts),
		Detail: fmt.Sprintf("%s's %d newest posts are served at their addresses on %s", src, len(posts), origin)})
}

// follow requests u, following at most maxHops redirects that stay on origin,
// and returns the last status and a description of where it ended.
func (c *Checker) follow(ctx context.Context, origin, u string) (int, string) {
	cl := c.noRedirect()
	for hop := 0; hop <= maxHops; hop++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return 0, "an address that cannot be asked"
		}
		resp, err := cl.Do(req)
		if err != nil {
			return 0, "nothing (" + err.Error() + ")"
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody))
		_ = resp.Body.Close() // drained and done; a failed close changes nothing here
		if resp.StatusCode < 300 || resp.StatusCode >= 400 {
			return resp.StatusCode, fmt.Sprintf("%d", resp.StatusCode)
		}
		// A Location is resolved against the address asked, so a relative one
		// ("/posts/…") stays on the website.
		base, berr := url.Parse(u)
		loc, lerr := url.Parse(resp.Header.Get("Location"))
		if berr != nil || lerr != nil || resp.Header.Get("Location") == "" {
			return resp.StatusCode, fmt.Sprintf("%d with no usable Location", resp.StatusCode)
		}
		next := base.ResolveReference(loc)
		if originOf(next.String()) != origin {
			return resp.StatusCode, fmt.Sprintf("%d to %s, off the website", resp.StatusCode, next.String())
		}
		u = next.String()
	}
	return 0, fmt.Sprintf("more than %d redirects", maxHops)
}

func originOf(s string) string {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
}

func (c *Checker) get(ctx context.Context, cl *http.Client, u string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := cl.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	return b, resp.StatusCode, err
}

func fail(id, detail string, findings ...string) sitecheck.Check {
	return sitecheck.Check{ID: id, Family: sitecheck.FamilyDisplay, Outcome: sitecheck.OutcomeFailed, Detail: detail, Examined: 1, Findings: findings}
}
