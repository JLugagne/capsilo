package examples_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/examples"
	"github.com/JLugagne/capsilo/internal/pkg/authctx"
	v1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeApp struct {
	ensureFn func(ctx context.Context, actor *domain.Actor) (domain.ExamplesResult, error)
	addFn    func(ctx context.Context, actor *domain.Actor) (domain.ExamplesResult, error)
}

func (f fakeApp) EnsureExamples(ctx context.Context, actor *domain.Actor) (domain.ExamplesResult, error) {
	if f.ensureFn == nil {
		panic("fakeApp.ensureFn not set")
	}
	return f.ensureFn(ctx, actor)
}

func (f fakeApp) AddExamples(ctx context.Context, actor *domain.Actor) (domain.ExamplesResult, error) {
	if f.addFn == nil {
		panic("fakeApp.addFn not set")
	}
	return f.addFn(ctx, actor)
}

func newRouter(app fakeApp, userID string) *mux.Router {
	root := mux.NewRouter()
	api := root.PathPrefix("/api/v1").Subrouter()
	examples.SetupRouter(api, app, examples.Config{
		RequireUser: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if userID == "" {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				next.ServeHTTP(w, r.WithContext(authctx.WithPrincipal(r.Context(), authctx.Principal{UserID: userID})))
			})
		},
		Now: func() time.Time { return time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC) },
	})
	return root
}

func post(t *testing.T, r http.Handler, path string) (*httptest.ResponseRecorder, v1.ExamplesResponse) {
	t.Helper()
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
	var body v1.ExamplesResponse
	if rec.Code == http.StatusOK {
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	}
	return rec, body
}

func TestEnsureReportsTheSeedingWithoutCaching(t *testing.T) {
	userID := domain.NewID()
	folderID := domain.FolderID(domain.NewID())
	app := fakeApp{ensureFn: func(_ context.Context, actor *domain.Actor) (domain.ExamplesResult, error) {
		assert.Equal(t, domain.UserID(userID), actor.UserID)
		return domain.ExamplesResult{Seeded: true, FolderID: folderID, Added: 2, Failed: []string{"kanban"}}, nil
	}}

	rec, body := post(t, newRouter(app, userID), "/api/v1/examples/ensure")

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Contains(t, rec.Header().Get("X-Robots-Tag"), "noindex")
	assert.Equal(t, v1.ExamplesResponse{Seeded: true, FolderID: string(folderID), Added: 2, Failed: []string{"kanban"}}, body)
}

func TestAddAnswersAnEmptyFailedListAndIsRateLimitedPerUser(t *testing.T) {
	userID := domain.NewID()
	calls := 0
	app := fakeApp{addFn: func(context.Context, *domain.Actor) (domain.ExamplesResult, error) {
		calls++
		return domain.ExamplesResult{}, nil
	}}
	r := newRouter(app, userID)

	for range examples.AddsPerMinute {
		rec, _ := post(t, r, "/api/v1/examples")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"seeded":false,"added":0,"restored":0,"failed":[]}`, rec.Body.String())
	}
	rec, _ := post(t, r, "/api/v1/examples")
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.NotEmpty(t, rec.Header().Get("Retry-After"))
	assert.Equal(t, examples.AddsPerMinute, calls)

	other, _ := post(t, newRouter(app, domain.NewID()), "/api/v1/examples")
	assert.Equal(t, http.StatusOK, other.Code, "budgets are per user")
}

func TestAddReportsTheRestoredExamples(t *testing.T) {
	folderID := domain.FolderID(domain.NewID())
	app := fakeApp{addFn: func(context.Context, *domain.Actor) (domain.ExamplesResult, error) {
		return domain.ExamplesResult{FolderID: folderID, Added: 1, Restored: 2}, nil
	}}

	rec, body := post(t, newRouter(app, domain.NewID()), "/api/v1/examples")

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, v1.ExamplesResponse{FolderID: string(folderID), Added: 1, Restored: 2, Failed: []string{}}, body)
}

func TestAddMapsAConcurrentRunToConflict(t *testing.T) {
	app := fakeApp{addFn: func(context.Context, *domain.Actor) (domain.ExamplesResult, error) {
		return domain.ExamplesResult{}, domain.ErrExamplesInProgress
	}}

	rec, _ := post(t, newRouter(app, domain.NewID()), "/api/v1/examples")

	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Contains(t, rec.Body.String(), "EXAMPLES_IN_PROGRESS")
}

func TestExamplesRequireASignedInUserAndPost(t *testing.T) {
	r := newRouter(fakeApp{}, "")
	for _, path := range []string{"/api/v1/examples", "/api/v1/examples/ensure"} {
		rec, _ := post(t, r, path)
		assert.Equal(t, http.StatusUnauthorized, rec.Code, path)
	}
	rec := httptest.NewRecorder()
	newRouter(fakeApp{}, domain.NewID()).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/examples", nil))
	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
}
