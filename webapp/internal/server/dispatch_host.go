package server

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/apidesc"
	"github.com/vdibart/polis-cli/cli-go/pkg/discovery"
	"github.com/vdibart/polis-cli/cli-go/pkg/dispatch"
	"github.com/vdibart/polis-cli/cli-go/pkg/ops"
	"github.com/vdibart/polis-cli/webapp/internal/api"
)

// This server as a host of the site's event dispatcher (pkg/dispatch): it
// supplies the queue (files, unless the host injects one), the sinks, the
// after-write source, a discovery-service stream source for sentences about
// other sites, and something to call Drain. ⭐ The dispatcher is library code;
// none of its rules live here.

type dispatchState struct {
	once sync.Once
	d    *dispatch.Dispatcher
}

// Dispatcher is the site's dispatcher, built on first use.
func (s *Server) Dispatcher() *dispatch.Dispatcher {
	s.dispatch.once.Do(func() {
		q := s.DispatchQueue
		if q == nil {
			q = &dispatch.FileQueue{Site: s.Site()}
		}
		sinks := map[string]dispatch.Sink{}
		for k, v := range s.DispatchSinks {
			sinks[k] = v
		}
		if _, ok := sinks[dispatch.SinkWebhook]; !ok {
			sinks[dispatch.SinkWebhook] = &dispatch.WebhookSink{Client: dispatch.NewWebhookClient(s.strictOutbound())}
		}
		s.dispatch.d = &dispatch.Dispatcher{
			Site: s.Site(), BaseURL: s.GetBaseURL(), Queue: q, Sinks: sinks,
			Emit: s.LogEvent,
		}
	})
	return s.dispatch.d
}

// dispatchWrite is the after-write module's Dispatch sink: record the write's
// event, then deliver what is due straight away (a receiver hears of a post in
// seconds, not at the next tick). Retries are the host loop's.
func (s *Server) dispatchWrite(ctx context.Context, w ops.Written) {
	d := s.Dispatcher()
	dispatch.RecordWrite(ctx, d, w.Type, w.Action, w.Path, w.Title, w.Version, w.Previous(), func(f string, a ...any) { s.LogWarn(f, a...) })
	// The delivery outlives the request that caused it: the request's values
	// (its id) carry on, its cancellation does not.
	dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	go func() {
		defer cancel()
		_, _ = d.Drain(dctx, 20)
	}()
}

// DrainDispatch delivers what is due. polis.pub's one loop over tenants calls
// it; the self-hosted ticker calls it.
func (s *Server) DrainDispatch(ctx context.Context) (dispatch.DrainResult, error) {
	return s.Dispatcher().Drain(ctx, 50)
}

// StartDispatchTicker drains the dispatcher every 30 seconds until Close.
// `polis serve` starts it; polis.pub does not (its one loop drives every
// tenant).
func (s *Server) StartDispatchTicker() {
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-s.dispatchDone():
				return
			case <-t.C:
				ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
				_, _ = s.DrainDispatch(ctx)
				cancel()
			}
		}
	}()
}

func (s *Server) dispatchDone() <-chan struct{} {
	s.dispatchStopOnce.Do(func() { s.dispatchStop = make(chan struct{}) })
	return s.dispatchStop
}

// stopDispatch ends the ticker (Close calls it).
func (s *Server) stopDispatch() {
	s.dispatchDone()
	s.dispatchCloseOnce.Do(func() { close(s.dispatchStop) })
}

// pollNetworkEvents reads what other sites did, for subscriptions whose
// sentence is about this site ("all comments about me"), from the discovery
// service's stream, with the dispatcher's own cursor. Called at the end of a
// sync cycle; nothing is read when no subscription needs it.
func (s *Server) pollNetworkEvents() {
	if s.DiscoveryURL == "" {
		return
	}
	subs, err := dispatch.ListSubscriptions(s.Site())
	if err != nil {
		return
	}
	needs := false
	for _, sub := range subs {
		if sub.State == dispatch.StateLive && dispatch.NeedsNetwork(sub.Sentence) {
			needs = true
			break
		}
	}
	if !needs {
		return
	}
	domain := discovery.ExtractDomainFromURL(s.GetBaseURL())
	client := s.NewAuthDSClient(nil, domain)
	src := &dispatch.DSSource{
		Site: s.Site(), DSDomain: discovery.ExtractDomainFromURL(s.DiscoveryURL),
		Read: func(_ context.Context, cursor string) (dispatch.StreamPage, error) {
			resp, err := client.StreamQueryInvolved(cursor, 200, domain)
			if err != nil {
				return dispatch.StreamPage{}, err
			}
			return dispatch.StreamPage{Events: resp.Events, Cursor: resp.Cursor, HasMore: resp.HasMore}, nil
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	n, cursor, err := src.Poll(ctx, s.Dispatcher(), 5)
	fields := map[string]any{"events_read": n, "cursor": cursor, "op": "dispatch.stream_read", "surface": "sync", "request_id": ""}
	if err != nil {
		fields["error"] = err.Error()
	}
	// The cursor's lag behind the stream's newest event, in events: how far
	// the network sentences are behind (an Axiom monitor reads it).
	if h, herr := client.StreamHealth(); herr == nil {
		if latest, e1 := strconv.ParseInt(h.LatestCursor, 10, 64); e1 == nil {
			if at, e2 := strconv.ParseInt(cursor, 10, 64); e2 == nil && latest >= at {
				fields["cursor_lag"] = latest - at
			}
		}
	}
	s.LogEvent("pub.polis.dispatch.stream_read", fields)
	_, _ = s.DrainDispatch(ctx)
}

// eventsRoutes is GET /v1/events: the site's own event log, after a cursor.
func (s *Server) eventsRoutes() []api.HostRoute {
	return []api.HostRoute{{Op: apidesc.Operation{
		Type: "pub.polis.event", Action: "list", Title: "See what changed on your site", Method: "GET", Path: "/v1/events",
		Summary: "What happened on the site, in order, after a cursor",
		Description: "The site's own event log: each post published, republished or unpublished, oldest " +
			"first, with its page and source addresses and version, and no content. Ask again with the " +
			"cursor it answers to get only what is newer (since=<cursor>, limit up to 500). A site needs " +
			"no discovery service to answer this. Read scope.",
		Auth: apidesc.AuthOwner, Scope: apidesc.ScopeRead,
	}, Serve: s.handleEventsList}}
}

func (s *Server) handleEventsList(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	since, _ := strconv.ParseInt(strings.TrimSpace(q.Get("since")), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	evs, cursor, err := dispatch.EventsSince(s.Site(), since, limit)
	if err != nil {
		s.LogError("events: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "could not read the site's events just now")
		return
	}
	writeJSON(w, map[string]any{"events": evs, "cursor": strconv.FormatInt(cursor, 10)})
}
