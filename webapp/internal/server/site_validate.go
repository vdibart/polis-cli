package server

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/mode"
	"github.com/vdibart/polis-cli/cli-go/pkg/netguard"
	"github.com/vdibart/polis-cli/cli-go/pkg/site"
	"github.com/vdibart/polis-cli/cli-go/pkg/sitecheck"
)

// siteValidateAnswer is /v1/site/validate's answer: the setup check it always
// gave (is this a polis site at all: status, errors, site_info), and beside it
// polis validate's own report for the site's files, explained.
//
// ⭐ ONE ANSWER TO "IS THIS SITE VALID?" The CLI (`polis validate` in the
// site's directory), validate.polis.pub and an agent through MCP (this
// operation is the site_validate tool) all run cli-go's sitecheck. This one runs
// its LOCAL form, on the site's own files, so it also makes the checks the web
// cannot: key files, key permissions, the private policy, the bundle registry,
// agents' acts.
type siteValidateAnswer struct {
	*site.ValidationResult
	// Report is `polis validate --json` for the site's directory.
	Report *sitecheck.Report `json:"report,omitempty"`
	// ReportUnavailable says why there is no report, when there is none.
	ReportUnavailable string                                 `json:"report_unavailable,omitempty"`
	Explanations      map[string]sitecheck.Explanation       `json:"explanations,omitempty"`
	Families          map[string]sitecheck.FamilyExplanation `json:"families,omitempty"`
}

// noLocalFiles is why a site on a store with no filesystem gets no local report.
const noLocalFiles = "this instance keeps the site's files in a store with no directory to read, so polis validate's " +
	"checks of the files themselves cannot run here; https://validate.polis.pub checks what the site serves"

// siteValidateClient asks the discovery services a site's witness set names.
// Those addresses come from a file in the site, not from the operator, so on a
// custodied or remote instance the request goes through the guarded client
// (public addresses only, decided after DNS; a short timeout; a capped body),
// as validate.polis.pub's does: the server must not be turned against its own
// network. A local instance asks what its owner's site names, on their own
// machine, so nil keeps sitecheck's own client.
func (s *Server) siteValidateClient() *http.Client {
	if s.Mode == mode.Local || s.Mode == "" {
		return nil
	}
	return netguard.NewClient(netguard.Options{Timeout: 10 * time.Second, MaxBody: 1 << 20})
}

func (s *Server) handleSiteValidate(w http.ResponseWriter, r *http.Request) {
	st := s.Site()
	ans := siteValidateAnswer{ValidationResult: site.Validate(st)}

	if st.Store().Capabilities().RealPath {
		// NOT the storage interface: sitecheck's local form reads a directory,
		// as `polis validate` does on the owner's machine; the store says it
		// has one.
		dir, err := st.Store().RealPath("")
		if err == nil {
			reqID := RequestIDFromContext(r.Context())
			hc := s.siteValidateClient()
			ans.Report = sitecheck.RunLocalOptions(dir, sitecheck.LocalOptions{
				DSKeys:    sitecheck.NewDSKeyLookup(hc, reqID),
				DSRecords: sitecheck.NewDSRecordLookup(hc, reqID),
			})
		} else {
			ans.ReportUnavailable = noLocalFiles
		}
	} else {
		ans.ReportUnavailable = noLocalFiles
	}
	if ans.Report != nil {
		ans.Explanations = map[string]sitecheck.Explanation{}
		ans.Families = map[string]sitecheck.FamilyExplanation{}
		for _, c := range ans.Report.Checks {
			if e, ok := sitecheck.Explanations[c.ID]; ok {
				ans.Explanations[c.ID] = e
			}
			if f, ok := sitecheck.Families[c.Family]; ok {
				ans.Families[c.Family] = f
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(ans)
}
