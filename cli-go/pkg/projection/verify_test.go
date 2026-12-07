package projection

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
)

// network serves the source site from its own files and the display website
// from a map, by host.
type network struct {
	sourceDir string
	display   map[string]string // path → body on vdibart.com
}

func (n *network) client() *http.Client {
	return &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		switch r.URL.Host {
		case "alice.polis.pub":
			b, err := os.ReadFile(filepath.Join(n.sourceDir, filepath.FromSlash(strings.TrimPrefix(r.URL.Path, "/"))))
			if err != nil {
				http.NotFound(w, r)
			} else {
				_, _ = w.Write(b)
			}
		case "vdibart.com":
			if body, ok := n.display[r.URL.Path]; ok {
				_, _ = w.WriteString(body)
			} else {
				http.NotFound(w, r)
			}
		default:
			return nil, errors.New("no such host")
		}
		return w.Result(), nil
	})}
}

func authorisedNetwork(t *testing.T) (*network, Signer, *Outcome) {
	t.Helper()
	s := newSite(t)
	n := &network{display: map[string]string{ConfirmationPath: string(ConfirmationFor(source))}}
	dir, _ := s.Site.Store().RealPath("")
	n.sourceDir = dir
	out, _, err := Add(context.Background(), s, n.client(), "vdibart.com")
	if err != nil {
		t.Fatal(err)
	}
	return n, s, out
}

func TestADisplayIsAuthorisedOnlyWithBothHalves(t *testing.T) {
	n, s, out := authorisedNetwork(t)
	ctx := context.Background()

	v := VerifyDisplay(ctx, n.client(), "https://vdibart.com", nil)
	if !v.Authorised || len(v.Sources) != 1 || v.Sources[0].Status != attestation.StatusValid {
		t.Fatalf("both halves, read from the site's own index = %+v", v)
	}
	// The same through a lookup (the discovery service's answer).
	lookup := func(context.Context, string) ([]Claim, error) {
		return []Claim{{Source: "alice.polis.pub", RecordURL: out.Projection.AttestationURL}}, nil
	}
	if v := VerifyDisplay(ctx, n.client(), "https://vdibart.com", lookup); !v.Authorised {
		t.Fatalf("through a lookup = %+v", v)
	}

	// The website's half missing, or naming someone else.
	delete(n.display, ConfirmationPath)
	if v := VerifyDisplay(ctx, n.client(), "https://vdibart.com", nil); v.Authorised || v.Confirmed {
		t.Errorf("no confirmation file = %+v", v)
	}
	n.display[ConfirmationPath] = string(ConfirmationFor("https://bob.polis.pub"))
	if v := VerifyDisplay(ctx, n.client(), "https://vdibart.com", nil); v.Authorised {
		t.Errorf("a confirmation naming another site = %+v", v)
	}
	n.display[ConfirmationPath] = string(ConfirmationFor(source))

	// A withdrawn_by pointer is not signed: a false one changes nothing.
	recPath := filepath.Join(n.sourceDir, filepath.FromSlash(attestation.Key(out.Projection.AttestationID)))
	raw, _ := os.ReadFile(recPath)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	m["withdrawn_by"] = "https://alice.polis.pub/content/pub.polis.core/attestation/nope.json"
	forged, _ := json.MarshalIndent(m, "", "  ")
	_ = os.WriteFile(recPath, forged, 0o644)
	if v := VerifyDisplay(ctx, n.client(), "https://vdibart.com", nil); !v.Authorised {
		t.Errorf("a false withdrawal pointer withdrew it: %+v", v)
	}
	_ = os.WriteFile(recPath, raw, 0o644)

	// A real withdrawal does.
	if _, err := Remove(s, "vdibart.com"); err != nil {
		t.Fatal(err)
	}
	if v := VerifyDisplay(ctx, n.client(), "https://vdibart.com", lookup); v.Authorised || !v.Sources[0].Withdrawn {
		t.Errorf("after the site withdrew = %+v", v)
	}
}

func TestATamperedProjectionRecordIsNotAnAuthorisation(t *testing.T) {
	n, _, out := authorisedNetwork(t)
	recPath := filepath.Join(n.sourceDir, filepath.FromSlash(attestation.Key(out.Projection.AttestationID)))
	raw, _ := os.ReadFile(recPath)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	m["asserted"] = "2020-01-01T00:00:00Z" // still names the website, but the signature no longer covers it
	b, _ := json.MarshalIndent(m, "", "  ")
	_ = os.WriteFile(recPath, b, 0o644)
	v := VerifyDisplay(context.Background(), n.client(), "https://vdibart.com", nil)
	if v.Authorised || v.Sources[0].Status == attestation.StatusValid {
		t.Errorf("a tampered record = %+v", v)
	}
}
