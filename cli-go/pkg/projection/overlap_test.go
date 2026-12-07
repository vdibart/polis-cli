package projection

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/attestation"
)

// fakeDS answers /v1/sites/check from registered (domains) and
// /v1/projections?display= from displayed (display origin -> source domains).
func fakeDS(t *testing.T, registered []string, displayed map[string][]string) *httptest.Server {
	t.Helper()
	reg := map[string]bool{}
	for _, d := range registered {
		reg[d] = true
	}
	ds := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/sites/check":
			d := r.URL.Query().Get("domain")
			_ = json.NewEncoder(w).Encode(map[string]any{"is_registered": reg[d], "domain": d})
		case "/v1/projections":
			disp := r.URL.Query().Get("display")
			var ps []map[string]string
			for _, src := range displayed[disp] {
				ps = append(ps, map[string]string{"source": src, "display": disp})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"projections": ps})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(ds.Close)
	return ds
}

// deadDS is a discovery service address nothing answers at.
func deadDS(t *testing.T) string {
	ds := httptest.NewServer(http.NotFoundHandler())
	u := ds.URL
	ds.Close()
	return u
}

func TestWWWTwinsIsOneDomainWithAndWithoutWWW(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"https://www.example.com", "https://example.com", true},
		{"example.com", "www.example.com", true},
		{"example.com", "example.com", false},
		{"www.example.com", "www.www.example.com", true},
		{"blog.example.com", "example.com", false},
		{"", "www.", false},
	} {
		if got := WWWTwins(c.a, c.b); got != c.want {
			t.Errorf("WWWTwins(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestRegisteredDisplayWarnsWhenTheWebsiteIsARegisteredSite(t *testing.T) {
	ds := fakeDS(t, []string{"www.danawrites.com"}, nil)
	got := RegisteredDisplay(context.Background(), nil, ds.URL, "https://www.danawrites.com", "https://dana.polis.pub")
	if !got.Ran || len(got.Domains) != 1 || got.Domains[0] != "www.danawrites.com" {
		t.Fatalf("check = %+v", got)
	}
	for _, want := range []string{"www.danawrites.com", "polis unregister", "holds its key", "goes ahead"} {
		if !strings.Contains(got.Warning, want) {
			t.Errorf("warning does not say %q: %s", want, got.Warning)
		}
	}
}

func TestRegisteredDisplayIsQuietWhenTheWebsiteIsNoSite(t *testing.T) {
	ds := fakeDS(t, []string{"someone-else.com"}, nil)
	got := RegisteredDisplay(context.Background(), nil, ds.URL, "https://vdibart.com", source)
	if !got.Ran || got.Warning != "" || got.Problem != "" || got.Message() != "" {
		t.Fatalf("check = %+v", got)
	}
}

func TestRegisteredDisplayCountsTheWWWTwinAsTheSameWebsite(t *testing.T) {
	ds := fakeDS(t, []string{"danawrites.com"}, nil)
	got := RegisteredDisplay(context.Background(), nil, ds.URL, "https://www.danawrites.com", "https://dana.polis.pub")
	if len(got.Domains) != 1 || got.Domains[0] != "danawrites.com" || !strings.Contains(got.Warning, "danawrites.com is also registered") {
		t.Fatalf("the bare twin was not found: %+v", got)
	}
	ds = fakeDS(t, []string{"www.vdibart.com"}, nil)
	if got := RegisteredDisplay(context.Background(), nil, ds.URL, "https://vdibart.com", source); len(got.Domains) != 1 {
		t.Fatalf("the www twin was not found: %+v", got)
	}
}

func TestRegisteredDisplayNeverWarnsAboutTheSiteItself(t *testing.T) {
	ds := fakeDS(t, []string{"example.com"}, nil)
	got := RegisteredDisplay(context.Background(), nil, ds.URL, "https://www.example.com", "https://example.com")
	if got.Warning != "" {
		t.Fatalf("warned about the source itself: %+v", got)
	}
}

func TestRegisteredDisplaySaysItCouldNotRunWhenTheServiceIsUnreachable(t *testing.T) {
	got := RegisteredDisplay(context.Background(), nil, deadDS(t), "https://vdibart.com", source)
	if got.Ran || got.Warning != "" || !strings.Contains(got.Problem, "Could not check") || !strings.Contains(got.Problem, "Going ahead") {
		t.Fatalf("check = %+v", got)
	}
	if got := RegisteredDisplay(context.Background(), nil, "", "https://vdibart.com", source); got.Ran || !strings.Contains(got.Problem, "no discovery service") {
		t.Fatalf("no service = %+v", got)
	}
}

// ⭐ Moment one: Add warns and goes ahead.
func TestAddWarnsWhenTheWebsiteIsARegisteredSiteAndStillAuthorises(t *testing.T) {
	ds := fakeDS(t, []string{"www.vdibart.com"}, nil)
	s := newSite(t)
	s.Discovery = &attestation.DiscoveryConfig{DiscoveryURL: ds.URL}
	d := displays{"vdibart.com": serves(string(ConfirmationFor(source)))}
	out, _, err := Add(context.Background(), s, d.client(), "vdibart.com")
	if err != nil || !out.Created {
		t.Fatalf("Add = %+v, %v", out, err)
	}
	if len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], "polis unregister") || out.SiteCheck == nil || !out.SiteCheck.Ran {
		t.Fatalf("no warning: %+v", out)
	}
	// Already authorised: the answer still carries it.
	again, _, err := Add(context.Background(), s, d.client(), "vdibart.com")
	if err != nil || again.Created || len(again.Warnings) != 1 {
		t.Fatalf("again = %+v, %v", again, err)
	}
}

func TestAddWithNoRegisteredSiteCarriesNoWarning(t *testing.T) {
	ds := fakeDS(t, nil, nil)
	s := newSite(t)
	s.Discovery = &attestation.DiscoveryConfig{DiscoveryURL: ds.URL}
	d := displays{"vdibart.com": serves(string(ConfirmationFor(source)))}
	out, _, err := Add(context.Background(), s, d.client(), "vdibart.com")
	if err != nil || !out.Created || len(out.Warnings) != 0 {
		t.Fatalf("Add = %+v, %v", out, err)
	}
}

func TestAddGoesAheadWhenTheServiceIsUnreachableAndSaysTheCheckDidNotRun(t *testing.T) {
	s := newSite(t)
	s.Discovery = &attestation.DiscoveryConfig{DiscoveryURL: deadDS(t)}
	d := displays{"vdibart.com": serves(string(ConfirmationFor(source)))}
	out, _, err := Add(context.Background(), s, d.client(), "vdibart.com")
	if err != nil || !out.Created {
		t.Fatalf("Add = %+v, %v", out, err)
	}
	if len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], "Could not check") || out.SiteCheck.Ran {
		t.Fatalf("the unrun check was not said: %+v", out)
	}
}

// ⭐ Moment two: registering a site that is someone's display website.
func TestDisplayedByNamesTheSiteADomainDisplays(t *testing.T) {
	ds := fakeDS(t, nil, map[string][]string{"https://www.danawrites.com": {"dana.polis.pub"}})
	got := DisplayedBy(context.Background(), nil, ds.URL, "www.danawrites.com")
	if !got.Ran || len(got.Domains) != 1 || got.Domains[0] != "dana.polis.pub" || !strings.Contains(got.Warning, "dana.polis.pub") {
		t.Fatalf("check = %+v", got)
	}
}

func TestDisplayedByIsQuietForADomainNoProjectionNames(t *testing.T) {
	ds := fakeDS(t, nil, map[string][]string{"https://other.com": {"bob.polis.pub"}})
	if got := DisplayedBy(context.Background(), nil, ds.URL, "vdibart.com"); !got.Ran || got.Message() != "" {
		t.Fatalf("check = %+v", got)
	}
}

func TestDisplayedByCountsTheWWWTwinAsTheSameWebsite(t *testing.T) {
	ds := fakeDS(t, nil, map[string][]string{"https://www.danawrites.com": {"dana.polis.pub"}})
	if got := DisplayedBy(context.Background(), nil, ds.URL, "danawrites.com"); len(got.Domains) != 1 {
		t.Fatalf("the www twin's projection was not found: %+v", got)
	}
	ds = fakeDS(t, nil, map[string][]string{"https://example.com": {"alice.polis.pub"}})
	if got := DisplayedBy(context.Background(), nil, ds.URL, "www.example.com"); len(got.Domains) != 1 {
		t.Fatalf("the bare twin's projection was not found: %+v", got)
	}
}

func TestDisplayedBySaysItCouldNotRunWhenTheServiceIsUnreachable(t *testing.T) {
	got := DisplayedBy(context.Background(), nil, deadDS(t), "vdibart.com")
	if got.Ran || got.Warning != "" || !strings.Contains(got.Problem, "Could not check") {
		t.Fatalf("check = %+v", got)
	}
}
