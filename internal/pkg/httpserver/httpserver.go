// Package httpserver configures the HTTP server, request context logging,
// baseline security headers, health checks, and graceful shutdown.
package httpserver

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/pkg/logger"
	"github.com/JLugagne/capsilo/internal/pkg/metrics"
	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

// Options configures the HTTP server.
type Options struct {
	Addr         string
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
	Log          *slog.Logger
	ReadyCheck   func(ctx context.Context) error
	Metrics      *metrics.Registry
}

// Server wraps an http.Server and root mux.Router.
type Server struct {
	httpServer *http.Server
	router     *mux.Router
	log        *slog.Logger
}

// New creates a Server with health endpoints and baseline middleware.
func New(opts Options) *Server {
	log := opts.Log
	if log == nil {
		log = slog.Default()
	}
	r := mux.NewRouter().SkipClean(true)
	r.Use(requestContextMiddleware(log))
	if opts.Metrics != nil {
		r.Use(metricsMiddleware(opts.Metrics))
		r.NotFoundHandler = metricsUnmatchedHandler(opts.Metrics, http.NotFoundHandler())
		r.MethodNotAllowedHandler = metricsUnmatchedHandler(opts.Metrics, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusMethodNotAllowed)
		}))
	}
	r.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}).Methods(http.MethodGet)
	r.HandleFunc("/readyz", func(w http.ResponseWriter, req *http.Request) {
		if opts.ReadyCheck != nil {
			if err := opts.ReadyCheck(req.Context()); err != nil {
				http.Error(w, "not ready", http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready"))
	}).Methods(http.MethodGet)

	readTimeout := opts.ReadTimeout
	if readTimeout <= 0 {
		readTimeout = 15 * time.Second
	}
	writeTimeout := opts.WriteTimeout
	if writeTimeout <= 0 {
		writeTimeout = 30 * time.Second
	}
	idleTimeout := opts.IdleTimeout
	if idleTimeout <= 0 {
		idleTimeout = 120 * time.Second
	}

	return &Server{
		router: r,
		log:    log,
		httpServer: &http.Server{
			Addr:              opts.Addr,
			Handler:           refuseUncleanPaths(r),
			ReadHeaderTimeout: readTimeout,
			ReadTimeout:       readTimeout,
			WriteTimeout:      writeTimeout,
			IdleTimeout:       idleTimeout,
		},
	}
}

// Router returns the root gorilla/mux router.
func (s *Server) Router() *mux.Router { return s.router }

// Handler returns the http.Handler (useful for httptest).
func (s *Server) Handler() http.Handler { return refuseUncleanPaths(s.router) }

// refuseUncleanPaths answers 404 to paths with dot or empty segments instead of letting the
// router clean and redirect them: a same-origin redirect keeps the method, cookies and
// Origin, so a crafted path would become a request on another endpoint.
func refuseUncleanPaths(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		cleaned := path.Clean(p)
		if strings.HasSuffix(p, "/") && cleaned != "/" {
			cleaned += "/"
		}
		if p == "" || cleaned != p {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "no-store")
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Run starts listening and shuts down gracefully when ctx is cancelled.
func (s *Server) Run(ctx context.Context) error {
	errCh := make(chan error, 1)
	go func() {
		s.log.Info("http server listening", "addr", s.httpServer.Addr)
		if err := s.httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return s.httpServer.Shutdown(shutdownCtx)
	}
}

// RunMetricsServer serves only GET /metrics (404 elsewhere) on addr with timeouts
// and shuts down gracefully (up to 5s) when ctx is cancelled.
func RunMetricsServer(ctx context.Context, addr string, reg *metrics.Registry, log *slog.Logger) error {
	if reg == nil {
		return errors.New("httpserver: metrics registry is nil")
	}
	if log == nil {
		log = slog.Default()
	}
	metricsHandler := reg.Handler()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/metrics" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		metricsHandler.ServeHTTP(w, r)
	})
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("metrics server listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wroteHeader && (code < 100 || code >= 200 || code == http.StatusSwitchingProtocols) {
		w.status = code
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.status = http.StatusOK
		w.wroteHeader = true
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func metricsMiddleware(reg *metrics.Registry) mux.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			route := "unmatched"
			if curr := mux.CurrentRoute(r); curr != nil {
				if tmpl, err := curr.GetPathTemplate(); err == nil && tmpl != "" {
					route = tmpl
				}
			}
			serveWithMetrics(reg, route, next, w, r)
		})
	}
}

func metricsUnmatchedHandler(reg *metrics.Registry, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serveWithMetrics(reg, "unmatched", next, w, r)
	})
}

func serveWithMetrics(reg *metrics.Registry, route string, next http.Handler, w http.ResponseWriter, r *http.Request) {
	sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
	start := time.Now()
	reg.IncInFlight()
	defer func() {
		reg.DecInFlight()
		reg.ObserveHTTP(normalizeMethod(r.Method), route, sw.status, time.Since(start))
	}()
	next.ServeHTTP(sw, r)
}

func normalizeMethod(m string) string {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return m
	default:
		return "OTHER"
	}
}

var safeRequestIDRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func requestContextMiddleware(base *slog.Logger) mux.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reqID := r.Header.Get("X-Request-Id")
			if !safeRequestIDRe.MatchString(reqID) {
				reqID = uuid.NewString()
			}
			w.Header().Set("X-Request-Id", reqID)
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Referrer-Policy", "no-referrer")

			reqLog := base.With("request_id", reqID, "method", r.Method, "path", redactPath(r.URL.Path), "host", r.Host)
			ctx := logger.WithLogger(r.Context(), reqLog)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// secretPathPrefixes lists routes whose trailing path segment is a bearer credential
// (presigned upload tokens) and must never reach the logs.
var secretPathPrefixes = []string{"/api/v1/uploads/"}

func redactPath(p string) string {
	for _, prefix := range secretPathPrefixes {
		if strings.HasPrefix(p, prefix) && len(p) > len(prefix) {
			return prefix + "[redacted]"
		}
	}
	return p
}
