package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/vdibart/polis-cli/cli-go/pkg/attestation"
	"github.com/vdibart/polis-cli/cli-go/pkg/connection"
	"github.com/vdibart/polis-cli/cli-go/pkg/ops"
)

// The owner's connections: every agent holding a grant to act through the
// site's API, by personal token or by signing in, and the switch that ends
// one.
//
// ⭐ The list reads the grants themselves (the signed records), so it shows a
// connection whichever way it was made; the act log adds when it last acted.
// ⛔ Switch off withdraws the grant first, so the connection is ended on the
// record; then any key presenting it is revoked and the host revokes its
// sign-in tokens (ConnectionOff).

// connectionView is one connection as the owner sees it.
type connectionView struct {
	GrantID  string   `json:"grant_id"`
	Grant    string   `json:"grant"`
	Name     string   `json:"name"`
	Client   string   `json:"client"`
	Scopes   []string `json:"scopes"`
	Created  string   `json:"created"`
	LastUsed string   `json:"last_used,omitempty"`
	Live     bool     `json:"live"`
	Off      string   `json:"off,omitempty"`
	// Via is "token" for a personal token, "sign-in" otherwise.
	Via string `json:"via"`
}

// connectionsSettings lists the site's connections, newest first.
func (s *Server) connectionsSettings() []connectionView {
	grants, err := attestation.Grants(s.Site(), "")
	if err != nil {
		return []connectionView{}
	}
	keys, _ := ops.ListAPIKeys(s.Site())
	byGrant := map[string]bool{}
	for _, k := range keys {
		if k.Grant != "" {
			byGrant[k.Grant] = true
		}
	}
	acts, _ := connection.Acts(s.Site(), "")
	last := map[string]string{}
	for _, a := range acts {
		last[a.Grant] = a.Time
	}
	// ⭐ A connection whose scopes were changed is ONE connection: its latest
	// grant names the one it replaces (`replaces`). The replaced grants are not
	// listed on their own; the connection shows when it was first made and when
	// any of its grants last acted.
	replacedBy := map[string]string{}
	asserted := map[string]string{}
	live := map[string]bool{}
	for _, g := range grants {
		asserted[g.URL] = g.Record.Asserted
		live[g.URL] = !g.Withdrawn && g.Signature == attestation.StatusValid
	}
	failed := map[string]bool{}
	for _, g := range grants {
		prev := g.Record.Payload[attestation.GrantKeyReplaces]
		if prev == "" {
			continue
		}
		// ⚠️ A change that failed part-way withdrew its new grant and left the
		// old one standing: that connection is still the old grant.
		if !live[g.URL] && live[prev] {
			failed[g.URL] = true
			continue
		}
		replacedBy[prev] = g.URL
	}
	out := []connectionView{}
	for i := len(grants) - 1; i >= 0; i-- {
		g := grants[i]
		if g.Set != connection.Set || replacedBy[g.URL] != "" || failed[g.URL] {
			continue
		}
		created, used := g.Record.Asserted, last[g.URL]
		for prev, n := g.Record.Payload[attestation.GrantKeyReplaces], 0; prev != "" && n < 64; n++ {
			if a := asserted[prev]; a != "" {
				created = a
			}
			if last[prev] > used {
				used = last[prev]
			}
			prev = previousGrant(grants, prev)
		}
		v := connectionView{
			GrantID: g.ID, Grant: g.URL, Name: g.Agent,
			Client:  g.Record.Payload[attestation.GrantKeyProvider],
			Scopes:  strings.Fields(g.Record.Payload[attestation.GrantKeyScopes]),
			Created: created, LastUsed: used,
			Live: !g.Withdrawn && g.Signature == attestation.StatusValid,
			Off:  g.WithdrawnAt, Via: "sign-in",
		}
		if byGrant[g.URL] {
			v.Via = "token"
		}
		out = append(out, v)
	}
	return out
}

// handleConnectionOff serves POST /api/connections/off {"grant_id": "..."}.
func (s *Server) handleConnectionOff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		GrantID string `json:"grant_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.GrantID) == "" {
		writeJSONError(w, http.StatusBadRequest, `body must be JSON: {"grant_id": "..."}`)
		return
	}
	if s.PrivateKey == nil {
		writeJSONError(w, http.StatusConflict, "this site has no key, so it cannot sign the withdrawal")
		return
	}
	known := false
	for _, c := range s.connectionsSettings() {
		if c.GrantID == req.GrantID {
			known = true
		}
	}
	if !known {
		writeJSONError(w, http.StatusNotFound, "no connection has that grant")
		return
	}
	if err := connection.Withdraw(s.connectionConfig(), req.GrantID); err != nil {
		s.LogError("Failed to switch off connection %s: %v", req.GrantID, err)
		writeJSONError(w, http.StatusInternalServerError, "could not withdraw the connection's grant")
		return
	}
	if keys, err := ops.ListAPIKeys(s.Site()); err == nil {
		for _, k := range keys {
			if k.GrantID == req.GrantID {
				_ = ops.RevokeAPIKey(s.Site(), k.ID)
			}
		}
	}
	if s.ConnectionOff != nil {
		s.ConnectionOff(r.Context(), req.GrantID)
	}
	s.LogEvent("pub.polis.connection.switched_off", map[string]interface{}{"grant_id": req.GrantID})
	writeJSON(w, map[string]interface{}{"connections": s.connectionsSettings()})
}

// handleConnectionChange serves POST /v1/agents/connections/change
// {"grant_id": "...", "scopes": [...]}: the connection keeps working, on a new
// grant with those scopes (connection.Change). ⛔ Owner only; Rosie's grant is
// not a connection, so it cannot be reached here.
func (s *Server) handleConnectionChange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		GrantID string   `json:"grant_id"`
		Scopes  []string `json:"scopes"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil || strings.TrimSpace(req.GrantID) == "" {
		writeJSONError(w, http.StatusBadRequest, `body must be JSON: {"grant_id": "...", "scopes": ["read", ...]}`)
		return
	}
	if s.PrivateKey == nil {
		writeJSONError(w, http.StatusConflict, "this site has no key, so it cannot sign the new grant")
		return
	}
	live := false
	for _, c := range s.connectionsSettings() {
		if c.GrantID == req.GrantID && c.Live {
			live = true
		}
	}
	if !live {
		writeJSONError(w, http.StatusNotFound, "no live connection has that grant")
		return
	}
	ch, err := connection.Change(s.connectionConfig(), req.GrantID, req.Scopes, func(newID, newURL string) error {
		// Every personal token presenting the old grant moves to the new one,
		// with its scopes; then the host moves its sign-in tokens.
		keys, err := ops.ListAPIKeys(s.Site())
		if err != nil {
			return err
		}
		clean, _ := connection.Scopes(req.Scopes)
		var moved []ops.APIKey
		restore := func() {
			for _, k := range moved {
				_ = ops.SetAPIKeyGrant(s.Site(), k.ID, k.Scopes, k.Grant, k.GrantID)
			}
		}
		for _, k := range keys {
			if k.GrantID == req.GrantID {
				if err := ops.SetAPIKeyGrant(s.Site(), k.ID, clean, newURL, newID); err != nil {
					restore()
					return err
				}
				moved = append(moved, k)
			}
		}
		if s.ConnectionChanged != nil {
			if err := s.ConnectionChanged(r.Context(), req.GrantID, newID, newURL); err != nil {
				// Nothing changed: the keys go back to the old grant, which stands.
				restore()
				return err
			}
		}
		return nil
	})
	switch {
	case errors.Is(err, connection.ErrUnchanged):
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	case errors.Is(err, connection.ErrNotGrantable), err != nil && strings.Contains(err.Error(), "at least one scope"):
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, connection.ErrNotAConnection):
		writeJSONError(w, http.StatusNotFound, "no live connection has that grant")
		return
	case err != nil:
		s.LogError("Failed to change connection %s: %v", req.GrantID, err)
		writeJSONError(w, http.StatusInternalServerError, "could not change the connection; it keeps its permissions")
		return
	}
	fields := map[string]interface{}{"grant_id": ch.ID, "replaces": req.GrantID, "scopes": strings.Join(cleanScopes(req.Scopes), " ")}
	if ch.WithdrawErr != nil {
		// The connection works on its new grant; the old one is still live.
		s.LogError("Connection %s changed, but its old grant could not be withdrawn: %v", req.GrantID, ch.WithdrawErr)
		fields["old_grant_live"] = true
	}
	s.LogEvent("pub.polis.connection.changed", fields)
	writeJSON(w, map[string]interface{}{"connections": s.connectionsSettings()})
}

func cleanScopes(scopes []string) []string {
	c, _ := connection.Scopes(scopes)
	return c
}

// previousGrant is the grant the one at url replaced, or "".
func previousGrant(grants []attestation.GrantEntry, url string) string {
	for _, g := range grants {
		if g.URL == url {
			return g.Record.Payload[attestation.GrantKeyReplaces]
		}
	}
	return ""
}
