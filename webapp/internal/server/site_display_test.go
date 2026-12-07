package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/sitedisplay"
)

func confirmedCache(t *testing.T, source, origin string) *sitedisplay.Cache {
	t.Helper()
	c := &sitedisplay.Cache{
		List:    func(context.Context) ([]sitedisplay.Claim, error) { return []sitedisplay.Claim{{Source: source, Display: origin}}, nil },
		Confirm: func(context.Context, string, string) (bool, error) { return true, nil },
	}
	if err := c.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	return c
}

// ⭐ A JSON answer of items names a site with a display website by it; any
// other answer passes through byte for byte.
func TestAnswersOfItemsCarryDisplayDomains(t *testing.T) {
	c := confirmedCache(t, "dana.polis.pub", "https://www.danawrites.com")
	items := `{"items":[{"type":"post","author_domain":"dana.polis.pub","url":"https://dana.polis.pub/writing/boogie-woogier"}]}`
	h := WithDisplays(func() *sitedisplay.Cache { return c }, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "html") {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(items))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(items))
	})
	call := func(path, accept string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Accept", accept)
		w := httptest.NewRecorder()
		h(w, req)
		return w
	}
	var doc struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(call("/pql/x", "application/json").Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Items[0]["author_display"] != "https://www.danawrites.com" || doc.Items[0]["display_url"] != "https://www.danawrites.com/writing/boogie-woogier" {
		t.Errorf("item = %v", doc.Items[0])
	}
	if got := call("/pql/html", "application/json").Body.String(); got != items {
		t.Errorf("a non-JSON answer changed: %s", got)
	}
	if got := call("/pql/x", "text/html").Body.String(); got != items {
		t.Errorf("an HTML request changed: %s", got)
	}
	if got := call("/pql/x?format=json", "text/html").Body.String(); !strings.Contains(got, "author_display") {
		t.Errorf("?format=json was not annotated: %s", got)
	}
}

// The site's own /pql/ and /v1/query answer with the display domain of a site
// that has one (here, the site itself), and still agree with each other.
func TestPQLAndQueryShowAProjectedSiteByItsDisplayDomain(t *testing.T) {
	s, h := queryRoutes(t)
	if code, out := apiCall(t, h, "POST", "/v1/content/post", mint(t, s), `{"markdown":"# Shown\n\nThere.\n","filename":"shown"}`); code != 200 && code != 201 {
		t.Fatalf("publish = %d %v", code, out)
	}
	host := strings.TrimPrefix(strings.TrimPrefix(s.GetBaseURL(), "https://"), "http://")
	s.SiteDisplay = confirmedCache(t, host, "https://display.example")
	for _, p := range []string{"/pql/all+posts+by+date", "/v1/query?pql=all+posts+by+date"} {
		w := get(t, h, p, "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"author_display":"https://display.example"`) {
			t.Errorf("%s: %d %s", p, w.Code, w.Body.String())
		}
	}
}
