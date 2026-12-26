package http

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	"github.com/JLugagne/capsilo/internal/pkg/ratelimit"
)

// Default budgets for ANONYMOUS DocumentDB writes (public contribute artefacts).
// Authenticated (tab-token) writes are attributed and not limited here.
const (
	defaultAnonWritesPerClient   = 20
	defaultAnonWritesPerArtefact = 120
	anonWriteWindow              = time.Minute
	// Shared document clients batch keystrokes, so they write far more often than
	// DocumentDB apps; each update stays bounded by domain.MaxCRDTUpdateBytes.
	anonCRDTWritesPerClient   = 600
	anonCRDTWritesPerArtefact = 3000
	anonLimiterMaxKeys        = 50_000
	// A full limiter evicts the least used of a few sampled keys (expired ones first), so
	// a flood of one-shot keys costs O(1) per request and never evicts a busy budget.
	anonEvictSample = 64
	// Anonymous render exchanges (each counts a view) and public link password attempts.
	anonExchangesPerClient   = 30
	anonExchangesPerArtefact = 600
	passwordTriesPerClient   = 10
	passwordTriesPerArtefact = 100
	// Anonymous DocumentDB reads/queries (public read/contribute artefacts).
	anonDBReadsPerClient   = 120
	anonDBReadsPerArtefact = 600
	// WebSocket upgrade rate limits per client IP and per artefact.
	wsUpgradesPerClient   = 60
	wsUpgradesPerArtefact = 300
)

// anonWriteLimiter is a fixed-window limiter (per pod) for anonymous writes, keyed per
// artefact and per (artefact, client IP).
type anonWriteLimiter struct {
	mu          sync.Mutex
	perClient   int
	perArtefact int
	now         func() time.Time
	windows     map[string]*anonWindow
}

type anonWindow struct {
	start time.Time
	count int
}

func newAnonWriteLimiter(perClient, perArtefact int) *anonWriteLimiter {
	if perClient <= 0 {
		perClient = defaultAnonWritesPerClient
	}
	if perArtefact <= 0 {
		perArtefact = defaultAnonWritesPerArtefact
	}
	return &anonWriteLimiter{perClient: perClient, perArtefact: perArtefact, now: time.Now, windows: map[string]*anonWindow{}}
}

// allow records one write and reports whether it is within budget; when it is not,
// it returns how long until the client may retry.
func (l *anonWriteLimiter) allow(artefactID, clientIP string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	artKey, clientKey := "a|"+artefactID, "c|"+artefactID+"|"+clientIP
	l.makeRoom(now, artKey, clientKey)
	art, client := l.window(artKey, now), l.window(clientKey, now)
	if client.count >= l.perClient {
		return false, anonWriteWindow - now.Sub(client.start)
	}
	if art.count >= l.perArtefact {
		return false, anonWriteWindow - now.Sub(art.start)
	}
	client.count++
	art.count++
	return true, 0
}

func (l *anonWriteLimiter) makeRoom(now time.Time, artKey, clientKey string) {
	need := 0
	for _, k := range []string{artKey, clientKey} {
		if _, ok := l.windows[k]; !ok {
			need++
		}
	}
	for len(l.windows)+need > anonLimiterMaxKeys {
		l.evictOne(now, artKey, clientKey)
	}
}

func (l *anonWriteLimiter) evictOne(now time.Time, artKey, clientKey string) {
	victim, lowest, seen := "", 0, 0
	for k, w := range l.windows {
		if k == artKey || k == clientKey {
			continue
		}
		count := w.count
		if now.Sub(w.start) >= anonWriteWindow {
			count = 0
		}
		if victim == "" || count < lowest {
			victim, lowest = k, count
		}
		seen++
		if lowest <= 1 || seen >= anonEvictSample {
			break
		}
	}
	delete(l.windows, victim)
}

func (l *anonWriteLimiter) window(key string, now time.Time) *anonWindow {
	w, ok := l.windows[key]
	if !ok || now.Sub(w.start) >= anonWriteWindow {
		w = &anonWindow{start: now}
		l.windows[key] = w
	}
	return w
}

func clientIP(r *http.Request, trustedHops int) string {
	return ratelimit.ClientIP(r, trustedHops)
}

// limitAnonymousWrite answers 429 and reports false when an anonymous write is over budget.
func (h *Handler) limitAnonymousWrite(w http.ResponseWriter, r *http.Request, artID, tabToken string) bool {
	return h.limitAnonymous(h.anonLimiter, w, r, artID, tabToken, "too many anonymous writes, retry later")
}

// limitAnonymousRead answers 429 and reports false when an anonymous DocDB read/query is over budget.
func (h *Handler) limitAnonymousRead(w http.ResponseWriter, r *http.Request, artID, tabToken string) bool {
	return h.limitAnonymous(h.anonReadLimiter, w, r, artID, tabToken, "too many anonymous reads, retry later")
}

// limitAnonymous budgets every call that does not come from a signed-in viewer: no
// token, a token that does not validate (it falls back to the public role) or the
// token of an anonymous password session.
func (h *Handler) limitAnonymous(l *anonWriteLimiter, w http.ResponseWriter, r *http.Request, artID, tabToken, message string) bool {
	if tabToken != "" {
		if sess, err := h.svc.ValidateTabToken(r.Context(), tabToken, artID); err == nil && sess.UserID != "" {
			return true
		}
	}
	return h.limit(l, w, r, artID, message)
}

func (h *Handler) limit(l *anonWriteLimiter, w http.ResponseWriter, r *http.Request, artID, message string) bool {
	ok, retry := l.allow(artID, clientIP(r, h.cfg.TrustedProxyHops))
	if ok {
		return true
	}
	secs := int(retry.Round(time.Second) / time.Second)
	if secs < 1 {
		secs = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	httpjson.Error(w, r, http.StatusTooManyRequests, "RATE_LIMITED", message)
	return false
}
