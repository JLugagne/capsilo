package httpserver_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/pkg/httpserver"
	"github.com/JLugagne/capsilo/internal/pkg/metrics"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHealthAndReadyEndpoints(t *testing.T) {
	srv := httpserver.New(httpserver.Options{
		ReadyCheck: func(context.Context) error { return nil },
	})

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.NotEmpty(t, rec.Header().Get("X-Request-Id"))
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))

	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	assert.Equal(t, http.StatusOK, rec2.Code)

	unready := httpserver.New(httpserver.Options{
		ReadyCheck: func(context.Context) error { return errors.New("db down") },
	})
	rec3 := httptest.NewRecorder()
	unready.Handler().ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	assert.Equal(t, http.StatusServiceUnavailable, rec3.Code)
}

// A path with dot segments must never be cleaned and redirected: a same-origin redirect
// keeps the method, cookies and Origin, turning a crafted path into a request on another
// endpoint (e.g. DELETE /api/v1/artefacts/..%2Fpats%2F<id> -> DELETE /api/v1/pats/<id>).
func TestServerNeverRedirectsUncleanPaths(t *testing.T) {
	srv := httpserver.New(httpserver.Options{})
	hit := ""
	srv.Router().HandleFunc("/api/v1/pats/{id}", func(w http.ResponseWriter, r *http.Request) {
		hit = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	})
	srv.Router().HandleFunc("/api/v1/artefacts/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	for _, target := range []string{
		"/api/v1/artefacts/..%2Fpats%2Fabc",
		"/api/v1/artefacts/%2e%2e/pats/abc",
		"/api/v1/artefacts/x/../../pats/abc",
		"/api/v1//pats/abc",
		"/api/v1/pats/./abc",
	} {
		for _, method := range []string{http.MethodGet, http.MethodDelete, http.MethodPut} {
			rec := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rec, httptest.NewRequest(method, target, nil))
			assert.Equal(t, http.StatusNotFound, rec.Code, "%s %s", method, target)
			assert.Empty(t, rec.Header().Get("Location"), "%s %s", method, target)
		}
	}
	assert.Empty(t, hit, "no crafted path reached another endpoint")

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/pats/abc", nil))
	assert.Equal(t, http.StatusNoContent, rec.Code)
}

func TestRequestIDValidation(t *testing.T) {
	srv := httpserver.New(httpserver.Options{})

	// Valid request ID is preserved.
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("X-Request-Id", "req-abc_123.456")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	assert.Equal(t, "req-abc_123.456", rec.Header().Get("X-Request-Id"))

	// Oversized or untrusted characters are replaced with a fresh UUID.
	for _, bad := range []string{
		"has spaces",
		"evil\ninjection",
		`{"injected":true}`,
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", // 65 chars
	} {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.Header.Set("X-Request-Id", bad)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		got := rec.Header().Get("X-Request-Id")
		assert.NotEqual(t, bad, got)
		assert.Len(t, got, 36, "invalid X-Request-Id should be replaced with a UUID")
	}
}

func TestMetricsMiddlewareUsesRouteTemplatesAndUnwraps(t *testing.T) {
	reg := metrics.NewRegistry("v1.0.0")
	srv := httpserver.New(httpserver.Options{Metrics: reg})

	srv.Router().HandleFunc("/api/v1/items/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("created"))
		rc := http.NewResponseController(w)
		assert.NoError(t, rc.Flush(), "statusWriter must preserve Unwrap for ResponseController")
	}).Methods(http.MethodPost)

	// Matched route uses template, never raw id/token.
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/items/secret-id-123", nil))
	assert.Equal(t, http.StatusCreated, rec.Code)

	// Unmatched route reports "unmatched", never raw path.
	rec404 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec404, httptest.NewRequest(http.MethodGet, "/api/v1/uploads/super-secret-token", nil))
	assert.Equal(t, http.StatusNotFound, rec404.Code)

	// Wrong method reports "unmatched" and 405.
	rec405 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec405, httptest.NewRequest(http.MethodDelete, "/api/v1/items/secret-id-456", nil))
	assert.Equal(t, http.StatusMethodNotAllowed, rec405.Code)

	// Custom/unknown method is bucketed as OTHER.
	recOther := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recOther, httptest.NewRequest("PROPFIND", "/api/v1/items/x", nil))
	assert.Equal(t, http.StatusMethodNotAllowed, recOther.Code)

	scrape := httptest.NewRecorder()
	reg.Handler().ServeHTTP(scrape, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := scrape.Body.String()

	assert.Contains(t, body, `capsilo_http_requests_total{method="POST",route="/api/v1/items/{id}",status_class="2xx"} 1`)
	assert.Contains(t, body, `capsilo_http_requests_total{method="GET",route="unmatched",status_class="4xx"} 1`)
	assert.Contains(t, body, `capsilo_http_requests_total{method="DELETE",route="unmatched",status_class="4xx"} 1`)
	assert.Contains(t, body, `capsilo_http_requests_total{method="OTHER",route="unmatched",status_class="4xx"} 1`)
	assert.Contains(t, body, "capsilo_http_requests_in_flight 0\n")
	assert.NotContains(t, body, "secret-id-123")
	assert.NotContains(t, body, "secret-id-456")
	assert.NotContains(t, body, "super-secret-token")
}

func TestRunMetricsServer(t *testing.T) {
	require.Error(t, httpserver.RunMetricsServer(context.Background(), "127.0.0.1:0", nil, nil))

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()
	require.NoError(t, ln.Close())

	reg := metrics.NewRegistry("test-ver")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- httpserver.RunMetricsServer(ctx, addr, reg, nil)
	}()

	client := &http.Client{Timeout: 2 * time.Second}
	var (
		statusCode  int
		contentType string
		body        []byte
	)
	require.Eventually(t, func() bool {
		r, err := client.Get(fmt.Sprintf("http://%s/metrics", addr))
		if err != nil {
			return false
		}
		defer func() { _ = r.Body.Close() }()
		statusCode = r.StatusCode
		contentType = r.Header.Get("Content-Type")
		body, err = io.ReadAll(r.Body)
		return err == nil
	}, 2*time.Second, 20*time.Millisecond)

	assert.Equal(t, http.StatusOK, statusCode)
	assert.Equal(t, "text/plain; version=0.0.4; charset=utf-8", contentType)
	assert.Contains(t, string(body), `capsilo_build_info{version="test-ver"} 1`)

	resp404, err := client.Get(fmt.Sprintf("http://%s/healthz", addr))
	require.NoError(t, err)
	_, _ = io.Copy(io.Discard, resp404.Body)
	_ = resp404.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp404.StatusCode)

	resp405, err := client.Post(fmt.Sprintf("http://%s/metrics", addr), "text/plain", nil)
	require.NoError(t, err)
	_, _ = io.Copy(io.Discard, resp405.Body)
	_ = resp405.Body.Close()
	assert.Equal(t, http.StatusMethodNotAllowed, resp405.StatusCode)

	client.CloseIdleConnections()
	cancel()
	require.NoError(t, <-errCh)
}
