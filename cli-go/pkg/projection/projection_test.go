package projection

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/attestation"
	"github.com/vdibart/polis-cli/cli-go/pkg/signing"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

const source = "https://alice.polis.pub"

// displays answers for every origin a test asks, by host: what each display
// origin serves at ConfirmationPath.
type displays map[string]http.HandlerFunc

// client sends every request to the handler for its host, whatever the URL's
// scheme, so a test can stand in for https://vdibart.com.
func (d displays) client() *http.Client {
	return &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		h, ok := d[r.URL.Host]
		if !ok {
			return nil, errors.New("no such host")
		}
		w := httptest.NewRecorder()
		h(w, r)
		return w.Result(), nil
	})}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func serves(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != ConfirmationPath {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}
}

func newSite(t *testing.T) Signer {
	t.Helper()
	priv, pub, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, ".well-known"), 0755)
	wk, _ := json.Marshal(map[string]string{"public_key": string(pub)})
	_ = os.WriteFile(filepath.Join(dir, ".well-known", "polis"), wk, 0644)
	return Signer{Site: storage.At(dir), BaseURL: source, PrivateKey: priv}
}

func TestNormalizeDomainAcceptsWhatAnOwnerTypesAndRefusesTheRest(t *testing.T) {
	for in, want := range map[string]string{
		"vdibart.com": "https://vdibart.com", "https://vdibart.com/": "https://vdibart.com",
		" VDIBART.com ": "https://vdibart.com", "www.vdibart.com": "https://www.vdibart.com",
	} {
		if got, err := NormalizeDomain(in); err != nil || got != want {
			t.Errorf("NormalizeDomain(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "http://vdibart.com", "vdibart.com/posts", "vdibart.com:8443", "localhost", "https://a@vdibart.com", "vdibart.com?x=1"} {
		if got, err := NormalizeDomain(in); err == nil {
			t.Errorf("NormalizeDomain(%q) = %q, want a refusal", in, got)
		}
	}
}

func TestTheConfirmationFileRoundTripsAndNamesItsSources(t *testing.T) {
	c, err := ParseConfirmation(ConfirmationFor(source, "https://bob.polis.pub"))
	if err != nil {
		t.Fatal(err)
	}
	if !c.Names(source) || !c.Names("https://ALICE.polis.pub/") || c.Names("https://carol.polis.pub") {
		t.Errorf("Names is wrong: %+v", c)
	}
	if _, err := ParseConfirmation([]byte(`{"public_key":"x"}`)); err == nil {
		t.Error("a .well-known/polis was read as a confirmation file")
	}
	// Tolerant: an unknown member is ignored.
	if _, err := ParseConfirmation([]byte(`{"v":"pub.polis.projection.v1","sources":[],"note":"hi"}`)); err != nil {
		t.Errorf("an extra member was refused: %v", err)
	}
}

func TestCheckSaysWhyAnOriginHasNotConfirmed(t *testing.T) {
	d := displays{
		"good.example":    serves(string(ConfirmationFor(source))),
		"other.example":   serves(string(ConfirmationFor("https://bob.polis.pub"))),
		"garbage.example": serves("<html>hello</html>"),
		"missing.example": func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		"redirect.example": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://good.example"+ConfirmationPath, http.StatusFound)
		},
	}
	cases := map[string]struct{ found, confirmed bool }{
		"good.example": {true, true}, "other.example": {true, false}, "garbage.example": {false, false},
		"missing.example": {false, false}, "redirect.example": {false, false},
	}
	for host, want := range cases {
		res := Check(context.Background(), d.client(), "https://"+host, source)
		if res.Found != want.found || res.Confirmed != want.confirmed {
			t.Errorf("%s: found=%v confirmed=%v (%s), want %v/%v", host, res.Found, res.Confirmed, res.Problem, want.found, want.confirmed)
		}
		if !res.Confirmed && res.Problem == "" {
			t.Errorf("%s: not confirmed and no problem stated", host)
		}
		if res.Expected == "" {
			t.Errorf("%s: no expected file to show the owner", host)
		}
	}
}

func TestAddIssuesOnlyAfterTheOriginConfirmsAndRemoveWithdraws(t *testing.T) {
	s := newSite(t)
	d := displays{"vdibart.com": serves(string(ConfirmationFor(source))), "nope.example": serves(string(ConfirmationFor("https://bob.polis.pub")))}

	// Not confirmed: nothing issued.
	if _, check, err := Add(context.Background(), s, d.client(), "nope.example"); !errors.Is(err, ErrNotConfirmed) || check.Confirmed {
		t.Fatalf("Add to an unconfirmed origin = %v, %+v", err, check)
	}
	if recs, _ := attestation.List(s.Site); len(recs) != 0 {
		t.Fatalf("an unconfirmed Add issued %d records", len(recs))
	}

	out, _, err := Add(context.Background(), s, d.client(), "vdibart.com")
	if err != nil || !out.Created {
		t.Fatalf("Add = %+v, %v", out, err)
	}
	rec, err := attestation.Load(s.Site, out.Projection.AttestationID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Predicate != attestation.PredicateProjection || rec.Subject.ID != "https://vdibart.com" || rec.Payload["scope"] != "domain" {
		t.Errorf("issued record = %+v", rec)
	}
	if st, _ := attestation.VerifyRecord(s.Site, rec); st != attestation.StatusValid {
		t.Errorf("issued record verifies as %s", st)
	}
	if out.Registered {
		t.Error("reported registered with no discovery service configured")
	}

	// Again: the live one comes back, nothing new is signed.
	again, _, err := Add(context.Background(), s, d.client(), "https://vdibart.com/")
	if err != nil || again.Created || again.Projection.AttestationID != out.Projection.AttestationID {
		t.Errorf("a second Add = %+v, %v; want the same live projection", again, err)
	}

	list, _ := List(s.Site, source)
	if len(list) != 1 || list[0].Domain != "https://vdibart.com" {
		t.Fatalf("List = %+v", list)
	}

	rm, err := Remove(s, "vdibart.com")
	if err != nil || rm.WithdrawalURL == "" {
		t.Fatalf("Remove = %+v, %v", rm, err)
	}
	if list, _ := List(s.Site, source); len(list) != 0 {
		t.Errorf("after Remove, List = %+v", list)
	}
	// The record is still there, retracted, not deleted.
	if r, err := attestation.Load(s.Site, out.Projection.AttestationID); err != nil || r.WithdrawnBy == "" {
		t.Errorf("the withdrawn record = %+v, %v; want it kept with withdrawn_by", r, err)
	}
	if _, err := Remove(s, "vdibart.com"); !errors.Is(err, ErrNoProjection) {
		t.Errorf("a second Remove = %v, want ErrNoProjection", err)
	}
	// Authorising it again after a withdrawal is a new record.
	back, _, err := Add(context.Background(), s, d.client(), "vdibart.com")
	if err != nil || !back.Created || back.Projection.AttestationID == out.Projection.AttestationID {
		t.Errorf("re-adding = %+v, %v; want a new record", back, err)
	}
}
