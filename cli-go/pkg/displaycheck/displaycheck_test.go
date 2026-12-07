package displaycheck

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/attestation"
	"github.com/vdibart/polis-cli/cli-go/pkg/projection"
	"github.com/vdibart/polis-cli/cli-go/pkg/signing"
	"github.com/vdibart/polis-cli/cli-go/pkg/sitecheck"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

const (
	src     = "https://alice.polis.pub"
	display = "https://alice.example"
	ds      = "https://ds.test"
)

// roundTrip is a pointer type: remote.NewClientWithHTTP compares transports,
// and a func value cannot be compared.
// dsClaim is one projection the fake discovery service witnesses.
type dsClaim struct {
	Source  string `json:"source"`
	Display string `json:"display"`
	URL     string `json:"url"`
}

type roundTrip struct {
	f func(*http.Request) (*http.Response, error)
}

func (t *roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return t.f(r) }

// net answers each request with the handler for its host.
type net map[string]http.Handler

func (n net) client() *http.Client {
	return &http.Client{Transport: &roundTrip{f: func(r *http.Request) (*http.Response, error) {
		h, ok := n[r.URL.Host]
		if !ok {
			return nil, errors.New("no such host: " + r.URL.Host)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Result(), nil
	}}}
}

// world is a source site that authorised the display (a signed record on its
// disk), a display website serving the confirmation file and the site's one
// post at its address, and a discovery service witnessing the record.
type world struct {
	net      net
	recordID string
	dir      string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	priv, pub, err := signing.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	wk, _ := json.Marshal(map[string]string{"public_key": string(pub)})
	write(".well-known/polis", string(wk))
	write("content/pub.polis.core/index.jsonl",
		`{"type":"post","path":"content/pub.polis.core/post/20261129/hi.md","title":"Hi","published":"2026-11-29T00:00:00Z"}`+"\n")

	w := &world{net: net{}, dir: dir}
	w.net["alice.example"] = displaySite(string(projection.ConfirmationFor(src)), map[string]int{"/posts/20261129/hi.html": http.StatusOK})
	signer := projection.Signer{Site: storage.At(dir), BaseURL: src, PrivateKey: priv}
	out, _, err := projection.Add(context.Background(), signer, w.net.client(), "alice.example")
	if err != nil {
		t.Fatalf("projection.Add: %v", err)
	}
	w.recordID = out.Projection.AttestationID
	w.net["alice.polis.pub"] = http.FileServer(http.Dir(dir))
	w.net["ds.test"] = witness([]dsClaim{{Source: "alice.polis.pub", Display: display, URL: attestation.RecordURL(src, w.recordID)}})
	return w
}

// onlyThePostIndexed leaves the site's index listing its post alone, so its
// projection record cannot be found there.
func (w *world) onlyThePostIndexed(t *testing.T) {
	t.Helper()
	err := os.WriteFile(filepath.Join(w.dir, "content", "pub.polis.core", "index.jsonl"),
		[]byte(`{"type":"post","path":"content/pub.polis.core/post/20261129/hi.md","title":"Hi","published":"2026-11-29T00:00:00Z"}`+"\n"), 0o644)
	if err != nil {
		t.Fatal(err)
	}
}

func displaySite(confirmation string, pages map[string]int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == projection.ConfirmationPath && confirmation != "" {
			_, _ = w.Write([]byte(confirmation))
			return
		}
		if code, ok := pages[r.URL.Path]; ok {
			w.WriteHeader(code)
			return
		}
		http.NotFound(w, r)
	}
}

func witness(claims []dsClaim) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"projections": claims})
	}
}

func (w *world) run(t *testing.T) *sitecheck.Report {
	t.Helper()
	c := &Checker{HTTP: w.net.client(), DiscoveryURL: ds}
	r, err := c.Run(display)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return r
}

func outcome(r *sitecheck.Report, id string) sitecheck.Check {
	for _, c := range r.Checks {
		if c.ID == id {
			return c
		}
	}
	return sitecheck.Check{}
}

// Both halves present: the display passes, and the site it names is validated
// as a whole beneath it.
func TestADisplayWebsiteWithBothHalvesPasses(t *testing.T) {
	r := newWorld(t).run(t)
	for _, id := range []string{"display.confirmation", "display.authorised", "display.posts"} {
		if c := outcome(r, id); c.Outcome != sitecheck.OutcomePassed {
			t.Errorf("%s = %s: %s %s %v", id, c.Outcome, c.Detail, c.Reason, c.Findings)
		}
	}
	if len(r.Sources) != 1 || r.Sources[0].Target != src {
		t.Fatalf("want the named site validated beneath it, got %d sources", len(r.Sources))
	}
}

// ⭐ The confirmation file alone proves nothing: with no signed record by the
// site (neither witnessed nor in its own index), the display fails.
func TestAConfirmationFileWithNoSignedRecordFails(t *testing.T) {
	w := newWorld(t)
	w.net["ds.test"] = witness(nil)
	w.onlyThePostIndexed(t)
	r := w.run(t)
	if c := outcome(r, "display.authorised"); c.Outcome != sitecheck.OutcomeFailed || !strings.Contains(c.Detail, "proves nothing") {
		t.Fatalf("display.authorised = %s: %s", c.Outcome, c.Detail)
	}
	if r.OK() {
		t.Fatal("a display with only a confirmation file reported OK")
	}
}

// With no discovery service record, the site's own index leads to its record.
func TestTheSitesOwnIndexStandsInForTheDiscoveryService(t *testing.T) {
	w := newWorld(t)
	w.net["ds.test"] = witness(nil)
	b, _ := os.ReadFile(filepath.Join(w.dir, "content", "pub.polis.core", "index.jsonl"))
	if !strings.Contains(string(b), w.recordID) {
		line := `{"type":"attestation","path":"content/pub.polis.core/attestation/` + w.recordID + `.json"}` + "\n"
		if err := os.WriteFile(filepath.Join(w.dir, "content", "pub.polis.core", "index.jsonl"), append(b, line...), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if c := outcome(w.run(t), "display.authorised"); c.Outcome != sitecheck.OutcomePassed {
		t.Fatalf("display.authorised = %s: %s", c.Outcome, c.Detail)
	}
}

// A record that does not name this website (or is not the site's) fails.
func TestARecordNamingAnotherWebsiteFails(t *testing.T) {
	w := newWorld(t)
	other := display + "/"
	w.net["ds.test"] = witness([]dsClaim{{Source: "alice.polis.pub", Display: other, URL: src + "/content/pub.polis.core/attestation/nope.json"}})
	if c := outcome(w.run(t), "display.authorised"); c.Outcome != sitecheck.OutcomeFailed {
		t.Fatalf("display.authorised = %s: %s", c.Outcome, c.Detail)
	}
}

// A record whose bytes were changed after signing does not verify.
func TestATamperedRecordFails(t *testing.T) {
	w := newWorld(t)
	p := filepath.Join(w.dir, "content", "pub.polis.core", "attestation", w.recordID+".json")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(strings.Replace(string(b), `"asserted": "`, `"asserted": "1`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if c := outcome(w.run(t), "display.authorised"); c.Outcome == sitecheck.OutcomePassed {
		t.Fatalf("a tampered record passed: %s", c.Detail)
	}
}

// A website that does not serve the site's posts at their addresses fails:
// polis.pub sends readers there.
func TestAWebsiteNotServingPostsAtTheirAddressesFails(t *testing.T) {
	w := newWorld(t)
	w.net["alice.example"] = displaySite(string(projection.ConfirmationFor(src)), nil)
	c := outcome(w.run(t), "display.posts")
	if c.Outcome != sitecheck.OutcomeFailed || len(c.Findings) != 1 || !strings.Contains(c.Findings[0], "/posts/20261129/hi.html answers 404") {
		t.Fatalf("display.posts = %s: %s %v", c.Outcome, c.Detail, c.Findings)
	}
}

// A redirect that stays on the website is followed; one off it is not.
func TestPostRedirectsCountOnlyWhileTheyStayOnTheWebsite(t *testing.T) {
	w := newWorld(t)
	conf := string(projection.ConfirmationFor(src))
	w.net["alice.example"] = http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case projection.ConfirmationPath:
			_, _ = rw.Write([]byte(conf))
		case "/posts/20261129/hi.html":
			http.Redirect(rw, r, "/posts/20261129/hi", http.StatusPermanentRedirect)
		case "/posts/20261129/hi":
			rw.WriteHeader(http.StatusOK)
		default:
			http.NotFound(rw, r)
		}
	})
	if c := outcome(w.run(t), "display.posts"); c.Outcome != sitecheck.OutcomePassed {
		t.Fatalf("a same-site redirect: display.posts = %s %v", c.Outcome, c.Findings)
	}

	w.net["alice.example"] = http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == projection.ConfirmationPath {
			_, _ = rw.Write([]byte(conf))
			return
		}
		http.Redirect(rw, r, "https://elsewhere.example"+r.URL.Path, http.StatusFound)
	})
	if c := outcome(w.run(t), "display.posts"); c.Outcome != sitecheck.OutcomeFailed {
		t.Fatalf("an off-site redirect: display.posts = %s", c.Outcome)
	}
}

// No confirmation file, or one served only through a redirect: not a display.
func TestAnAddressWithNoConfirmationFileIsNotADisplay(t *testing.T) {
	n := net{"alice.example": displaySite("", nil)}
	if _, err := (&Checker{HTTP: n.client(), DiscoveryURL: ds}).Run(display); !errors.Is(err, ErrNotADisplay) {
		t.Fatalf("no file: err = %v", err)
	}
	n["alice.example"] = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://other.example"+projection.ConfirmationPath, http.StatusFound)
	})
	if _, err := (&Checker{HTTP: n.client(), DiscoveryURL: ds}).Run(display); !errors.Is(err, ErrNotADisplay) {
		t.Fatalf("a redirected file: err = %v", err)
	}
}

// An unreachable discovery service is no obstacle: the site's own index is
// read instead.
func TestAnUnreachableDiscoveryServiceFallsBackToTheSitesIndex(t *testing.T) {
	w := newWorld(t)
	delete(w.net, "ds.test")
	b, _ := os.ReadFile(filepath.Join(w.dir, "content", "pub.polis.core", "index.jsonl"))
	line := `{"type":"attestation","path":"content/pub.polis.core/attestation/` + w.recordID + `.json"}` + "\n"
	if !strings.Contains(string(b), w.recordID) {
		_ = os.WriteFile(filepath.Join(w.dir, "content", "pub.polis.core", "index.jsonl"), append(b, line...), 0o644)
	}
	if c := outcome(w.run(t), "display.authorised"); c.Outcome != sitecheck.OutcomePassed {
		t.Fatalf("display.authorised = %s: %s", c.Outcome, c.Detail)
	}
}

// Every check this package emits is declared (and so explained) in sitecheck,
// so validate.polis.pub never shows a result nobody explained.
func TestEveryDisplayCheckIsDeclared(t *testing.T) {
	declared := map[string]bool{}
	for _, id := range sitecheck.DisplayChecks {
		declared[id] = true
	}
	w := newWorld(t)
	for _, c := range w.run(t).Checks {
		if !declared[c.ID] {
			t.Errorf("%s is emitted but not in sitecheck.DisplayChecks", c.ID)
		}
	}
}

func redirectsTo(target string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target+r.URL.Path, http.StatusPermanentRedirect)
	}
}

// The same domain's www twin is followed, once, and the report says it is
// about the twin, never the address asked.
func TestARedirectToTheWwwTwinIsFollowedAndSaid(t *testing.T) {
	w := newWorld(t)
	w.net["www.alice.example"] = redirectsTo(display)
	r, err := (&Checker{HTTP: w.net.client(), DiscoveryURL: ds}).Run("https://www.alice.example")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if r.Target != display || r.RedirectedFrom != "https://www.alice.example" || !strings.Contains(r.Note, "redirects to "+display) {
		t.Fatalf("target %q, from %q, note %q", r.Target, r.RedirectedFrom, r.Note)
	}
	if c := outcome(r, "display.authorised"); c.Outcome != sitecheck.OutcomePassed {
		t.Fatalf("display.authorised = %s: %s", c.Outcome, c.Detail)
	}
}

// A redirect to another domain is not followed: the answer says where it
// leads and to validate that.
func TestARedirectToAnotherDomainIsNotFollowed(t *testing.T) {
	w := newWorld(t)
	w.net["elsewhere.example"] = redirectsTo(display)
	_, err := (&Checker{HTTP: w.net.client(), DiscoveryURL: ds}).Run("https://elsewhere.example")
	var re *RedirectError
	if !errors.As(err, &re) || re.Followed || re.To != display || !errors.Is(err, ErrNotADisplay) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(err.Error(), "not followed: validate alice.example itself") {
		t.Errorf("message = %q", err.Error())
	}
}

// A twin that is no display either says so; and the twin's own redirect is
// never followed (one hop).
func TestATwinThatIsNoDisplayEitherSaysSo(t *testing.T) {
	n := net{"www.nobody.example": redirectsTo("https://nobody.example"), "nobody.example": redirectsTo("https://www.nobody.example")}
	_, err := (&Checker{HTTP: n.client(), DiscoveryURL: ds}).Run("https://www.nobody.example")
	var re *RedirectError
	if !errors.As(err, &re) || !re.Followed || !strings.Contains(err.Error(), "which serves no") {
		t.Fatalf("err = %v", err)
	}
}
