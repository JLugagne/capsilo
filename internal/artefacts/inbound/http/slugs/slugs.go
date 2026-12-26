// Package slugs serves vanity slugs: owner-only PUT and DELETE
// /api/v1/artefacts/{id}/slug behind RequireUser, and GET /api/v1/slugs/{slug}, which is
// also open to anonymous visitors behind OptionalUser (same origin guards as RequireUser).
//
// The resolver is never an existence oracle: a malformed, reserved, unknown, trashed or
// unreadable slug always gives the same 404. Every route is rate limited (per client
// address for anonymous visitors, per user otherwise), answers with no-store and
// X-Robots-Tag noindex, and the middlewares add CORP same-origin.
package slugs

import (
	"net/http"
	"strconv"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/converters"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/shared"
	"github.com/JLugagne/capsilo/internal/pkg/authctx"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	"github.com/JLugagne/capsilo/internal/pkg/ratelimit"
	v1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/gorilla/mux"
)

// Per-minute budgets of each pod.
const (
	AnonymousResolvesPerMinute = 60
	UserResolvesPerMinute      = 300
	UserChangesPerMinute       = 30
)

type App interface {
	artefactuc.SlugCommands
	artefactuc.SlugQueries
}

// Config wires the middlewares and the proxy depth used to find the client address.
type Config struct {
	RequireUser      func(http.Handler) http.Handler
	OptionalUser     func(http.Handler) http.Handler
	TrustedProxyHops int
	URLBuilder       converters.RenderURLBuilder
	// Now overrides the limiter clock (tests only).
	Now func() time.Time
}

type svc struct {
	app        App
	cfg        Config
	anonymous  *ratelimit.Limiter
	resolves   *ratelimit.Limiter
	changes    *ratelimit.Limiter
	urlBuilder converters.RenderURLBuilder
}

// SetupRouter mounts the slug routes on the /api/v1 router. RequireUser and
// OptionalUser are both required.
func SetupRouter(api *mux.Router, app App, cfg Config) {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	s := svc{
		app:        app,
		cfg:        cfg,
		anonymous:  ratelimit.NewWithClock(AnonymousResolvesPerMinute, time.Minute, now),
		resolves:   ratelimit.NewWithClock(UserResolvesPerMinute, time.Minute, now),
		changes:    ratelimit.NewWithClock(UserChangesPerMinute, time.Minute, now),
		urlBuilder: cfg.URLBuilder,
	}

	protected := api.NewRoute().Subrouter()
	protected.Use(mux.MiddlewareFunc(cfg.RequireUser))
	protected.HandleFunc("/artefacts/{id}/slug", shared.WithActor(s.setSlug)).Methods(http.MethodPut)
	protected.HandleFunc("/artefacts/{id}/slug", shared.WithActor(s.removeSlug)).Methods(http.MethodDelete)

	open := api.NewRoute().Subrouter()
	open.Use(mux.MiddlewareFunc(cfg.OptionalUser))
	open.HandleFunc("/slugs/{slug}", s.resolve).Methods(http.MethodGet)
}

func noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
}

func (s svc) allow(w http.ResponseWriter, r *http.Request, l *ratelimit.Limiter, key string) bool {
	ok, retry := l.Allow(key)
	if ok {
		return true
	}
	secs := int(retry.Round(time.Second) / time.Second)
	if secs < 1 {
		secs = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	httpjson.Error(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "too many slug requests, retry later")
	return false
}

func (s svc) resolve(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	var actor *domain.Actor
	if _, ok := authctx.FromContext(r.Context()); ok {
		a, err := shared.ActorFromRequest(r)
		if err != nil {
			shared.WriteDomainError(w, r, err)
			return
		}
		actor = a
	}
	if actor == nil {
		if !s.allow(w, r, s.anonymous, ratelimit.ClientIP(r, s.cfg.TrustedProxyHops)) {
			return
		}
	} else if !s.allow(w, r, s.resolves, string(actor.UserID)) {
		return
	}
	id, err := s.app.ResolveSlug(r.Context(), actor, mux.Vars(r)["slug"])
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, v1.SlugResolution{ID: string(id)})
}

func (s svc) setSlug(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	noStore(w)
	if !s.allow(w, r, s.changes, string(actor.UserID)) {
		return
	}
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.SetSlugRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	art, err := s.app.SetSlug(r.Context(), actor, id, req.Slug)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicSummary(artefactuc.ArtefactSummary{Artefact: art, Role: domain.RoleOwner}, s.urlBuilder))
}

func (s svc) removeSlug(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	noStore(w)
	if !s.allow(w, r, s.changes, string(actor.UserID)) {
		return
	}
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	art, err := s.app.RemoveSlug(r.Context(), actor, id)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicSummary(artefactuc.ArtefactSummary{Artefact: art, Role: domain.RoleOwner}, s.urlBuilder))
}
