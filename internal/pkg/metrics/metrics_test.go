package metrics_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/pkg/metrics"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func scrape(t *testing.T, reg *metrics.Registry) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	return rec
}

func TestHeadersAndBuiltinMetrics(t *testing.T) {
	reg := metrics.NewRegistry("1.2.3-rc1")
	rec := scrape(t, reg)

	assert.Equal(t, "text/plain; version=0.0.4; charset=utf-8", rec.Header().Get("Content-Type"))
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))

	body := rec.Body.String()
	for _, want := range []string{
		"# HELP capsilo_build_info ",
		"# TYPE capsilo_build_info gauge",
		`capsilo_build_info{version="1.2.3-rc1"} 1`,
		"# HELP capsilo_go_goroutines ",
		"# TYPE capsilo_go_goroutines gauge",
		"capsilo_go_goroutines ",
		"# HELP capsilo_go_mem_alloc_bytes ",
		"# TYPE capsilo_go_mem_alloc_bytes gauge",
		"# HELP capsilo_go_mem_heap_inuse_bytes ",
		"# TYPE capsilo_go_mem_heap_inuse_bytes gauge",
		"# HELP capsilo_go_gc_cycles_total ",
		"# TYPE capsilo_go_gc_cycles_total counter",
		"# HELP capsilo_http_requests_in_flight ",
		"# TYPE capsilo_http_requests_in_flight gauge",
		"capsilo_http_requests_in_flight 0",
		"# HELP capsilo_http_requests_total ",
		"# TYPE capsilo_http_requests_total counter",
		"# HELP capsilo_http_request_duration_seconds ",
		"# TYPE capsilo_http_request_duration_seconds histogram",
	} {
		assert.Contains(t, body, want)
	}
}

func TestObserveHTTPAndHistogramBuckets(t *testing.T) {
	reg := metrics.NewRegistry("dev")
	reg.ObserveHTTP(http.MethodGet, "/api/v1/artefacts/{id}", http.StatusOK, 3*time.Millisecond)       // <= 0.005
	reg.ObserveHTTP(http.MethodGet, "/api/v1/artefacts/{id}", http.StatusCreated, 40*time.Millisecond) // <= 0.05
	reg.ObserveHTTP(http.MethodGet, "/api/v1/artefacts/{id}", http.StatusNotFound, 15*time.Second)     // > 10 (+Inf only)
	reg.ObserveHTTP(http.MethodPost, "/api/v1/artefacts", http.StatusInternalServerError, -5*time.Millisecond)
	reg.ObserveHTTP(http.MethodGet, "/unknown", 999, 10*time.Millisecond)

	body := scrape(t, reg).Body.String()

	assert.Contains(t, body, `capsilo_http_requests_total{method="GET",route="/api/v1/artefacts/{id}",status_class="2xx"} 2`)
	assert.Contains(t, body, `capsilo_http_requests_total{method="GET",route="/api/v1/artefacts/{id}",status_class="4xx"} 1`)
	assert.Contains(t, body, `capsilo_http_requests_total{method="POST",route="/api/v1/artefacts",status_class="5xx"} 1`)
	assert.Contains(t, body, `capsilo_http_requests_total{method="GET",route="/unknown",status_class="unknown"} 1`)

	// Verify cumulative histogram buckets for GET /api/v1/artefacts/{id}.
	for _, want := range []string{
		`capsilo_http_request_duration_seconds_bucket{method="GET",route="/api/v1/artefacts/{id}",le="0.005"} 1`,
		`capsilo_http_request_duration_seconds_bucket{method="GET",route="/api/v1/artefacts/{id}",le="0.01"} 1`,
		`capsilo_http_request_duration_seconds_bucket{method="GET",route="/api/v1/artefacts/{id}",le="0.025"} 1`,
		`capsilo_http_request_duration_seconds_bucket{method="GET",route="/api/v1/artefacts/{id}",le="0.05"} 2`,
		`capsilo_http_request_duration_seconds_bucket{method="GET",route="/api/v1/artefacts/{id}",le="10"} 2`,
		`capsilo_http_request_duration_seconds_bucket{method="GET",route="/api/v1/artefacts/{id}",le="+Inf"} 3`,
		`capsilo_http_request_duration_seconds_count{method="GET",route="/api/v1/artefacts/{id}"} 3`,
		`capsilo_http_request_duration_seconds_sum{method="GET",route="/api/v1/artefacts/{id}"} 15.043`,
	} {
		assert.Contains(t, body, want)
	}
	// Negative duration clamped to 0.
	assert.Contains(t, body, `capsilo_http_request_duration_seconds_bucket{method="POST",route="/api/v1/artefacts",le="0.005"} 1`)
	assert.Contains(t, body, `capsilo_http_request_duration_seconds_sum{method="POST",route="/api/v1/artefacts"} 0`)
}

func TestInFlightGauge(t *testing.T) {
	reg := metrics.NewRegistry("dev")
	reg.IncInFlight()
	reg.IncInFlight()
	assert.Contains(t, scrape(t, reg).Body.String(), "capsilo_http_requests_in_flight 2\n")
	reg.DecInFlight()
	assert.Contains(t, scrape(t, reg).Body.String(), "capsilo_http_requests_in_flight 1\n")
}

func TestLabelEscaping(t *testing.T) {
	reg := metrics.NewRegistry("v1\"beta\\2\nline")
	reg.ObserveHTTP(http.MethodGet, "/a\"b\\c\nd", http.StatusOK, time.Millisecond)

	body := scrape(t, reg).Body.String()
	assert.Contains(t, body, `capsilo_build_info{version="v1\"beta\\2\nline"} 1`)
	assert.Contains(t, body, `capsilo_http_requests_total{method="GET",route="/a\"b\\c\nd",status_class="2xx"} 1`)
	assert.Equal(t, `a\\b\"c\nd`, metrics.EscapeLabel("a\\b\"c\nd"))
}

func TestCustomCollectorsAndFamilyMerging(t *testing.T) {
	reg := metrics.NewRegistry("dev")
	reg.RegisterCollector(nil) // ignored safely
	reg.RegisterCollector(func(w io.Writer) {
		_, _ = fmt.Fprint(w, "# HELP capsilo_pg_pool_acquired_conns Acquired conns.\n# TYPE capsilo_pg_pool_acquired_conns gauge\ncapsilo_pg_pool_acquired_conns{pool=\"backend\"} 3\n")
	})
	reg.RegisterCollector(func(w io.Writer) {
		_, _ = fmt.Fprint(w, "# HELP capsilo_pg_pool_acquired_conns Acquired conns.\n# TYPE capsilo_pg_pool_acquired_conns gauge\ncapsilo_pg_pool_acquired_conns{pool=\"frontend\"} 1")
	})
	reg.RegisterCollector(func(w io.Writer) {
		_, _ = fmt.Fprint(w, "capsilo_custom_bare_metric 42")
	})

	body := scrape(t, reg).Body.String()
	assert.Equal(t, 1, strings.Count(body, "# HELP capsilo_pg_pool_acquired_conns "))
	assert.Equal(t, 1, strings.Count(body, "# TYPE capsilo_pg_pool_acquired_conns gauge"))
	assert.Contains(t, body, "# TYPE capsilo_pg_pool_acquired_conns gauge\ncapsilo_pg_pool_acquired_conns{pool=\"backend\"} 3\ncapsilo_pg_pool_acquired_conns{pool=\"frontend\"} 1\n")
	assert.Contains(t, body, "capsilo_custom_bare_metric 42\n")
}

func TestConcurrency(t *testing.T) {
	reg := metrics.NewRegistry("dev")
	reg.RegisterCollector(func(w io.Writer) {
		_, _ = io.WriteString(w, "# HELP test_custom Custom.\n# TYPE test_custom gauge\ntest_custom 1\n")
	})

	const workers = 16
	const iters = 200
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := range iters {
				reg.IncInFlight()
				reg.ObserveHTTP(http.MethodGet, fmt.Sprintf("/r/%d", id%4), 200+(j%4)*100, time.Duration(j%10)*time.Millisecond)
				if j%25 == 0 {
					_ = scrape(t, reg)
				}
				reg.DecInFlight()
			}
		}(i)
	}
	wg.Wait()

	body := scrape(t, reg).Body.String()
	assert.Contains(t, body, "capsilo_http_requests_in_flight 0\n")

	var total int
	for line := range strings.SplitSeq(body, "\n") {
		if strings.HasPrefix(line, "capsilo_http_requests_total{") {
			var n int
			parts := strings.Split(line, " ")
			_, err := fmt.Sscanf(parts[len(parts)-1], "%d", &n)
			require.NoError(t, err)
			total += n
		}
	}
	assert.Equal(t, workers*iters, total)
}
