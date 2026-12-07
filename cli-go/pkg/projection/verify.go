package projection

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/vdibart/polis-cli/cli-go/pkg/attestation"
	"github.com/vdibart/polis-cli/cli-go/pkg/sitecheck"
)

// ⭐ AUTHORISED DISPLAY NEEDS BOTH HALVES, CHECKED BY THE READER. VerifyDisplay
// decides, for any website, whether it is an authorised display of a polis
// site: its confirmation file names the site, AND the site's projection record
// names the website, verifies against the site's key (through its key
// history), and is not withdrawn. Either half alone proves nothing.
//
// ⛔ It proves which display the author authorised. It does not, and nothing
// built on it may claim to, stop anyone copying what the site publishes.

// Claim points at one source's projection record for an origin.
type Claim struct {
	Source    string // the source site's domain or base URL
	RecordURL string // the record's URL
}

// ClaimLookup finds the claims naming an origin (the discovery service's
// GET /v1/projections?display=). nil, or a lookup that fails, falls back to
// reading each named source's own published records.
type ClaimLookup func(ctx context.Context, origin string) ([]Claim, error)

// SourceVerdict is what was found for one source the website names.
type SourceVerdict struct {
	Source     string                      `json:"source"`
	RecordURL  string                      `json:"record_url,omitempty"`
	Status     attestation.SignatureStatus `json:"status,omitempty"`
	KeyUsed    *sitecheck.KeyUsed          `json:"key_used,omitempty"`
	Withdrawn  bool                        `json:"withdrawn,omitempty"`
	Authorised bool                        `json:"authorised"`
	Problem    string                      `json:"problem,omitempty"`
}

// DisplayVerdict is the whole answer for one website.
type DisplayVerdict struct {
	Origin string `json:"origin"`
	// File is the confirmation file's URL; Confirmed whether a well-formed
	// one was there.
	File      string          `json:"file"`
	Confirmed bool            `json:"confirmed"`
	Sources   []SourceVerdict `json:"sources"`
	// Authorised: at least one source has both halves.
	Authorised bool   `json:"authorised"`
	Problem    string `json:"problem,omitempty"`
}

const maxRecord = 256 << 10

// The bounds on one verification.
const (
	maxSources          = 20
	maxIndexRead        = 1 << 20
	maxRecordsPerSource = 50
)

func fetchBytes(ctx context.Context, client *http.Client, url string, max int64) ([]byte, error) {
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %d", url, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("%s is too large", url)
	}
	return b, nil
}

func sourceOrigin(s string) string {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	return originOf(s)
}

// VerifyDisplay checks website origin's two halves with client (netguard's on a
// server that fetches for strangers).
func VerifyDisplay(ctx context.Context, client *http.Client, origin string, lookup ClaimLookup) DisplayVerdict {
	v := DisplayVerdict{Origin: origin, File: origin + ConfirmationPath, Sources: []SourceVerdict{}}
	body, err := fetchBytes(ctx, client, v.File, maxConfirmation)
	if err != nil {
		v.Problem = "the website serves no confirmation file at " + ConfirmationPath
		return v
	}
	conf, err := ParseConfirmation(body)
	if err != nil {
		v.Problem = "the file at " + ConfirmationPath + " is not a confirmation file"
		return v
	}
	v.Confirmed = true
	if len(conf.Sources) == 0 {
		v.Problem = "the confirmation file names no site"
		return v
	}

	claims := map[string]string{} // source origin → record URL, from the lookup
	if lookup != nil {
		if found, err := lookup(ctx, origin); err == nil {
			for _, c := range found {
				claims[sourceOrigin(c.Source)] = c.RecordURL
			}
		}
	}
	fetch := func(u string) ([]byte, error) { return fetchBytes(ctx, client, u, maxRecord) }

	// ⛔ Bounded, because a stranger can ask validate.polis.pub to verify any
	// website: duplicates dropped, at most maxSources sources, and per source
	// at most one index read and maxRecordsPerSource records.
	done := map[string]bool{}
	for _, src := range conf.Sources {
		so := sourceOrigin(src.Site)
		if so == "" || done[so] {
			continue
		}
		done[so] = true
		if len(done) > maxSources {
			v.Problem = fmt.Sprintf("the website names more than %d sites; only the first %d were checked", maxSources, maxSources)
			break
		}
		sv := SourceVerdict{Source: so}
		recURL := claims[so]
		var rec *attestation.Record
		if recURL != "" {
			rec, sv.Problem = loadClaim(fetch, recURL, so, origin)
		} else {
			recURL, rec, sv.Problem = findClaim(ctx, client, fetch, so, origin)
		}
		sv.RecordURL = recURL
		if rec == nil {
			if sv.Problem == "" {
				sv.Problem = "the site has made no projection record naming this website"
			}
			v.Sources = append(v.Sources, sv)
			continue
		}
		iv := sitecheck.VerifyIssuedAttestation(rec, fetch)
		sv.Status, sv.KeyUsed = iv.Status, iv.KeyUsed
		if iv.Status != attestation.StatusValid {
			sv.Problem = "the site's projection record does not verify against its key (" + string(iv.Status) + ")"
			v.Sources = append(v.Sources, sv)
			continue
		}
		if rec.WithdrawnBy != "" && withdrawalVerifies(fetch, rec.WithdrawnBy, recURL, rec.Issuer) {
			sv.Withdrawn = true
			sv.Problem = "the site has withdrawn its authorisation"
			v.Sources = append(v.Sources, sv)
			continue
		}
		sv.Authorised = true
		v.Authorised = true
		v.Sources = append(v.Sources, sv)
	}
	if !v.Authorised && v.Problem == "" {
		v.Problem = "no site it names has authorised it"
	}
	return v
}

// loadClaim fetches one record and checks it says what a projection of origin
// by source must.
func loadClaim(fetch sitecheck.IssuerFetch, recURL, source, origin string) (*attestation.Record, string) {
	if originOf(recURL) != source {
		return nil, "the record is not on the site it claims to be from"
	}
	b, err := fetch(recURL)
	if err != nil {
		return nil, "the site's projection record could not be read"
	}
	rec, err := attestation.Parse(b)
	if err != nil {
		return nil, "the site's projection record is not an attestation"
	}
	if rec.Predicate != attestation.PredicateProjection || rec.Subject.ID != origin || sourceOrigin(rec.Issuer) != source {
		return nil, "the record is not this site's projection of this website"
	}
	if rec.Payload[attestation.ProjectionKeyScope] != attestation.ProjectionScopeDomain {
		return nil, "the record's scope is one this check does not read"
	}
	return rec, ""
}

// findClaim reads a source's own content index for a projection record naming
// origin (no discovery service needed): the newest that loads.
func findClaim(ctx context.Context, client *http.Client, fetch sitecheck.IssuerFetch, source, origin string) (string, *attestation.Record, string) {
	idx, err := fetchBytes(ctx, client, source+"/content/pub.polis.core/index.jsonl", maxIndexRead)
	if err != nil {
		return "", nil, "the site's records could not be read"
	}
	var paths []string
	sc := bufio.NewScanner(bytes.NewReader(idx))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		var e struct {
			Type string `json:"type"`
			Path string `json:"path"`
		}
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.Type == "attestation" && e.Path != "" {
			paths = append(paths, e.Path)
		}
	}
	for i, tried := len(paths)-1, 0; i >= 0 && tried < maxRecordsPerSource; i, tried = i-1, tried+1 {
		u := source + "/" + strings.TrimLeft(paths[i], "/")
		if rec, problem := loadClaim(fetch, u, source, origin); rec != nil && problem == "" {
			return u, rec, ""
		}
	}
	return "", nil, ""
}

// withdrawalVerifies follows a withdrawn_by pointer (which is NOT signed) and
// believes it only when the withdrawal it names is signed by the same issuer,
// verifies, and names the record.
func withdrawalVerifies(fetch sitecheck.IssuerFetch, withdrawalURL, recordURL, issuer string) bool {
	b, err := fetch(withdrawalURL)
	if err != nil {
		return false
	}
	w, err := attestation.Parse(b)
	if err != nil || w.Predicate != attestation.PredicateWithdrawal || w.Subject.ID != recordURL ||
		sourceOrigin(w.Issuer) != sourceOrigin(issuer) {
		return false
	}
	return sitecheck.VerifyIssuedAttestation(w, fetch).Status == attestation.StatusValid
}
