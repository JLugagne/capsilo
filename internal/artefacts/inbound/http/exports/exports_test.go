package exports_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/exports"
	"github.com/JLugagne/capsilo/internal/pkg/authctx"
	"github.com/JLugagne/capsilo/internal/pkg/pptx"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeApp struct {
	recordFn  func(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in artefactuc.ExportInput) (artefactuc.ExportRecord, error)
	presentFn func(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in artefactuc.ExportInput) (artefactuc.ExportFile, error)
}

func (f fakeApp) RecordExport(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in artefactuc.ExportInput) (artefactuc.ExportRecord, error) {
	if f.recordFn == nil {
		panic("fakeApp.recordFn not set")
	}
	return f.recordFn(ctx, actor, id, in)
}

func (f fakeApp) ExportPresentation(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in artefactuc.ExportInput) (artefactuc.ExportFile, error) {
	if f.presentFn == nil {
		panic("fakeApp.presentFn not set")
	}
	return f.presentFn(ctx, actor, id, in)
}

func withUser(userID string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if userID != "" {
				r = r.WithContext(authctx.WithPrincipal(r.Context(), authctx.Principal{UserID: userID}))
			}
			next.ServeHTTP(w, r)
		})
	}
}

func newRouter(app fakeApp, userID string, now func() time.Time) *mux.Router {
	root := mux.NewRouter()
	api := root.PathPrefix("/api/v1").Subrouter()
	exports.SetupRouter(api, app, exports.Config{RequireUser: withUser(userID), Now: now})
	return root
}

func post(r http.Handler, id, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/artefacts/"+id+"/exports", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	return rec
}

func get(r http.Handler, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestRecordReturnsTheDownloadName(t *testing.T) {
	user := domain.NewID()
	id := domain.NewArtefactID()
	app := fakeApp{recordFn: func(_ context.Context, actor *domain.Actor, got domain.ArtefactID, in artefactuc.ExportInput) (artefactuc.ExportRecord, error) {
		assert.Equal(t, domain.UserID(user), actor.UserID)
		assert.Equal(t, id, got)
		assert.Equal(t, artefactuc.ExportInput{Format: "pdf", Page: "intro", Version: 2}, in)
		return artefactuc.ExportRecord{Format: domain.ExportPDF, Page: "intro", Version: 2, FileName: "Plan - Intro.pdf"}, nil
	}}
	rec := post(newRouter(app, user, time.Now), string(id), `{"format":"pdf","page":"intro","version":2}`)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"format":"pdf","page":"intro","version":2,"filename":"Plan - Intro.pdf"}`, rec.Body.String())
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Contains(t, rec.Header().Get("X-Robots-Tag"), "noindex")
}

func TestRecordMapsDomainErrors(t *testing.T) {
	cases := map[string]struct {
		err    error
		status int
		code   string
	}{
		"no access":      {domain.ErrArtefactNotFound, http.StatusNotFound, "ARTEFACT_NOT_FOUND"},
		"invalid format": {domain.ErrInvalidExportFormat, http.StatusBadRequest, "INVALID_EXPORT_FORMAT"},
		"unknown page":   {domain.ErrPageNotFound, http.StatusNotFound, "PAGE_NOT_FOUND"},
		"no actor":       {domain.ErrActorRequired, http.StatusUnauthorized, "ACTOR_REQUIRED"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			app := fakeApp{recordFn: func(context.Context, *domain.Actor, domain.ArtefactID, artefactuc.ExportInput) (artefactuc.ExportRecord, error) {
				return artefactuc.ExportRecord{}, tc.err
			}}
			rec := post(newRouter(app, domain.NewID(), time.Now), string(domain.NewArtefactID()), `{"format":"pdf"}`)
			assert.Equal(t, tc.status, rec.Code)
			assert.Contains(t, rec.Body.String(), tc.code)
		})
	}
}

func TestRecordRefusesAnonymousCallersAndBadInput(t *testing.T) {
	r := newRouter(fakeApp{}, "", time.Now)
	assert.Equal(t, http.StatusUnauthorized, post(r, string(domain.NewArtefactID()), `{"format":"pdf"}`).Code)

	r = newRouter(fakeApp{}, domain.NewID(), time.Now)
	assert.Equal(t, http.StatusBadRequest, post(r, "not-a-uuid", `{"format":"pdf"}`).Code)
	assert.Equal(t, http.StatusBadRequest, post(r, string(domain.NewArtefactID()), `{"format":`).Code)
}

func TestExportsAreRateLimitedPerUser(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	calls := 0
	app := fakeApp{
		recordFn: func(context.Context, *domain.Actor, domain.ArtefactID, artefactuc.ExportInput) (artefactuc.ExportRecord, error) {
			calls++
			return artefactuc.ExportRecord{Format: domain.ExportPDF, FileName: "a.pdf"}, nil
		},
		presentFn: func(context.Context, *domain.Actor, domain.ArtefactID, artefactuc.ExportInput) (artefactuc.ExportFile, error) {
			calls++
			return artefactuc.ExportFile{ExportRecord: artefactuc.ExportRecord{FileName: "a.pptx"}, Content: []byte("PK")}, nil
		},
	}
	alice := domain.NewID()
	id := string(domain.NewArtefactID())
	r := newRouter(app, alice, func() time.Time { return now })
	for i := 0; i < exports.UserExportsPerMinute-1; i++ {
		require.Equal(t, http.StatusOK, post(r, id, `{"format":"pdf"}`).Code)
	}
	require.Equal(t, http.StatusOK, get(r, "/api/v1/artefacts/"+id+"/export.pptx").Code)

	limited := post(r, id, `{"format":"pdf"}`)
	assert.Equal(t, http.StatusTooManyRequests, limited.Code)
	assert.Contains(t, limited.Body.String(), "RATE_LIMITED")
	assert.NotEmpty(t, limited.Header().Get("Retry-After"))
	assert.Equal(t, http.StatusTooManyRequests, get(r, "/api/v1/artefacts/"+id+"/export.pptx").Code, "both routes share the budget")
	assert.Equal(t, exports.UserExportsPerMinute, calls)

	now = now.Add(time.Minute)
	assert.Equal(t, http.StatusOK, post(r, id, `{"format":"pdf"}`).Code, "the budget resets after a minute")
}

func TestRateLimitIsPerUser(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	app := fakeApp{recordFn: func(context.Context, *domain.Actor, domain.ArtefactID, artefactuc.ExportInput) (artefactuc.ExportRecord, error) {
		return artefactuc.ExportRecord{Format: domain.ExportPDF, FileName: "a.pdf"}, nil
	}}
	root := mux.NewRouter()
	api := root.PathPrefix("/api/v1").Subrouter()
	user := domain.NewID()
	exports.SetupRouter(api, app, exports.Config{
		RequireUser: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				uid := r.Header.Get("X-Test-User")
				r = r.WithContext(authctx.WithPrincipal(r.Context(), authctx.Principal{UserID: uid}))
				next.ServeHTTP(w, r)
			})
		},
		Now: func() time.Time { return now },
	})
	send := func(uid string) int {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/artefacts/"+string(domain.NewArtefactID())+"/exports", strings.NewReader(`{"format":"pdf"}`))
		req.Header.Set("X-Test-User", uid)
		root.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := 0; i < exports.UserExportsPerMinute; i++ {
		require.Equal(t, http.StatusOK, send(user))
	}
	assert.Equal(t, http.StatusTooManyRequests, send(user))
	assert.Equal(t, http.StatusOK, send(domain.NewID()), "another user keeps their own budget")
}

func TestPPTXIsAnAttachmentThatIsNeverSniffedOrCached(t *testing.T) {
	id := domain.NewArtefactID()
	app := fakeApp{presentFn: func(_ context.Context, _ *domain.Actor, got domain.ArtefactID, in artefactuc.ExportInput) (artefactuc.ExportFile, error) {
		assert.Equal(t, id, got)
		assert.Equal(t, "pptx", in.Format)
		assert.Equal(t, "main", in.Page)
		assert.Equal(t, 3, in.Version)
		return artefactuc.ExportFile{
			ExportRecord: artefactuc.ExportRecord{Format: domain.ExportPPTX, Page: "main", Version: 3, FileName: "Revue Q4 — 東京.pptx"},
			Content:      []byte("PK\x03\x04deck"),
		}, nil
	}}
	rec := get(newRouter(app, domain.NewID(), time.Now), "/api/v1/artefacts/"+string(id)+"/export.pptx?page=main&version=3")

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, pptx.ContentType, rec.Header().Get("Content-Type"))
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.True(t, strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment;"), rec.Header().Get("Content-Disposition"))
	assert.Contains(t, rec.Header().Get("Content-Disposition"), "filename*=utf-8''Revue%20Q4%20%E2%80%94%20%E6%9D%B1%E4%BA%AC.pptx")
	assert.Equal(t, "PK\x03\x04deck", rec.Body.String())
}

func TestPPTXErrors(t *testing.T) {
	cases := map[string]struct {
		err    error
		status int
		code   string
	}{
		"not a slides.json deck": {domain.ErrPPTXUnavailable, http.StatusNotFound, "PPTX_UNAVAILABLE"},
		"no access":              {domain.ErrArtefactNotFound, http.StatusNotFound, "ARTEFACT_NOT_FOUND"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			app := fakeApp{presentFn: func(context.Context, *domain.Actor, domain.ArtefactID, artefactuc.ExportInput) (artefactuc.ExportFile, error) {
				return artefactuc.ExportFile{}, tc.err
			}}
			rec := get(newRouter(app, domain.NewID(), time.Now), "/api/v1/artefacts/"+string(domain.NewArtefactID())+"/export.pptx")
			assert.Equal(t, tc.status, rec.Code)
			assert.Contains(t, rec.Body.String(), tc.code)
			assert.NotEqual(t, pptx.ContentType, rec.Header().Get("Content-Type"))
		})
	}

	r := newRouter(fakeApp{}, domain.NewID(), time.Now)
	for _, v := range []string{"-1", "two"} {
		rec := get(r, "/api/v1/artefacts/"+string(domain.NewArtefactID())+"/export.pptx?version="+v)
		assert.Equal(t, http.StatusNotFound, rec.Code, v)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/artefacts/"+string(domain.NewArtefactID())+"/export.pptx", nil))
	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
}
