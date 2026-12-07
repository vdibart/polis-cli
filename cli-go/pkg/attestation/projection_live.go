package attestation

import "github.com/vdibart/polis-cli/cli-go/pkg/storage"

// HasLiveProjection reports whether the site has authorised a display
// website: a projection record of its own, not withdrawn. While it has, its
// post pages live on that website (plan S33): the renderer writes none here,
// and polis.pub redirects a request for one there.
func HasLiveProjection(site storage.Site) bool {
	recs, err := List(site)
	if err != nil {
		return false
	}
	for _, r := range recs {
		if r.Predicate == PredicateProjection && r.WithdrawnBy == "" {
			return true
		}
	}
	return false
}
