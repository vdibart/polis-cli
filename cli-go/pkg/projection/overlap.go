package projection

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
)

// ⭐ ONE WEBSITE, TWO LISTINGS. A display website is not a polis site (see
// ConfirmationPath), but nothing stops its domain from also being registered
// with the discovery service as one: an earlier experiment that ran a polis
// instance at that address, say. The network then shows the person twice, once
// by their display domain and once as an empty site of the same name. The two
// checks here warn at the two moments that can notice it:
//
//   - adding a projection (RegisteredDisplay): is the website's domain a
//     registered polis site?
//   - registering a site (DisplayedBy): is the domain a live projection's
//     display website?
//
// ⛔ They warn; they never refuse, and nothing here unregisters anything. Only
// the owner of the other registration can remove it (a signed `polis
// unregister` from the instance holding its key). And when the discovery
// service cannot be asked, the check says it could not run and the action goes
// ahead: a lookup that failed is not a finding.
//
// ⭐ A domain and its www twin are one website, as validate's rule has it
// (WWWTwins): www.example.com registered while example.com is the display
// (or the other way round) is the same duplicate.

// overlapTimeout bounds one lookup: a warning must not hold up the action.
const overlapTimeout = 10 * time.Second

// maxOverlapBody caps a discovery service answer read here.
const maxOverlapBody = 256 << 10

// WWWTwins reports whether a and b (hosts or https origins) are one domain
// with and without "www.".
func WWWTwins(a, b string) bool {
	ha, hb := hostOf(a), hostOf(b)
	return ha != "" && hb != "" && (ha == "www."+hb || hb == "www."+ha)
}

// sameWebsite reports whether a and b are one domain or www twins.
func sameWebsite(a, b string) bool {
	ha, hb := hostOf(a), hostOf(b)
	return ha != "" && (ha == hb || WWWTwins(ha, hb))
}

// hostOf is the lower-case host of a host or an https origin.
func hostOf(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	return strings.TrimRight(s, "/")
}

// twinsOf is host and its www twin, host first.
func twinsOf(host string) []string {
	if strings.HasPrefix(host, "www.") {
		return []string{host, strings.TrimPrefix(host, "www.")}
	}
	return []string{host, "www." + host}
}

// OverlapCheck is what one of the two checks found.
type OverlapCheck struct {
	// Ran is false when the discovery service could not be asked; Problem
	// says why, and nothing was found either way.
	Ran     bool   `json:"ran"`
	Problem string `json:"problem,omitempty"`
	// Domains are the domains found: for RegisteredDisplay, the registered
	// polis sites at the website's domain or its www twin; for DisplayedBy,
	// the polis sites whose display website the domain is.
	Domains []string `json:"domains,omitempty"`
	// Warning is the sentence to show, with what to do; empty when there is
	// nothing to warn about.
	Warning string `json:"warning,omitempty"`
}

// Message is the sentence a surface shows: the warning, or why the check
// could not run, or "" when it ran and found nothing.
func (o OverlapCheck) Message() string {
	if o.Warning != "" {
		return o.Warning
	}
	return o.Problem
}

func dsGet(ctx context.Context, client *http.Client, u string, into any) error {
	if client == nil {
		client = &http.Client{Timeout: overlapTimeout}
	}
	ctx, cancel := context.WithTimeout(ctx, overlapTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("it could not be reached")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("it answered %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxOverlapBody)).Decode(into); err != nil {
		return errors.New("its answer did not parse")
	}
	return nil
}

func couldNotRun(what, dsURL, why string) OverlapCheck {
	if dsURL == "" {
		return OverlapCheck{Problem: "Could not check " + what + ": no discovery service is configured. Going ahead."}
	}
	return OverlapCheck{Problem: "Could not check " + what + " with the discovery service (" + why + "). Going ahead."}
}

// RegisteredDisplay asks the discovery service at dsURL whether origin's
// domain, or its www twin, is registered as a polis site of its own, other
// than source (this site). It is the check made when a projection is added.
func RegisteredDisplay(ctx context.Context, client *http.Client, dsURL, origin, source string) OverlapCheck {
	what := "whether " + hostOf(origin) + " is also registered as a polis site"
	dsURL = strings.TrimRight(strings.TrimSpace(dsURL), "/")
	if dsURL == "" {
		return couldNotRun(what, "", "")
	}
	self := hostOf(originOf(source))
	res := OverlapCheck{Ran: true}
	for _, host := range twinsOf(hostOf(origin)) {
		if host == self {
			continue
		}
		var body struct {
			IsRegistered bool   `json:"is_registered"`
			Domain       string `json:"domain"`
		}
		if err := dsGet(ctx, client, dsURL+"/v1/sites/check?domain="+url.QueryEscape(host), &body); err != nil {
			return couldNotRun(what, dsURL, err.Error())
		}
		if body.IsRegistered {
			d := hostOf(body.Domain)
			if d == "" {
				d = host
			}
			res.Domains = append(res.Domains, d)
		}
	}
	if len(res.Domains) > 0 {
		res.Warning = registeredDisplayWarning(hostOf(origin), res.Domains)
	}
	return res
}

func registeredDisplayWarning(website string, registered []string) string {
	var b strings.Builder
	for i, d := range registered {
		if i > 0 {
			b.WriteString("; ")
		}
		fmt.Fprintf(&b, "%s is also registered with the discovery service as a polis site of its own", d)
	}
	fmt.Fprintf(&b, ". So %s will be listed twice: as this site's own website, and as that separate (probably empty) site. "+
		"If that registration is left over from an earlier setup, its owner removes it with a signed `polis unregister`, "+
		"run on the polis instance that holds its key (with POLIS_BASE_URL=https://%s). "+
		"This warning does not stop you: authorising the website goes ahead either way.", website, registered[0])
	return b.String()
}

// DisplayedBy asks the discovery service at dsURL whether domain, or its www
// twin, is the display website of a live projection, naming each polis site
// it displays (other than domain itself). It is the check made before a site
// registers.
func DisplayedBy(ctx context.Context, client *http.Client, dsURL, domain string) OverlapCheck {
	host := hostOf(domain)
	what := "whether " + host + " is the display website of another polis site"
	dsURL = strings.TrimRight(strings.TrimSpace(dsURL), "/")
	if dsURL == "" {
		return couldNotRun(what, "", "")
	}
	res := OverlapCheck{Ran: true}
	seen := map[string]bool{}
	for _, h := range twinsOf(host) {
		var body struct {
			Projections []struct {
				Source  string `json:"source"`
				Display string `json:"display"`
			} `json:"projections"`
		}
		if err := dsGet(ctx, client, dsURL+"/v1/projections?display="+url.QueryEscape("https://"+h), &body); err != nil {
			return couldNotRun(what, dsURL, err.Error())
		}
		for _, p := range body.Projections {
			src := hostOf(originOf(p.Source))
			if src == "" {
				src = hostOf(p.Source)
			}
			if src == "" || sameWebsite(src, host) || seen[src] {
				continue
			}
			seen[src] = true
			res.Domains = append(res.Domains, src)
		}
	}
	sort.Strings(res.Domains)
	if len(res.Domains) > 0 {
		res.Warning = fmt.Sprintf("%s is the display website of the polis site %s (a projection witnessed by the discovery service). "+
			"Registering it as a polis site of its own lists the same person twice: once by that site shown at %s, and once as this site. "+
			"If %s is meant to be the website that shows %s, do not register it.",
			host, strings.Join(res.Domains, ", "), host, host, strings.Join(res.Domains, ", "))
	}
	return res
}
