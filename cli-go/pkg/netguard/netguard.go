// Package netguard is an HTTP client for fetching addresses someone else chose,
// from a server that must not be turned against its own network.
//
// A public service that fetches whatever address it is given (a validator, a
// webhook, a link preview) can be pointed at the machines around it: a cloud
// metadata endpoint, a database on a private network, the service itself on
// loopback. The guard is decided on the ADDRESS ACTUALLY DIALLED, after DNS, so
// neither a hostname that resolves inward nor a redirect to one gets through.
//
// ⛔ Refused: loopback, private (RFC 1918 and IPv6 unique-local, which covers
// Fly's private network, fdaa::/16), link-local, CGNAT (100.64/10), unspecified,
// multicast, the 0/8 "this network" block, and any port but 80 and 443. Names
// ending .internal, .flycast or .local are refused before any lookup.
//
// The CLI does not use this: it fetches what its own user typed, on their own
// machine. Use it wherever a server fetches for a stranger.
package netguard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
	"time"
)

// ErrRefused is returned (wrapped) for an address the guard will not reach.
var ErrRefused = errors.New("refused: not a public address")

// ErrTooLarge is returned (wrapped) when a response body passes the cap.
var ErrTooLarge = errors.New("response too large")

// Options bound one client.
type Options struct {
	// Timeout is the whole of one request, response body included.
	Timeout time.Duration
	// MaxBody caps each response body; reading past it fails with ErrTooLarge.
	MaxBody int64
	// AllowAddr, when set, is consulted instead of the public-address rule.
	// For tests that must reach a local server; never set it in production.
	AllowAddr func(ip net.IP, port int) bool
}

// DefaultOptions suit fetching a site's small public files.
var DefaultOptions = Options{Timeout: 15 * time.Second, MaxBody: 8 << 20}

var cgnat = mustCIDR("100.64.0.0/10")
var thisNetwork = mustCIDR("0.0.0.0/8")

func mustCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return n
}

// Public reports whether ip is an address the guard will dial.
func Public(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	switch {
	case ip.IsLoopback(), ip.IsPrivate(), ip.IsLinkLocalUnicast(), ip.IsLinkLocalMulticast(),
		ip.IsInterfaceLocalMulticast(), ip.IsMulticast(), ip.IsUnspecified():
		return false
	case cgnat.Contains(ip), thisNetwork.Contains(ip):
		return false
	}
	return true
}

// refusedName reports a host name the guard refuses without a lookup.
func refusedName(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if h == "localhost" {
		return true
	}
	for _, s := range []string{".internal", ".flycast", ".local", ".localhost"} {
		if strings.HasSuffix(h, s) {
			return true
		}
	}
	return false
}

// NewClient returns an http.Client that dials only public addresses on ports
// 80 and 443, caps each response body, and times each request out.
func NewClient(o Options) *http.Client {
	if o.Timeout <= 0 {
		o.Timeout = DefaultOptions.Timeout
	}
	if o.MaxBody <= 0 {
		o.MaxBody = DefaultOptions.MaxBody
	}
	allow := o.AllowAddr
	if allow == nil {
		allow = func(ip net.IP, port int) bool { return Public(ip) && (port == 80 || port == 443) }
	}
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		// The check runs on the address being connected to, after resolution:
		// the only place a name that resolves inward is caught.
		Control: func(network, address string, _ syscall.RawConn) error {
			host, portStr, err := net.SplitHostPort(address)
			if err != nil {
				return fmt.Errorf("%w: %s", ErrRefused, address)
			}
			var port int
			_, _ = fmt.Sscanf(portStr, "%d", &port)
			if ip := net.ParseIP(host); ip == nil || !allow(ip, port) {
				return fmt.Errorf("%w: %s", ErrRefused, address)
			}
			return nil
		},
	}
	tr := &http.Transport{
		Proxy: nil, // never through an environment proxy: the guard must see the real address
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if host, _, err := net.SplitHostPort(addr); err == nil && refusedName(host) {
				return nil, fmt.Errorf("%w: %s", ErrRefused, host)
			}
			return dialer.DialContext(ctx, network, addr)
		},
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		MaxIdleConns:          32,
		IdleConnTimeout:       60 * time.Second,
	}
	return &http.Client{
		Timeout:   o.Timeout,
		Transport: &capped{rt: tr, max: o.MaxBody},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("stopped after 5 redirects")
			}
			return nil // each hop is dialled through the same guard
		},
	}
}

// capped limits every response body it hands back.
type capped struct {
	rt  http.RoundTripper
	max int64
}

func (c *capped) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := c.rt.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if res.ContentLength > c.max {
		_ = res.Body.Close()
		return nil, fmt.Errorf("%w: %d bytes declared, %d allowed", ErrTooLarge, res.ContentLength, c.max)
	}
	res.Body = &limited{r: res.Body, left: c.max}
	return res, nil
}

type limited struct {
	r    io.ReadCloser
	left int64
}

func (l *limited) Read(p []byte) (int, error) {
	if l.left <= 0 {
		// One byte more tells a body that ends exactly at the cap from one that runs past it.
		var one [1]byte
		if n, _ := l.r.Read(one[:]); n > 0 {
			return 0, ErrTooLarge
		}
		return 0, io.EOF
	}
	if int64(len(p)) > l.left {
		p = p[:l.left]
	}
	n, err := l.r.Read(p)
	l.left -= int64(n)
	return n, err
}

func (l *limited) Close() error { return l.r.Close() }
