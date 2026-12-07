package netguard

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOnlyPublicAddressesArePublic(t *testing.T) {
	refused := []string{
		"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1",
		"0.0.0.0", "0.1.2.3", "224.0.0.1", "::1", "fdaa::3", "fd00::1", "fe80::1", "::",
	}
	for _, s := range refused {
		if Public(net.ParseIP(s)) {
			t.Errorf("%s must not be public", s)
		}
	}
	for _, s := range []string{"1.1.1.1", "66.241.124.1", "2606:4700::1111"} {
		if !Public(net.ParseIP(s)) {
			t.Errorf("%s should be public", s)
		}
	}
}

// The guard refuses loopback even when the server is up and answering: the
// test server below is reachable, and the default client must not reach it.
func TestTheDefaultClientRefusesLoopback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("secret")) }))
	defer srv.Close()
	_, err := NewClient(Options{}).Get(srv.URL)
	if err == nil || !errors.Is(err, ErrRefused) {
		t.Fatalf("want a refusal, got %v", err)
	}
}

func TestNamesThatPointInwardAreRefusedBeforeAnyLookup(t *testing.T) {
	for _, h := range []string{"localhost", "polis-db.internal", "app.flycast", "printer.local"} {
		_, err := NewClient(Options{}).Get("http://" + h + "/")
		if err == nil || !errors.Is(err, ErrRefused) {
			t.Errorf("%s: want a refusal, got %v", h, err)
		}
	}
}

// A redirect to an inward address is dialled through the same guard.
func TestARedirectInwardIsRefused(t *testing.T) {
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("secret")) }))
	defer inner.Close()
	outer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, inner.URL, http.StatusFound)
	}))
	defer outer.Close()
	outerPort := outer.Listener.Addr().(*net.TCPAddr).Port
	c := NewClient(Options{AllowAddr: func(ip net.IP, port int) bool { return port == outerPort }})
	_, err := c.Get(outer.URL)
	if err == nil || !errors.Is(err, ErrRefused) {
		t.Fatalf("the redirect inward must be refused, got %v", err)
	}
}

func TestABodyPastTheCapFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(strings.Repeat("x", 100)))
		w.(http.Flusher).Flush() // no Content-Length: the cap must hold while reading
		_, _ = w.Write([]byte(strings.Repeat("x", 100)))
	}))
	defer srv.Close()
	c := NewClient(Options{MaxBody: 150, AllowAddr: func(net.IP, int) bool { return true }})
	res, err := c.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if _, err := io.ReadAll(res.Body); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("want ErrTooLarge, got %v", err)
	}
	// Exactly at the cap is fine.
	ok := NewClient(Options{MaxBody: 200, AllowAddr: func(net.IP, int) bool { return true }})
	res2, err := ok.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer res2.Body.Close()
	if b, err := io.ReadAll(res2.Body); err != nil || len(b) != 200 {
		t.Fatalf("a body at the cap should read whole: %d bytes, %v", len(b), err)
	}
}
