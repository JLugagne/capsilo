// Package ratelimit is a per-pod fixed-window limiter keyed by caller, and the trusted
// client address it is usually keyed with.
package ratelimit

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	maxKeys     = 50_000
	evictSample = 16
)

// Limiter admits at most limit hits per key in each fixed window. It is safe for
// concurrent use and its memory is bounded: expired windows are dropped once more than
// 50 000 keys are tracked. State is per process, not shared between pods.
type Limiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	now     func() time.Time
	windows map[string]*fixedWindow
}

type fixedWindow struct {
	start time.Time
	count int
}

// New returns a limiter of limit hits per window and key (limit and window must be positive).
func New(limit int, window time.Duration) *Limiter {
	return NewWithClock(limit, window, time.Now)
}

// NewWithClock is New with an injected clock, for tests.
func NewWithClock(limit int, window time.Duration, now func() time.Time) *Limiter {
	if window <= 0 {
		window = time.Second
	}
	if now == nil {
		now = time.Now
	}
	return &Limiter{limit: limit, window: window, now: now, windows: map[string]*fixedWindow{}}
}

// Allow records one hit for key and reports whether it is within budget; when it is
// not, nothing is recorded and it returns how long until the window resets.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	w, ok := l.windows[key]
	if !ok {
		for len(l.windows) >= maxKeys {
			l.evictOne(now)
		}
		w = &fixedWindow{start: now}
		l.windows[key] = w
	} else if now.Sub(w.start) >= l.window {
		w.start = now
		w.count = 0
	}
	if w.count >= l.limit {
		return false, l.window - now.Sub(w.start)
	}
	w.count++
	return true, 0
}

// evictOne drops one entry in O(evictSample) time, preferring expired windows and
// lowest-count keys so a high-cardinality flood cannot push out actively rate-limited keys.
func (l *Limiter) evictOne(now time.Time) {
	victim, lowest, seen := "", 0, 0
	for k, w := range l.windows {
		count := w.count
		if now.Sub(w.start) >= l.window {
			count = 0
		}
		if victim == "" || count < lowest {
			victim, lowest = k, count
		}
		seen++
		if lowest == 0 || seen >= evictSample {
			break
		}
	}
	delete(l.windows, victim)
}

// ClientIP is the visitor address as seen by the outermost TRUSTED proxy: each of the
// trustedHops reverse proxies in front of the app appends the address it received the
// request from, so the visitor is the trustedHops-th X-Forwarded-For entry from the
// right. Entries further left are client-controlled and never used. When trustedHops <= 0
// (no reverse proxy) or when X-Forwarded-For has fewer entries than trustedHops,
// RemoteAddr is returned directly.
func ClientIP(r *http.Request, trustedHops int) string {
	if trustedHops > 0 {
		var entries []string
		for _, hdr := range r.Header.Values("X-Forwarded-For") {
			for _, p := range strings.Split(hdr, ",") {
				if ip := strings.TrimSpace(p); ip != "" {
					entries = append(entries, ip)
				}
			}
		}
		if len(entries) >= trustedHops {
			return entries[len(entries)-trustedHops]
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
