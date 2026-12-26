package http

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnonLimiterStaysBoundedUnderAKeyFlood(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	l := newAnonWriteLimiter(30, 600)
	l.now = func() time.Time { return now }

	for i := range anonLimiterMaxKeys {
		ok, _ := l.allow("flood-"+strconv.Itoa(i), "203.0.113.9")
		require.True(t, ok)
	}
	assert.LessOrEqual(t, len(l.windows), anonLimiterMaxKeys, "random artefact ids never grow the map past its cap")

	for range 30 {
		ok, _ := l.allow("victim", "198.51.100.7")
		require.True(t, ok)
	}
	ok, _ := l.allow("victim", "198.51.100.7")
	assert.False(t, ok, "budgets still apply once the map is full")

	start := time.Now()
	for i := range 20_000 {
		l.allow("flood2-"+strconv.Itoa(i), "203.0.113.9")
	}
	assert.Less(t, time.Since(start), 2*time.Second, "a full map is never scanned on every request")
	assert.LessOrEqual(t, len(l.windows), anonLimiterMaxKeys)
	ok, _ = l.allow("victim", "198.51.100.7")
	assert.False(t, ok, "a flood of one-shot keys does not evict a busy budget")
}
