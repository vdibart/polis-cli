// Package projection is a site's remote projections: other origins that
// display the site's content, each authorised by the site and confirmed by the
// origin.
//
// A site's owner may build their own website that reads the site's published
// files and renders them their own way. Two halves make that display the
// author's, provably:
//
//   - the SOURCE's half: a signed pub.polis.attestation.projection record
//     naming the display origin (issued here, registered with the discovery
//     service, which witnesses it);
//   - the DISPLAY's half: an unsigned file the origin serves at
//     ConfirmationPath, naming the source.
//
// ⭐ CHECK, THEN ISSUE. Add issues the record only after it has found the
// origin's file naming this site, so a witnessed record means the origin had
// confirmed when the source signed. The check is the one fetch: nothing here
// fetches on a stranger's behalf, and the discovery service never fetches the
// origin at all.
//
// ⛔ It proves which copy the author authorised. It does not stop anyone
// copying public content; nothing may say it does.
package projection

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/vdibart/polis-cli/cli-go/pkg/attestation"
	"github.com/vdibart/polis-cli/cli-go/pkg/discovery"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// ConfirmationPath is where a display origin serves its half.
//
// ⛔ Never a .well-known/polis: every polis tool reads that document as "this
// origin is a polis site", and a display site is not one.
const ConfirmationPath = "/.well-known/polis-projection"

// ConfirmationVersion is the file's `v`.
const ConfirmationVersion = "pub.polis.projection.v1"

// maxConfirmation caps the file read: it names a few sites.
const maxConfirmation = 64 << 10

// Confirmation is the display origin's file.
//
// ⭐ "posts" is the website's LANDING ROUTE for redirected post pages (plan
// S33/O14): while a site is projected, polis.pub serves none of its post
// pages and sends a request for one to <website><route>?source=<the post's
// signed source URL>, where the website (the polis SDK) maps it to its own
// address for the post. It may be set for every source (top level) or for one
// (on a source entry); the more specific wins (Vincent, 2026-11-28). With
// none, the redirect goes to the website's home page.
type Confirmation struct {
	V       string   `json:"v"`
	Posts   string   `json:"posts,omitempty"`
	Sources []Source `json:"sources"`
}

// Source is one site the website displays: an address, or an object with its
// own landing route. It reads both forms and writes the short one when it can.
type Source struct {
	Site  string `json:"site"`
	Posts string `json:"posts,omitempty"`
}

func (s *Source) UnmarshalJSON(b []byte) error {
	var str string
	if json.Unmarshal(b, &str) == nil {
		*s = Source{Site: str}
		return nil
	}
	type plain Source
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*s = Source(p)
	return nil
}

func (s Source) MarshalJSON() ([]byte, error) {
	if s.Posts == "" {
		return json.Marshal(s.Site)
	}
	type plain Source
	return json.Marshal(plain(s))
}

// ConfirmationFor is the file a display origin serves to confirm sources.
func ConfirmationFor(sources ...string) []byte {
	c := Confirmation{V: ConfirmationVersion}
	for _, s := range sources {
		c.Sources = append(c.Sources, Source{Site: s})
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return append(b, '\n')
}

// PostsRoute is the landing route for source's redirected post pages: the
// source entry's own, else the file's, else "". A route must be a path on
// the website ("/…", never "//…" or anything with a scheme); one that is not
// is ignored.
func (c *Confirmation) PostsRoute(source string) string {
	want := originOf(source)
	route := ""
	for _, s := range c.Sources {
		if originOf(s.Site) == want && s.Posts != "" {
			route = s.Posts
		}
	}
	if route == "" {
		route = c.Posts
	}
	if !strings.HasPrefix(route, "/") || strings.HasPrefix(route, "//") || strings.ContainsAny(route, "\\?#") {
		return ""
	}
	return route
}

// ParseConfirmation reads a confirmation file. Tolerant: members it does not
// know are ignored, and a later v1-family version is read the same way.
func ParseConfirmation(raw []byte) (*Confirmation, error) {
	var c Confirmation
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("not a confirmation file: %w", err)
	}
	if !strings.HasPrefix(c.V, "pub.polis.projection.") {
		return nil, fmt.Errorf("not a confirmation file: v is %q, want %q", c.V, ConfirmationVersion)
	}
	return &c, nil
}

// Names reports whether the file names source (a site's base URL), compared
// as origins: scheme and host, case-insensitively, with no trailing slash.
func (c *Confirmation) Names(source string) bool {
	want := originOf(source)
	if want == "" {
		return false
	}
	for _, s := range c.Sources {
		if originOf(s.Site) == want {
			return true
		}
	}
	return false
}

func originOf(s string) string {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
}

// ErrNotAnOrigin is returned for a display address that is not an https origin.
var ErrNotAnOrigin = errors.New("not a website address")

// NormalizeDomain turns what an owner types ("vdibart.com",
// "https://vdibart.com/", "VDIBART.com") into the origin a projection names
// ("https://vdibart.com"). It refuses anything with a path, port, query, user
// or a scheme other than https, rather than trimming them away.
func NormalizeDomain(in string) (string, error) {
	s := strings.TrimSpace(in)
	if s == "" {
		return "", fmt.Errorf("%w: give a domain, e.g. example.com", ErrNotAnOrigin)
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("%w: %q", ErrNotAnOrigin, in)
	}
	if u.Scheme != "https" {
		return "", fmt.Errorf("%w: %q must be https", ErrNotAnOrigin, in)
	}
	if u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || u.Port() != "" {
		return "", fmt.Errorf("%w: %q must be just a domain, with no path or port", ErrNotAnOrigin, in)
	}
	origin := "https://" + strings.ToLower(u.Hostname())
	if !attestation.IsDisplayOrigin(origin) {
		return "", fmt.Errorf("%w: %q", ErrNotAnOrigin, in)
	}
	return origin, nil
}

// CheckResult is what a check of a display origin found.
type CheckResult struct {
	// Domain is the origin checked.
	Domain string `json:"domain"`
	// File is the URL that was fetched.
	File string `json:"file"`
	// Expected is the file the origin should serve, to show the owner.
	Expected string `json:"expected"`
	// Found is whether a well-formed confirmation file was there.
	Found bool `json:"found"`
	// Confirmed is whether it names this site.
	Confirmed bool `json:"confirmed"`
	// Problem says, in a sentence, why it is not confirmed.
	Problem string `json:"problem,omitempty"`
}

// FetchConfirmation reads origin's confirmation file with client, never
// following a redirect.
func FetchConfirmation(ctx context.Context, client *http.Client, origin string) (*Confirmation, error) {
	b, err := fetchBytes(ctx, client, origin+ConfirmationPath, maxConfirmation)
	if err != nil {
		return nil, err
	}
	return ParseConfirmation(b)
}

// Check fetches origin's confirmation file with client and says whether it
// names source. It never follows a redirect: another host must not be able to
// confirm in the origin's name.
func Check(ctx context.Context, client *http.Client, origin, source string) CheckResult {
	res := CheckResult{Domain: origin, File: origin + ConfirmationPath, Expected: string(ConfirmationFor(strings.TrimRight(source, "/")))}
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, res.File, nil)
	if err != nil {
		res.Problem = "that address could not be asked"
		return res
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		res.Problem = "the website could not be reached"
		return res
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			res.Problem = fmt.Sprintf("%s redirects; it must be served at that address itself", ConfirmationPath)
		} else {
			res.Problem = fmt.Sprintf("the website answered %d for %s", resp.StatusCode, ConfirmationPath)
		}
		return res
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxConfirmation+1))
	if err != nil || len(body) > maxConfirmation {
		res.Problem = "the file could not be read"
		return res
	}
	conf, err := ParseConfirmation(body)
	if err != nil {
		res.Problem = "the file there is not a confirmation file"
		return res
	}
	res.Found = true
	if !conf.Names(source) {
		res.Problem = "the file there does not name this site"
		return res
	}
	res.Confirmed = true
	return res
}

// Projection is one live (not withdrawn) projection this site has authorised.
type Projection struct {
	Domain         string `json:"domain"`
	Scope          string `json:"scope"`
	AttestationID  string `json:"attestation_id"`
	AttestationURL string `json:"attestation_url"`
	Asserted       string `json:"asserted"`
}

// List returns the site's live projections, one per origin, newest first.
func List(site storage.Site, baseURL string) ([]Projection, error) {
	recs, err := attestation.List(site)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []Projection
	for i := len(recs) - 1; i >= 0; i-- {
		r := recs[i]
		if r.Predicate != attestation.PredicateProjection || r.WithdrawnBy != "" || seen[r.Subject.ID] {
			continue
		}
		seen[r.Subject.ID] = true
		id := attestation.ID(r)
		out = append(out, Projection{
			Domain:         r.Subject.ID,
			Scope:          r.Payload[attestation.ProjectionKeyScope],
			AttestationID:  id,
			AttestationURL: attestation.RecordURL(baseURL, id),
			Asserted:       r.Asserted,
		})
	}
	return out, nil
}

// Find returns the live projection for origin, or nil.
func Find(site storage.Site, baseURL, origin string) (*Projection, error) {
	all, err := List(site, baseURL)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].Domain == origin {
			return &all[i], nil
		}
	}
	return nil, nil
}

// ErrNotConfirmed is returned by Add when the origin has not confirmed.
var ErrNotConfirmed = errors.New("the website has not confirmed")

// Signer issues and registers records with the site's key. The host supplies
// it: the key, the site's base URL, and how to reach the discovery service.
type Signer struct {
	Site       storage.Site
	BaseURL    string
	PrivateKey []byte
	// Discovery, when set, registers each record it issues. Registration is
	// best effort: the record is already signed and on disk, and a failure is
	// returned as Registered=false with its error, never as a failed Add.
	Discovery *attestation.DiscoveryConfig
}

// Outcome is what Add or Remove did.
type Outcome struct {
	Projection *Projection `json:"projection,omitempty"`
	// Created is false when Add found the origin already authorised.
	Created bool `json:"created"`
	// Registered reports whether the record reached the discovery service.
	Registered  bool   `json:"registered"`
	RegisterErr string `json:"register_error,omitempty"`
	// Withdrawal is the withdrawal Remove issued.
	WithdrawalURL string `json:"withdrawal_url,omitempty"`
	// SiteCheck is Add's ask of the discovery service: is the website's
	// domain (or its www twin) also registered as a polis site of its own?
	SiteCheck *OverlapCheck `json:"site_check,omitempty"`
	// Warnings are sentences for the owner (and their agent) to read: what
	// SiteCheck found, or that it could not run. They never stop the add.
	Warnings []string `json:"warnings,omitempty"`
}

// CheckRegisteredSite is Add's check that the website's domain is not also a
// registered polis site, through the signer's discovery service.
func (s Signer) CheckRegisteredSite(ctx context.Context, origin string) OverlapCheck {
	var dsURL string
	var hc *http.Client
	if s.Discovery != nil {
		dsURL, hc = s.Discovery.DiscoveryURL, s.Discovery.HTTPClient
	}
	return RegisteredDisplay(ctx, hc, dsURL, origin, s.BaseURL)
}

func (o *Outcome) noteSiteCheck(c OverlapCheck) {
	o.SiteCheck = &c
	if m := c.Message(); m != "" {
		o.Warnings = append(o.Warnings, m)
	}
}

// Add checks origin's confirmation and, only when it names this site, issues
// the projection record (or returns the live one already there) and registers
// it. The check result comes back either way, for the caller to show. It also
// asks the discovery service whether the website's domain is registered as a
// polis site of its own, and puts what it found in the outcome's Warnings.
func Add(ctx context.Context, s Signer, client *http.Client, domain string) (*Outcome, CheckResult, error) {
	origin, err := NormalizeDomain(domain)
	if err != nil {
		return nil, CheckResult{}, err
	}
	if existing, err := Find(s.Site, s.BaseURL, origin); err != nil {
		return nil, CheckResult{}, err
	} else if existing != nil {
		out := &Outcome{Projection: existing}
		out.noteSiteCheck(s.CheckRegisteredSite(ctx, origin))
		return out, CheckResult{Domain: origin, Found: true, Confirmed: true}, nil
	}
	check := Check(ctx, client, origin, s.BaseURL)
	if !check.Confirmed {
		return nil, check, fmt.Errorf("%w: %s", ErrNotConfirmed, check.Problem)
	}
	// A record issued in the same second as an earlier, now withdrawn one for
	// this origin would share its id; Issue stamps the time itself so that it
	// can wait that second out rather than overwrite the withdrawn record.
	rec := &attestation.Record{
		Issuer:    strings.TrimRight(s.BaseURL, "/"),
		Predicate: attestation.PredicateProjection,
		Subject:   attestation.Subject{Type: attestation.SubjectURI, ID: origin},
		Payload:   map[string]string{attestation.ProjectionKeyScope: attestation.ProjectionScopeDomain},
	}
	id, err := attestation.Issue(s.Site, rec, s.PrivateKey)
	if err != nil {
		return nil, check, err
	}
	out := &Outcome{Created: true, Projection: &Projection{
		Domain: origin, Scope: attestation.ProjectionScopeDomain, AttestationID: id,
		AttestationURL: attestation.RecordURL(s.BaseURL, id), Asserted: rec.Asserted,
	}}
	out.Registered, out.RegisterErr = s.register(rec, id)
	// Warn, never refuse: the record is issued either way (see overlap.go).
	out.noteSiteCheck(s.CheckRegisteredSite(ctx, origin))
	return out, check, nil
}

// ErrNoProjection is returned by Remove when origin is not authorised.
var ErrNoProjection = errors.New("that website is not one of this site's displays")

// Remove withdraws origin's live projection and registers the withdrawal.
// Nothing is deleted: the record stays, retracted by a signed withdrawal.
func Remove(s Signer, domain string) (*Outcome, error) {
	origin, err := NormalizeDomain(domain)
	if err != nil {
		return nil, err
	}
	p, err := Find(s.Site, s.BaseURL, origin)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, ErrNoProjection
	}
	wid, err := attestation.Withdraw(s.Site, p.AttestationID, s.PrivateKey)
	if err != nil {
		return nil, err
	}
	out := &Outcome{Projection: p, WithdrawalURL: attestation.RecordURL(s.BaseURL, wid)}
	if w, err := attestation.Load(s.Site, wid); err == nil {
		out.Registered, out.RegisterErr = s.register(w, wid)
	}
	return out, nil
}

func (s Signer) register(r *attestation.Record, id string) (bool, string) {
	if s.Discovery == nil || s.Discovery.DiscoveryURL == "" {
		return false, ""
	}
	cfg := *s.Discovery
	if !cfg.Site.Valid() {
		cfg.Site = s.Site
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = s.BaseURL
	}
	// ⚠️ Register returns nil WITHOUT sending when the site is not registered
	// with that service; a silent nil must not be reported as registered.
	if !discovery.IsRegisteredLocally(cfg.Site, cfg.DiscoveryURL) {
		return false, ""
	}
	if err := attestation.Register(r, id, s.PrivateKey, &cfg); err != nil {
		return false, err.Error()
	}
	return true, ""
}

// RedirectTarget is where a request for one of source's post pages goes while
// it is projected to origin: the website's landing route with the post's
// signed source URL, or its home page when the website names no route. It is
// always on origin.
func RedirectTarget(origin string, conf *Confirmation, source, postSourceURL string) string {
	route := ""
	if conf != nil {
		route = conf.PostsRoute(source)
	}
	if route == "" {
		return origin + "/"
	}
	return origin + route + "?source=" + url.QueryEscape(postSourceURL)
}
