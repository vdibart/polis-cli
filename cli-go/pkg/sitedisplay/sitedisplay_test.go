package sitedisplay

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

type fakeWorld struct {
	claims   []Claim
	listErr  error
	confirms map[string]bool // origin -> names the source
	down     map[string]bool // origin -> unreachable
	asked    int
}

func (w *fakeWorld) cache(now *time.Time) *Cache {
	return &Cache{
		List: func(context.Context) ([]Claim, error) { return w.claims, w.listErr },
		Confirm: func(_ context.Context, origin, source string) (bool, error) {
			w.asked++
			if w.down[origin] {
				return false, errors.New("unreachable")
			}
			return w.confirms[origin], nil
		},
		Now: func() time.Time { return *now },
	}
}

// ⭐ A display domain is shown only when the website confirms the site's
// claim: a claim alone (any domain a site names) shows nothing.
func TestADisplayDomainNeedsBothHalves(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	w := &fakeWorld{
		claims: []Claim{
			{Source: "dana.polis.pub", Display: "https://www.danawrites.com"},
			{Source: "mallory.polis.pub", Display: "https://www.nytimes.com"},
			{Source: "bad.polis.pub", Display: "http://insecure.example"},
		},
		confirms: map[string]bool{"https://www.danawrites.com": true},
	}
	c := w.cache(&now)
	if err := c.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := c.Display("Dana.polis.pub"); got != "https://www.danawrites.com" {
		t.Errorf("confirmed site shows %q", got)
	}
	for _, d := range []string{"mallory.polis.pub", "bad.polis.pub", "nobody.polis.pub"} {
		if got := c.Display(d); got != "" {
			t.Errorf("%s shows %q", d, got)
		}
	}
}

// A withdrawn claim, or a website whose file stops naming the site, is
// dropped; a website that does not answer keeps its last answer; a
// confirmation is re-read only after ConfirmEvery.
func TestADisplayDomainFollowsTheClaimAndTheWebsite(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	w := &fakeWorld{
		claims:   []Claim{{Source: "a.polis.pub", Display: "https://a.example"}},
		confirms: map[string]bool{"https://a.example": true},
		down:     map[string]bool{},
	}
	c := w.cache(&now)
	_ = c.Refresh(context.Background())
	_ = c.Refresh(context.Background())
	if w.asked != 1 {
		t.Errorf("asked the website %d times within the interval, want 1", w.asked)
	}
	// Unreachable after the interval: kept.
	now = now.Add(2 * time.Hour)
	w.down["https://a.example"] = true
	_ = c.Refresh(context.Background())
	if c.Display("a.polis.pub") == "" {
		t.Error("an unreachable website lost its display domain")
	}
	// The website stops naming the site: dropped.
	now = now.Add(2 * time.Hour)
	w.down["https://a.example"] = false
	w.confirms["https://a.example"] = false
	_ = c.Refresh(context.Background())
	if c.Display("a.polis.pub") != "" {
		t.Error("a website that no longer names the site still shows")
	}
	// Confirmed again, then the claim is withdrawn: dropped at once.
	now = now.Add(2 * time.Hour)
	w.confirms["https://a.example"] = true
	_ = c.Refresh(context.Background())
	if c.Display("a.polis.pub") == "" {
		t.Fatal("not shown again once confirmed")
	}
	w.claims = nil
	_ = c.Refresh(context.Background())
	if c.Display("a.polis.pub") != "" {
		t.Error("a withdrawn claim still shows")
	}
	// The list failing keeps the last answer.
	w.claims = []Claim{{Source: "a.polis.pub", Display: "https://a.example"}}
	_ = c.Refresh(context.Background())
	w.listErr = errors.New("ds down")
	if err := c.Refresh(context.Background()); err == nil || c.Display("a.polis.pub") == "" {
		t.Errorf("a failed list: err=%v shown=%q", err, c.Display("a.polis.pub"))
	}
}

// Items that name a site with a display website carry its origin and their
// posts' addresses there; the polis addresses stay as they were.
func TestAnswersCarryTheDisplayDomainAndPostAddresses(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	w := &fakeWorld{
		claims:   []Claim{{Source: "dana.polis.pub", Display: "https://www.danawrites.com"}},
		confirms: map[string]bool{"https://www.danawrites.com": true},
	}
	c := w.cache(&now)
	_ = c.Refresh(context.Background())
	body := []byte(`{"items":[
		{"type":"post","author_domain":"dana.polis.pub","url":"https://dana.polis.pub/posts/20261129/a-boogie-woogie-chorus.html"},
		{"type":"post","author_url":"https://dana.polis.pub","url":"https://dana.polis.pub/writing/boogie-woogier"},
		{"type":"comment","author_domain":"bob.polis.pub","url":"https://bob.polis.pub/comments/1/c.html","target_url":"https://dana.polis.pub/content/pub.polis.core/post/writing/boogie-woogier.md"},
		{"type":"profile","author_domain":"dana.polis.pub","recent_post":{"url":"https://dana.polis.pub/posts/20261129/x.html"}},
		{"type":"post","author_domain":"bob.polis.pub","url":"https://bob.polis.pub/posts/1/x.html"}
	],"cursor":"7"}`)
	var doc struct {
		Items  []map[string]any `json:"items"`
		Cursor string           `json:"cursor"`
	}
	if err := json.Unmarshal(c.AnnotateJSON(body), &doc); err != nil {
		t.Fatal(err)
	}
	it := doc.Items
	if it[0]["author_display"] != "https://www.danawrites.com" || it[0]["display_url"] != "https://www.danawrites.com/posts/20261129/a-boogie-woogie-chorus.html" {
		t.Errorf("default post: %v", it[0])
	}
	if it[0]["author_domain"] != "dana.polis.pub" || it[0]["url"] != "https://dana.polis.pub/posts/20261129/a-boogie-woogie-chorus.html" {
		t.Errorf("the polis addresses changed: %v", it[0])
	}
	if it[1]["display_url"] != "https://www.danawrites.com/writing/boogie-woogier" {
		t.Errorf("custom post: %v", it[1])
	}
	if _, ok := it[2]["author_display"]; ok || it[2]["target_display"] != "https://www.danawrites.com" || it[2]["target_display_url"] != "https://www.danawrites.com/writing/boogie-woogier" {
		t.Errorf("comment on a projected post: %v", it[2])
	}
	if rp, _ := it[3]["recent_post"].(map[string]any); rp["display_url"] != "https://www.danawrites.com/posts/20261129/x.html" {
		t.Errorf("profile: %v", it[3])
	}
	if _, ok := it[4]["author_display"]; ok {
		t.Errorf("a site with no display website: %v", it[4])
	}
	if doc.Cursor != "7" {
		t.Error("the rest of the answer was lost")
	}
	// Not an items answer, or nothing to show: the bytes are untouched.
	for _, b := range []string{`[1,2]`, `{"x":1}`, `not json`} {
		if got := string(c.AnnotateJSON([]byte(b))); got != b {
			t.Errorf("%s became %s", b, got)
		}
	}
}
