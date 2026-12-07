package sitecheck

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/discovery"
	"github.com/vdibart/polis-cli/cli-go/pkg/signing"
	"github.com/vdibart/polis-cli/cli-go/pkg/site"
)

// ---------- the shared comparison ----------

func TestTheKeySequenceComparisonAgreesOnTheSameKeysInTheSameOrder(t *testing.T) {
	c := CompareKeySequences([]string{"K0", "K1", "K2"}, []string{"K0", "K1 ", "K2"})
	if !c.Agree() || c.Position != -1 || !strings.Contains(c.Detail, "same order") {
		t.Fatalf("identical sequences must agree: %+v", c)
	}
}

func TestTheKeySequenceComparisonCatchesAReorderingACountWouldMiss(t *testing.T) {
	c := CompareKeySequences([]string{"K0", "K2", "K1"}, []string{"K0", "K1", "K2"})
	if c.Kind != KeySequenceDiverge || c.Position != 1 || c.PublishedKey != "K2" || c.WitnessedKey != "K1" {
		t.Fatalf("same keys, same count, another order is a different claim: %+v", c)
	}
}

func TestTheKeySequenceComparisonNamesTheFirstOmittedKey(t *testing.T) {
	c := CompareKeySequences([]string{"K0", "K1"}, []string{"K0", "K1", "K2"})
	if c.Kind != KeySequenceOmits || c.Position != 2 || c.WitnessedKey != "K2" || !strings.Contains(c.Detail, "OMITS 1 key(s)") {
		t.Fatalf("a chain that stops short omits what the record holds: %+v", c)
	}
}

func TestTheKeySequenceComparisonReportsRotationsTheWitnessNeverSaw(t *testing.T) {
	c := CompareKeySequences([]string{"K0", "K1"}, []string{"K0"})
	if c.Kind != KeySequenceAhead || c.Position != 1 || c.PublishedKey != "K1" || c.Agree() {
		t.Fatalf("a chain ahead of the record is a difference: %+v", c)
	}
}

func TestTheKeySequenceComparisonWithNoRecordIsNotADifference(t *testing.T) {
	c := CompareKeySequences([]string{"K0"}, nil)
	if c.Kind != KeySequenceNoRecord || c.Agree() {
		t.Fatalf("no record is its own answer: %+v", c)
	}
}

// ---------- over the wire, through the client the run was given ----------

// recordDS is a discovery service over TLS. Each path prefix is one service
// (one TLS certificate serves them all, so one client trusts them all); a
// prefix maps to the keys that service witnessed, oldest first. A prefix with
// nil keys answers 500. Every answer is signed, as the real one is, and
// verified by the client against the key the service publishes.
func recordDS(t *testing.T, services map[string][]string) *httptest.Server {
	t.Helper()
	dsKey := genKey(t)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for prefix, keys := range services {
			if !strings.HasPrefix(r.URL.Path, prefix+"/") {
				continue
			}
			switch strings.TrimPrefix(r.URL.Path, prefix) {
			case "/.well-known/polis":
				json.NewEncoder(w).Encode(map[string]string{"public_key": dsKey.pub, "key_id": "ds-test"})
				return
			case "/v1/sites/keys/history":
				if keys == nil {
					http.Error(w, "down", http.StatusInternalServerError)
					return
				}
				rows := []map[string]any{}
				for _, k := range keys {
					// Dates deliberately unlike the site's: the comparison must not read them.
					rows = append(rows, map[string]any{"public_key": k, "valid_from": "2030-01-01T00:00:00Z", "valid_until": nil, "transition_sig": nil, "created_at": "2030-01-01T00:00:00Z"})
				}
				body := map[string]any{"domain": r.URL.Query().Get("domain"), "keys": rows}
				raw, _ := json.Marshal(body)
				var data map[string]any
				json.Unmarshal(raw, &data)
				sig, err := signing.SignContent([]byte(discovery.BuildCanonicalJSON(data)), dsKey.priv)
				if err != nil {
					t.Error(err)
				}
				body["ds_signature"], body["ds_key_id"] = sig, "ds-test"
				json.NewEncoder(w).Encode(body)
				return
			}
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// chainWellKnown is a .well-known/polis publishing keys as its chain (the
// transition signatures are not real: this is about the sequence) and, when
// withWitnesses, the default witnesses pointer.
func chainWellKnown(keys []string, withWitnesses bool) string {
	block := &site.KeyHistoryBlock{History: []site.KeyHistoryEntry{}}
	sig := "-----BEGIN SSH SIGNATURE-----\nfake\n-----END SSH SIGNATURE-----\n"
	for i, k := range keys {
		e := site.KeyHistoryEntry{Epoch: i, Key: k, ValidFrom: "2026-03-03T05:35:09Z"}
		if i > 0 {
			e.TransitionSig = &sig
		}
		if i == len(keys)-1 {
			block.Current = e
		} else {
			e.ValidUntil = "2026-09-15T10:22:03Z"
			block.History = append(block.History, e)
		}
	}
	wk := map[string]any{"public_key": keys[len(keys)-1], "public_key_history": block}
	if withWitnesses {
		wk["witnesses"] = site.DefaultWitnessesPointer
	}
	b, _ := json.Marshal(wk)
	return string(b)
}

// witnessSetNaming is a witness set whose witnesses name the given services.
func witnessSetNaming(services ...string) string {
	set := map[string][]map[string]string{}
	for i, ds := range services {
		set["https://alice.example/posts/p"+string(rune('0'+i))+".md"] = []map[string]string{{"action": "content", "ds": ds}}
	}
	b, _ := json.Marshal(map[string]any{"witnesses": set})
	return string(b)
}

// runRecordCheck serves a site publishing chain whose witness set names
// services, and validates it over the wire through ds's client.
func runRecordCheck(t *testing.T, ds *httptest.Server, chain []string, services ...string) Check {
	t.Helper()
	files := map[string]string{"/.well-known/polis": chainWellKnown(chain, len(services) > 0)}
	if len(services) > 0 {
		files[site.DefaultWitnessesPointer] = witnessSetNaming(services...)
	}
	ts := (&remoteSite{files: files}).serve(t)
	rr := NewRemote()
	rr.DSKeys = nil
	rr.DSRecords = NewDSRecordLookup(ds.Client(), "")
	return checkByID(t, rr.RunSite(ts.URL), "identity.key_history_witness")
}

func TestValidatePassesAChainTheDiscoveryServiceRecordedTheSame(t *testing.T) {
	keys := []string{"ssh-ed25519 K0", "ssh-ed25519 K1", "ssh-ed25519 K2"}
	ds := recordDS(t, map[string][]string{"/a": keys})
	c := runRecordCheck(t, ds, keys, ds.URL+"/a")
	if c.Outcome != OutcomePassed || !strings.Contains(c.Detail, "same 3 keys, in the same order") || !strings.Contains(c.Detail, ds.URL+"/a") {
		t.Fatalf("an agreeing record must pass and name the service: %+v", c)
	}
}

func TestValidateFailsAChainThatOmitsARecordedKey(t *testing.T) {
	ds := recordDS(t, map[string][]string{"/a": {"ssh-ed25519 K0", "ssh-ed25519 K1", "ssh-ed25519 K2"}})
	c := runRecordCheck(t, ds, []string{"ssh-ed25519 K0", "ssh-ed25519 K1"}, ds.URL+"/a")
	if c.Outcome != OutcomeFailed || !strings.Contains(c.Detail, "OMITS 1 key(s)") || len(c.Findings) == 0 ||
		!strings.Contains(c.Findings[0], "recorded there: ssh-ed25519 K2") {
		t.Fatalf("an omitted key must fail and name the first difference: %+v", c)
	}
}

func TestValidateFailsAChainWhoseKeysAreReordered(t *testing.T) {
	ds := recordDS(t, map[string][]string{"/a": {"ssh-ed25519 K0", "ssh-ed25519 K1", "ssh-ed25519 K2"}})
	c := runRecordCheck(t, ds, []string{"ssh-ed25519 K0", "ssh-ed25519 K2", "ssh-ed25519 K1"}, ds.URL+"/a")
	if c.Outcome != OutcomeFailed || !strings.Contains(c.Detail, "position 1") ||
		!strings.Contains(c.Findings[0], "published there: ssh-ed25519 K2; recorded there: ssh-ed25519 K1") {
		t.Fatalf("a reordered chain must fail at the first difference: %+v", c)
	}
}

func TestValidateWithNoRecordOfTheSiteIsNotApplicable(t *testing.T) {
	ds := recordDS(t, map[string][]string{"/a": {}})
	c := runRecordCheck(t, ds, []string{"ssh-ed25519 K0"}, ds.URL+"/a")
	if c.Outcome != OutcomeNotApplicable || !strings.Contains(c.Reason, "has no record of 127.0.0.1") || !strings.Contains(c.Reason, "omitted") {
		t.Fatalf("no record is not applicable, and says so: %+v", c)
	}
}

func TestValidateWithAnUnreachableDiscoveryServiceIsNotApplicable(t *testing.T) {
	ds := recordDS(t, map[string][]string{"/down": nil})
	c := runRecordCheck(t, ds, []string{"ssh-ed25519 K0"}, ds.URL+"/down")
	if c.Outcome != OutcomeNotApplicable || !strings.Contains(c.Reason, "could not be fetched") {
		t.Fatalf("an unreachable service is not applicable, never failed: %+v", c)
	}
}

func TestValidateRefusesARecordFromAPlainHTTPService(t *testing.T) {
	ds := recordDS(t, map[string][]string{"/a": {"ssh-ed25519 K0"}})
	c := runRecordCheck(t, ds, []string{"ssh-ed25519 K0"}, "http://ds.example")
	if c.Outcome != OutcomeNotApplicable || !strings.Contains(c.Reason, "not an https discovery service") {
		t.Fatalf("a plain-http service is never asked: %+v", c)
	}
}

func TestValidateWithNoWitnessSetCannotIdentifyTheDiscoveryService(t *testing.T) {
	ds := recordDS(t, map[string][]string{})
	c := runRecordCheck(t, ds, []string{"ssh-ed25519 K0"})
	if c.Outcome != OutcomeNotApplicable || !strings.Contains(c.Reason, "could not be identified") {
		t.Fatalf("no witness set, no service to ask, and no default: %+v", c)
	}
}

// Several services named: each is compared and each is reported; one that
// disagrees fails the check whatever the others say.
func TestValidateComparesEveryDiscoveryServiceTheWitnessSetNames(t *testing.T) {
	keys := []string{"ssh-ed25519 K0", "ssh-ed25519 K1"}
	ds := recordDS(t, map[string][]string{"/a": keys, "/b": keys, "/c": {"ssh-ed25519 K0"}, "/down": nil})
	c := runRecordCheck(t, ds, keys, ds.URL+"/a", ds.URL+"/b", ds.URL+"/down")
	if c.Outcome != OutcomePassed || len(c.Findings) != 4 || !strings.Contains(c.Findings[3], "epoch 1") || !strings.Contains(c.Detail, ds.URL+"/a and "+ds.URL+"/b") {
		t.Fatalf("two agreeing services, one unreachable, and the rotation note: %+v", c)
	}
	c = runRecordCheck(t, ds, keys, ds.URL+"/a", ds.URL+"/c")
	if c.Outcome != OutcomeFailed || !strings.Contains(c.Findings[0], ds.URL+"/c") {
		t.Fatalf("one disagreeing service fails the check, first finding first: %+v", c)
	}
}

// The local form asks the same question of the domain the site's did.json states.
func TestValidateLocalComparesTheChainWithTheRecord(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	keys := []string{"ssh-ed25519 K0", "ssh-ed25519 K1"}
	write(".well-known/polis", chainWellKnown(keys, true))
	write(".well-known/did.json", `{"id":"did:web:alice.example"}`)
	write(strings.TrimPrefix(site.DefaultWitnessesPointer, "/"), witnessSetNaming("https://ds.example"))

	var askedFor string
	records := func(ds, domain string) (*discovery.KeyHistoryResponse, error) {
		askedFor = ds + " " + domain
		return StaticDSRecords(map[string][]string{"https://ds.example": {"ssh-ed25519 K0"}})(ds, domain)
	}
	c := findCheck(t, RunLocalOptions(dir, LocalOptions{DSRecords: records}), "identity.key_history_witness")
	if askedFor != "https://ds.example alice.example" {
		t.Fatalf("asked %q", askedFor)
	}
	if c.Outcome != OutcomeFailed || !strings.Contains(c.Detail, "never reached the DS") {
		t.Fatalf("a chain ahead of the record fails locally too: %+v", c)
	}

	// No lookup (an offline run): not applicable, and it says why.
	c = findCheck(t, RunLocalOptions(dir, LocalOptions{}), "identity.key_history_witness")
	if c.Outcome != OutcomeNotApplicable || !strings.Contains(c.Reason, "does not ask a discovery service") {
		t.Fatalf("an offline run says it did not ask: %+v", c)
	}
}
