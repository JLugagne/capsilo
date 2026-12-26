package http

import (
	"net/http/httptest"
	"testing"
)

func TestClientIPHonoursTrustedProxyHops(t *testing.T) {
	cases := []struct {
		name, xff, remote string
		hops              int
		want              string
	}{
		{"one proxy: last entry", "1.1.1.1, 198.51.100.1", "10.0.0.1:5000", 1, "198.51.100.1"},
		{"zero hops ignores XFF", "198.51.100.1", "10.0.0.1:5000", 0, "10.0.0.1"},
		{"two proxies: second from the right", "198.51.100.1, 10.42.0.17", "10.0.0.1:5000", 2, "198.51.100.1"},
		{"spoofed prefix is ignored", "6.6.6.6, 198.51.100.1, 10.42.0.17", "10.0.0.1:5000", 2, "198.51.100.1"},
		{"fewer entries than hops falls back to remote", "198.51.100.1", "10.0.0.1:5000", 2, "10.0.0.1"},
		{"no header: remote address", "", "203.0.113.5:4321", 2, "203.0.113.5"},
		{"blank entries skipped", " , 198.51.100.1, ", "10.0.0.1:5000", 1, "198.51.100.1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = c.remote
			if c.xff != "" {
				r.Header.Set("X-Forwarded-For", c.xff)
			}
			if got := clientIP(r, c.hops); got != c.want {
				t.Fatalf("clientIP = %q, want %q", got, c.want)
			}
		})
	}
}
