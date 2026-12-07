package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/dispatch"
	"github.com/vdibart/polis-cli/cli-go/pkg/mode"
	"github.com/vdibart/polis-cli/cli-go/pkg/projection"
)

type receiver struct {
	mu     sync.Mutex
	bodies [][]byte
	sigs   []string
}

func (rc *receiver) handler(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	rc.mu.Lock()
	rc.bodies = append(rc.bodies, b)
	rc.sigs = append(rc.sigs, r.Header.Get(dispatch.HeaderSignature))
	rc.mu.Unlock()
}

func (rc *receiver) count() int { rc.mu.Lock(); defer rc.mu.Unlock(); return len(rc.bodies) }

// ⭐ The owner subscribes an address; the next post reaches it as a signed
// POST the receiver can verify with the secret it was shown once.
func TestAWebhookTheOwnerAddsReceivesTheNextPostSigned(t *testing.T) {
	s, h := queryRoutes(t)
	rc := &receiver{}
	srv := httptest.NewServer(http.HandlerFunc(rc.handler))
	defer srv.Close()
	owner := mint(t, s)

	code, body := apiCall(t, h, "POST", "/v1/site/webhooks", owner, `{"sentence":"all posts from me","target":"`+srv.URL+`/hook?token=SECRET"}`)
	if code != 200 && code != 201 {
		t.Fatalf("add = %d %v", code, body)
	}
	made := body["webhook"].(map[string]any)
	secret, _ := made["secret"].(string)
	if made["state"] != "live" || !strings.HasPrefix(secret, "whsec_") || strings.Contains(made["target"].(string), "SECRET") {
		t.Fatalf("made = %v", made)
	}
	_, list := apiCall(t, h, "GET", "/v1/site/webhooks", mint(t, s, "read"), "")
	raw, _ := json.Marshal(list)
	if strings.Contains(string(raw), secret) || strings.Contains(string(raw), "SECRET") {
		t.Fatalf("the listing shows a secret or a query string: %s", raw)
	}

	if code, _ := apiCall(t, h, "POST", "/v1/content/post", owner, `{"markdown":"# Hooked\n\nhello"}`); code >= 300 {
		t.Fatalf("publish = %d", code)
	}
	deadline := time.Now().Add(5 * time.Second)
	for rc.count() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if rc.count() != 1 {
		t.Fatalf("the receiver got %d deliveries", rc.count())
	}
	if err := dispatch.VerifySignature(secret, rc.sigs[0], rc.bodies[0], time.Now(), dispatch.SignatureTolerance); err != nil {
		t.Errorf("the receiver cannot verify it: %v", err)
	}
	var p map[string]any
	_ = json.Unmarshal(rc.bodies[0], &p)
	if p["event"] != dispatch.PostPublished {
		t.Errorf("payload = %v", p)
	}
	var att map[string]any
	for time.Now().Before(deadline.Add(5 * time.Second)) {
		_, att = apiCall(t, h, "GET", "/v1/site/webhooks/attempts?id="+made["id"].(string), owner, "")
		if len(att["attempts"].([]any)) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if a := att["attempts"].([]any); len(a) != 1 || a[0].(map[string]any)["outcome"] != "delivered" {
		t.Errorf("attempts = %v", att)
	}
}

// An agent (publish scope) makes a live webhook only to a website the owner
// has authorised; anywhere else it waits until the owner confirms, and the
// agent cannot confirm it. A read-scoped token cannot make one at all.
func TestAnAgentsWebhookWaitsUnlessItsTargetIsAnAuthorisedWebsite(t *testing.T) {
	s, h := queryRoutes(t)
	site := strings.TrimRight(s.GetBaseURL(), "/")
	s.projectionHTTP = displayWebsite("vdibart.com", string(projection.ConfirmationFor(site)))
	owner, agent := mint(t, s), mint(t, s, "integrations")

	for _, scope := range []string{"read", "publish"} {
		if code, _ := apiCall(t, h, "POST", "/v1/site/webhooks", mint(t, s, scope), `{"sentence":"all posts from me","target":"https://elsewhere.example/h"}`); code != 403 && code != 401 {
			t.Errorf("a %s token made a webhook: %d", scope, code)
		}
	}
	_, body := apiCall(t, h, "POST", "/v1/site/webhooks", agent, `{"sentence":"all posts from me","target":"https://elsewhere.example/h"}`)
	waiting := body["webhook"].(map[string]any)
	if waiting["state"] != dispatch.StateWaiting || waiting["created_by"] == "owner" {
		t.Fatalf("an agent's webhook elsewhere = %v, want waiting", waiting)
	}
	id := waiting["id"].(string)
	if code, _ := apiCall(t, h, "POST", "/v1/site/webhooks/confirm", agent, `{"id":"`+id+`"}`); code != 403 && code != 401 {
		t.Errorf("an agent confirmed its own webhook: %d", code)
	}
	if code, body := apiCall(t, h, "POST", "/v1/site/webhooks/confirm", owner, `{"id":"`+id+`"}`); code != 200 || body["webhook"].(map[string]any)["state"] != "live" {
		t.Errorf("owner confirm = %d %v", code, body)
	}

	if code, _ := apiCall(t, h, "POST", "/v1/site/projections", owner, `{"domain":"vdibart.com"}`); code >= 300 {
		t.Fatalf("authorise = %d", code)
	}
	_, body = apiCall(t, h, "POST", "/v1/site/webhooks", agent, `{"sentence":"all posts from me","target":"https://vdibart.com/polis-webhook"}`)
	if body["webhook"].(map[string]any)["state"] != "live" {
		t.Errorf("an agent's webhook to the authorised website = %v, want live", body)
	}
	if code, _ := apiCall(t, h, "POST", "/v1/site/webhooks", owner, `{"sentence":"all posts by date","target":"https://vdibart.com/h"}`); code != 400 {
		t.Errorf("a sentence outside the table = %d, want 400", code)
	}
}

// On polis.pub (custodied) a webhook to an inward address is refused when it
// is made.
func TestOnPolisPubAWebhookToAnInwardAddressIsRefused(t *testing.T) {
	s, h := queryRoutes(t)
	s.Mode = mode.Custodied
	owner := mint(t, s)
	for _, target := range []string{"http://example.com/h", "https://127.0.0.1/h", "https://10.1.2.3/h", "https://169.254.169.254/latest/meta-data", "https://db.internal/h"} {
		if code, body := apiCall(t, h, "POST", "/v1/site/webhooks", owner, `{"sentence":"all posts from me","target":"`+target+`"}`); code != 400 {
			t.Errorf("%s = %d %v, want 400", target, code, body)
		}
	}
}

// ⭐ The owner's webhooks stay the owner's: an agent may remove or test only a
// webhook its own grant added; the owner may act on any.
func TestAnAgentManagesOnlyTheWebhooksItAdded(t *testing.T) {
	s, h := queryRoutes(t)
	owner := mint(t, s)
	agentA, _ := mintVia(t, s, "Claude", "integrations")
	agentB, _ := mintVia(t, s, "Other agent", "integrations")

	_, body := apiCall(t, h, "POST", "/v1/site/webhooks", owner, `{"sentence":"all posts from me","target":"https://owner.example/h"}`)
	ownerID := body["webhook"].(map[string]any)["id"].(string)
	_, body = apiCall(t, h, "POST", "/v1/site/webhooks", agentA, `{"sentence":"all posts from me","target":"https://a.example/h"}`)
	aID := body["webhook"].(map[string]any)["id"].(string)

	for _, path := range []string{"/v1/site/webhooks/remove", "/v1/site/webhooks/ping"} {
		if code, _ := apiCall(t, h, "POST", path, agentA, `{"id":"`+ownerID+`"}`); code != 403 {
			t.Errorf("%s on the owner's webhook by an agent = %d, want 403", path, code)
		}
		if code, _ := apiCall(t, h, "POST", path, agentB, `{"id":"`+aID+`"}`); code != 403 {
			t.Errorf("%s on another agent's webhook = %d, want 403", path, code)
		}
	}
	if code, _ := apiCall(t, h, "POST", "/v1/site/webhooks/remove", agentA, `{"id":"`+aID+`"}`); code != 200 {
		t.Errorf("an agent removing its own webhook = %d", code)
	}
	if code, _ := apiCall(t, h, "POST", "/v1/site/webhooks/remove", owner, `{"id":"`+ownerID+`"}`); code != 200 {
		t.Errorf("the owner removing their webhook = %d", code)
	}
}

// A token listing webhooks sees no address's path: a deploy hook keeps its
// secret there.
func TestATokenListingWebhooksSeesNoPath(t *testing.T) {
	s, h := queryRoutes(t)
	owner := mint(t, s)
	if code, _ := apiCall(t, h, "POST", "/v1/site/webhooks", owner, `{"sentence":"all posts from me","target":"https://api.vercel.com/v1/integrations/deploy/prj_abc/SECRETHOOK"}`); code >= 300 {
		t.Fatalf("add = %d", code)
	}
	_, body := apiCall(t, h, "GET", "/v1/site/webhooks", mint(t, s, "read"), "")
	raw, _ := json.Marshal(body)
	if strings.Contains(string(raw), "SECRETHOOK") || strings.Contains(string(raw), "prj_abc") || !strings.Contains(string(raw), "api.vercel.com") {
		t.Errorf("a read token's listing = %s", raw)
	}
}
