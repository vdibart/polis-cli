package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/vdibart/polis-cli/cli-go/pkg/apidesc"
	"github.com/vdibart/polis-cli/cli-go/pkg/dispatch"
	"github.com/vdibart/polis-cli/cli-go/pkg/mode"
	"github.com/vdibart/polis-cli/cli-go/pkg/ops"
	"github.com/vdibart/polis-cli/cli-go/pkg/projection"
	"github.com/vdibart/polis-cli/webapp/internal/api"
)

// A site's webhook subscriptions as /v1 operations, over the event dispatcher
// (pkg/dispatch). A subscription is a sentence from the fixed table ("all
// posts from me") and a URL that is sent a signed POST whenever the
// sentence's answer changes.
//
// ⭐ WHO MAY MAKE ONE (Vincent, 2026-11-26). The owner, live at once. A
// connected agent (the integrations scope: configuring how the site connects
// to other services is administrative, its own consent, never publishing) makes
// a live one only to a website this site has authorised to display it (a live
// projection); to any other address it is made WAITING, and delivers nothing
// until the owner confirms it (site.confirm_webhook, owner only). An
// agent's subscription points the server at an address, a higher-risk write
// than a post, so it is confined to what the owner already approved.
//
// ⛔ A listing never shows a secret (it is shown once, when made) or a
// target's query string (it may carry a token).

const webhooksPath = sitePath + "/webhooks"

// strictOutbound: every mode but local refuses inward addresses.
func (s *Server) strictOutbound() bool { return s.Mode != mode.Local && s.Mode != "" }

func (s *Server) webhookRoutes() []api.HostRoute {
	str := apidesc.String
	idIn := apidesc.Object(map[string]any{"id": str("The subscription's id.")}, "id")
	return []api.HostRoute{
		{Op: apidesc.Operation{
			Type: "pub.polis.site", Action: "webhooks", Title: "See your webhooks", Method: "GET", Path: webhooksPath,
			Summary: "List the site's webhook subscriptions",
			Description: "Each subscription: its sentence, its address (without any query string), whether it is " +
				"live or waiting for the owner, and who made it. Never its secret. Also the sentences a " +
				"subscription may use. Read scope.",
			Auth: apidesc.AuthOwner, Scope: apidesc.ScopeRead,
		}, Serve: s.handleWebhookList},
		{Op: apidesc.Operation{
			Type: "pub.polis.site", Action: "add_webhook", Title: "Add a webhook", Method: "POST", Path: webhooksPath,
			Summary: "Send a signed POST to an address whenever a sentence's answer changes",
			Description: "Subscribes an address (a Vercel deploy hook, a revalidate route) to a sentence from the " +
				"fixed table, e.g. \"all posts from me\": each post published, republished or unpublished is " +
				"delivered at least once, signed (Polis-Signature: t=<unix>,v1=<HMAC-SHA256 of \"<t>.<body>\">), " +
				"retried with backoff for a day. Answers the secret ONCE. The owner's is live at once; an " +
				"agent's is live only to a website this site has authorised to display it, and otherwise " +
				"waits for the owner (site.confirm_webhook). On polis.pub the address must be public https.",
			Input: apidesc.Object(map[string]any{
				"sentence": str("A sentence from the table, e.g. all posts from me."),
				"target":   str("The address to POST to, https."),
			}, "sentence", "target"),
			Auth: apidesc.AuthOwner, Scope: apidesc.ScopeIntegrations, Write: true,
		}, Serve: s.handleWebhookAdd},
		{Op: apidesc.Operation{
			Type: "pub.polis.site", Action: "remove_webhook", Title: "Remove a webhook", Method: "POST", Path: webhooksPath + "/remove",
			Summary: "Stop a webhook subscription",
			Description: "Removes the subscription; deliveries already queued for it are dropped. An agent may " +
				"remove only a subscription it added; the owner's stay the owner's. Integrations scope.",
			Input: idIn, Auth: apidesc.AuthOwner, Scope: apidesc.ScopeIntegrations, Write: true, Destructive: true,
		}, Serve: s.handleWebhookRemove},
		{Op: apidesc.Operation{
			Type: "pub.polis.site", Action: "confirm_webhook", Title: "Confirm a waiting webhook", Method: "POST", Path: webhooksPath + "/confirm",
			Summary: "Let a webhook an agent made start delivering",
			Description: "An agent's subscription to an address outside the websites this site has authorised " +
				"waits until the owner confirms it here. Owner only.",
			Input: idIn, Auth: apidesc.AuthOwner, Scope: apidesc.ScopeFull, OwnerOnly: true, Write: true,
		}, Serve: s.handleWebhookConfirm},
		{Op: apidesc.Operation{
			Type: "pub.polis.site", Action: "ping_webhook", Title: "Test a webhook", Method: "POST", Path: webhooksPath + "/ping",
			Summary: "Send a ping to a webhook now",
			Description: "Queues a signed ping event (event: ping) for the subscription and delivers it at once, " +
				"so the receiver can be checked before anything real is sent. Read the outcome in " +
				"site.webhook_attempts. An agent may test only a subscription it added. Integrations scope.",
			Input: idIn, Auth: apidesc.AuthOwner, Scope: apidesc.ScopeIntegrations, Write: true,
		}, Serve: s.handleWebhookPing},
		{Op: apidesc.Operation{
			Type: "pub.polis.site", Action: "webhook_attempts", Title: "See your webhooks' deliveries", Method: "GET", Path: webhooksPath + "/attempts",
			Summary: "The delivery log: each attempt, its outcome and the receiver's status",
			Description: "Newest first, optionally for one subscription (?id=). Each attempt: delivered, retrying " +
				"(with when) or given up, the receiver's HTTP status and why. Read scope.",
			Auth: apidesc.AuthOwner, Scope: apidesc.ScopeRead,
		}, Serve: s.handleWebhookAttempts},
	}
}

func publicSubscription(sub dispatch.Subscription) dispatch.Subscription {
	p := sub.Public()
	p.Target = dispatch.RedactTarget(sub.Target)
	return p
}

func (s *Server) handleWebhookList(w http.ResponseWriter, r *http.Request) {
	subs, err := dispatch.ListSubscriptions(s.Site())
	if err != nil {
		s.LogError("list webhooks: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not read the site's webhooks just now")
		return
	}
	// ⛔ Only the owner's own app sees an address's path: a deploy hook keeps
	// its secret there (Vercel's does), and a read-scoped token must not get a
	// credential that triggers deploys. Any token sees the host and the path's
	// last four characters.
	ownerApp := false
	if m := ops.RequestMetaFrom(r.Context()); m != nil && m.Surface == ops.SurfaceOwnerApp {
		ownerApp = true
	}
	out := make([]dispatch.Subscription, 0, len(subs))
	for _, sub := range subs {
		p := publicSubscription(sub)
		if !ownerApp {
			p.Target = dispatch.MaskTarget(sub.Target)
		}
		out = append(out, p)
	}
	writeJSON(w, map[string]any{"webhooks": out, "sentences": dispatch.Sentences()})
}

func (s *Server) handleWebhookAdd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Sentence string `json:"sentence"`
		Target   string `json:"target"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil || req.Sentence == "" || req.Target == "" {
		writeJSONError(w, http.StatusBadRequest, `body must be JSON: {"sentence": "all posts from me", "target": "https://…"}`)
		return
	}
	if err := dispatch.ValidateTarget(r.Context(), req.Target, s.strictOutbound()); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	sub := dispatch.Subscription{Sentence: req.Sentence, Sink: dispatch.SinkWebhook, Target: strings.TrimSpace(req.Target), CreatedBy: "owner"}
	if live := ops.GrantFrom(r.Context()); live != nil {
		sub.CreatedBy, sub.Grant = live.Agent(), live.URL()
		if !s.targetIsAuthorisedDisplay(sub.Target) {
			sub.State = dispatch.StateWaiting
		}
	}
	made, err := dispatch.AddSubscription(s.Site(), sub)
	if err != nil {
		if errors.Is(err, dispatch.ErrUnknownSentence) || errors.Is(err, dispatch.ErrTooManySubscriptions) {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		s.LogError("add webhook: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not save the webhook just now")
		return
	}
	s.LogEvent("pub.polis.webhook.created", ops.RequestFields(r.Context(), map[string]any{
		"subscription": made.ID, "sentence": made.Sentence, "target_host": dispatch.TargetHost(made.Target), "state": made.State,
	}))
	shown := publicSubscription(made)
	shown.Secret = made.Secret // shown once, here
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, map[string]any{"webhook": shown})
}

// targetIsAuthorisedDisplay: the target's origin is a website this site has
// authorised (a live projection).
func (s *Server) targetIsAuthorisedDisplay(target string) bool {
	host := dispatch.TargetHost(target)
	if host == "" || !strings.HasPrefix(strings.ToLower(target), "https://") {
		return false
	}
	p, err := projection.Find(s.Site(), strings.TrimRight(s.GetBaseURL(), "/"), "https://"+strings.ToLower(host))
	return err == nil && p != nil
}

func readSubscriptionID(w http.ResponseWriter, r *http.Request) (string, bool) {
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil || strings.TrimSpace(req.ID) == "" {
		writeJSONError(w, http.StatusBadRequest, `body must be JSON: {"id": "sub_…"}`)
		return "", false
	}
	return strings.TrimSpace(req.ID), true
}

// ownedByCaller: the owner may act on any subscription; an agent only on one
// its own grant made (Vincent, 2026-11-27: the owner's webhooks stay theirs).
// It answers the refusal itself.
func (s *Server) ownedByCaller(w http.ResponseWriter, r *http.Request, id string) bool {
	live := ops.GrantFrom(r.Context())
	if live == nil {
		return true
	}
	sub, found, err := dispatch.FindSubscription(s.Site(), id)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "could not read the site's webhooks just now")
		return false
	}
	if !found {
		writeJSONError(w, http.StatusNotFound, dispatch.ErrNoSubscription.Error())
		return false
	}
	if sub.Grant == "" || sub.Grant != live.URL() {
		writeJSONError(w, http.StatusForbidden, "an agent may remove or test only the webhooks it added; this one is the owner's or another agent's")
		return false
	}
	return true
}

func (s *Server) handleWebhookRemove(w http.ResponseWriter, r *http.Request) {
	id, ok := readSubscriptionID(w, r)
	if !ok || !s.ownedByCaller(w, r, id) {
		return
	}
	if err := dispatch.RemoveSubscription(s.Site(), id); err != nil {
		if errors.Is(err, dispatch.ErrNoSubscription) {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "could not remove the webhook just now")
		return
	}
	s.LogEvent("pub.polis.webhook.removed", ops.RequestFields(r.Context(), map[string]any{"subscription": id}))
	writeJSON(w, map[string]any{"removed": id})
}

func (s *Server) handleWebhookConfirm(w http.ResponseWriter, r *http.Request) {
	id, ok := readSubscriptionID(w, r)
	if !ok {
		return
	}
	sub, err := dispatch.SetState(s.Site(), id, dispatch.StateLive)
	if err != nil {
		if errors.Is(err, dispatch.ErrNoSubscription) {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "could not confirm the webhook just now")
		return
	}
	s.LogEvent("pub.polis.webhook.confirmed", ops.RequestFields(r.Context(), map[string]any{"subscription": id}))
	writeJSON(w, map[string]any{"webhook": publicSubscription(sub)})
}

func (s *Server) handleWebhookPing(w http.ResponseWriter, r *http.Request) {
	id, ok := readSubscriptionID(w, r)
	if !ok || !s.ownedByCaller(w, r, id) {
		return
	}
	d := s.Dispatcher()
	if err := d.Ping(r.Context(), id); err != nil {
		if errors.Is(err, dispatch.ErrNoSubscription) {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		if errors.Is(err, dispatch.ErrNotLive) {
			writeJSONError(w, http.StatusConflict, err.Error())
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "could not queue the ping just now")
		return
	}
	res, _ := d.Drain(r.Context(), 20)
	s.LogEvent("pub.polis.webhook.pinged", ops.RequestFields(r.Context(), map[string]any{"subscription": id}))
	writeJSON(w, map[string]any{"queued": true, "delivered": res.Delivered, "retrying": res.Retrying, "given_up": res.GivenUp})
}

func (s *Server) handleWebhookAttempts(w http.ResponseWriter, r *http.Request) {
	att, err := dispatch.Attempts(s.Site(), strings.TrimSpace(r.URL.Query().Get("id")), 50)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "could not read the delivery log just now")
		return
	}
	writeJSON(w, map[string]any{"attempts": att})
}
