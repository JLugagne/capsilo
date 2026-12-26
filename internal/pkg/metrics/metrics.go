// Package metrics provides a zero-dependency Prometheus text exposition (0.0.4)
// registry for HTTP, runtime, and custom collectors.
package metrics

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const contentType = "text/plain; version=0.0.4; charset=utf-8"

var (
	durationBuckets      = [...]float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}
	durationBucketLabels = [...]string{"0.005", "0.01", "0.025", "0.05", "0.1", "0.25", "0.5", "1", "2.5", "5", "10"}
	labelReplacer        = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
)

// EscapeLabel escapes a Prometheus label value per the text exposition format 0.0.4.
func EscapeLabel(s string) string {
	return labelReplacer.Replace(s)
}

type requestKey struct {
	method      string
	route       string
	statusClass string
}

type durationKey struct {
	method string
	route  string
}

type histogram struct {
	buckets [len(durationBuckets)]uint64
	count   uint64
	sum     float64
}

// Registry stores HTTP metrics, build info, and custom scrape-time collectors.
// All methods are safe for concurrent use.
type Registry struct {
	buildVersion string
	inFlight     atomic.Int64

	mu         sync.RWMutex
	requests   map[requestKey]uint64
	durations  map[durationKey]*histogram
	collectors []func(w io.Writer)
}

// NewRegistry creates an empty metrics registry tagged with buildVersion.
func NewRegistry(buildVersion string) *Registry {
	return &Registry{
		buildVersion: buildVersion,
		requests:     make(map[requestKey]uint64),
		durations:    make(map[durationKey]*histogram),
	}
}

// IncInFlight increments the in-flight HTTP request gauge.
func (r *Registry) IncInFlight() {
	r.inFlight.Add(1)
}

// DecInFlight decrements the in-flight HTTP request gauge.
func (r *Registry) DecInFlight() {
	r.inFlight.Add(-1)
}

// ObserveHTTP records a completed HTTP request count and duration.
func (r *Registry) ObserveHTTP(method, route string, status int, d time.Duration) {
	secs := d.Seconds()
	if secs < 0 {
		secs = 0
	}
	reqKey := requestKey{
		method:      method,
		route:       route,
		statusClass: statusClass(status),
	}
	durKey := durationKey{
		method: method,
		route:  route,
	}

	r.mu.Lock()
	r.requests[reqKey]++
	h := r.durations[durKey]
	if h == nil {
		h = &histogram{}
		r.durations[durKey] = h
	}
	for i, b := range durationBuckets {
		if secs <= b {
			h.buckets[i]++
		}
	}
	h.count++
	h.sum += secs
	r.mu.Unlock()
}

// RegisterCollector registers a callback invoked on each scrape to write
// Prometheus 0.0.4 text lines. Nil callbacks are ignored.
func (r *Registry) RegisterCollector(fn func(w io.Writer)) {
	if fn == nil {
		return
	}
	r.mu.Lock()
	r.collectors = append(r.collectors, fn)
	r.mu.Unlock()
}

// Handler returns an http.Handler that renders all metrics in Prometheus 0.0.4 format.
func (r *Registry) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		var buf bytes.Buffer
		r.writeExposition(&buf)

		h := w.Header()
		h.Set("Content-Type", contentType)
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buf.Bytes())
	})
}

func (r *Registry) writeExposition(buf *bytes.Buffer) {
	// Snapshot mutable state under lock, then format without holding it.
	r.mu.RLock()
	reqSnapshot := make(map[requestKey]uint64, len(r.requests))
	for k, v := range r.requests {
		reqSnapshot[k] = v
	}
	durSnapshot := make(map[durationKey]histogram, len(r.durations))
	for k, v := range r.durations {
		durSnapshot[k] = *v
	}
	collectors := make([]func(w io.Writer), len(r.collectors))
	copy(collectors, r.collectors)
	r.mu.RUnlock()

	// Build info & Go runtime metrics.
	fmt.Fprintf(buf, "# HELP capsilo_build_info Build version information.\n")
	fmt.Fprintf(buf, "# TYPE capsilo_build_info gauge\n")
	fmt.Fprintf(buf, "capsilo_build_info{version=\"%s\"} 1\n", EscapeLabel(r.buildVersion))

	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)

	fmt.Fprintf(buf, "# HELP capsilo_go_goroutines Number of goroutines that currently exist.\n")
	fmt.Fprintf(buf, "# TYPE capsilo_go_goroutines gauge\n")
	fmt.Fprintf(buf, "capsilo_go_goroutines %d\n", runtime.NumGoroutine())

	fmt.Fprintf(buf, "# HELP capsilo_go_mem_alloc_bytes Number of bytes allocated and still in use.\n")
	fmt.Fprintf(buf, "# TYPE capsilo_go_mem_alloc_bytes gauge\n")
	fmt.Fprintf(buf, "capsilo_go_mem_alloc_bytes %d\n", ms.Alloc)

	fmt.Fprintf(buf, "# HELP capsilo_go_mem_heap_inuse_bytes Number of heap bytes that are in use.\n")
	fmt.Fprintf(buf, "# TYPE capsilo_go_mem_heap_inuse_bytes gauge\n")
	fmt.Fprintf(buf, "capsilo_go_mem_heap_inuse_bytes %d\n", ms.HeapInuse)

	fmt.Fprintf(buf, "# HELP capsilo_go_gc_cycles_total Total number of completed GC cycles.\n")
	fmt.Fprintf(buf, "# TYPE capsilo_go_gc_cycles_total counter\n")
	fmt.Fprintf(buf, "capsilo_go_gc_cycles_total %d\n", ms.NumGC)

	// HTTP in-flight gauge.
	fmt.Fprintf(buf, "# HELP capsilo_http_requests_in_flight Current number of HTTP requests being served.\n")
	fmt.Fprintf(buf, "# TYPE capsilo_http_requests_in_flight gauge\n")
	fmt.Fprintf(buf, "capsilo_http_requests_in_flight %d\n", r.inFlight.Load())

	// HTTP request counter.
	fmt.Fprintf(buf, "# HELP capsilo_http_requests_total Total number of HTTP requests processed.\n")
	fmt.Fprintf(buf, "# TYPE capsilo_http_requests_total counter\n")
	reqKeys := make([]requestKey, 0, len(reqSnapshot))
	for k := range reqSnapshot {
		reqKeys = append(reqKeys, k)
	}
	sort.Slice(reqKeys, func(i, j int) bool {
		if reqKeys[i].method != reqKeys[j].method {
			return reqKeys[i].method < reqKeys[j].method
		}
		if reqKeys[i].route != reqKeys[j].route {
			return reqKeys[i].route < reqKeys[j].route
		}
		return reqKeys[i].statusClass < reqKeys[j].statusClass
	})
	for _, k := range reqKeys {
		fmt.Fprintf(buf, "capsilo_http_requests_total{method=\"%s\",route=\"%s\",status_class=\"%s\"} %d\n",
			EscapeLabel(k.method), EscapeLabel(k.route), EscapeLabel(k.statusClass), reqSnapshot[k])
	}

	// HTTP request duration histogram.
	fmt.Fprintf(buf, "# HELP capsilo_http_request_duration_seconds HTTP request latency in seconds.\n")
	fmt.Fprintf(buf, "# TYPE capsilo_http_request_duration_seconds histogram\n")
	durKeys := make([]durationKey, 0, len(durSnapshot))
	for k := range durSnapshot {
		durKeys = append(durKeys, k)
	}
	sort.Slice(durKeys, func(i, j int) bool {
		if durKeys[i].method != durKeys[j].method {
			return durKeys[i].method < durKeys[j].method
		}
		return durKeys[i].route < durKeys[j].route
	})
	for _, k := range durKeys {
		h := durSnapshot[k]
		m := EscapeLabel(k.method)
		rt := EscapeLabel(k.route)
		for i, label := range durationBucketLabels {
			fmt.Fprintf(buf, "capsilo_http_request_duration_seconds_bucket{method=\"%s\",route=\"%s\",le=\"%s\"} %d\n",
				m, rt, label, h.buckets[i])
		}
		fmt.Fprintf(buf, "capsilo_http_request_duration_seconds_bucket{method=\"%s\",route=\"%s\",le=\"+Inf\"} %d\n",
			m, rt, h.count)
		fmt.Fprintf(buf, "capsilo_http_request_duration_seconds_sum{method=\"%s\",route=\"%s\"} %s\n",
			m, rt, strconv.FormatFloat(h.sum, 'g', -1, 64))
		fmt.Fprintf(buf, "capsilo_http_request_duration_seconds_count{method=\"%s\",route=\"%s\"} %d\n",
			m, rt, h.count)
	}

	if len(collectors) > 0 {
		var custom bytes.Buffer
		for _, fn := range collectors {
			fn(&custom)
			if custom.Len() > 0 && custom.Bytes()[custom.Len()-1] != '\n' {
				custom.WriteByte('\n')
			}
		}
		writeMergedCollectors(buf, custom.String())
	}
}

type metricFamily struct {
	name    string
	help    string
	typ     string
	samples []string
}

// writeMergedCollectors groups custom collector samples by metric family so
// registering multiple instances of the same collector (e.g. multiple Postgres pools)
// emits each # HELP / # TYPE block only once, as required by Prometheus 0.0.4.
func writeMergedCollectors(buf *bytes.Buffer, raw string) {
	if raw == "" {
		return
	}
	var order []string
	families := make(map[string]*metricFamily)
	var ungrouped []string
	current := ""

	ensure := func(name string) *metricFamily {
		f := families[name]
		if f == nil {
			f = &metricFamily{name: name}
			families[name] = f
			order = append(order, name)
		}
		return f
	}

	for line := range strings.SplitSeq(raw, "\n") {
		if line == "" {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "# HELP "); ok {
			name, _, _ := strings.Cut(rest, " ")
			f := ensure(name)
			if f.help == "" {
				f.help = line
			}
			current = name
			continue
		}
		if rest, ok := strings.CutPrefix(line, "# TYPE "); ok {
			name, _, _ := strings.Cut(rest, " ")
			f := ensure(name)
			if f.typ == "" {
				f.typ = line
			}
			current = name
			continue
		}
		if strings.HasPrefix(line, "#") {
			ungrouped = append(ungrouped, line)
			continue
		}
		sampleName := extractMetricName(line)
		if f, ok := families[sampleName]; ok {
			f.samples = append(f.samples, line)
			continue
		}
		if current != "" && strings.HasPrefix(sampleName, current+"_") {
			families[current].samples = append(families[current].samples, line)
			continue
		}
		ungrouped = append(ungrouped, line)
	}

	for _, name := range order {
		f := families[name]
		if f.help != "" {
			buf.WriteString(f.help)
			buf.WriteByte('\n')
		}
		if f.typ != "" {
			buf.WriteString(f.typ)
			buf.WriteByte('\n')
		}
		for _, s := range f.samples {
			buf.WriteString(s)
			buf.WriteByte('\n')
		}
	}
	for _, s := range ungrouped {
		buf.WriteString(s)
		buf.WriteByte('\n')
	}
}

func extractMetricName(line string) string {
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == '{' || c == ' ' || c == '\t' {
			return line[:i]
		}
	}
	return line
}

func statusClass(status int) string {
	switch status / 100 {
	case 1:
		return "1xx"
	case 2:
		return "2xx"
	case 3:
		return "3xx"
	case 4:
		return "4xx"
	case 5:
		return "5xx"
	default:
		return "unknown"
	}
}
