// Package webhook delivers notifications to user webhooks without letting a URL reach
// internal services (SSRF): every connection is checked after DNS resolution.
package webhook

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/webhookpub"
)

const (
	requestTimeout  = 10 * time.Second
	maxResponseRead = 64 << 10
)

var ErrForbiddenDestination = errors.New("webhook: destination address is not public")

var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),     // RFC 6666 discard-only
	netip.MustParsePrefix("2001::/32"),    // RFC 4380 Teredo
	netip.MustParsePrefix("2001:2::/48"),  // RFC 5180 benchmarking
	netip.MustParsePrefix("2001:10::/28"), // RFC 4843 deprecated ORCHID
	netip.MustParsePrefix("2001:20::/28"), // RFC 7343 ORCHIDv2
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("fec0::/10"),       // RFC 3879 deprecated site-local
	netip.MustParsePrefix("::ffff:0:0:0/96"), // RFC 2765 IPv4-translated
}

// PublicAddress reports whether ip is a globally routable unicast address.
func PublicAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() ||
		ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	for _, p := range blockedPrefixes {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

type sender struct {
	client *http.Client
}

var _ webhookpub.Sender = (*sender)(nil)

// NewSender returns an SSRF-safe sender: no proxy, no redirects, public addresses only.
func NewSender() webhookpub.Sender {
	return newSender(PublicAddress)
}

func newSender(allowed func(netip.Addr) bool) *sender {
	dialer := &net.Dialer{
		Timeout: 5 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !allowed(ap.Addr()) {
				return ErrForbiddenDestination
			}
			return nil
		},
	}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: requestTimeout,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
	}
	return &sender{client: &http.Client{
		Transport: transport,
		Timeout:   requestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
}

func (s *sender) Send(ctx context.Context, url string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return errors.Join(errors.New("webhook: build request"), err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "capsilo-webhook/1")
	resp, err := s.client.Do(req)
	if err != nil {
		// Sanitize dial/transport errors so resolved internal IP addresses are never
		// persisted to last_error and returned to users.
		switch {
		case errors.Is(err, ErrForbiddenDestination):
			return ErrForbiddenDestination
		case errors.Is(err, context.DeadlineExceeded):
			return errors.New("webhook: request timed out")
		default:
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				return errors.New("webhook: request timed out")
			}
			return errors.New("webhook: delivery failed")
		}
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseRead))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("webhook: HTTP %d", resp.StatusCode)
	}
	return nil
}
