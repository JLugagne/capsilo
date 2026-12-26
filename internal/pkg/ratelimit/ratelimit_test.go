package ratelimit_test

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/pkg/ratelimit"
	"github.com/stretchr/testify/assert"
)

func TestLimiterFixedWindowPerKey(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	l := ratelimit.NewWithClock(2, time.Minute, func() time.Time { return now })

	ok, _ := l.Allow("a")
	assert.True(t, ok)
	ok, _ = l.Allow("a")
	assert.True(t, ok)
	ok, retry := l.Allow("a")
	assert.False(t, ok)
	assert.Equal(t, time.Minute, retry)

	ok, _ = l.Allow("b")
	assert.True(t, ok, "keys have their own budget")

	now = now.Add(30 * time.Second)
	ok, retry = l.Allow("a")
	assert.False(t, ok)
	assert.Equal(t, 30*time.Second, retry)

	now = now.Add(30 * time.Second)
	ok, _ = l.Allow("a")
	assert.True(t, ok, "a new window resets the budget")
}

func TestClientIPUsesTheTrustedHop(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.9:1234"
	assert.Equal(t, "10.0.0.9", ratelimit.ClientIP(r, 1))

	r.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.7")
	assert.Equal(t, "203.0.113.7", ratelimit.ClientIP(r, 1), "client-supplied entries on the left are ignored")
	assert.Equal(t, "6.6.6.6", ratelimit.ClientIP(r, 2))
	assert.Equal(t, "10.0.0.9", ratelimit.ClientIP(r, 5), "fewer XFF entries than trusted hops falls back to RemoteAddr")
	assert.Equal(t, "10.0.0.9", ratelimit.ClientIP(r, 0), "0 trusted hops ignores X-Forwarded-For")

	// Multiple X-Forwarded-For header lines (proxy appending a second header instead of folding):
	// the proxy's rightmost header must win over an attacker-supplied first header line.
	r2 := httptest.NewRequest("GET", "/", nil)
	r2.RemoteAddr = "10.0.0.9:1234"
	r2.Header.Add("X-Forwarded-For", "1.2.3.4")
	r2.Header.Add("X-Forwarded-For", "198.51.100.42")
	assert.Equal(t, "198.51.100.42", ratelimit.ClientIP(r2, 1), "must read all X-Forwarded-For header lines")
	assert.Equal(t, "1.2.3.4", ratelimit.ClientIP(r2, 2))
}

func TestLimiterHardCapsKeysInBoundedTime(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	l := ratelimit.NewWithClock(2, time.Minute, func() time.Time { return now })

	// Exhaust hot key first so we can verify it isn't evicted by single-hit flood keys.
	ok, _ := l.Allow("hot")
	assert.True(t, ok)
	ok, _ = l.Allow("hot")
	assert.True(t, ok)
	ok, _ = l.Allow("hot")
	assert.False(t, ok)

	// Insert well beyond maxKeys within a single window; must stay bounded and fast.
	start := time.Now()
	for i := 0; i < 60_000; i++ {
		l.Allow(string(rune('k')) + time.Duration(i).String())
	}
	assert.Less(t, time.Since(start), 5*time.Second, "flooding beyond maxKeys must stay O(1) per call")

	// Hot key should still be rate-limited (low-count flood keys are evicted first).
	ok, _ = l.Allow("hot")
	assert.False(t, ok, "hot key must survive single-hit key flood")
}
