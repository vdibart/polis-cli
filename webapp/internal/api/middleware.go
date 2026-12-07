package api

import (
	"net/http"

	"github.com/vdibart/polis-cli/cli-go/pkg/dm"
)

const (
	maxAPIBodySize = 1 << 20 // 1MB default
)

// corsMiddleware is a no-op passthrough enforcing same-origin policy.
// No CORS headers = browser enforces same-origin. Can be relaxed later
// with configurable allowed origins if cross-origin access is needed.
func corsMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" || !readerCrossOrigin[r.URL.Path] {
			next(w, r)
			return
		}
		// ⭐ The reader operations (comment, follow, unfollow) answer a page on
		// another origin, because a reader comments from the page they are
		// reading. Bearer tokens only: no credentials are allowed, so no cookie
		// (the owner's session) ever rides along. The token itself is bound
		// to one origin, checked where it is resolved (Host.ReaderTokens).
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", origin)
		h.Add("Vary", "Origin")
		if r.Method == http.MethodOptions {
			h.Set("Access-Control-Allow-Methods", "POST")
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			h.Set("Access-Control-Max-Age", "600")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next(w, r)
	}
}

// readerCrossOrigin are the /v1 paths a reader's widget token reaches from a
// page elsewhere: comment.create, follow.create, follow.delete.
var readerCrossOrigin = map[string]bool{
	"/v1/content/comment":               true,
	"/v1/content/follow":                true,
	"/v1/content/follow/actions/delete": true,
}

// limitBody wraps a handler to cap request body size.
func limitBody(next http.HandlerFunc, maxBytes int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
		next(w, r)
	}
}

// fetchRemotePublicKey fetches the public key for a domain from .well-known/polis.
// Used as the key-fetching callback for signed request verification.
func fetchRemotePublicKey(domain string) ([]byte, error) {
	return dm.FetchPublicKey(domain)
}
