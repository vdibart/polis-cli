// =============================================================================
// HANDBOOK TRAIL MARKER — DS-to-stream thread (continuous sync, Path A)
// =============================================================================
// This file is the *producer* of the continuous sync path. runUnifiedSync()
// pulls a cursor-paginated batch of events from the DS, fans them out to
// per-content-type handlers (feed / follow / blessing / notification), and
// advances the cursor. It runs when the server starts, when asked
// (TriggerSync: on polis.pub, the discovery service's GET /v1/wake for an
// event about this site), and when the owner reads a first-person view
// (my-network, my-mutuals, …) and the last sync is over two minutes old
// (syncIfStale, below).
//
// Trail across files (DS-to-stream, continuous sync):
//   producer (this file)  — webapp/internal/server/sync.go: runUnifiedSync()
//   DS endpoint           — the discovery service's GET /v1/stream (its source is not published; docs/ds/developer/api-reference.md)
//   event-to-FeedItem     — cli-go/pkg/feed/handler.go (FeedHandler.Process)
//   cursor + cache        — cli-go/pkg/stream/store.go (Store)
//   webapp HTTP surface   — webapp/internal/server/handlers_stream.go, read
//                           through /pql/<sentence> (handlers_pql.go) and /v1/query
//
// Aggregation path (Path B, complementary): handlers_stream.go batches URLs
// to the discovery service's POST /v1/content/comments/counts for cross-tenant
// decoration (docs/ds/developer/api-reference.md).
//
// Pull the thread:
//   https://github.com/vdibart/polis-cli/blob/main/docs/handbook/ds-to-stream.md      (tour)
//   https://github.com/vdibart/polis-cli/blob/main/docs/ds/developer/stream-architecture.md
//   https://github.com/vdibart/polis-cli/blob/main/docs/ds/developer/api-reference.md
//   https://github.com/vdibart/polis-cli/blob/main/AGENTS.md                          (map)
// =============================================================================

package server

import (
	"crypto/rand"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/cache"
	"github.com/vdibart/polis-cli/cli-go/pkg/comment"
	"github.com/vdibart/polis-cli/cli-go/pkg/discovery"
	"github.com/vdibart/polis-cli/cli-go/pkg/feed"
	"github.com/vdibart/polis-cli/cli-go/pkg/following"
	"github.com/vdibart/polis-cli/cli-go/pkg/metadata"
	"github.com/vdibart/polis-cli/cli-go/pkg/policy"
	"github.com/vdibart/polis-cli/cli-go/pkg/stream"
)

// networkStaleAfter is how old the last sync may be before an owner's read of
// their network asks for another.
const networkStaleAfter = 2 * time.Minute

// syncIfStale asks the background loop for a sync when none has run or been
// asked for within networkStaleAfter. It never waits: the read that calls it
// answers from the cache as it is, and the next read sees what the sync found.
//
// ⭐ This is what keeps an owner's network current: no timer syncs, and the
// DS wakes a site only for events about it, not when a site it follows posts.
// The owner app, an agent over /v1/query and MCP all read through here.
func (s *Server) syncIfStale() {
	now := time.Now().UnixNano()
	last := s.lastSyncAsked.Load()
	if last != 0 && time.Duration(now-last) < networkStaleAfter {
		return
	}
	if !s.lastSyncAsked.CompareAndSwap(last, now) {
		return // another read asked first
	}
	s.TriggerSync()
}

// SyncResult aggregates results from all handlers in a unified sync run.
type SyncResult struct {
	NewNotifications int
	NewFeedItems     int
	FollowersChanged bool
	CommentsChanged  bool
	FilesChanged     bool // any handler reported file changes -> triggers RenderSite
}

// runUnifiedSync performs a single unified sync cycle: queries the DS stream
// with a single cursor, fans out events to all registered handlers, then
// advances the cursor and renders if needed.
// generateBackgroundRequestID creates a prefixed UUIDv4 for background DS calls
// that aren't part of the unified sync cycle (e.g., comment-sync, feed-sync).
func generateBackgroundRequestID(prefix string) string {
	return prefix + "-" + generateSyncID()
}

// generateSyncID creates a UUIDv4 for sync cycle correlation.
func generateSyncID() string {
	var uuid [16]byte
	_, _ = rand.Read(uuid[:])
	uuid[6] = (uuid[6] & 0x0f) | 0x40
	uuid[8] = (uuid[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:16])
}

func (s *Server) runUnifiedSync() SyncResult {
	result := SyncResult{}
	s.lastSyncAsked.Store(time.Now().UnixNano())
	s.ReloadKeysIfChanged() // the cycle may sign; never with a retired key

	if s.DiscoveryURL == "" {
		return result
	}
	baseURL := s.GetBaseURL()
	if baseURL == "" || s.PrivateKey == nil {
		return result
	}

	myDomain := extractDomainFromURL(baseURL)
	if myDomain == "" {
		return result
	}

	// SIGNET epic 11 D13: when Rosie has become live since her last pass, decide
	// the requests the cursor already passed over. Before the stream query, in
	// the same serialised cycle as every other decision this server makes.
	s.rosieCatchUp()

	syncID := generateSyncID()
	syncStart := time.Now()

	discoveryDomain := s.GetDiscoveryDomain()
	store := stream.NewStore(s.Site(), discoveryDomain, "pub.polis.core")

	// Get unified cursor, migrating from old per-handler cursors on first run
	cursor := s.getUnifiedCursor(store)

	s.LogEvent("pub.polis.sync.start", map[string]interface{}{
		"sync_id":       syncID,
		"cursor":        cursor,
		"handler_count": len(s.syncHandlers),
	})

	// Collect events from targeted queries (2-3 DS calls with a shared cursor)
	allEvents, newCursor := s.queryStreamEvents(myDomain, cursor, syncID)
	if len(allEvents) == 0 {
		// Still update cursor timestamp even if no new events
		if newCursor != "" && cursorGreater(newCursor, cursor) {
			if err := store.SetCursor("pub.polis.sync", newCursor); err != nil {
				s.LogWarn("sync: could not save the pub.polis.sync cursor (the next cycle re-reads from the old one): %v", err)
			}
		}
		s.LogEvent("pub.polis.sync.complete", map[string]interface{}{
			"sync_id":          syncID,
			"events_processed": 0,
			"duration_ms":      time.Since(syncStart).Milliseconds(),
		})
		return result
	}

	s.LogDebug("unified sync: processing %d events from cursor %s", len(allEvents), cursor)

	// Fan out to registered handlers
	for _, h := range s.syncHandlers {
		filtered := stream.FilterEvents(allEvents, h.EventTypes())
		if len(filtered) == 0 {
			continue
		}

		hr := h.Process(filtered)
		if hr.Error != nil {
			s.LogWarn("unified sync: %s handler error: %v", h.Name(), hr.Error)
		}
		if hr.FilesChanged {
			result.FilesChanged = true
		}

		switch h.Name() {
		case "notifications":
			result.NewNotifications = hr.NewItems
		case "feed":
			result.NewFeedItems = hr.NewItems
		case "followers":
			result.FollowersChanged = hr.FilesChanged
		case "comment-status":
			result.CommentsChanged = hr.FilesChanged
		}
	}

	// Advance unified cursor
	if newCursor != "" {
		if err := store.SetCursor("pub.polis.sync", newCursor); err != nil {
			s.LogWarn("sync: could not save the pub.polis.sync cursor (the next cycle re-reads from the old one): %v", err)
		}
		// Feed-content high-water mark: advance ONLY when this cycle actually
		// added feed items. Your own posts are synced (so pub.polis.sync moves)
		// but the feed handler filters them out, so NewFeedItems stays 0 for an
		// own-post-only cycle. The gateway "new" dot keys off this cursor (not
		// pub.polis.sync), so publishing your own post no longer lights it with
		// nothing new to show.
		if result.NewFeedItems > 0 {
			if err := store.SetCursor("pub.polis.feed.content", newCursor); err != nil {
				s.LogWarn("sync: could not save the pub.polis.feed.content cursor: %v", err)
			}
		}
	}

	// Single RenderSite if any files changed
	if result.FilesChanged {
		if err := s.RenderSite(); err != nil {
			log.Printf("[warning] unified sync render failed: %v", err)
		}
	}

	// Events from other sites for subscriptions about this one.
	s.pollNetworkEvents()

	// Log sync completion
	s.LogEvent("pub.polis.sync.complete", map[string]interface{}{
		"sync_id":           syncID,
		"cursor_before":     cursor,
		"cursor_after":      newCursor,
		"events_processed":  len(allEvents),
		"new_notifications": result.NewNotifications,
		"new_feed_items":    result.NewFeedItems,
		"followers_changed": result.FollowersChanged,
		"files_changed":     result.FilesChanged,
		"duration_ms":       time.Since(syncStart).Milliseconds(),
	})

	return result
}

// getUnifiedCursor returns the pub.polis.sync cursor position.
// Returns "0" on first run to replay the full stream.
func (s *Server) getUnifiedCursor(store *stream.Store) string {
	cursor, _ := store.GetCursor("pub.polis.sync")
	if cursor != "" && cursor != "0" {
		return cursor
	}
	return "0"
}

// queryStreamEvents uses the unified DS endpoint to fetch all relevant events
// in a single HTTP request and single DB query. Combines:
// - Events involving our domain (target OR source) via involvedDomain
// - Events from followed authors via actors[]
// This replaces the previous 3-query approach (target + source + followed).
func (s *Server) queryStreamEvents(myDomain, cursor, syncID string) ([]discovery.StreamEvent, string) {
	// Check suspension before making any DS queries
	discoveryDomain := s.GetDiscoveryDomain()
	vStore := stream.NewStore(s.Site(), discoveryDomain, "pub.polis.core")
	vCfg := stream.LoadVerificationConfig(vStore)
	var vState stream.VerificationState
	_ = vState.Load(vStore)

	cooldown := time.Duration(vCfg.SuspendCooldownMin) * time.Minute
	if vState.ShouldSuspendSync(vCfg.MaxConsecutiveDSFails, cooldown) {
		s.LogWarn("unified sync paused — %d consecutive DS query failures (next retry after %v cooldown). Check DS connectivity; if this is a self-hosted tenant that is not publicly reachable, registration is not required for read sync but may be needed for publishing.", vState.DSFailures.Consecutive, cooldown)
		return nil, cursor
	}

	// Read-only stream query: NewReadDSClient sends auth headers only
	// if this tenant is registered with the DS. Unregistered local
	// tenants (e.g. developing on localhost) sync anonymously — the
	// DS allows anonymous reads on /v1/stream/unified, and sending
	// auth headers from a non-publicly-reachable origin would force
	// the DS into a live well-known fetch that necessarily fails.
	client := s.NewReadDSClient(nil)
	client.RequestID = syncID

	// Build followed authors list
	var followedDomains []string
	f, err := following.LoadSite(s.Site())
	if err == nil && f.Count() > 0 {
		for _, entry := range f.All() {
			d := discovery.ExtractDomainFromURL(entry.URL)
			if d != "" {
				followedDomains = append(followedDomains, d)
			}
		}
	}

	// Single unified query: involved domain OR followed actors
	// Limit 3000 to match combined capacity of the previous 3×1000 model
	result, err := client.StreamQueryUnified(cursor, 3000, myDomain, followedDomains)

	var allEvents []discovery.StreamEvent
	newCursor := cursor

	if err != nil {
		vState.RecordDSFailure()
		s.LogWarn("unified sync: DS query failed (will retry; %d consecutive failures so far). Enable LOG_LEVEL=2 for the underlying error.", vState.DSFailures.Consecutive)
		s.LogDebug("unified sync: unified query failed: %v", err)
	} else {
		vState.RecordDSSuccess()
		allEvents = result.Events
		if cursorGreater(result.Cursor, newCursor) {
			newCursor = result.Cursor
		}
	}

	// Verify author signatures on all events before processing
	allEvents = discovery.FilterVerifiedEvents(
		s.AuthorKeyCache,
		allEvents,
		vCfg.RequireAuthorSignatures,
		func(evt discovery.StreamEvent, msg string) {
			s.LogWarn("unified sync: [!] %s (event %v)", msg, evt.ID)
			vState.RecordAuthorFailure(evt.Actor, evt.Type)
		},
	)

	// Check for repeated failures and warn
	recent := vState.RecentAuthorFailures(24 * time.Hour)
	for domain, stat := range recent {
		if stat.Total >= 5 {
			s.LogWarn("unified sync: [!] Repeated verification failures from %s (%d in 24h) — consider blocking", domain, stat.Total)
		}
	}

	_ = vState.Save(vStore)

	return allEvents, newCursor
}

// --- Feed Sync Handler ---

type feedSyncHandler struct {
	server *Server
}

func (h *feedSyncHandler) Name() string { return "feed" }

func (h *feedSyncHandler) EventTypes() []string {
	return []string{
		"pub.polis.post.published",
		"pub.polis.post.republished",
		"pub.polis.comment.published",
		"pub.polis.comment.republished",
		"pub.polis.comment.blessing.granted",
		"pub.polis.comment.blessing.requested",
		"pub.polis.follow.announced",
		"pub.polis.site.registered",
	}
}

func (h *feedSyncHandler) Process(events []discovery.StreamEvent) stream.HandlerResult {
	s := h.server
	baseURL := s.GetBaseURL()
	if baseURL == "" {
		return stream.HandlerResult{}
	}

	myDomain := extractDomainFromURL(baseURL)
	if myDomain == "" {
		return stream.HandlerResult{}
	}

	// Load followed domains for feed filtering
	f, err := following.LoadSite(s.Site())
	if err != nil || f.Count() == 0 {
		return stream.HandlerResult{}
	}

	followedDomains := make(map[string]bool)
	for _, entry := range f.All() {
		d := discovery.ExtractDomainFromURL(entry.URL)
		if d != "" {
			followedDomains[d] = true
		}
	}

	// Feed is a local projection for display — skip policy evaluation here.
	// Policy enforcement happens at content acceptance (blessings, follows).
	// This matches syncFeed() in server.go which also skips policies.
	handler := &feed.FeedHandler{
		MyDomain:        myDomain,
		FollowedDomains: followedDomains,
	}

	items := handler.Process(events)
	if len(items) == 0 {
		return stream.HandlerResult{}
	}

	cm := s.feedCacheForScope("network")
	newCount, err := cm.MergeItems(items)
	if err != nil {
		return stream.HandlerResult{Error: err}
	}

	// step-06/6.l: kick off excerpt fetch immediately on sync, NOT
	// later on dashboard load. Without this, items without excerpts
	// wait until handleFeedGrouped's tail-trigger fires when the user
	// opens the dashboard — yielding a flicker where titles render
	// without preview text on first paint, then populate on a refresh.
	// Sync-time is the right moment: the items are fresh, the user
	// hasn't seen them yet, and the network is being exercised anyway.
	// kickOffExcerptFetch is idempotent (skips items that already have
	// an excerpt), so dashboard-load fallback still works for items
	// that didn't come through this sync handler (e.g., older items
	// whose excerpts failed earlier).
	if newCount > 0 {
		fullItems, listErr := cm.List()
		if listErr == nil {
			s.kickOffExcerptFetch(cm, fullItems)
		} else {
			s.LogDebug("excerpt fetch on sync skipped (list failed): %v", listErr)
		}
	}

	return stream.HandlerResult{NewItems: newCount}
}

// --- Follow Sync Handler ---

type followSyncHandler struct {
	server *Server
}

func (h *followSyncHandler) Name() string { return "followers" }

func (h *followSyncHandler) EventTypes() []string {
	return []string{"pub.polis.follow.announced", "pub.polis.follow.removed"}
}

func (h *followSyncHandler) Process(events []discovery.StreamEvent) stream.HandlerResult {
	s := h.server
	baseURL := s.GetBaseURL()
	if baseURL == "" {
		return stream.HandlerResult{}
	}

	myDomain := extractDomainFromURL(baseURL)
	if myDomain == "" {
		return stream.HandlerResult{}
	}

	discoveryDomain := s.GetDiscoveryDomain()
	store := stream.NewStore(s.Site(), discoveryDomain, "pub.polis.core")

	handler := &stream.FollowHandler{MyDomain: myDomain}

	state := handler.NewState()
	_ = store.LoadState(handler.TypePrefix(), state)

	newState, err := handler.Process(events, state)
	if err != nil {
		return stream.HandlerResult{Error: err}
	}

	_ = store.SaveState(handler.TypePrefix(), newState)

	// Check if follower count changed
	oldFs := state.(*stream.FollowerState)
	newFs := newState.(*stream.FollowerState)
	changed := oldFs.Count != newFs.Count

	return stream.HandlerResult{FilesChanged: changed}
}

// --- Blessing Sync Handler ---

type blessingSyncHandler struct {
	server *Server
}

func (h *blessingSyncHandler) Name() string { return "blessings" }

func (h *blessingSyncHandler) EventTypes() []string {
	// BlessingHandler covers requested/granted/denied; add comment.unpublished so
	// a comment author's withdrawal evicts our cached mirror (WS3·d). The DS now
	// stamps comment.unpublished with target_domain = the post author (derived from
	// in_reply_to) so the unified stream filter routes it to us — WS6 routing fix,
	// canary commentUnpublishTargetDomain.
	return append((&stream.BlessingHandler{}).EventTypes(), "pub.polis.comment.unpublished")
}

func (h *blessingSyncHandler) Process(events []discovery.StreamEvent) stream.HandlerResult {
	s := h.server
	baseURL := s.GetBaseURL()
	if baseURL == "" {
		return stream.HandlerResult{}
	}

	myDomain := extractDomainFromURL(baseURL)
	if myDomain == "" {
		return stream.HandlerResult{}
	}

	discoveryDomain := s.GetDiscoveryDomain()
	store := stream.NewStore(s.Site(), discoveryDomain, "pub.polis.core")

	handler := &stream.BlessingHandler{MyDomain: myDomain}

	state := handler.NewState()
	_ = store.LoadState(handler.TypePrefix(), state)

	newState, err := handler.Process(events, state)
	if err != nil {
		return stream.HandlerResult{Error: err}
	}

	_ = store.SaveState(handler.TypePrefix(), newState)

	// Policy-driven auto-decisions for blessing requests
	policies, _ := policy.LoadPolicies(s.Site())

	// ⛔ SIGNET EPIC 11 D10: an auto-decision needs Rosie's live grant, on every
	// server. No grant — or the hosted operator switch off — means no
	// auto-decision: the request stays for the owner. There is no unmarked path.
	live := s.rosieLiveGrant()

	if len(policies) > 0 && s.PrivateKey != nil && live.Valid() {
		ctx := s.blessingEvalContext(store, myDomain)

		// Read-only: fetches blessing-requested event details. See
		// NewReadDSClient comment in server.go for why this is gated
		// on local DS registration.
		client := s.NewReadDSClient(nil)
		client.RequestID = generateSyncID()
		hc := s.getHookConfig()

		for _, evt := range events {
			if evt.Type != "pub.polis.comment.blessing.requested" {
				continue
			}
			targetDomain, _ := evt.Payload["target_domain"].(string)
			if targetDomain != myDomain {
				continue
			}

			commentURL := firstNonEmptyString(evt.Payload, "comment_url", "source_url")
			inReplyTo := firstNonEmptyString(evt.Payload, "in_reply_to", "target_url")
			if commentURL == "" || inReplyTo == "" {
				continue
			}

			commentVersion, _ := evt.Payload["comment_version"].(string)
			rootPost, _ := evt.Payload["root_post"].(string)
			s.rosieEvaluate(live, policies, ctx, rosieRequest{
				CommentURL:     commentURL,
				CommentVersion: commentVersion,
				InReplyTo:      inReplyTo,
				RootPost:       rootPost,
				TargetDomain:   targetDomain,
				Actor:          evt.Actor,
			}, client, hc)
		}
	}

	// For granted blessings targeting our domain, fetch and store the comment
	// so it appears on our post pages (same as handleBlessingGrant does manually).
	filesChanged := false
	for _, evt := range events {
		// EVICTION (WS3·d): a post-author revoke/deny, or a comment author's
		// unpublish, removes our cached mirror + drops it from blessed.json so it
		// stops rendering. This honors a signed revocation — a 404 / unreachable
		// author alone never evicts (the cache exists precisely to survive that).
		//
		// ⚠️ The two halves are gated SEPARATELY (Signet epic 45, review of E2):
		// the cache evicts only what we cached, but the blessed.json entry goes
		// whether or not the comment was ever cached. blessed.json is what Rosie
		// reads for `thread-blessed`; an entry left behind by a failed fetch would
		// keep its author thread-blessed after the blessing was withdrawn.
		if evt.Type == "pub.polis.comment.blessing.denied" || evt.Type == "pub.polis.comment.unpublished" {
			cu := firstNonEmptyString(evt.Payload, "comment_url", "source_url", "url")
			if cu == "" {
				continue
			}
			_, _, cached := cache.FindBlessed(s.Site(), cu)
			listed := blessedListHas(s.Site(), cu)
			if !cached && !listed {
				continue
			}
			// ⛔ THE LIST FIRST, THEN THE CACHE. The list is the authority: the
			// render path's read-through filler re-fetches any LISTED comment
			// missing from the cache, so evicting first and then failing to
			// update the list (as this used to, with only a warn) left the
			// withdrawn comment listed and set to be cached again. If the list
			// cannot be updated, nothing is evicted — the pair stays consistent
			// — and an alertable event says the withdrawal was not applied.
			if listed {
				// SIGNED (epic 21.2): this is the owner's instance, holding the
				// owner's key. The unsigned remove cleared the list's signature,
				// so the first withdrawal un-signed a list the author had signed.
				if err := metadata.RemoveBlessedCommentSigned(s.Site(), cu, s.PrivateKey); err != nil {
					s.LogError("blessing sync: evict %s: could not update blessed.json, withdrawal NOT applied: %v", cu, err)
					s.LogEvent("pub.polis.comment.blessing.evict_failed", map[string]interface{}{
						"comment_url": cu,
						"cached":      cached,
						"reason":      err.Error(),
					})
					continue
				}
			}
			if cached {
				// Evict through the SAME generic op Rosie's Reconcile uses (WS-R1
				// anti-drift) — the blessed descriptor evicts across DS scopes.
				evStore := cache.Store{Site: s.Site(), DSDomain: extractDomainFromURL(s.DiscoveryURL)}
				evDesc := cache.NewBlessedDescriptor(cache.DescriptorConfig{})
				_ = cache.Evict(evStore, evDesc, cu)
			}
			filesChanged = true
			s.LogEvent("pub.polis.comment.blessing.evict", map[string]interface{}{
				"comment_url": cu,
				"cached":      cached,
				"listed":      listed,
			})
			continue
		}

		if evt.Type != "pub.polis.comment.blessing.granted" {
			continue
		}
		targetDomain, _ := evt.Payload["target_domain"].(string)
		if targetDomain != myDomain {
			continue
		}

		// comment_url (current DS) with source_url fallback (legacy DS)
		commentURL := firstNonEmptyString(evt.Payload, "comment_url", "source_url")
		inReplyTo := firstNonEmptyString(evt.Payload, "in_reply_to", "target_url")
		if commentURL == "" || inReplyTo == "" {
			continue
		}

		// Fetch + VERIFY + store into the ISOLATED blessed cache (never under
		// content/ — Defect 3). Idempotent: a no-op (false) if not a comment URL,
		// already cached, or the fetch failed. Shared with handleBlessingGrant via
		// cacheBlessedComment so the two Defect-3 write sites can't drift.
		if !s.cacheBlessedComment(commentURL) {
			continue
		}

		// Update blessed-comments.json index — SIGNED with the owner's key, for
		// the same reason as the eviction above (epic 21.2).
		postPath := extractPostPathFromURL(inReplyTo)
		if err := metadata.AddBlessedCommentSigned(s.Site(), postPath, metadata.BlessedComment{URL: commentURL}, s.PrivateKey); err != nil {
			s.LogWarn("blessing sync: failed to update blessed-comments for %s: %v", commentURL, err)
		}

		filesChanged = true
		s.LogEvent("pub.polis.comment.blessing.store", map[string]interface{}{
			"comment_url": commentURL,
		})
	}

	return stream.HandlerResult{FilesChanged: filesChanged}
}

// cacheBlessedComment fetches, verifies, and stores a blessed comment authored by
// another tenant into the ISOLATED blessed cache
// (.polis/ds/<ds>/pub.polis.core/cache/blessed/<author>/…) — NEVER under our
// content/ tree (Defect 3). The post-page renderer reads the body from this cache
// (render.LoadLocalCommentContent).
//
// It is idempotent: a no-op returning false when commentURL is not a comment path,
// the comment is already cached, or the fetch/store fails. Returns true only when a
// new entry was written. Both the real-time grant path (handleBlessingGrant) and the
// background sync handler (blessingSyncHandler.Process) call this, so the two
// Defect-3 write sites can never drift.
func (s *Server) cacheBlessedComment(commentURL string) bool {
	// Route through the SAME generic ingest Rosie's Reconcile uses (WS-R1
	// anti-drift): the blessed descriptor owns the fetch + verify-and-gate
	// policy (refuse invalid sig; cache missing/error). Here we only translate
	// the result into the existing observability events.
	store := cache.Store{Site: s.Site(), DSDomain: extractDomainFromURL(s.DiscoveryURL)}
	desc := cache.NewBlessedDescriptor(cache.DescriptorConfig{})
	res := cache.Ingest(store, desc, commentURL, cache.IngestOptions{})

	switch {
	case res.Stored:
		if res.Verdict != "valid" {
			// missing (unsigned legacy) / error (transient key-fetch) cached with
			// VerifiedAt unset — preserved availability, flagged for the canary.
			s.LogWarn("blessed-cache: cached comment %s with UNVERIFIED signature (%s)", commentURL, res.Verdict)
		}
		// Emit the ingest verdict + which source path resolved, so the canary
		// ("ingest with non-valid signature > 0") and the cache-ingest health
		// panel have a structured signal.
		s.LogEvent("pub.polis.comment.cache_ingest", map[string]interface{}{
			"comment_url": commentURL,
			"verdict":     res.Verdict,
			"source":      res.Source,
		})
		return true
	case res.Skipped:
		// Already cached — pinned to the blessed version, edits never refresh.
		return false
	case res.Refused:
		s.LogWarn("blessed-cache: REFUSED comment %s — signature INVALID (tampering/MITM signal)", commentURL)
		s.LogEvent("pub.polis.comment.cache_ingest", map[string]interface{}{
			"comment_url": commentURL,
			"verdict":     "invalid",
			"refused":     true,
		})
		return false
	case res.Err != nil:
		// fetch_failed (network) or store_failed (disk). Feeds the cache-ingest
		// health panel + the canary.
		s.LogWarn("blessed-cache: failed to cache comment %s: %v", commentURL, res.Err)
		s.LogEvent("pub.polis.comment.cache_ingest", map[string]interface{}{
			"comment_url": commentURL,
			"verdict":     res.Verdict,
			"error":       res.Err.Error(),
		})
		return false
	default:
		// unsupported_key — not a comment URL. Silent no-op (as before).
		return false
	}
}

// firstNonEmptyString returns the first non-empty string value from payload
// for the given keys, or empty string if none found.
func firstNonEmptyString(payload map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v, ok := payload[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

// extractPostPathFromURL extracts the relative post path from a full URL.
// e.g., "https://alice.polis.site/posts/20260127/hello.md" -> "posts/20260127/hello.md"
func extractPostPathFromURL(u string) string {
	idx := strings.Index(u, "/posts/")
	if idx >= 0 {
		return u[idx+1:] // "posts/..."
	}
	return u
}

// --- Comment Status Sync Handler ---

type commentStatusSyncHandler struct {
	server *Server
}

func (h *commentStatusSyncHandler) Name() string { return "comment-status" }

func (h *commentStatusSyncHandler) EventTypes() []string {
	return []string{"pub.polis.comment.blessing.granted", "pub.polis.comment.blessing.denied"}
}

func (h *commentStatusSyncHandler) Process(events []discovery.StreamEvent) stream.HandlerResult {
	s := h.server
	baseURL := s.GetBaseURL()
	if baseURL == "" || s.PrivateKey == nil {
		return stream.HandlerResult{}
	}

	hc := s.getHookConfig()

	result, err := comment.SyncFromEvents(s.Site(), baseURL, events, hc, s.PrivateKey)
	if err != nil {
		return stream.HandlerResult{Error: err}
	}

	filesChanged := len(result.Blessed) > 0 || len(result.Denied) > 0
	if filesChanged {
		s.LogEvent("pub.polis.comment.sync_auto", map[string]interface{}{
			"blessed": len(result.Blessed),
			"denied":  len(result.Denied),
		})
	}

	return stream.HandlerResult{
		FilesChanged: filesChanged,
		NewItems:     len(result.Blessed) + len(result.Denied),
	}
}
