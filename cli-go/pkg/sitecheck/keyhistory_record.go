package sitecheck

import (
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/discovery"
	"github.com/vdibart/polis-cli/cli-go/pkg/remote"
	"github.com/vdibart/polis-cli/cli-go/pkg/site"
)

// The published chain against the discovery service's record of it.
//
// A site's key history is self-signed, so it can be internally perfect and
// still be incomplete: its author holds every old key, and can publish a chain
// that quietly OMITS one they would rather disown, or that is quietly
// BACKDATED. A discovery service is append-only and third-party: it saw each
// rotation and stamped it itself. Comparing the two is the only check that
// catches either. Clerk makes it across the hosted fleet; `polis validate`,
// validate.polis.pub and the site API's site_validate make it for one site.
// Both call CompareKeySequences, so the rule cannot drift between them.

// KeySequenceKind is how a published key sequence relates to a witnessed one.
type KeySequenceKind string

const (
	// KeySequenceAgree — the same keys, in the same order.
	KeySequenceAgree KeySequenceKind = "agree"
	// KeySequenceNoRecord — the witness holds no keys for the domain, so there
	// is nothing to compare against. Not a difference: a site that never
	// registered has no witness by definition.
	KeySequenceNoRecord KeySequenceKind = "no_record"
	// KeySequenceDiverge — at some position the two hold different keys: a
	// reordered or substituted entry.
	KeySequenceDiverge KeySequenceKind = "diverge"
	// KeySequenceOmits — the published chain is a proper prefix of the
	// witnessed one: it stops short, leaving out keys the witness recorded.
	KeySequenceOmits KeySequenceKind = "omits"
	// KeySequenceAhead — the witnessed sequence is a proper prefix of the
	// published one: rotations that never reached the witness.
	KeySequenceAhead KeySequenceKind = "ahead"
)

// KeySequenceComparison is the outcome of comparing a published key sequence
// with a witnessed one.
type KeySequenceComparison struct {
	Kind KeySequenceKind
	// Position is the first index (0 = genesis) at which the two differ, or -1
	// when they agree or there is no record.
	Position int
	// Published and Witnessed are the two lengths.
	Published, Witnessed int
	// PublishedKey and WitnessedKey are the keys at Position, "" where that
	// side has ended.
	PublishedKey, WitnessedKey string
	// Detail is the sentence a person reads.
	Detail string
}

// Agree reports whether the two sequences are the same claim.
func (c KeySequenceComparison) Agree() bool { return c.Kind == KeySequenceAgree }

// CompareKeySequences compares the keys a site PUBLISHES (its
// public_key_history, oldest first) with the keys a discovery service
// WITNESSED for it (GET /v1/sites/keys/history, oldest first).
//
// ⛔ IT IS A SEQUENCE COMPARISON, NOT A COUNT. Two chains can hold the same keys
// in a different order and be completely different claims about who could sign
// what, when; a count would miss a reordering entirely.
//
// ⚠️ IT COMPARES KEYS AND ORDER, NEVER TIMESTAMPS, and that is not laziness.
// The two sides date the SAME key differently on purpose: the site's genesis
// entry uses its own `created` (when the site was made) while the DS's genesis
// row is stamped at registration (when it was told). A check that compared them
// would report permanent, unfixable drift on every site.
//
// ⛔ The comparison only REPORTS. Nothing may repair a chain from it: the
// entries that would need writing carry signatures by private keys that no
// longer exist.
func CompareKeySequences(published, witnessed []string) KeySequenceComparison {
	c := KeySequenceComparison{Position: -1, Published: len(published), Witnessed: len(witnessed)}
	if len(witnessed) == 0 {
		c.Kind = KeySequenceNoRecord
		c.Detail = "the discovery service has witnessed no keys for this domain, so the published chain could not be checked against a record"
		return c
	}

	// Both sides are oldest-first (the site's block by construction, the DS's
	// rows by ORDER BY valid_from ASC), so this is a straight zip and never a
	// reversal.
	for i := 0; i < len(published) && i < len(witnessed); i++ {
		if strings.TrimSpace(published[i]) != strings.TrimSpace(witnessed[i]) {
			c.Kind, c.Position = KeySequenceDiverge, i
			c.PublishedKey, c.WitnessedKey = published[i], witnessed[i]
			c.Detail = fmt.Sprintf("published chain and witnessed chain diverge at position %d of %d (epoch %d, genesis being 0): the site publishes a different key there than the discovery service recorded. Same length or not, this is a REORDERED or SUBSTITUTED entry, which a count comparison would not have seen",
				i, len(published), i)
			return c
		}
	}

	switch {
	case len(published) < len(witnessed):
		// ⛔ THE OMISSION CASE, and the reason this comparison exists. The
		// published chain is a valid prefix of the real one — every signature
		// in it verifies — and it stops short, dropping keys the author would
		// rather disown along with everything they signed.
		c.Kind, c.Position = KeySequenceOmits, len(published)
		c.WitnessedKey = witnessed[len(published)]
		c.Detail = fmt.Sprintf("the site publishes %d keys but the discovery service witnessed %d: the published chain is a valid prefix of the real one and OMITS %d key(s) the DS recorded, the first at epoch %d",
			len(published), len(witnessed), len(witnessed)-len(published), len(published))
	case len(published) > len(witnessed):
		// Usually innocent: a rotation made locally that never reached the DS.
		// Not tampering — but the witness is now behind, so it can no longer
		// contradict anything after it.
		c.Kind, c.Position = KeySequenceAhead, len(witnessed)
		c.PublishedKey = published[len(witnessed)]
		c.Detail = fmt.Sprintf("the site publishes %d keys but the discovery service witnessed only %d: %d rotation(s), from epoch %d, never reached the DS, so nothing third-party attests to them",
			len(published), len(witnessed), len(published)-len(witnessed), len(witnessed))
	default:
		c.Kind = KeySequenceAgree
		c.Detail = fmt.Sprintf("%d key(s), same order, no omissions", len(published))
	}
	return c
}

// DSRecordLookup returns the key history a discovery service has witnessed for
// a domain, oldest first. ds is the service's base URL.
type DSRecordLookup func(ds, domain string) (*discovery.KeyHistoryResponse, error)

// NewDSRecordLookup asks a discovery service for its record over HTTPS, through
// hc. The answer is signed by the service and verified against the key it
// publishes, fetched through the same client; an answer that does not verify
// is not a record. A plain-http service is refused: the record's only evidence
// of where it came from is the TLS connection to the service the site names.
// requestID, when set, is sent as X-Request-Id.
//
// A server that validates addresses a stranger chose passes its guarded client
// (pkg/netguard), so the request cannot be pointed at the server's own network.
func NewDSRecordLookup(hc *http.Client, requestID string) DSRecordLookup {
	if hc == nil {
		// MaybeWrapTransport is a no-op unless POLIS_ORIGIN_OVERRIDES is set,
		// which is test infrastructure only (the recipe book's harness).
		hc = &http.Client{Timeout: 10 * time.Second, Transport: remote.MaybeWrapTransport(http.DefaultTransport)}
	}
	return func(ds, domain string) (*discovery.KeyHistoryResponse, error) {
		u, err := url.Parse(ds)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			return nil, fmt.Errorf("%q is not an https discovery service, so its record could not be fetched with any assurance", ds)
		}
		c := discovery.NewClientWithHTTP(strings.TrimRight(ds, "/"), hc)
		c.RequestID = requestID
		return c.KeyHistory(domain)
	}
}

// StaticDSRecords is a lookup over records the caller already holds, keyed by
// the service's base URL: for a test, or an offline check against a saved
// answer. A service with no entry has no record of the domain.
func StaticDSRecords(records map[string][]string) DSRecordLookup {
	return func(ds, domain string) (*discovery.KeyHistoryResponse, error) {
		resp := &discovery.KeyHistoryResponse{Domain: domain}
		for _, k := range records[strings.TrimRight(ds, "/")] {
			resp.Keys = append(resp.Keys, discovery.KeyHistoryEntry{PublicKey: k})
		}
		return resp, nil
	}
}

// witnessingServices are the discovery services a site's witness set names,
// distinct and sorted. ⭐ This is how a site says which discovery service it is
// registered with: .well-known/polis does not, and a witness is that service's
// own countersignature of something the site registered there.
func witnessingServices(f *site.WitnessFile) []string {
	if f == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, set := range f.Witnesses {
		for _, w := range set {
			ds := strings.TrimRight(strings.TrimSpace(w.DS), "/")
			if ds == "" || seen[ds] {
				continue
			}
			seen[ds] = true
			out = append(out, ds)
		}
	}
	sort.Strings(out)
	return out
}

// dsRecordResult is one discovery service's part of the comparison.
type dsRecordResult struct {
	ds  string
	cmp *KeySequenceComparison // nil when the comparison could not be made
	why string                 // why not, when cmp is nil
}

// line is the finding a person reads for this service.
func (d dsRecordResult) line() string {
	if d.cmp == nil {
		return d.ds + ": not compared — " + d.why
	}
	s := d.ds + ": " + d.cmp.Detail
	if d.cmp.PublishedKey != "" || d.cmp.WitnessedKey != "" {
		s += fmt.Sprintf(" (published there: %s; recorded there: %s)", keyOrNone(d.cmp.PublishedKey), keyOrNone(d.cmp.WitnessedKey))
	}
	return s
}

func keyOrNone(k string) string {
	if k == "" {
		return "nothing"
	}
	return strings.TrimSpace(k)
}

// recordGap is what a report says whenever the record comparison did not run.
// ⛔ It is not padding: a clean report that silently skipped the comparison
// would be read as "my history was checked against the record".
const recordGap = "That comparison is what catches an entry quietly omitted from the chain or a chain quietly backdated — a chain can be internally perfect and still be incomplete — so this report does not cover either."

// compareWithRecords asks each discovery service the site's witness set names
// for its record of domain and compares it with the published chain. When no
// service could be asked at all it returns no results and the reason.
func compareWithRecords(block *site.KeyHistoryBlock, domain string, set *site.WitnessFile, setNote string, records DSRecordLookup) ([]dsRecordResult, string) {
	if set == nil {
		if setNote == noWitnessesPublished {
			return nil, "the discovery service to compare the chain with could not be identified: a site names it through its witness set, and this site publishes none (no `witnesses` pointer in .well-known/polis)"
		}
		return nil, "the discovery service to compare the chain with could not be identified: a site names it through its witness set, and this site's could not be read (" + setNote + ")"
	}
	services := witnessingServices(set)
	if len(services) == 0 {
		return nil, "the discovery service to compare the chain with could not be identified: the site's witness set names none"
	}
	if domain == "" {
		return nil, "the site's domain is not stated anywhere here (.well-known/polis has no host field, and there is no .well-known/did.json to read the site's own `id` from), so " + strings.Join(services, ", ") + " could not be asked for its record of it"
	}
	if records == nil {
		return nil, "this run does not ask a discovery service anything, so the chain was not compared with " + strings.Join(services, ", ") + "'s record of it"
	}

	published := block.Keys()
	out := make([]dsRecordResult, 0, len(services))
	for _, ds := range services {
		resp, err := records(ds, domain)
		if err != nil {
			out = append(out, dsRecordResult{ds: ds, why: fmt.Sprintf("its record of %s could not be fetched: %s", domain, strings.TrimSpace(err.Error()))})
			continue
		}
		cmp := CompareKeySequences(published, resp.PublicKeys())
		if cmp.Kind == KeySequenceNoRecord {
			out = append(out, dsRecordResult{ds: ds, why: fmt.Sprintf("it has no record of %s: it has witnessed no key for that domain", domain)})
			continue
		}
		out = append(out, dsRecordResult{ds: ds, cmp: &cmp})
	}
	return out, ""
}

// keyHistoryWitnessNA is identity.key_history_witness's reason when there is no
// chain to compare.
func keyHistoryWitnessNA(why string) string {
	return why + ", so there is nothing to compare with a discovery service's record. " + recordGap
}
