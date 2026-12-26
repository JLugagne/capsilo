package slugs_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/slugs"
	"github.com/JLugagne/capsilo/internal/pkg/authctx"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeApp struct {
	setFn     func(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, slug string) (*domain.Artefact, error)
	removeFn  func(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) (*domain.Artefact, error)
	resolveFn func(ctx context.Context, actor *domain.Actor, slug string) (domain.ArtefactID, error)
}

func (f fakeApp) SetSlug(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, slug string) (*domain.Artefact, error) {
	if f.setFn == nil {
		panic("fakeApp.setFn not set")
	}
	return f.setFn(ctx, actor, id, slug)
}

func (f fakeApp) RemoveSlug(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) (*domain.Artefact, error) {
	if f.removeFn == nil {
		panic("fakeApp.removeFn not set")
	}
	return f.removeFn(ctx, actor, id)
}

func (f fakeApp) ResolveSlug(ctx context.Context, actor *domain.Actor, slug string) (domain.ArtefactID, error) {
	if f.resolveFn == nil {
		panic("fakeApp.resolveFn not set")
	}
	return f.resolveFn(ctx, actor, slug)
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
	slugs.SetupRouter(api, app, slugs.Config{
		RequireUser:      withUser(userID),
		OptionalUser:     withUser(userID),
		TrustedProxyHops: 1,
		Now:              now,
	})
	return root
}

func TestResolveAnswersTheSame404ForEverythingUnreadable(t *testing.T) {
	known := domain.NewArtefactID()
	app := fakeApp{resolveFn: func(_ context.Context, actor *domain.Actor, slug string) (domain.ArtefactID, error) {
		assert.Nil(t, actor, "no principal means anonymous")
		if slug == "open-plan" {
			return known, nil
		}
		return "", domain.ErrArtefactNotFound
	}}
	r := newRouter(app, "", time.Now)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/slugs/open-plan", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"id":"`+string(known)+`"}`, rec.Body.String())
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Contains(t, rec.Header().Get("X-Robots-Tag"), "noindex")

	var bodies []string
	for _, slug := range []string{"secret-plan", "free-name", "admin"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/slugs/"+slug, nil))
		assert.Equal(t, http.StatusNotFound, rec.Code, slug)
		assert.Contains(t, rec.Header().Get("X-Robots-Tag"), "noindex")
		bodies = append(bodies, strings.TrimSpace(rec.Body.String()))
	}
	assert.Equal(t, bodies[0], bodies[1])
	assert.Equal(t, bodies[0], bodies[2])
}

func TestResolveIsRateLimitedPerAnonymousClient(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	calls := 0
	app := fakeApp{resolveFn: func(context.Context, *domain.Actor, string) (domain.ArtefactID, error) {
		calls++
		return "", domain.ErrArtefactNotFound
	}}
	r := newRouter(app, "", func() time.Time { return now })

	get := func(ip string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/slugs/guess-me", nil)
		req.RemoteAddr = ip + ":5000"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	for range slugs.AnonymousResolvesPerMinute {
		assert.Equal(t, http.StatusNotFound, get("198.51.100.1").Code)
	}
	rec := get("198.51.100.1")
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Equal(t, "60", rec.Header().Get("Retry-After"))
	assert.Equal(t, slugs.AnonymousResolvesPerMinute, calls, "over budget requests never reach the lookup")
	assert.Equal(t, http.StatusNotFound, get("198.51.100.2").Code, "other clients keep their budget")

	now = now.Add(time.Minute)
	assert.Equal(t, http.StatusNotFound, get("198.51.100.1").Code)
}

func TestSignedInResolveAndChangesAreRateLimitedPerUser(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	uid := domain.NewID()
	app := fakeApp{
		resolveFn: func(_ context.Context, actor *domain.Actor, _ string) (domain.ArtefactID, error) {
			require.NotNil(t, actor)
			assert.Equal(t, uid, string(actor.UserID))
			return "", domain.ErrArtefactNotFound
		},
		setFn: func(context.Context, *domain.Actor, domain.ArtefactID, string) (*domain.Artefact, error) {
			return nil, domain.ErrSlugTaken
		},
	}
	r := newRouter(app, uid, func() time.Time { return now })

	for range slugs.UserResolvesPerMinute {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/slugs/guess-me", nil))
		require.Equal(t, http.StatusNotFound, rec.Code)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/slugs/guess-me", nil))
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)

	path := "/api/v1/artefacts/" + string(domain.NewArtefactID()) + "/slug"
	for range slugs.UserChangesPerMinute {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, path, strings.NewReader(`{"slug":"taken"}`)))
		require.Equal(t, http.StatusConflict, rec.Code)
		assert.Contains(t, rec.Body.String(), "SLUG_TAKEN")
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, path, strings.NewReader(`{"slug":"taken"}`)))
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
}
