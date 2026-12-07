package server

import (
	"bytes"
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/netguard"
	"github.com/vdibart/polis-cli/cli-go/pkg/render"
	"github.com/vdibart/polis-cli/cli-go/pkg/sitedisplay"
)

// ⭐ A SITE WITH A DISPLAY WEBSITE IS SHOWN BY ITS DISPLAY DOMAIN. Every JSON
// answer of items (the site's /pql/, polis.pub's gather) is annotated from the
// instance's one cache (sitedisplay): each item naming such a site carries
// author_display and its post's display_url, which the cards show and link
// to. Reading it fetches nothing; the cache is filled in the background.

// WithDisplays annotates next's JSON answers of items from the cache cache()
// gives at request time (a host may set it after the routes are made); a nil
// cache leaves the answer as it is.
func WithDisplays(cache func() *sitedisplay.Cache, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := cache()
		wantsJSON := strings.Contains(r.Header.Get("Accept"), "json") || r.URL.Query().Get("format") == "json"
		if c == nil || r.Method != http.MethodGet || !wantsJSON {
			next(w, r)
			return
		}
		rec := &displayRecorder{ResponseWriter: w, status: http.StatusOK}
		next(rec, r)
		if !rec.wrote {
			rec.flushHeader()
		}
		body := rec.buf.Bytes()
		if rec.status == http.StatusOK && strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
			body = c.AnnotateJSON(body)
		}
		if w.Header().Get("Content-Length") != "" {
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		}
		w.WriteHeader(rec.status)
		_, _ = w.Write(body)
	}
}

// displayRecorder holds an answer back until it can be annotated.
type displayRecorder struct {
	http.ResponseWriter
	buf    bytes.Buffer
	status int
	wrote  bool
}

func (d *displayRecorder) WriteHeader(code int) {
	if !d.wrote {
		d.status, d.wrote = code, true
	}
}

func (d *displayRecorder) flushHeader() { d.wrote = true }

func (d *displayRecorder) Write(b []byte) (int, error) {
	d.wrote = true
	return d.buf.Write(b)
}

// displays is the server's display cache, read per request.
func (s *Server) displays() *sitedisplay.Cache { return s.SiteDisplay }

// StartSiteDisplayTicker fills a self-hosted instance's display cache. `polis
// serve` starts it; polis.pub runs one cache for every tenant.
func (s *Server) StartSiteDisplayTicker() {
	if s.SiteDisplay == nil || s.DiscoveryURL == "" {
		return
	}
	c := s.SiteDisplay
	c.DS = s.DiscoveryURL
	if c.Web == nil {
		c.Web = netguard.NewClient(netguard.Options{Timeout: 5 * time.Second, MaxBody: 64 << 10})
	}
	if c.DSClient == nil {
		c.DSClient = &http.Client{Timeout: 10 * time.Second}
	}
	// Pages this server renders show a commenter with a display website by it.
	render.DisplayOf = c.Display
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-s.dispatchDone()
		cancel()
	}()
	go c.Run(ctx, sitedisplay.DefaultEvery, func(err error) {
		s.LogEvent("pub.polis.sitedisplay.pass_failed", map[string]any{"op": "sitedisplay.fill", "surface": "operator", "error": err.Error()})
	})
}
