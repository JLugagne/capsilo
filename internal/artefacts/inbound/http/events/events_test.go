package events_test

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/changepub"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/events"
	"github.com/JLugagne/capsilo/internal/pkg/authctx"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testAliceID = "11111111-1111-4111-8111-111111111111"
	testBobID   = "22222222-2222-4222-8222-222222222222"
	testPingID  = "33333333-3333-4333-8333-333333333333"
)

type sseConn struct {
	resp   *http.Response
	cancel context.CancelFunc
	lines  chan string
}

func newTestServer(hub *events.Hub) *httptest.Server {
	root := mux.NewRouter()
	api := root.PathPrefix("/api/v1").Subrouter()
	requireUser := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID := r.Header.Get("X-Test-User")
			if userID == "" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			var groups []string
			if raw := r.Header.Get("X-Test-Groups"); raw != "" {
				groups = strings.Split(raw, ",")
			}
			ctx := authctx.WithPrincipal(r.Context(), authctx.Principal{UserID: userID, Groups: groups})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	events.SetupRouter(api, events.Config{
		RequireUser: requireUser,
		Hub:         hub,
		Heartbeat:   40 * time.Millisecond,
		Retry:       1500 * time.Millisecond,
	})
	return httptest.NewServer(root)
}

func openSSE(t *testing.T, url, userID string, groups ...string) *sseConn {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url+"/api/v1/events", nil)
	require.NoError(t, err)
	if userID != "" {
		req.Header.Set("X-Test-User", userID)
	}
	if len(groups) > 0 {
		req.Header.Set("X-Test-Groups", strings.Join(groups, ","))
	}
	resp, err := http.DefaultClient.Do(req) //nolint:bodyclose // closed by t.Cleanup
	require.NoError(t, err)
	conn := &sseConn{resp: resp, cancel: cancel, lines: make(chan string, 32)}
	go func() {
		defer close(conn.lines)
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			conn.lines <- sc.Text()
		}
	}()
	t.Cleanup(func() {
		cancel()
		_ = resp.Body.Close()
	})
	return conn
}

// nextData returns the next SSE data payload, skipping comments/other fields, or ""
// when wait elapses.
func nextData(t *testing.T, c *sseConn, wait time.Duration) string {
	t.Helper()
	deadline := time.After(wait)
	for {
		select {
		case line, ok := <-c.lines:
			if !ok {
				return ""
			}
			if strings.HasPrefix(line, "data: ") {
				return strings.TrimPrefix(line, "data: ")
			}
		case <-deadline:
			return ""
		}
	}
}

func nextLine(t *testing.T, c *sseConn, wait time.Duration) string {
	t.Helper()
	select {
	case line, ok := <-c.lines:
		if !ok {
			return ""
		}
		return line
	case <-time.After(wait):
		return ""
	}
}

func TestEventsStreamHeadersAndDelivery(t *testing.T) {
	hub := events.NewHub()
	srv := newTestServer(hub)
	t.Cleanup(srv.Close)

	alice := openSSE(t, srv.URL, testAliceID, "engineering")
	assert.Equal(t, http.StatusOK, alice.resp.StatusCode)
	assert.Equal(t, "text/event-stream", alice.resp.Header.Get("Content-Type"))
	assert.Equal(t, "no-store", alice.resp.Header.Get("Cache-Control"))
	assert.Equal(t, "no", alice.resp.Header.Get("X-Accel-Buffering"))
	assert.Equal(t, "nosniff", alice.resp.Header.Get("X-Content-Type-Options"))
	assert.Contains(t, alice.resp.Header.Get("X-Robots-Tag"), "noindex")
	assert.Equal(t, "same-origin", alice.resp.Header.Get("Cross-Origin-Resource-Policy"))
	assert.Equal(t, "retry: 1500", nextLine(t, alice, time.Second))
	// Skip the initial blank/comment lines until the stream is live.
	for {
		line := nextLine(t, alice, time.Second)
		if line == ": connected" {
			break
		}
		if line == "" {
			continue // SSE event separator
		}
		require.NotEmpty(t, line, "stream starts with retry and a connected comment")
	}

	bob := openSSE(t, srv.URL, testBobID, "sales")
	require.NotEmpty(t, nextLine(t, bob, time.Second))

	// An event for Alice alone is delivered only to Alice, with no audience in the
	// wire payload.
	hub.Publish(changepub.Change{
		Kind: changepub.KindArtefacts, Reason: "artefact.created", Users: []string{testAliceID},
	})
	data := nextData(t, alice, time.Second)
	assert.JSONEq(t, `{"kind":"artefacts","reason":"artefact.created"}`, data)
	assert.NotContains(t, data, testAliceID)
	assert.NotContains(t, data, "users")
	assert.Empty(t, nextData(t, bob, 150*time.Millisecond), "Bob never receives Alice's event")

	// A group share reaches subscribers holding that group, never other groups.
	hub.Publish(changepub.Change{
		Kind: changepub.KindArtefacts, Reason: "share.set", Groups: []string{"engineering"},
	})
	assert.Contains(t, nextData(t, alice, time.Second), `"reason":"share.set"`)
	assert.Empty(t, nextData(t, bob, 150*time.Millisecond))

	hub.Publish(changepub.Change{
		Kind: changepub.KindArtefacts, Reason: "artefact.updated", Users: []string{testBobID}, Groups: []string{"sales"},
	})
	// Bob matches both lists but receives a single invalidation.
	assert.Contains(t, nextData(t, bob, time.Second), `"reason":"artefact.updated"`)
	assert.Empty(t, nextData(t, bob, 150*time.Millisecond))

	// Keep-alive comments keep proxies and the cleared write deadline alive.
	ping := openSSE(t, srv.URL, testPingID)
	require.NotEmpty(t, nextLine(t, ping, time.Second))
	foundPing := false
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if nextLine(t, ping, time.Until(deadline)) == ": ping" {
			foundPing = true
			break
		}
	}
	assert.True(t, foundPing, "heartbeat comment is sent")
}

func TestEventsRequireAuthentication(t *testing.T) {
	hub := events.NewHub()
	srv := newTestServer(hub)
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + "/api/v1/events")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestHubSubscribeCancelIsIdempotent(t *testing.T) {
	hub := events.NewHub()
	ch, cancel := hub.Subscribe(testPingID, []string{"g1"})
	cancel()
	cancel()
	_, ok := <-ch
	assert.False(t, ok, "cancellation closes the subscriber channel")
	hub.Publish(changepub.Change{Kind: changepub.KindArtefacts, Users: []string{testPingID}})
}

func TestEventsPerUserAndGlobalCaps(t *testing.T) {
	hub := events.NewHubWithLimits(2, 3)
	srv := newTestServer(hub)
	t.Cleanup(srv.Close)

	// Per-user cap: 2 allowed, 3rd returns 429 with Retry-After.
	c1 := openSSE(t, srv.URL, testAliceID)
	require.Equal(t, http.StatusOK, c1.resp.StatusCode)
	c2 := openSSE(t, srv.URL, testAliceID)
	require.Equal(t, http.StatusOK, c2.resp.StatusCode)

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/events", nil)
	require.NoError(t, err)
	req.Header.Set("X-Test-User", testAliceID)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	assert.Equal(t, http.StatusTooManyRequests, resp.StatusCode)
	assert.NotEmpty(t, resp.Header.Get("Retry-After"))

	// Global cap: 3rd total connection (Bob) succeeds, 4th (Ping) fails with 429.
	c3 := openSSE(t, srv.URL, testBobID)
	require.Equal(t, http.StatusOK, c3.resp.StatusCode)

	req2, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/events", nil)
	require.NoError(t, err)
	req2.Header.Set("X-Test-User", testPingID)
	resp2, err := http.DefaultClient.Do(req2)
	require.NoError(t, err)
	defer func() { _ = resp2.Body.Close() }()
	assert.Equal(t, http.StatusTooManyRequests, resp2.StatusCode)
	assert.NotEmpty(t, resp2.Header.Get("Retry-After"))

	// Cancelling releases the slot so a new connection succeeds.
	c1.cancel()
	_ = c1.resp.Body.Close()
	assert.Eventually(t, func() bool {
		_, cancel, ok := hub.TrySubscribe(testPingID, nil)
		if ok {
			cancel()
		}
		return ok
	}, time.Second, 10*time.Millisecond)
}
