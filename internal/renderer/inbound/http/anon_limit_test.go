package http_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/pkg/renderhost"
	"github.com/JLugagne/capsilo/internal/renderer/app"
	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport/artefactporttest"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport/identityporttest"
	renderhttp "github.com/JLugagne/capsilo/internal/renderer/inbound/http"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func publicContributeService(writes *int) *app.App {
	return app.New(app.Deps{
		Identity: &identityporttest.MockIdentity{
			ValidateCookieFn: func(context.Context, string, string) (identityport.Session, error) {
				return identityport.Session{}, domain.ErrUnauthorized
			},
			ValidateTabTokenFn: func(context.Context, string, string) (identityport.Session, error) {
				return identityport.Session{}, domain.ErrUnauthorized
			},
		},
		Artefacts: &artefactporttest.MockArtefacts{
			GetPagesFn:        func(context.Context, string, int) ([]artefactport.Page, error) { return nil, nil },
			GetPublicAccessFn: func(context.Context, string) (string, error) { return "contribute", nil },
			GetFileFn: func(context.Context, string, string, int) (artefactport.File, error) {
				return artefactport.File{Path: "index.html", MIMEType: "text/html", Content: []byte("<html></html>"), VersionNum: 1}, nil
			},
			PutDocumentFn: func(_ context.Context, _ string, _ artefactport.Caller, col, id string, data json.RawMessage, _ *int) (artefactport.Document, error) {
				*writes++
				return artefactport.Document{Collection: col, ID: id, Data: data, Version: 1}, nil
			},
			DeleteDocumentFn: func(context.Context, string, artefactport.Caller, string, string) error { *writes++; return nil },
		},
	})
}

// Anonymous writes on a public-contribute artefact are rate limited per client and per
// artefact, so a leaked link cannot be used to flood the DocumentDB.
func TestAnonymousWritesAreRateLimited(t *testing.T) {
	writes := 0
	h := newHandler(t, publicContributeService(&writes))
	app := "http://app.localhost:8080"
	art := uuid.NewString()
	put := func(ip string, i int) int {
		return do(h, http.MethodPut, fmt.Sprintf("%s/_r/%s/_db/collections/c/documents/d%d", app, art, i), `{"data":{"x":1}}`,
			map[string]string{"Origin": app, "X-Forwarded-For": "203.0.113.9, " + ip}).Code
	}
	for i := 0; i < 20; i++ {
		require.Equal(t, http.StatusOK, put("198.51.100.1", i), "write %d within the per-client budget", i)
	}
	rec := do(h, http.MethodPut, app+"/_r/"+art+"/_db/collections/c/documents/over", `{"data":{"x":1}}`,
		map[string]string{"Origin": app, "X-Forwarded-For": "198.51.100.1"})
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.NotEmpty(t, rec.Header().Get("Retry-After"))
	assert.Equal(t, 20, writes, "the refused write never reaches the DocumentDB")

	// Deletes share the budget.
	del := do(h, http.MethodDelete, app+"/_r/"+art+"/_db/collections/c/documents/d1", "",
		map[string]string{"Origin": app, "X-Forwarded-For": "198.51.100.1"})
	assert.Equal(t, http.StatusTooManyRequests, del.Code)

	// Another client still has its own budget, until the artefact-wide cap.
	ok := 0
	for c := 2; c < 20; c++ {
		for i := 0; i < 20; i++ {
			if put(fmt.Sprintf("198.51.100.%d", c), i) == http.StatusOK {
				ok++
			}
		}
	}
	assert.Equal(t, 100, ok, "artefact-wide cap: 120 anonymous writes per minute in total")
}

func TestRendererResponsesAreNotIndexable(t *testing.T) {
	writes := 0
	h := newHandler(t, publicContributeService(&writes))
	art := uuid.NewString()
	for _, target := range []string{
		"http://" + art + ".usercontent.localhost:8080/t/public/",
		"http://app.localhost:8080/_r/" + art + "/_auth/me",
	} {
		rec := do(h, http.MethodGet, target, "", map[string]string{"Origin": "http://app.localhost:8080", "Sec-Fetch-Dest": "iframe"})
		assert.Contains(t, rec.Header().Get("X-Robots-Tag"), "noindex", target)
	}
}

// Behind two trusted proxies (e.g. tenant Traefik, then a tunnel pod), the gateway
// appends the tunnel's IP last: the visitor is the second entry from the right.
// Every anonymous visitor must still get their own budget.
func TestAnonymousWriteBudgetIsPerVisitorBehindTwoProxies(t *testing.T) {
	writes := 0
	rh, err := renderhost.Parse("http", "usercontent.localhost:8080")
	require.NoError(t, err)
	h := renderhttp.NewHandler(publicContributeService(&writes), renderhttp.NewHub(), renderhttp.Config{
		AppOrigin: "http://app.localhost:8080", RenderHost: rh, TrustedProxyHops: 2,
	})
	app := "http://app.localhost:8080"
	art := uuid.NewString()
	const tunnelPod = "10.42.0.17"
	put := func(visitor string, i int) int {
		return do(h, http.MethodPut, fmt.Sprintf("%s/_r/%s/_db/collections/c/documents/%s-%d", app, art, visitor, i), `{"data":{"x":1}}`,
			map[string]string{"Origin": app, "X-Forwarded-For": "6.6.6.6, " + visitor + ", " + tunnelPod}).Code
	}
	for i := 0; i < 20; i++ {
		require.Equal(t, http.StatusOK, put("198.51.100.1", i))
	}
	assert.Equal(t, http.StatusTooManyRequests, put("198.51.100.1", 99), "visitor 1 exhausted its own budget")
	assert.Equal(t, http.StatusOK, put("198.51.100.2", 0), "visitor 2 must not share visitor 1's budget")
}

// A forged or expired bearer token must be rejected outright rather than falling
// back to the public role or escaping the anonymous write budget.
func TestAnonymousWriteBudgetCannotBeBypassedWithABogusBearer(t *testing.T) {
	writes := 0
	h := newHandler(t, publicContributeService(&writes))
	app := "http://app.localhost:8080"
	art := uuid.NewString()
	for i := 0; i < 30; i++ {
		rec := do(h, http.MethodPut, fmt.Sprintf("%s/_r/%s/_db/collections/c/documents/b%d", app, art, i), `{"data":{"x":1}}`,
			map[string]string{"Origin": app, "X-Forwarded-For": "198.51.100.7", "Authorization": fmt.Sprintf("Bearer bogus-%d", i)})
		if i < 20 {
			assert.Equal(t, http.StatusUnauthorized, rec.Code)
		} else {
			assert.Equal(t, http.StatusTooManyRequests, rec.Code)
		}
	}
	assert.Zero(t, writes, "bogus bearer tokens must never write")
}

func TestOversizedAuthExchangeAndDocDBQueryAreRejected(t *testing.T) {
	writes := 0
	h := newHandler(t, publicContributeService(&writes))
	app := "http://app.localhost:8080"
	art := uuid.NewString()

	hugeAuth := `{"password":"` + strings.Repeat("a", 5000) + `"}`
	rec := do(h, http.MethodPost, fmt.Sprintf("%s/_r/%s/_auth/exchange", app, art), hugeAuth,
		map[string]string{"Origin": app, "Sec-Fetch-Site": "same-origin"})
	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, "auth exchange body > 4 KiB must be rejected with 413")

	hugeQuery := `{"where":{"x":"` + strings.Repeat("b", 70*1024) + `"}}`
	rec = do(h, http.MethodPost, fmt.Sprintf("%s/_r/%s/_db/collections/c/query", app, art), hugeQuery,
		map[string]string{"Origin": app})
	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, "dbQuery body > 64 KiB must be rejected with 413")

	hugeFilter := `{"x":"` + strings.Repeat("c", 5000) + `"}`
	rec = do(h, http.MethodGet, fmt.Sprintf("%s/_r/%s/_db/collections/c/documents?filter=%s", app, art, hugeFilter), "",
		map[string]string{"Origin": app})
	assert.Equal(t, http.StatusBadRequest, rec.Code, "dbList filter > 4 KiB must be rejected with 400")
}
