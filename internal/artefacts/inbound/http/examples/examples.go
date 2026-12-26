// Package examples serves the per-user template examples behind RequireUser (which
// rejects null, artefact and cross-site origins and adds CORP same-origin):
// POST /api/v1/examples/ensure, called by the SPA when the dashboard loads, performs
// the once-only automatic seeding, and POST /api/v1/examples (the "Add examples"
// button) re-adds the missing examples. Both answer no-store and X-Robots-Tag noindex
// and are rate limited per user and pod.
package examples

import (
	"net/http"
	"strconv"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/shared"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	"github.com/JLugagne/capsilo/internal/pkg/ratelimit"
	v1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/gorilla/mux"
)

// Per-minute budgets of each pod and user. Ensure is cheap after the first call but
// runs on every dashboard load; adding examples creates up to one artefact per template.
const (
	EnsuresPerMinute = 60
	AddsPerMinute    = 5
)

// Config wires the authentication middleware (required).
type Config struct {
	RequireUser func(http.Handler) http.Handler
	// Now overrides the limiter clock (tests only).
	Now func() time.Time
}

type svc struct {
	app     artefactuc.ExampleCommands
	ensures *ratelimit.Limiter
	adds    *ratelimit.Limiter
}

// SetupRouter mounts both routes on the /api/v1 router behind cfg.RequireUser
// (required). Each call owns its rate limiters: mount it once per process.
func SetupRouter(api *mux.Router, app artefactuc.ExampleCommands, cfg Config) {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	s := svc{
		app:     app,
		ensures: ratelimit.NewWithClock(EnsuresPerMinute, time.Minute, now),
		adds:    ratelimit.NewWithClock(AddsPerMinute, time.Minute, now),
	}
	protected := api.NewRoute().Subrouter()
	protected.Use(mux.MiddlewareFunc(cfg.RequireUser))
	protected.HandleFunc("/examples/ensure", shared.WithActor(s.ensure)).Methods(http.MethodPost)
	protected.HandleFunc("/examples", shared.WithActor(s.add)).Methods(http.MethodPost)
}

func (s svc) ensure(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	noStore(w)
	if !allow(w, r, s.ensures, actor) {
		return
	}
	res, err := s.app.EnsureExamples(r.Context(), actor)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, toResponse(res))
}

func (s svc) add(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	noStore(w)
	if !allow(w, r, s.adds, actor) {
		return
	}
	res, err := s.app.AddExamples(r.Context(), actor)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, toResponse(res))
}

func toResponse(res domain.ExamplesResult) v1.ExamplesResponse {
	failed := res.Failed
	if failed == nil {
		failed = []string{}
	}
	return v1.ExamplesResponse{Seeded: res.Seeded, FolderID: string(res.FolderID), Added: res.Added, Restored: res.Restored, Failed: failed}
}

func noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
}

func allow(w http.ResponseWriter, r *http.Request, l *ratelimit.Limiter, actor *domain.Actor) bool {
	ok, retry := l.Allow(string(actor.UserID))
	if ok {
		return true
	}
	secs := max(int(retry.Round(time.Second)/time.Second), 1)
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	httpjson.Error(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "too many example requests, retry later")
	return false
}
