package http_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	httpinbound "github.com/JLugagne/capsilo/internal/identity/inbound/http"
	"github.com/JLugagne/capsilo/internal/identity/inbound/http/shared"
	"github.com/JLugagne/capsilo/internal/pkg/authctx"
	"github.com/stretchr/testify/assert"
)

type rejectingAuthQueries struct{ stubAuthQueries }

func (rejectingAuthQueries) AuthenticateSession(context.Context, string) (*domain.User, error) {
	return nil, errors.New("expired")
}

func (rejectingAuthQueries) AuthenticateBearer(context.Context, string) (*domain.User, string, []string, error) {
	return nil, "", nil, errors.New("invalid")
}

func optionalUserProbe(t *testing.T, q stubAuthQueries, rejecting bool) (http.Handler, *string) {
	t.Helper()
	seen := new(string)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*seen = "anonymous"
		if p, ok := authctx.FromContext(r.Context()); ok {
			*seen = p.UserID + "/" + p.AuthMethod
		}
		w.WriteHeader(http.StatusOK)
	})
	if rejecting {
		return httpinbound.OptionalUser(rejectingAuthQueries{q}, "https://app.example.com", testRenderHost(t))(next), seen
	}
	return httpinbound.OptionalUser(q, "https://app.example.com", testRenderHost(t))(next), seen
}

func TestOptionalUserRejectsSandboxArtefactAndForeignOrigins(t *testing.T) {
	u := domain.ReconstituteUser(domain.UserID("u1"), "dev", "u1", "alice@corp.io", "Alice", nil, time.Now(), time.Now())
	h, seen := optionalUserProbe(t, stubAuthQueries{user: u}, false)

	cases := map[string]func(*http.Request){
		"null origin anonymous": func(r *http.Request) { r.Header.Set("Origin", "null") },
		"null origin bearer": func(r *http.Request) {
			r.Header.Set("Origin", "null")
			r.Header.Set("Authorization", "Bearer oa_pat_valid")
		},
		"artefact origin anonymous": func(r *http.Request) {
			r.Header.Set("Origin", "https://0b0c3f43-5a8e-4f2c-9d7e-1f2a3b4c5d6e.u.example-usercontent.com")
		},
		"artefact origin bearer": func(r *http.Request) {
			r.Header.Set("Origin", "https://0b0c3f43-5a8e-4f2c-9d7e-1f2a3b4c5d6e.u.example-usercontent.com")
			r.Header.Set("Authorization", "Bearer oa_pat_valid")
		},
		"cdn origin bearer": func(r *http.Request) {
			r.Header.Set("Origin", "https://cdn.u.example-usercontent.com")
			r.Header.Set("Authorization", "Bearer oa_pat_valid")
		},
		"artefact domain cookie": func(r *http.Request) {
			r.Header.Set("Origin", "https://u.example-usercontent.com")
			r.AddCookie(&http.Cookie{Name: shared.SessionCookieName, Value: "valid"})
		},
		"foreign origin anonymous": func(r *http.Request) { r.Header.Set("Origin", "https://evil.example.org") },
		"cross-site anonymous":     func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
		"cross-site cookie": func(r *http.Request) {
			r.Header.Set("Sec-Fetch-Site", "cross-site")
			r.AddCookie(&http.Cookie{Name: shared.SessionCookieName, Value: "valid"})
		},
		"same-site cookie": func(r *http.Request) {
			r.Header.Set("Sec-Fetch-Site", "same-site")
			r.AddCookie(&http.Cookie{Name: shared.SessionCookieName, Value: "valid"})
		},
	}
	for name, set := range cases {
		*seen = ""
		req := httptest.NewRequest(http.MethodGet, "/api/v1/slugs/team-roadmap", nil)
		set(req)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusForbidden, rec.Code, name)
		assert.Empty(t, *seen, "%s must not reach the handler", name)
		assert.Equal(t, "same-origin", rec.Header().Get("Cross-Origin-Resource-Policy"), name)
	}
}

func TestOptionalUserAttachesAPrincipalOnlyForValidCredentials(t *testing.T) {
	u := domain.ReconstituteUser(domain.UserID("u1"), "dev", "u1", "alice@corp.io", "Alice", nil, time.Now(), time.Now())

	h, seen := optionalUserProbe(t, stubAuthQueries{user: u}, false)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/slugs/x", nil)
	req.Header.Set("Origin", "https://app.example.com")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.AddCookie(&http.Cookie{Name: shared.SessionCookieName, Value: "valid"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "u1/session", *seen)

	req = httptest.NewRequest(http.MethodGet, "/api/v1/slugs/x", nil)
	req.Header.Set("Authorization", "Bearer oa_pat_valid")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "u1/pat", *seen)

	req = httptest.NewRequest(http.MethodGet, "/api/v1/slugs/x", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "anonymous", *seen)

	rh, seen := optionalUserProbe(t, stubAuthQueries{user: u}, true)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/slugs/x", nil)
	req.AddCookie(&http.Cookie{Name: shared.SessionCookieName, Value: "stale"})
	rec = httptest.NewRecorder()
	rh.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "anonymous", *seen, "a stale session cookie is just anonymous")

	*seen = ""
	req = httptest.NewRequest(http.MethodGet, "/api/v1/slugs/x", nil)
	req.Header.Set("Authorization", "Bearer forged")
	rec = httptest.NewRecorder()
	rh.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code, "an invalid bearer token is never downgraded to anonymous")
	assert.Empty(t, *seen)
}
