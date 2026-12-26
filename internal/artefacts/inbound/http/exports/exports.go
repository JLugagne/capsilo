// Package exports serves PDF/PPTX exports of artefacts to signed-in users with read
// access or more, behind RequireUser (so Origin null, artefact origins and cross-site
// cookie requests are refused and CORP same-origin is set by the middleware):
//
//   - POST /api/v1/artefacts/{id}/exports records an export the Host Shell is about to run
//     inside the artefact frame, and returns the download name;
//   - GET /api/v1/artefacts/{id}/export.pptx?page=&version= builds the editable PowerPoint
//     deck of a slides.json presentation page, as an attachment.
//
// Both share one per-user rate limit, answer no-store and noindex, and are written to the
// artefact event log by the application. There is no anonymous route and no admin bypass.
package exports

import (
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/shared"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	"github.com/JLugagne/capsilo/internal/pkg/pptx"
	"github.com/JLugagne/capsilo/internal/pkg/ratelimit"
	v1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/gorilla/mux"
)

// UserExportsPerMinute is the per-pod budget of exports (recorded or built) of one user.
const UserExportsPerMinute = 12

// Config wires the middleware. RequireUser is required.
type Config struct {
	RequireUser func(http.Handler) http.Handler
	// Now overrides the limiter clock (tests only).
	Now func() time.Time
}

type svc struct {
	app     artefactuc.ExportCommands
	exports *ratelimit.Limiter
}

// SetupRouter mounts the export routes on the /api/v1 router.
func SetupRouter(api *mux.Router, app artefactuc.ExportCommands, cfg Config) {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	s := svc{app: app, exports: ratelimit.NewWithClock(UserExportsPerMinute, time.Minute, now)}
	protected := api.NewRoute().Subrouter()
	protected.Use(mux.MiddlewareFunc(cfg.RequireUser))
	protected.HandleFunc("/artefacts/{id}/exports", shared.WithActor(s.record)).Methods(http.MethodPost)
	protected.HandleFunc("/artefacts/{id}/export.pptx", shared.WithActor(s.pptx)).Methods(http.MethodGet)
}

func noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
}

func (s svc) allow(w http.ResponseWriter, r *http.Request, actor *domain.Actor) bool {
	ok, retry := s.exports.Allow(string(actor.UserID))
	if ok {
		return true
	}
	secs := max(int(retry.Round(time.Second)/time.Second), 1)
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	httpjson.Error(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "too many exports, retry in a minute")
	return false
}

func (s svc) record(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	noStore(w)
	if !s.allow(w, r, actor) {
		return
	}
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var req v1.RecordExportRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	rec, err := s.app.RecordExport(r.Context(), actor, id, artefactuc.ExportInput{Format: req.Format, Page: req.Page, Version: req.Version})
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, v1.ExportRecord{Format: string(rec.Format), Page: rec.Page, Version: rec.Version, Filename: rec.FileName})
}

func (s svc) pptx(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	noStore(w)
	if !s.allow(w, r, actor) {
		return
	}
	id, err := shared.PathID(r, "id", domain.ParseArtefactID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	q := r.URL.Query()
	version := 0
	if raw := q.Get("version"); raw != "" {
		version, err = strconv.Atoi(raw)
		if err != nil || version < 0 {
			shared.WriteDomainError(w, r, domain.ErrVersionNotFound)
			return
		}
	}
	file, err := s.app.ExportPresentation(r.Context(), actor, id, artefactuc.ExportInput{Format: string(domain.ExportPPTX), Page: q.Get("page"), Version: version})
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", pptx.ContentType)
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": file.FileName})
	if disposition == "" {
		disposition = `attachment; filename="presentation.pptx"`
	}
	h.Set("Content-Disposition", disposition)
	h.Set("Content-Length", strconv.Itoa(len(file.Content)))
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(file.Content)
}
