package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/mode"
	"github.com/vdibart/polis-cli/cli-go/pkg/sitecheck"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// One answer to "is this site valid?": /v1/site/validate (MCP's site_validate)
// keeps the setup check's fields and adds polis validate's own report for the
// site's files, the same one `polis validate` gives in the site's directory,
// with each check explained.
func TestSiteValidateGivesPolisValidatesReportExplained(t *testing.T) {
	s, h := queryRoutes(t)
	code, out := apiCall(t, h, "GET", "/v1/site/validate", mint(t, s), "")
	if code != http.StatusOK {
		t.Fatalf("validate = %d %v", code, out)
	}
	if out["status"] == nil {
		t.Error("the setup check's status is still answered")
	}

	raw, _ := json.Marshal(out)
	var ans struct {
		Report       *sitecheck.Report                      `json:"report"`
		Explanations map[string]sitecheck.Explanation       `json:"explanations"`
		Families     map[string]sitecheck.FamilyExplanation `json:"families"`
	}
	if err := json.Unmarshal(raw, &ans); err != nil || ans.Report == nil {
		t.Fatalf("want a report, got %v (%v)", out["report"], err)
	}
	if ans.Report.Form != sitecheck.FormLocal || ans.Report.Scope != sitecheck.ScopeSite {
		t.Errorf("want the local, site-wide form, got %s/%s", ans.Report.Form, ans.Report.Scope)
	}

	// The same checks polis validate runs on that directory.
	want := sitecheck.RunLocalWith(s.DataDir, sitecheck.StaticDSKeys(nil))
	if len(ans.Report.Checks) != len(want.Checks) {
		t.Errorf("the report has %d checks, polis validate %d", len(ans.Report.Checks), len(want.Checks))
	}
	for _, c := range ans.Report.Checks {
		if _, ok := ans.Explanations[c.ID]; !ok {
			t.Errorf("%s has no explanation", c.ID)
		}
		if _, ok := ans.Families[c.Family]; !ok {
			t.Errorf("family %s has no explanation", c.Family)
		}
	}
}

// A site whose files are not on a disk this instance can read (a remote
// instance's object store) gets no local report, and is told why and where to
// look instead: never a silent omission.
func TestSiteValidateSaysWhyThereIsNoReportWithoutADisk(t *testing.T) {
	s := newTestServer(t)
	if err := s.UseBackend(storage.Backend{Store: storage.NewObjectStore("")}); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	s.handleSiteValidate(w, httptest.NewRequest(http.MethodGet, "/v1/site/validate", nil))
	var ans map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	if ans["report"] != nil {
		t.Errorf("no disk, so no local report: %v", ans["report"])
	}
	why, _ := ans["report_unavailable"].(string)
	if !strings.Contains(why, "validate.polis.pub") {
		t.Errorf("the answer must say why, and where to look instead: %q", why)
	}
	if ans["status"] == nil {
		t.Error("the setup check is still answered")
	}
}

// ⛔ The discovery services site_validate asks come from the site's own
// witness set, so on a custodied or remote instance the request is guarded:
// it cannot reach the server's own network. A local instance keeps sitecheck's
// own client, as polis validate on the owner's machine does.
func TestSiteValidateAsksADiscoveryServiceOnlyAtAPublicAddressWhenNotLocal(t *testing.T) {
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{}"))
	}))
	defer inner.Close()

	s := &Server{Mode: mode.Custodied}
	hc := s.siteValidateClient()
	if hc == nil {
		t.Fatal("a custodied instance must use the guarded client, not sitecheck's own")
	}
	if resp, err := hc.Get(inner.URL); err == nil {
		resp.Body.Close()
		t.Fatalf("the guarded client reached a loopback address (%s)", inner.URL)
	}

	if (&Server{Mode: mode.Local}).siteValidateClient() != nil {
		t.Error("a local instance should keep sitecheck's own client")
	}
}
