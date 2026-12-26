package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/admin/domain"
	adminhttp "github.com/JLugagne/capsilo/internal/admin/inbound/http"
	"github.com/JLugagne/capsilo/internal/pkg/authctx"
	v1 "github.com/JLugagne/capsilo/pkg/admin/http/v1"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeApp struct {
	adminhttp.App
	setQuotaFn  func(ctx context.Context, actor *domain.Actor, userID string, maxBytes int64) (domain.UserQuota, error)
	listUsersFn func(ctx context.Context, actor *domain.Actor, query, cursor string, limit int) (domain.UserQuotaPage, error)
	setPolicyFn func(ctx context.Context, actor *domain.Actor, in domain.PublicAccessPolicy) (domain.PublicAccessPolicy, error)
	impactFn    func(ctx context.Context, actor *domain.Actor, mode string) (domain.PublicAccessImpact, error)
}

func (f *fakeApp) PublicAccessImpact(ctx context.Context, actor *domain.Actor, mode string) (domain.PublicAccessImpact, error) {
	if f.impactFn == nil {
		panic("fakeApp.impactFn not set")
	}
	return f.impactFn(ctx, actor, mode)
}

func (f *fakeApp) SetUserQuota(ctx context.Context, actor *domain.Actor, userID string, maxBytes int64) (domain.UserQuota, error) {
	if f.setQuotaFn == nil {
		panic("fakeApp.setQuotaFn not set")
	}
	return f.setQuotaFn(ctx, actor, userID, maxBytes)
}

func (f *fakeApp) ListUserQuotas(ctx context.Context, actor *domain.Actor, query, cursor string, limit int) (domain.UserQuotaPage, error) {
	if f.listUsersFn == nil {
		panic("fakeApp.listUsersFn not set")
	}
	return f.listUsersFn(ctx, actor, query, cursor, limit)
}

func (f *fakeApp) SetPublicAccessPolicy(ctx context.Context, actor *domain.Actor, in domain.PublicAccessPolicy) (domain.PublicAccessPolicy, error) {
	if f.setPolicyFn == nil {
		panic("fakeApp.setPolicyFn not set")
	}
	return f.setPolicyFn(ctx, actor, in)
}

func serve(t *testing.T, app adminhttp.App, method, target, body, authMethod string) *httptest.ResponseRecorder {
	t.Helper()
	root := mux.NewRouter()
	api := root.PathPrefix("/api/v1").Subrouter()
	adminhttp.SetupRouter(api, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := authctx.WithPrincipal(r.Context(), authctx.Principal{UserID: "admin", Admin: true, AuthMethod: authMethod})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}, app, adminhttp.Config{MaxVersionSizeBytes: 1 << 20})
	rec := httptest.NewRecorder()
	root.ServeHTTP(rec, httptest.NewRequest(method, target, strings.NewReader(body)))
	return rec
}

func TestUserQuotaRoutes(t *testing.T) {
	limit := int64(2048)
	var gotActor *domain.Actor
	app := &fakeApp{
		setQuotaFn: func(_ context.Context, actor *domain.Actor, userID string, maxBytes int64) (domain.UserQuota, error) {
			gotActor = actor
			if userID == "missing" {
				return domain.UserQuota{}, domain.ErrUserNotFound
			}
			return domain.UserQuota{ID: userID, Email: "ada@example.com", UsageBytes: 10, QuotaBytes: maxBytes, Override: &limit}, nil
		},
		listUsersFn: func(_ context.Context, _ *domain.Actor, query, cursor string, limit int) (domain.UserQuotaPage, error) {
			assert.Equal(t, "ada", query)
			assert.Equal(t, "abc", cursor)
			assert.Equal(t, 25, limit)
			return domain.UserQuotaPage{Items: []domain.UserQuota{{ID: "u1", Email: "ada@example.com"}}, NextCursor: "n", DefaultQuotaBytes: 99}, nil
		},
	}

	rec := serve(t, app, http.MethodPut, "/api/v1/admin/users/u1/quota", `{"max_bytes":2048}`, "session")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var u v1.UserQuota
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &u))
	assert.Equal(t, int64(2048), u.QuotaBytes)
	require.NotNil(t, u.Override)
	assert.True(t, gotActor.Admin)

	rec = serve(t, app, http.MethodPut, "/api/v1/admin/users/u1/quota", `{}`, "session")
	assert.Equal(t, http.StatusBadRequest, rec.Code, "max_bytes is required")
	rec = serve(t, app, http.MethodPut, "/api/v1/admin/users/missing/quota", `{"max_bytes":1}`, "session")
	assert.Equal(t, http.StatusNotFound, rec.Code)

	serve(t, app, http.MethodPut, "/api/v1/admin/users/u1/quota", `{"max_bytes":1}`, "pat")
	assert.False(t, gotActor.Admin, "only cookie sessions carry the admin flag")

	rec = serve(t, app, http.MethodGet, "/api/v1/admin/users?q=ada&cursor=abc&limit=25", "", "session")
	require.Equal(t, http.StatusOK, rec.Code)
	var page v1.UserQuotaList
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &page))
	assert.Equal(t, "n", page.NextCursor)
	assert.Equal(t, int64(99), page.DefaultQuotaBytes)
	require.Len(t, page.Items, 1)
	assert.Nil(t, page.Items[0].Override)
	assert.NotContains(t, rec.Body.String(), "title", "the user list never carries artefact data")
}

func TestPublicAccessPolicyRoute(t *testing.T) {
	app := &fakeApp{setPolicyFn: func(_ context.Context, _ *domain.Actor, in domain.PublicAccessPolicy) (domain.PublicAccessPolicy, error) {
		if in.Mode == "bogus" {
			return domain.PublicAccessPolicy{}, domain.Wrap(domain.ErrValidation, "INVALID_PUBLIC_ACCESS_MODE", "bad mode")
		}
		return domain.PublicAccessPolicy{Mode: in.Mode}, nil
	}}
	rec := serve(t, app, http.MethodPut, "/api/v1/admin/public-access", `{"mode":"off","groups":null}`, "session")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"mode":"off","groups":[]}`, rec.Body.String())

	rec = serve(t, app, http.MethodPut, "/api/v1/admin/public-access", `{"mode":"bogus"}`, "session")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "INVALID_PUBLIC_ACCESS_MODE")
}

func TestPublicAccessImpactRoute(t *testing.T) {
	app := &fakeApp{impactFn: func(_ context.Context, _ *domain.Actor, mode string) (domain.PublicAccessImpact, error) {
		if mode != "off" {
			return domain.PublicAccessImpact{}, domain.Wrap(domain.ErrValidation, "INVALID_PUBLIC_ACCESS_MODE", "bad mode")
		}
		return domain.PublicAccessImpact{Cut: 7, Capped: 0}, nil
	}}
	rec := serve(t, app, http.MethodGet, "/api/v1/admin/public-access/impact?mode=off", "", "session")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"cut":7,"capped":0}`, rec.Body.String())
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Equal(t, "noindex, nofollow, noarchive", rec.Header().Get("X-Robots-Tag"))
	rec = serve(t, app, http.MethodGet, "/api/v1/admin/public-access/impact?mode=x", "", "session")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Equal(t, "noindex, nofollow, noarchive", rec.Header().Get("X-Robots-Tag"))
}
