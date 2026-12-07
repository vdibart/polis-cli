package dispatch

import (
	"sync"

	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// siteLocks holds one mutex per site, keyed by storage.Site.ID. Within a site
// it serialises writers exactly as one package-wide mutex did; across sites it
// does not, because a hosted process serves every tenant and one tenant's slow
// storage write must not hold every other tenant's.
type siteLocks struct{ m sync.Map }

// lock takes site's mutex and returns its unlock.
func (l *siteLocks) lock(site storage.Site) func() {
	v, _ := l.m.LoadOrStore(site.ID(), &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

var (
	// logLocks guards a site's event log and its delivery log.
	logLocks siteLocks
	// subsLocks guards a site's subscriptions file.
	subsLocks siteLocks
)
