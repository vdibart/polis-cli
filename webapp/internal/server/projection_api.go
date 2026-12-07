package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/apidesc"
	"github.com/vdibart/polis-cli/cli-go/pkg/attestation"
	"github.com/vdibart/polis-cli/cli-go/pkg/mode"
	"github.com/vdibart/polis-cli/cli-go/pkg/netguard"
	"github.com/vdibart/polis-cli/cli-go/pkg/ops"
	"github.com/vdibart/polis-cli/cli-go/pkg/projection"
	"github.com/vdibart/polis-cli/webapp/internal/api"
)

// The site's remote projections as /v1 operations: other websites that display
// this site's content, each confirmed by the website (a file it serves) and
// authorised by this site (a signed projection record, registered with the
// discovery service, which witnesses it). One implementation, pkg/projection,
// which `polis projection` calls too.
//
// ⭐ AN AGENT SETS IT UP; THE OWNER SIGNS IT (Vincent, 2026-11-26). Listing and
// checking a website are open to a read-scoped token, so a connected agent can
// do every step but one. Authorising (which signs a statement that a website
// speaks for the owner) and withdrawing are OwnerOnly: the owner's own sign-in
// or full token.
//
// ⭐ CHECK, THEN ISSUE: add re-checks the website's file itself, whatever a
// caller says it found.

const projectionsPath = sitePath + "/projections"

func (s *Server) projectionRoutes() []api.HostRoute {
	domainIn := apidesc.Object(map[string]any{
		"domain": apidesc.String("The website, e.g. example.com (https, no path)."),
	}, "domain")
	return []api.HostRoute{
		{Op: apidesc.Operation{
			Type: "pub.polis.site", Action: "projections", Title: "See the websites that display your site", Method: "GET", Path: projectionsPath,
			Summary: "List the websites authorised to display this site",
			Description: "The other websites this site has authorised to display its content: each a signed " +
				"projection record naming the website, not withdrawn. Read scope.",
			Auth: apidesc.AuthOwner, Scope: apidesc.ScopeRead,
		}, Serve: s.handleProjectionList},
		{Op: apidesc.Operation{
			Type: "pub.polis.site", Action: "check_projection", Title: "Check a website that displays your site", Method: "POST", Path: projectionsPath + "/check",
			Summary: "Check whether a website has confirmed it displays this site",
			Description: "Fetches the website's /.well-known/polis-projection once and says whether it names this " +
				"site, and if not why, with the exact file to serve. Beside it, site_check: whether the discovery " +
				"service has the website's domain (or its www twin) registered as a polis site of its own, which " +
				"would list the owner twice; its warning says how that registration is removed, and a check that " +
				"could not run says so. Changes nothing. Read scope, so a " +
				"connected agent can set a website up; authorising it is the owner's (site.add_projection).",
			Input: domainIn,
			Auth:  apidesc.AuthOwner, Scope: apidesc.ScopeRead,
		}, Serve: s.handleProjectionCheck},
		{Op: apidesc.Operation{
			Type: "pub.polis.site", Action: "add_projection", Title: "Authorise a website to display your site", Method: "POST", Path: projectionsPath,
			Summary: "Authorise a website to display this site",
			Description: "Checks the website's /.well-known/polis-projection again and, only if it names this " +
				"site, signs a projection record naming the website and registers it with the discovery " +
				"service, which witnesses it. Already authorised: answers the live record. The answer's warnings " +
				"(and site_check) say whether the website's domain or its www twin is also registered as a polis " +
				"site of its own, and how that registration is removed; a warning never stops the add. It proves which " +
				"display the owner authorised; it does not stop anyone copying public content. Owner only: " +
				"the owner's own sign-in or full token.",
			Input: domainIn,
			Auth:  apidesc.AuthOwner, Scope: apidesc.ScopeFull, OwnerOnly: true,
			Write: true, Signs: true,
		}, Serve: s.handleProjectionAdd},
		{Op: apidesc.Operation{
			Type: "pub.polis.site", Action: "remove_projection", Title: "Withdraw a website's authorisation", Method: "POST", Path: projectionsPath + "/remove",
			Summary: "Withdraw a website's authorisation to display this site",
			Description: "Signs a withdrawal of the website's projection record and registers it. Nothing is " +
				"deleted: the record stays, retracted. Owner only.",
			Input: domainIn,
			Auth:  apidesc.AuthOwner, Scope: apidesc.ScopeFull, OwnerOnly: true,
			Write: true, Signs: true, Destructive: true,
		}, Serve: s.handleProjectionRemove},
	}
}

// projectionClient fetches a website's confirmation file. On a custodied or
// remote instance it is the guarded client: the address is typed by someone
// over the network, and the server must not be turned against its own
// network. A local instance fetches what its owner typed on their machine.
func (s *Server) projectionClient() *http.Client {
	if s.projectionHTTP != nil { // tests
		return s.projectionHTTP
	}
	if s.Mode == mode.Local || s.Mode == "" {
		return &http.Client{Timeout: 10 * time.Second}
	}
	return netguard.NewClient(netguard.Options{Timeout: 10 * time.Second, MaxBody: 64 << 10})
}

func (s *Server) projectionSigner() projection.Signer {
	sig := projection.Signer{Site: s.Site(), BaseURL: strings.TrimRight(s.GetBaseURL(), "/"), PrivateKey: s.PrivateKey}
	if s.DiscoveryURL != "" {
		sig.Discovery = &attestation.DiscoveryConfig{
			DiscoveryURL: s.DiscoveryURL, BaseURL: s.GetBaseURL(), Site: s.Site(), HTTPClient: s.SharedHTTPClient,
		}
	}
	return sig
}

func readDomain(w http.ResponseWriter, r *http.Request) (string, bool) {
	var req struct {
		Domain string `json:"domain"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil || strings.TrimSpace(req.Domain) == "" {
		writeJSONError(w, http.StatusBadRequest, `body must be JSON: {"domain": "example.com"}`)
		return "", false
	}
	origin, err := projection.NormalizeDomain(req.Domain)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return "", false
	}
	return origin, true
}

func (s *Server) handleProjectionList(w http.ResponseWriter, r *http.Request) {
	list, err := projection.List(s.Site(), strings.TrimRight(s.GetBaseURL(), "/"))
	if err != nil {
		s.LogError("list projections: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not read the site's projections just now")
		return
	}
	if list == nil {
		list = []projection.Projection{}
	}
	writeJSON(w, map[string]any{"projections": list, "confirmation_path": projection.ConfirmationPath})
}

func (s *Server) handleProjectionCheck(w http.ResponseWriter, r *http.Request) {
	origin, ok := readDomain(w, r)
	if !ok {
		return
	}
	res := projection.Check(r.Context(), s.projectionClient(), origin, strings.TrimRight(s.GetBaseURL(), "/"))
	// The same ask add makes (projection.Signer.CheckRegisteredSite), so the
	// owner sees a duplicate listing before authorising, not only after.
	site := s.projectionSigner().CheckRegisteredSite(r.Context(), origin)
	s.LogEvent("pub.polis.projection.checked", ops.RequestFields(r.Context(), map[string]any{
		"domain": origin, "confirmed": res.Confirmed, "registered_site": len(site.Domains) > 0,
	}))
	writeJSON(w, struct {
		projection.CheckResult
		SiteCheck *projection.OverlapCheck `json:"site_check,omitempty"`
	}{res, &site})
}

func (s *Server) handleProjectionAdd(w http.ResponseWriter, r *http.Request) {
	origin, ok := readDomain(w, r)
	if !ok {
		return
	}
	if len(s.PrivateKey) == 0 {
		writeJSONError(w, http.StatusConflict, "this site has no signing key here")
		return
	}
	out, check, err := projection.Add(r.Context(), s.projectionSigner(), s.projectionClient(), origin)
	if err != nil {
		if errors.Is(err, projection.ErrNotConfirmed) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": "the website has not confirmed: " + check.Problem, "check": check,
			})
			return
		}
		s.LogError("add projection: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not authorise the website just now")
		return
	}
	if out.Created {
		s.LogEvent("pub.polis.projection.authorised", ops.RequestFields(r.Context(), map[string]any{
			"domain": origin, "attestation_id": out.Projection.AttestationID, "registered": out.Registered,
			"registered_site": out.SiteCheck != nil && len(out.SiteCheck.Domains) > 0,
		}))
		// The post pages now live on the website: the render removes them here.
		if err := s.RenderSite(); err != nil {
			s.LogWarn("authorised %s, but the site did not re-render: %v", origin, err)
		}
	}
	writeJSON(w, out)
}

func (s *Server) handleProjectionRemove(w http.ResponseWriter, r *http.Request) {
	origin, ok := readDomain(w, r)
	if !ok {
		return
	}
	out, err := projection.Remove(s.projectionSigner(), origin)
	if err != nil {
		if errors.Is(err, projection.ErrNoProjection) {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		s.LogError("remove projection: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not withdraw the website just now")
		return
	}
	s.LogEvent("pub.polis.projection.withdrawn", ops.RequestFields(r.Context(), map[string]any{
		"domain": origin, "attestation_id": out.Projection.AttestationID, "registered": out.Registered,
	}))
	// The post pages come home: the render writes them again, unless another
	// website is still authorised.
	if err := s.RenderSite(); err != nil {
		s.LogWarn("withdrew %s, but the site did not re-render: %v", origin, err)
	}
	writeJSON(w, out)
}
