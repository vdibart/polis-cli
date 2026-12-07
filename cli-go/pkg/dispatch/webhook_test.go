package dispatch

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestASignatureVerifiesAndTamperingOrAgeFails(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	body := Payload(post(PostPublished))
	h := Sign("whsec_x", now, body)
	if err := VerifySignature("whsec_x", h, body, now.Add(time.Minute), SignatureTolerance); err != nil {
		t.Fatalf("a good signature failed: %v", err)
	}
	for name, check := range map[string]func() error{
		"another secret": func() error { return VerifySignature("whsec_y", h, body, now, SignatureTolerance) },
		"changed body":   func() error { return VerifySignature("whsec_x", h, append(body, ' '), now, SignatureTolerance) },
		"too old":        func() error { return VerifySignature("whsec_x", h, body, now.Add(10*time.Minute), SignatureTolerance) },
		"malformed":      func() error { return VerifySignature("whsec_x", "v1=abc", body, now, SignatureTolerance) },
	} {
		if check() == nil {
			t.Errorf("%s: verified", name)
		}
	}
	if strings.Contains(string(body), "\"title\":\"\"") {
		t.Errorf("payload carries empty fields: %s", body)
	}
}

func TestValidateTargetRefusesInwardAddressesWhenStrict(t *testing.T) {
	ctx := context.Background()
	for _, target := range []string{
		"http://example.com/h", "https://127.0.0.1/h", "https://10.0.0.5/h", "https://[fdaa::3]/h",
		"https://169.254.169.254/latest", "https://db.internal/h", "https://x.flycast/h", "https://localhost/h",
		"https://example.com:8443/h", "https://user:pw@example.com/h", "not a url",
	} {
		if err := ValidateTarget(ctx, target, true); !errors.Is(err, ErrBadTarget) {
			t.Errorf("strict %q = %v, want refused", target, err)
		}
	}
	if err := ValidateTarget(ctx, "https://8.8.8.8/h", true); err != nil {
		t.Errorf("a public address was refused: %v", err)
	}
	// Local: the owner's LAN is theirs.
	for _, target := range []string{"http://192.168.1.10:8080/h", "https://127.0.0.1/h"} {
		if err := ValidateTarget(ctx, target, false); err != nil {
			t.Errorf("local %q = %v, want allowed", target, err)
		}
	}
	if r := RedactTarget("https://api.vercel.com/v1/deploy/abc?token=secret#x"); strings.Contains(r, "secret") || strings.Contains(r, "#") {
		t.Errorf("RedactTarget kept the query: %s", r)
	}
}

// The sink signs what it sends, follows no redirect, and classifies answers:
// 2xx done, 5xx/408/429 retry, any other 4xx or a redirect permanent.
func TestTheWebhookSinkSignsAndClassifiesAnswers(t *testing.T) {
	var lastBody []byte
	var lastSig string
	status := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastBody, _ = io.ReadAll(r.Body)
		lastSig = r.Header.Get(HeaderSignature)
		if r.Header.Get(HeaderEvent) == "" || r.Header.Get(HeaderDelivery) == "" {
			t.Error("event headers missing")
		}
		if status == 302 {
			http.Redirect(w, r, "http://127.0.0.1/elsewhere", 302)
			return
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()
	sink := &WebhookSink{Client: NewWebhookClient(false)}
	sub := Subscription{Target: srv.URL + "/hook", Secret: "whsec_s"}
	ev := post(PostPublished)
	ev.ID = "evt_1"

	r := sink.Deliver(context.Background(), sub, ev)
	if r.Err != nil || r.Status != 200 {
		t.Fatalf("200: %+v", r)
	}
	if err := VerifySignature("whsec_s", lastSig, lastBody, time.Now(), SignatureTolerance); err != nil {
		t.Errorf("the receiver could not verify what it got: %v", err)
	}
	for code, permanent := range map[int]bool{500: false, 503: false, 408: false, 429: false, 400: true, 404: true, 410: true, 302: true} {
		status = code
		r := sink.Deliver(context.Background(), sub, ev)
		if r.Err == nil || r.Permanent != permanent {
			t.Errorf("%d: %+v, want permanent=%v", code, r, permanent)
		}
	}
	// netguard refuses a loopback receiver outright, and permanently.
	strict := &WebhookSink{Client: NewWebhookClient(true)}
	if r := strict.Deliver(context.Background(), sub, ev); r.Err == nil || !r.Permanent {
		t.Errorf("strict to loopback: %+v, want refused permanently", r)
	}
}
