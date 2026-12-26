package http_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	httpinbound "github.com/JLugagne/capsilo/internal/identity/inbound/http"
	"github.com/JLugagne/capsilo/internal/identity/inbound/http/shared"
	"github.com/JLugagne/capsilo/internal/pkg/authctx"
	"github.com/JLugagne/capsilo/internal/pkg/renderhost"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubAuthQueries struct {
	user *domain.User
}

func (s stubAuthQueries) FindUserByID(context.Context, domain.UserID) (*domain.User, error) {
	return s.user, nil
}
func (s stubAuthQueries) FindUserByEmail(context.Context, string) (*domain.User, error) {
	return s.user, nil
}
func (s stubAuthQueries) SearchDirectory(context.Context, string, int) ([]*domain.User, error) {
	return nil, nil
}
func (s stubAuthQueries) AuthenticateSession(context.Context, string) (*domain.User, error) {
	return s.user, nil
}
func (s stubAuthQueries) AuthenticateBearer(context.Context, string) (*domain.User, string, []string, error) {
	return s.user, "pat", []string{domain.ScopeMCP, domain.ScopeAPI}, nil
}

func TestRequireUserBlocksSandboxedOpaqueOriginAndCrossSite(t *testing.T) {
	u := domain.ReconstituteUser(domain.UserID("u1"), "dev", "u1", "alice@corp.io", "Alice", []string{"eng"}, time.Now(), time.Now())
	mw := httpinbound.RequireUser(stubAuthQueries{user: u}, "https://app.example.com", testRenderHost(t), nil)
	okHandler := mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// 1. Opaque origin (Origin: null from sandboxed artefact iframe) MUST be rejected with 403 on GET and POST!
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		req := httptest.NewRequest(method, "/api/v1/artefacts", nil)
		req.AddCookie(&http.Cookie{Name: shared.SessionCookieName, Value: "valid-session"})
		req.Header.Set("Origin", "null")
		rec := httptest.NewRecorder()
		okHandler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusForbidden, rec.Code, "Origin: null must be rejected for %s", method)
	}

	// 2. Sec-Fetch-Site: cross-site and same-site MUST be rejected with 403 on cookie auth!
	for _, sfs := range []string{"cross-site", "same-site"} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/artefacts", nil)
		req.AddCookie(&http.Cookie{Name: shared.SessionCookieName, Value: "valid-session"})
		req.Header.Set("Sec-Fetch-Site", sfs)
		rec := httptest.NewRecorder()
		okHandler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusForbidden, rec.Code, "Sec-Fetch-Site: %s must be rejected", sfs)
	}

	// 3. Foreign Origin MUST be rejected with 403!
	req := httptest.NewRequest(http.MethodPost, "/api/v1/artefacts", nil)
	req.AddCookie(&http.Cookie{Name: shared.SessionCookieName, Value: "valid-session"})
	req.Header.Set("Origin", "https://evil.example.com")
	rec := httptest.NewRecorder()
	okHandler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// 4. Legitimate same-origin dashboard request MUST succeed and emit CORP: same-origin!
	req = httptest.NewRequest(http.MethodPost, "/api/v1/artefacts", nil)
	req.AddCookie(&http.Cookie{Name: shared.SessionCookieName, Value: "valid-session"})
	req.Header.Set("Origin", "https://app.example.com")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	rec = httptest.NewRecorder()
	okHandler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "same-origin", rec.Header().Get("Cross-Origin-Resource-Policy"))
}

func testRenderHost(t *testing.T) renderhost.Host {
	t.Helper()
	rh, err := renderhost.Parse("https", "u.example-usercontent.com")
	require.NoError(t, err)
	return rh
}

// An artefact runs on its own origin <uuid>.<artefact domain>: whatever credentials it might
// carry (cookie, bearer), the control plane and MCP MUST refuse it.
func TestMiddlewaresRejectArtefactOrigins(t *testing.T) {
	u := domain.ReconstituteUser(domain.UserID("u1"), "dev", "u1", "alice@corp.io", "Alice", []string{"eng"}, time.Now(), time.Now())
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	user := httpinbound.RequireUser(stubAuthQueries{user: u}, "https://app.example.com", testRenderHost(t), nil)(ok)
	bearer := httpinbound.RequireBearer(stubAuthQueries{user: u}, "https://app.example.com", testRenderHost(t))(ok)

	for _, origin := range []string{
		"https://0b0c3f43-5a8e-4f2c-9d7e-1f2a3b4c5d6e.u.example-usercontent.com",
		"https://u.example-usercontent.com",
		"https://anything.u.example-usercontent.com:8443",
		"https://cdn.u.example-usercontent.com",
	} {
		for name, h := range map[string]http.Handler{"RequireUser": user, "RequireBearer": bearer} {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/artefacts", nil)
			req.Header.Set("Origin", origin)
			req.Header.Set("Authorization", "Bearer oa_pat_valid")
			req.AddCookie(&http.Cookie{Name: shared.SessionCookieName, Value: "valid-session"})
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusForbidden, rec.Code, "%s must reject artefact origin %s", name, origin)
		}
	}

	// MCP clients calling cross-site with a bearer token keep working.
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("Origin", "https://claude.ai")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Authorization", "Bearer oa_pat_valid")
	rec := httptest.NewRecorder()
	bearer.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
}

type methodAuthQueries struct {
	stubAuthQueries
	method string
	scopes []string
}

func (s methodAuthQueries) AuthenticateBearer(context.Context, string) (*domain.User, string, []string, error) {
	sc := s.scopes
	if sc == nil {
		sc = []string{domain.ScopeMCP, domain.ScopeAPI}
	}
	return s.user, s.method, sc, nil
}

func TestRequireAdminAdmitsOnlyAdminSessions(t *testing.T) {
	admin := domain.ReconstituteUser(domain.UserID("u1"), "dev", "u1", "root@corp.io", "Root", []string{"eng", "oa-admins"}, time.Now(), time.Now())
	plain := domain.ReconstituteUser(domain.UserID("u2"), "dev", "u2", "bob@corp.io", "Bob", []string{"eng"}, time.Now(), time.Now())
	admins := domain.NewAdminGroups([]string{"oa-admins"})
	var reached authctx.Principal
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached, _ = authctx.FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})
	call := func(u *domain.User, method string, prepare func(*http.Request)) *httptest.ResponseRecorder {
		h := httpinbound.RequireAdmin(methodAuthQueries{stubAuthQueries: stubAuthQueries{user: u}, method: method}, "https://app.example.com", testRenderHost(t), admins)(ok)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/stats", nil)
		req.Header.Set("Origin", "https://app.example.com")
		prepare(req)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	session := func(r *http.Request) { r.AddCookie(&http.Cookie{Name: shared.SessionCookieName, Value: "s"}) }
	bearer := func(r *http.Request) { r.Header.Set("Authorization", "Bearer oa_pat_x") }

	rec := call(admin, "", session)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.True(t, reached.Admin)
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Equal(t, "same-origin", rec.Header().Get("Cross-Origin-Resource-Policy"))

	rec = call(plain, "", session)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), "ADMIN_REQUIRED")

	for _, method := range []string{"pat", "oauth"} {
		rec = call(admin, method, bearer)
		assert.Equal(t, http.StatusForbidden, rec.Code, method)
		assert.Contains(t, rec.Body.String(), "ADMIN_SESSION_REQUIRED")
	}

	rec = call(admin, "", func(r *http.Request) {
		session(r)
		r.Header.Set("Origin", "https://0b0c3f43-5a8e-4f2c-9d7e-1f2a3b4c5d6e.u.example-usercontent.com")
	})
	assert.Equal(t, http.StatusForbidden, rec.Code, "artefact origins never reach admin routes")

	rec = call(admin, "", func(*http.Request) {})
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestRequireUserFlagsAdminsOnSessionsOnly(t *testing.T) {
	admin := domain.ReconstituteUser(domain.UserID("u1"), "dev", "u1", "root@corp.io", "Root", []string{"oa-admins"}, time.Now(), time.Now())
	admins := domain.NewAdminGroups([]string{"oa-admins"})
	var reached authctx.Principal
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached, _ = authctx.FromContext(r.Context()) })
	h := httpinbound.RequireUser(stubAuthQueries{user: admin}, "https://app.example.com", testRenderHost(t), admins)(ok)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer oa_pat_x")
	h.ServeHTTP(httptest.NewRecorder(), req)
	assert.False(t, reached.Admin, "tokens never carry admin power")

	req = httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.AddCookie(&http.Cookie{Name: shared.SessionCookieName, Value: "s"})
	h.ServeHTTP(httptest.NewRecorder(), req)
	assert.True(t, reached.Admin)
}

func TestTokenScopesEnforcedBetweenAPIAndMCP(t *testing.T) {
	u := domain.ReconstituteUser(domain.UserID("u1"), "dev", "u1", "alice@corp.io", "Alice", nil, time.Now(), time.Now())
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	mcpOnly := methodAuthQueries{stubAuthQueries: stubAuthQueries{user: u}, method: "oauth", scopes: []string{domain.ScopeMCP}}
	apiOnly := methodAuthQueries{stubAuthQueries: stubAuthQueries{user: u}, method: "pat", scopes: []string{domain.ScopeAPI}}

	// MCP-only token must be rejected on /api/v1/* (RequireUser) and accepted on /mcp (RequireBearer).
	req := httptest.NewRequest(http.MethodGet, "/api/v1/artefacts", nil)
	req.Header.Set("Authorization", "Bearer oao_mcp_only")
	rec := httptest.NewRecorder()
	httpinbound.RequireUser(mcpOnly, "https://app.example.com", testRenderHost(t), nil)(ok).ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), "INSUFFICIENT_SCOPE")

	rec = httptest.NewRecorder()
	httpinbound.RequireBearer(mcpOnly, "https://app.example.com", testRenderHost(t))(ok).ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	// API-only token must be rejected on /mcp (RequireBearer) and accepted on /api/v1/* (RequireUser).
	req2 := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req2.Header.Set("Authorization", "Bearer oat_api_only")
	rec2 := httptest.NewRecorder()
	httpinbound.RequireBearer(apiOnly, "https://app.example.com", testRenderHost(t))(ok).ServeHTTP(rec2, req2)
	assert.Equal(t, http.StatusForbidden, rec2.Code)
	assert.Contains(t, rec2.Body.String(), "INSUFFICIENT_SCOPE")

	rec2 = httptest.NewRecorder()
	httpinbound.RequireUser(apiOnly, "https://app.example.com", testRenderHost(t), nil)(ok).ServeHTTP(rec2, req2)
	assert.Equal(t, http.StatusOK, rec2.Code)
}
