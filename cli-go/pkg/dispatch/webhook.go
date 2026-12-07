package dispatch

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/netguard"
)

// A webhook is a signed POST of an event to the owner's URL (a Vercel deploy
// hook, a Next.js revalidate route).
//
// THE SIGNATURE. Header Polis-Signature: "t=<unix seconds>,v1=<hex>", where
// v1 is HMAC-SHA256 under the subscription's secret of "<t>.<body>". A
// receiver recomputes it over the exact bytes it received, compares in
// constant time, and refuses a t more than a few minutes old (replay). It
// also skips an event id it has already handled: delivery is at least once.
//
// ⛔ SSRF, BY MODE. On a custodied or remote instance (polis.pub) the target
// was typed by someone over the network: the client is netguard's, which
// dials only public addresses on 80 and 443, decided after DNS, and the
// target is checked the same way when it is registered. A local instance is
// the owner's own machine, which may point a webhook at its own LAN. Either
// way no redirect is followed and the response body is ignored.

// Delivery headers.
const (
	HeaderSignature = "Polis-Signature"
	HeaderEvent     = "Polis-Event"
	HeaderDelivery  = "Polis-Delivery"
	// SignatureTolerance is how old a signature's t may be before a receiver
	// should refuse it.
	SignatureTolerance = 5 * time.Minute
)

// Payload is what a webhook's body says: the event, with no content.
func Payload(ev Event) []byte {
	b, _ := json.Marshal(struct {
		ID     string `json:"id"`
		Event  string `json:"event"`
		Site   string `json:"site"`
		Object Object `json:"object"`
		At     string `json:"at"`
	}{ev.ID, ev.Name, ev.Site, ev.Object, ev.At})
	return b
}

// Sign is the Polis-Signature header value for body at t.
func Sign(secret string, t time.Time, body []byte) string {
	ts := strconv.FormatInt(t.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	return "t=" + ts + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

// VerifySignature checks a Polis-Signature header against body, as a receiver
// should: the HMAC in constant time, and t within tolerance of now.
func VerifySignature(secret, header string, body []byte, now time.Time, tolerance time.Duration) error {
	var ts, sig string
	for _, part := range strings.Split(header, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch k {
		case "t":
			ts = v
		case "v1":
			sig = v
		}
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || sig == "" {
		return errors.New("malformed signature header")
	}
	if d := now.Sub(time.Unix(sec, 0)); d > tolerance || d < -tolerance {
		return errors.New("signature timestamp outside tolerance")
	}
	want := Sign(secret, time.Unix(sec, 0), body)
	if !hmac.Equal([]byte(want), []byte("t="+ts+",v1="+sig)) {
		return errors.New("signature does not match")
	}
	return nil
}

// ErrBadTarget is returned for a webhook address that may not be used.
var ErrBadTarget = errors.New("not a usable webhook address")

// ValidateTarget checks a webhook address before it is stored. strict is
// every mode but local: https only, and the host must resolve to public
// addresses alone.
func ValidateTarget(ctx context.Context, target string, strict bool) error {
	u, err := url.Parse(strings.TrimSpace(target))
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return fmt.Errorf("%w: give a full address, e.g. https://example.com/hook", ErrBadTarget)
	}
	if u.Scheme != "https" && (strict || u.Scheme != "http") {
		return fmt.Errorf("%w: it must be https", ErrBadTarget)
	}
	if !strict {
		return nil
	}
	if p := u.Port(); p != "" && p != "443" {
		return fmt.Errorf("%w: only the standard https port", ErrBadTarget)
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); ip != nil {
		if !netguard.Public(ip) {
			return fmt.Errorf("%w: not a public address", ErrBadTarget)
		}
		return nil
	}
	h := strings.ToLower(host)
	if strings.HasSuffix(h, ".internal") || strings.HasSuffix(h, ".flycast") || strings.HasSuffix(h, ".local") || !strings.Contains(h, ".") {
		return fmt.Errorf("%w: not a public name", ErrBadTarget)
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return fmt.Errorf("%w: the name does not resolve", ErrBadTarget)
	}
	for _, ip := range ips {
		if !netguard.Public(ip.IP) {
			return fmt.Errorf("%w: it resolves to a private address", ErrBadTarget)
		}
	}
	return nil
}

// RedactTarget is a target fit for a listing, an event or a log: no query
// string (it may carry a token) and no user info.
func RedactTarget(target string) string {
	u, err := url.Parse(target)
	if err != nil {
		return ""
	}
	u.User = nil
	if u.RawQuery != "" {
		u.RawQuery = "…"
	}
	u.Fragment = ""
	return u.String()
}

// MaskTarget is a target for a reader who is not its owner: scheme and host,
// and only the last four characters of the path (a deploy hook keeps its
// secret in the path).
func MaskTarget(target string) string {
	u, err := url.Parse(target)
	if err != nil || u.Host == "" {
		return ""
	}
	p := strings.TrimRight(u.Path, "/")
	tail := ""
	if len(p) > 4 {
		tail = "/…" + p[len(p)-4:]
	} else if p != "" {
		tail = "/…"
	}
	return u.Scheme + "://" + u.Host + tail
}

// TargetHost is a target's host, for events.
func TargetHost(target string) string {
	u, err := url.Parse(target)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// NewWebhookClient is the client a webhook is delivered with: netguard's when
// strict, a plain one otherwise; a short timeout; no redirect, ever.
func NewWebhookClient(strict bool) *http.Client {
	var c *http.Client
	if strict {
		c = netguard.NewClient(netguard.Options{Timeout: 5 * time.Second, MaxBody: 64 << 10})
	} else {
		c = &http.Client{Timeout: 5 * time.Second}
	}
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c
}

// WebhookSink delivers events as signed POSTs.
type WebhookSink struct {
	Client *http.Client
	// Now is the clock (tests).
	Now func() time.Time
}

func (s *WebhookSink) Deliver(ctx context.Context, sub Subscription, ev Event) Result {
	if sub.Secret == "" {
		return Result{Err: errors.New("the subscription has no secret"), Permanent: true}
	}
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	body := Payload(ev)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Target, bytes.NewReader(body))
	if err != nil {
		return Result{Err: fmt.Errorf("bad target: %w", err), Permanent: true}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "polis-webhook/1")
	req.Header.Set(HeaderEvent, ev.Name)
	req.Header.Set(HeaderDelivery, ev.ID)
	req.Header.Set(HeaderSignature, Sign(sub.Secret, now, body))
	resp, err := s.Client.Do(req) //nolint:gosec // G704: the target was validated at registration and the client is netguard's on every non-local instance (dials public addresses only, after DNS, no redirects)
	if err != nil {
		if errors.Is(err, netguard.ErrRefused) {
			return Result{Err: errors.New("the address is not a public one"), Permanent: true}
		}
		return Result{Err: errors.New("the receiver could not be reached")}
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
	code := resp.StatusCode
	switch {
	case code >= 200 && code < 300:
		return Result{Status: code}
	case code == http.StatusRequestTimeout || code == http.StatusTooManyRequests || code >= 500:
		return Result{Status: code, Err: fmt.Errorf("the receiver answered %d", code)}
	default:
		// A 3xx (redirects are not followed) or a 4xx: retrying cannot help.
		return Result{Status: code, Err: fmt.Errorf("the receiver answered %d", code), Permanent: true}
	}
}
