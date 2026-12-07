package server

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/attestation"
	"github.com/vdibart/polis-cli/cli-go/pkg/projection"
)

type projectionRT func(*http.Request) (*http.Response, error)

func (f projectionRT) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// displayWebsite stands in for the owner's own website: it serves body at the
// confirmation path for host, and nothing for any other host.
func displayWebsite(host, body string) *http.Client {
	return &http.Client{Transport: projectionRT(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != host {
			return nil, errors.New("no such host")
		}
		w := httptest.NewRecorder()
		if r.URL.Path == projection.ConfirmationPath {
			_, _ = w.WriteString(body)
		} else {
			http.NotFound(w, r)
		}
		return w.Result(), nil
	})}
}

// ⭐ An agent sets a website up; the owner signs it. A read-scoped token lists
// and checks; authorising and withdrawing need the owner's own token, and
// authorising happens only once the website's file names this site.
func TestProjectionsThroughTheAPI(t *testing.T) {
	s, h := queryRoutes(t)
	site := strings.TrimRight(s.GetBaseURL(), "/")
	s.projectionHTTP = displayWebsite("vdibart.com", string(projection.ConfirmationFor(site)))
	owner := mint(t, s)
	agent := mint(t, s, "read")

	if code, body := apiCall(t, h, "GET", "/v1/site/projections", agent, ""); code != 200 || len(body["projections"].([]any)) != 0 {
		t.Fatalf("list = %d %v", code, body)
	}
	code, body := apiCall(t, h, "POST", "/v1/site/projections/check", agent, `{"domain":"vdibart.com"}`)
	if code != 200 || body["confirmed"] != true {
		t.Fatalf("an agent's check = %d %v", code, body)
	}
	code, body = apiCall(t, h, "POST", "/v1/site/projections/check", agent, `{"domain":"elsewhere.example"}`)
	if code != 200 || body["confirmed"] != false || body["problem"] == "" || !strings.Contains(body["expected"].(string), site) {
		t.Fatalf("a check of an unconfirmed website = %d %v", code, body)
	}

	// The agent cannot authorise.
	if code, _ := apiCall(t, h, "POST", "/v1/site/projections", agent, `{"domain":"vdibart.com"}`); code != http.StatusForbidden && code != http.StatusUnauthorized {
		t.Fatalf("an agent authorised a website: %d", code)
	}
	if n := projectionRecords(s); n != 0 {
		t.Fatalf("a refused authorisation signed %d projection records", n)
	}

	// The owner cannot authorise a website that has not confirmed.
	if code, body := apiCall(t, h, "POST", "/v1/site/projections", owner, `{"domain":"elsewhere.example"}`); code != http.StatusConflict || !strings.Contains(fmtBody(body), "has not confirmed") {
		t.Fatalf("authorising an unconfirmed website = %d %v", code, body)
	}

	code, body = apiCall(t, h, "POST", "/v1/site/projections", owner, `{"domain":"https://vdibart.com/"}`)
	if code != 200 && code != 201 {
		t.Fatalf("owner authorises = %d %v", code, body)
	}
	if body["created"] != true {
		t.Fatalf("not created: %v", body)
	}
	code, body = apiCall(t, h, "GET", "/v1/site/projections", agent, "")
	list := body["projections"].([]any)
	if code != 200 || len(list) != 1 || list[0].(map[string]any)["domain"] != "https://vdibart.com" {
		t.Fatalf("list after authorising = %d %v", code, body)
	}

	if code, _ := apiCall(t, h, "POST", "/v1/site/projections/remove", agent, `{"domain":"vdibart.com"}`); code != http.StatusForbidden && code != http.StatusUnauthorized {
		t.Fatalf("an agent withdrew a website: %d", code)
	}
	code, body = apiCall(t, h, "POST", "/v1/site/projections/remove", owner, `{"domain":"vdibart.com"}`)
	if code != 200 || body["withdrawal_url"] == "" {
		t.Fatalf("owner withdraws = %d %v", code, body)
	}
	if _, body := apiCall(t, h, "GET", "/v1/site/projections", owner, ""); len(body["projections"].([]any)) != 0 {
		t.Fatalf("still listed after withdrawal: %v", body)
	}
	if code, _ := apiCall(t, h, "POST", "/v1/site/projections/check", agent, `{"domain":"http://vdibart.com"}`); code != http.StatusBadRequest {
		t.Errorf("an http website was accepted: %d", code)
	}
}

func projectionRecords(s *Server) int {
	recs, _ := attestation.List(s.Site())
	n := 0
	for _, r := range recs {
		if r.Predicate == attestation.PredicateProjection {
			n++
		}
	}
	return n
}

func fmtBody(b map[string]any) string { return fmt.Sprint(b) }

// A website whose domain (here its www twin) is also registered as a polis
// site of its own: check and add both say so, name it and how it is removed,
// and the add goes ahead. A discovery service that cannot answer is said too.
func TestProjectionAddWarnsWhenTheWebsiteIsARegisteredSite(t *testing.T) {
	s, h := queryRoutes(t)
	site := strings.TrimRight(s.GetBaseURL(), "/")
	s.projectionHTTP = displayWebsite("vdibart.com", string(projection.ConfirmationFor(site)))
	ds := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d := r.URL.Query().Get("domain")
		_, _ = fmt.Fprintf(w, `{"is_registered": %v, "domain": %q}`, d == "www.vdibart.com", d)
	}))
	defer ds.Close()
	s.DiscoveryURL = ds.URL
	owner := mint(t, s)
	agent := mint(t, s, "read")

	code, body := apiCall(t, h, "POST", "/v1/site/projections/check", agent, `{"domain":"vdibart.com"}`)
	sc, _ := body["site_check"].(map[string]any)
	if code != 200 || body["confirmed"] != true || sc == nil || !strings.Contains(fmt.Sprint(sc["warning"]), "www.vdibart.com") {
		t.Fatalf("check = %d %v", code, body)
	}
	code, body = apiCall(t, h, "POST", "/v1/site/projections", owner, `{"domain":"vdibart.com"}`)
	warnings, _ := body["warnings"].([]any)
	if code != 200 || body["created"] != true || len(warnings) != 1 || !strings.Contains(fmt.Sprint(warnings[0]), "polis unregister") {
		t.Fatalf("add = %d %v", code, body)
	}
	if n := projectionRecords(s); n != 1 {
		t.Fatalf("the warning stopped the add: %d records", n)
	}

	ds.Close()
	code, body = apiCall(t, h, "POST", "/v1/site/projections/check", agent, `{"domain":"vdibart.com"}`)
	sc, _ = body["site_check"].(map[string]any)
	if code != 200 || sc == nil || sc["ran"] != false || !strings.Contains(fmt.Sprint(sc["problem"]), "Could not check") {
		t.Fatalf("check with the service down = %d %v", code, body)
	}
}
