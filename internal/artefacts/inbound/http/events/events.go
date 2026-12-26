// Package events serves the authenticated Server-Sent Events stream that tells open
// dashboards when their artefact lists may have changed. It is mounted behind
// RequireUser like every control-plane API (rejecting opaque, artefact and cross-site
// origins) and forwards only an invalidation kind and static reason: never artefact
// ids, titles, audiences, content or credentials.
package events

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/changepub"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/shared"
	"github.com/gorilla/mux"
)

const (
	defaultHeartbeat  = 20 * time.Second
	defaultRetry      = 3 * time.Second
	writeTimeout      = 30 * time.Second
	DefaultMaxPerUser = 8
	DefaultMaxGlobal  = 2000
	retryAfterSeconds = "5"
)

// Config wires the stream route. RequireUser and Hub are required.
type Config struct {
	RequireUser func(http.Handler) http.Handler
	Hub         *Hub
	// Heartbeat overrides the keep-alive interval (tests only; default 20s).
	Heartbeat time.Duration
	// Retry overrides the reconnection delay advertised to EventSource (default 3s).
	Retry time.Duration
}

// Hub tracks authenticated SSE subscribers and fans each invalidation out only to
// subscribers in its audience (a listed user id or a shared group).
type Hub struct {
	mu          sync.RWMutex
	subscribers map[*subscriber]struct{}
	perUser     map[string]int
	maxPerUser  int
	maxGlobal   int
}

type subscriber struct {
	userID string
	groups map[string]struct{}
	send   chan changepub.Change
}

// NewHub creates an empty subscriber hub with default per-user and global caps.
func NewHub() *Hub {
	return NewHubWithLimits(DefaultMaxPerUser, DefaultMaxGlobal)
}

// NewHubWithLimits creates an empty subscriber hub with explicit per-user and global
// connection limits. Non-positive values fall back to the defaults.
func NewHubWithLimits(maxPerUser, maxGlobal int) *Hub {
	if maxPerUser <= 0 {
		maxPerUser = DefaultMaxPerUser
	}
	if maxGlobal <= 0 {
		maxGlobal = DefaultMaxGlobal
	}
	return &Hub{
		subscribers: make(map[*subscriber]struct{}),
		perUser:     make(map[string]int),
		maxPerUser:  maxPerUser,
		maxGlobal:   maxGlobal,
	}
}

// Subscribe registers one authenticated connection. If the per-user or global cap is
// reached, it returns a closed channel and a no-op cancel function. Prefer TrySubscribe
// in HTTP handlers so callers can answer 429 Too Many Requests.
func (h *Hub) Subscribe(userID string, groups []string) (<-chan changepub.Change, func()) {
	ch, cancel, ok := h.TrySubscribe(userID, groups)
	if !ok {
		closed := make(chan changepub.Change)
		close(closed)
		return closed, func() {}
	}
	return ch, cancel
}

// TrySubscribe registers one authenticated connection if neither the global cap nor
// the per-user cap is exceeded. The returned cancel function is idempotent and closes
// the channel after unregistering.
func (h *Hub) TrySubscribe(userID string, groups []string) (<-chan changepub.Change, func(), bool) {
	sub := &subscriber{
		userID: userID,
		groups: make(map[string]struct{}, len(groups)),
		send:   make(chan changepub.Change, 1),
	}
	for _, g := range groups {
		if g != "" {
			sub.groups[g] = struct{}{}
		}
	}
	h.mu.Lock()
	if len(h.subscribers) >= h.maxGlobal || (userID != "" && h.perUser[userID] >= h.maxPerUser) {
		h.mu.Unlock()
		return nil, nil, false
	}
	h.subscribers[sub] = struct{}{}
	if userID != "" {
		h.perUser[userID]++
	}
	h.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			h.mu.Lock()
			delete(h.subscribers, sub)
			if userID != "" {
				if h.perUser[userID] <= 1 {
					delete(h.perUser, userID)
				} else {
					h.perUser[userID]--
				}
			}
			close(sub.send)
			h.mu.Unlock()
		})
	}
	return sub.send, cancel, true
}

// Publish delivers evt to every matching subscriber without blocking. A subscriber
// that has not read its previous invalidation coalesces (drops the duplicate): the
// missing event only signals "refresh the list", so an already pending refresh wins.
func (h *Hub) Publish(evt changepub.Change) {
	if h == nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for sub := range h.subscribers {
		if !sub.matches(evt) {
			continue
		}
		select {
		case sub.send <- evt:
		default:
		}
	}
}

func (s *subscriber) matches(evt changepub.Change) bool {
	if s.userID != "" && slices.Contains(evt.Users, s.userID) {
		return true
	}
	for _, g := range evt.Groups {
		if _, ok := s.groups[g]; ok {
			return true
		}
	}
	return false
}

type svc struct {
	hub       *Hub
	heartbeat time.Duration
	retry     time.Duration
}

// SetupRouter mounts GET /events behind RequireUser on the /api/v1 router.
func SetupRouter(api *mux.Router, cfg Config) {
	if cfg.Hub == nil {
		panic("events: Hub is required")
	}
	s := svc{hub: cfg.Hub, heartbeat: cfg.Heartbeat, retry: cfg.Retry}
	if s.heartbeat <= 0 {
		s.heartbeat = defaultHeartbeat
	}
	if s.retry <= 0 {
		s.retry = defaultRetry
	}
	protected := api.NewRoute().Subrouter()
	protected.Use(mux.MiddlewareFunc(cfg.RequireUser))
	protected.HandleFunc("/events", shared.WithActor(s.serve)).Methods(http.MethodGet)
}

type wireEvent struct {
	Kind   string `json:"kind"`
	Reason string `json:"reason,omitempty"`
}

func (s svc) serve(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")

	ch, unsubscribe, ok := s.hub.TrySubscribe(string(actor.UserID), actor.Groups)
	if !ok {
		w.Header().Set("Retry-After", retryAfterSeconds)
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	defer unsubscribe()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")

	rc := http.NewResponseController(w)
	// The server's default WriteTimeout would end a long-lived stream; heartbeat
	// writes below carry their own deadline instead.
	_ = rc.SetWriteDeadline(time.Time{})
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprintf(w, "retry: %d\n\n: connected\n\n", s.retry.Milliseconds()); err != nil {
		return
	}
	if err := rc.Flush(); err != nil {
		return
	}

	ping := time.NewTicker(s.heartbeat)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case evt, ok := <-ch:
			if !ok {
				return
			}
			kind := evt.Kind
			if kind == "" {
				kind = changepub.KindArtefacts
			}
			data, err := json.Marshal(wireEvent{Kind: kind, Reason: evt.Reason})
			if err != nil {
				continue
			}
			_ = rc.SetWriteDeadline(time.Now().Add(writeTimeout))
			if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
				return
			}
			if err := rc.Flush(); err != nil {
				return
			}
		case <-ping.C:
			_ = rc.SetWriteDeadline(time.Now().Add(writeTimeout))
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			if err := rc.Flush(); err != nil {
				return
			}
		}
	}
}
