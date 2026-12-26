// Package http mounts the admin API under /api/v1/admin behind the RequireAdmin guard
// (admin cookie sessions only).
package http

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/JLugagne/capsilo/internal/admin/domain"
	"github.com/JLugagne/capsilo/internal/admin/domain/usecases/adminuc"
	"github.com/JLugagne/capsilo/internal/pkg/authctx"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	"github.com/JLugagne/capsilo/internal/pkg/logger"
	v1 "github.com/JLugagne/capsilo/pkg/admin/http/v1"
	"github.com/gorilla/mux"
)

type App interface {
	adminuc.AuditQueries
	adminuc.InstanceQueries
	adminuc.TemplateCommands
	adminuc.ControlCommands
}

// Config bounds request bodies. MaxVersionSizeBytes is the artefacts version size
// limit: a template archive travels base64-encoded in JSON.
type Config struct {
	MaxVersionSizeBytes int64
}

func (c Config) maxCreateBody() int64 {
	const slack = 1 << 20
	return (c.MaxVersionSizeBytes+slack)/3*4 + slack
}

type svc struct {
	app App
	cfg Config
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
		next.ServeHTTP(w, r)
	})
}

// SetupRouter mounts the admin routes on api (the /api/v1 subrouter). requireAdmin
// MUST be the identity RequireAdmin guard.
func SetupRouter(api *mux.Router, requireAdmin func(http.Handler) http.Handler, a App, cfg Config) {
	r := api.PathPrefix("/admin").Subrouter()
	r.Use(securityHeaders)
	r.Use(mux.MiddlewareFunc(requireAdmin))
	s := svc{app: a, cfg: cfg}
	r.HandleFunc("/audit", withActor(s.listAudit)).Methods(http.MethodGet)
	r.HandleFunc("/stats", withActor(s.stats)).Methods(http.MethodGet)
	r.HandleFunc("/config", withActor(s.config)).Methods(http.MethodGet)
	r.HandleFunc("/templates", withActor(s.listTemplates)).Methods(http.MethodGet)
	r.HandleFunc("/templates", withActor(s.createTemplate)).Methods(http.MethodPost)
	r.HandleFunc("/templates/{key}", withActor(s.updateTemplate)).Methods(http.MethodPatch)
	r.HandleFunc("/templates/{key}", withActor(s.deleteTemplate)).Methods(http.MethodDelete)
	r.HandleFunc("/templates/{key}/files", withActor(s.replaceTemplateFiles)).Methods(http.MethodPut)
	r.HandleFunc("/public-access", withActor(s.getPublicAccess)).Methods(http.MethodGet)
	r.HandleFunc("/public-access", withActor(s.setPublicAccess)).Methods(http.MethodPut)
	r.HandleFunc("/public-access/impact", withActor(s.publicAccessImpact)).Methods(http.MethodGet)
	r.HandleFunc("/users", withActor(s.listUsers)).Methods(http.MethodGet)
	r.HandleFunc("/users/{id}/quota", withActor(s.setUserQuota)).Methods(http.MethodPut)
	r.HandleFunc("/users/{id}/quota", withActor(s.deleteUserQuota)).Methods(http.MethodDelete)
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, httpjson.ErrBadRequest):
		httpjson.Error(w, r, http.StatusBadRequest, "BAD_REQUEST", "malformed request body")
		return
	case errors.Is(err, domain.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, domain.ErrValidation):
		status = http.StatusBadRequest
	case errors.Is(err, domain.ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, domain.ErrUnauthorized):
		status = http.StatusUnauthorized
	case errors.Is(err, domain.ErrForbidden):
		status = http.StatusForbidden
	}
	var derr *domain.Error
	if status != http.StatusInternalServerError && errors.As(err, &derr) {
		httpjson.Error(w, r, status, derr.Code, derr.Message)
		return
	}
	logger.FromContext(r.Context()).Error("admin: unexpected error", "error", err)
	httpjson.Error(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
}

func withActor(fn func(w http.ResponseWriter, r *http.Request, actor *domain.Actor)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := authctx.FromContext(r.Context())
		if !ok {
			writeError(w, r, domain.ErrUnauthorized)
			return
		}
		fn(w, r, &domain.Actor{
			UserID:      p.UserID,
			Email:       p.Email,
			DisplayName: p.DisplayName,
			Groups:      p.Groups,
			Admin:       p.Admin && p.AuthMethod == "session",
		})
	}
}

func (s svc) listAudit(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	q := r.URL.Query()
	var before *time.Time
	if raw := q.Get("before"); raw != "" {
		t, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			writeError(w, r, domain.Wrap(domain.ErrValidation, "INVALID_CURSOR", "before must be an RFC 3339 timestamp"))
			return
		}
		before = &t
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	items, err := s.app.ListAudit(r.Context(), actor, before, limit)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := v1.AuditLog{Items: make([]v1.AuditEntry, 0, len(items))}
	for _, e := range items {
		out.Items = append(out.Items, v1.AuditEntry{
			ID:        e.ID,
			ActorID:   e.ActorID,
			ActorName: e.ActorName,
			Action:    string(e.Action),
			Target:    e.Target,
			Details:   e.Details,
			CreatedAt: e.CreatedAt.UTC().Format(time.RFC3339Nano),
		})
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) stats(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	st, err := s.app.Stats(r.Context(), actor)
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, v1.Stats{
		GeneratedAt: st.GeneratedAt.Format(time.RFC3339),
		Users:       v1.UserStats{Total: st.Users.Total, Active30d: st.Users.Active},
		Artefacts: v1.ArtefactStats{
			Total:            st.Artefacts.Total,
			Trashed:          st.Artefacts.Trashed,
			ByKind:           st.Artefacts.ByKind,
			DBEnabled:        st.Artefacts.DBEnabled,
			Versions:         st.Artefacts.Versions,
			LogicalBytes:     st.Artefacts.LogicalBytes,
			StoredBlobs:      st.Artefacts.StoredBlobs,
			StoredBytes:      st.Artefacts.StoredBytes,
			Shares:           st.Artefacts.Shares,
			Comments:         st.Artefacts.Comments,
			Webhooks:         st.Artefacts.Webhooks,
			Notifications:    st.Artefacts.Notifications,
			VisitorFiles:     st.Artefacts.VisitorFiles,
			VisitorFileBytes: st.Artefacts.VisitorFileBytes,
		},
		Exposure: v1.ExposureStats{PublicRead: st.Exposure.PublicRead, PublicWrite: st.Exposure.PublicWrite, Org: st.Exposure.Org},
		DocDB: v1.DocDBStats{
			Databases:       st.DocDB.Databases,
			UsedBytes:       st.DocDB.UsedBytes,
			QuotaBytes:      st.DocDB.QuotaBytes,
			UsageBuckets:    st.DocDB.UsageBuckets,
			MaxUsagePercent: st.DocDB.MaxUsagePercent,
		},
		Realtime: v1.RealtimeStats{CRDTDocs: st.Realtime.CRDTDocs, CRDTBytes: st.Realtime.CRDTBytes},
		Events:   toPublicEventStats(st.Events),
	})
}

func toPublicEventStats(e domain.EventStats) v1.EventStats {
	out := v1.EventStats{WindowDays: int(e.Window / (24 * time.Hour)), Artefacts: e.Artefacts, Security: e.Security}
	if out.Artefacts == nil {
		out.Artefacts = map[string]int64{}
	}
	if out.Security == nil {
		out.Security = map[string]int64{}
	}
	return out
}

func (s svc) config(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	settings, version, err := s.app.Settings(r.Context(), actor)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := v1.Settings{Version: version, Settings: make([]v1.Setting, 0, len(settings))}
	for _, st := range settings {
		out.Settings = append(out.Settings, v1.Setting{Section: st.Section, Key: st.Key, Value: st.Value, Env: st.Env})
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}
