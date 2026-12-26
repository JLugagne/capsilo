package e2eapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createSlugArtefact(t *testing.T, env *testEnv, c *http.Client, title string) string {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: title, Files: []artv1.FileInput{{Path: "index.html", Content: "<p>" + title + "</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &created))
	return created.Artefact.ID
}

func resolveSlug(t *testing.T, env *testEnv, c *http.Client, slug string, headers map[string]string) (*httpRes, string) {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodGet, env.backendURL+"/api/v1/slugs/"+slug, nil, headers)
	return resp, string(raw)
}

func TestVanitySlugsE2E(t *testing.T) {
	env := startEnv(t)
	ctx := context.Background()
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")
	carol := devLogin(t, env, "carol@corp.io")
	anon := &http.Client{}
	anonHeaders := func(ip string) map[string]string { return map[string]string{"X-Forwarded-For": ip} }

	artID := createSlugArtefact(t, env, alice, "Board pack")
	artURL := env.backendURL + "/api/v1/artefacts/" + artID
	resp, raw := doJSON(t, alice, http.MethodPut, artURL+"/shares", artv1.SetShareRequest{PrincipalType: "user", Principal: "carol@corp.io", Role: "editor"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

	// Only the owner sets a slug; strangers get 404 (anti-IDOR), editors 403.
	resp, _ = doJSON(t, bob, http.MethodPut, artURL+"/slug", artv1.SetSlugRequest{Slug: "board-pack"}, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp, _ = doJSON(t, carol, http.MethodPut, artURL+"/slug", artv1.SetSlugRequest{Slug: "board-pack"}, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp, _ = doJSON(t, anon, http.MethodPut, artURL+"/slug", artv1.SetSlugRequest{Slug: "board-pack"}, nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	for _, origin := range []string{"null", "http://" + artID + ".usercontent.localhost:8080", "http://evil.example.org"} {
		resp, _ = doJSON(t, alice, http.MethodPut, artURL+"/slug", artv1.SetSlugRequest{Slug: "board-pack"}, map[string]string{"Origin": origin})
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, origin)
	}

	for slug, code := range map[string]string{
		"<img src=x onerror=alert(1)>":         "INVALID_SLUG",
		"javascript:alert(1)":                  "INVALID_SLUG",
		"ab":                                   "INVALID_SLUG",
		"0b8f7e8a-1c2d-4e5f-8a9b-0c1d2e3f4a5b": "INVALID_SLUG",
		"admin":                                "SLUG_RESERVED",
		"api":                                  "SLUG_RESERVED",
	} {
		resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/slug", artv1.SetSlugRequest{Slug: slug}, nil)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, slug)
		assert.Contains(t, string(raw), code, slug)
	}

	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/slug", artv1.SetSlugRequest{Slug: "Board-Pack"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Equal(t, "same-origin", resp.Header.Get("Cross-Origin-Resource-Policy"))
	assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
	var summary artv1.ArtefactSummary
	require.NoError(t, json.Unmarshal(raw, &summary))
	assert.Equal(t, "board-pack", summary.Slug)
	resp, raw = doJSON(t, alice, http.MethodGet, artURL, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, string(raw), `"slug":"board-pack"`)

	otherID := createSlugArtefact(t, env, alice, "Other")
	otherURL := env.backendURL + "/api/v1/artefacts/" + otherID
	resp, raw = doJSON(t, alice, http.MethodPut, otherURL+"/slug", artv1.SetSlugRequest{Slug: "board-pack"}, nil)
	assert.Equal(t, http.StatusConflict, resp.StatusCode)
	assert.Contains(t, string(raw), "SLUG_TAKEN")

	// Private artefact: readers resolve it, everybody else gets the same 404 as a free slug.
	for name, c := range map[string]*http.Client{"owner": alice, "editor": carol} {
		resp, body := resolveSlug(t, env, c, "board-pack", nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, name)
		assert.JSONEq(t, `{"id":"`+artID+`"}`, body, name)
		assert.Equal(t, "same-origin", resp.Header.Get("Cross-Origin-Resource-Policy"))
		assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
		assert.Contains(t, resp.Header.Get("X-Robots-Tag"), "noindex")
	}
	resp, body := resolveSlug(t, env, alice, "BOARD-PACK", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, "resolution ignores case")
	assert.JSONEq(t, `{"id":"`+artID+`"}`, body)

	resp, takenBody := resolveSlug(t, env, bob, "board-pack", nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp, freeBody := resolveSlug(t, env, bob, "never-used-slug", nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Equal(t, freeBody, takenBody, "no oracle between taken-but-private and free")
	resp, anonTaken := resolveSlug(t, env, anon, "board-pack", anonHeaders("203.0.113.10"))
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("X-Robots-Tag"), "noindex")
	assert.Equal(t, "same-origin", resp.Header.Get("Cross-Origin-Resource-Policy"))
	resp, anonFree := resolveSlug(t, env, anon, "never-used-slug", anonHeaders("203.0.113.10"))
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Equal(t, anonFree, anonTaken)
	resp, _ = resolveSlug(t, env, anon, "admin", anonHeaders("203.0.113.10"))
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "reserved names are just unknown")
	resp, _ = resolveSlug(t, env, anon, artID, anonHeaders("203.0.113.10"))
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "an id is never a slug")

	// The anonymous path keeps the RequireUser origin rules.
	for _, h := range []map[string]string{
		{"Origin": "null"},
		{"Origin": "http://" + artID + ".usercontent.localhost:8080"},
		{"Origin": "http://usercontent.localhost:8080"},
		{"Origin": "http://evil.example.org"},
		{"Sec-Fetch-Site": "cross-site"},
	} {
		resp, _ = resolveSlug(t, env, anon, "board-pack", h)
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, fmt.Sprint(h))
		resp, _ = resolveSlug(t, env, alice, "board-pack", h)
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, "with a session too: %v", h)
	}
	resp, _ = resolveSlug(t, env, anon, "board-pack", map[string]string{"Authorization": "Bearer forged"})
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, "a forged bearer is never treated as anonymous")
	resp, _ = resolveSlug(t, env, alice, "board-pack", map[string]string{"Origin": "http://app.localhost", "Sec-Fetch-Site": "same-origin"})
	assert.Equal(t, http.StatusOK, resp.StatusCode, "the SPA itself resolves slugs")

	// Organisation access: any signed-in user resolves, anonymous visitors still do not.
	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/public-access", artv1.SetPublicAccessRequest{PublicAccess: "none", OrgAccess: "read"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, _ = resolveSlug(t, env, bob, "board-pack", nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	resp, _ = resolveSlug(t, env, anon, "board-pack", anonHeaders("203.0.113.10"))
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	// Active public link: anonymous visitors resolve it, until it expires.
	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/public-access", artv1.SetPublicAccessRequest{PublicAccess: "read", OrgAccess: "none"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, body = resolveSlug(t, env, anon, "board-pack", anonHeaders("203.0.113.10"))
	require.Equal(t, http.StatusOK, resp.StatusCode, body)
	assert.JSONEq(t, `{"id":"`+artID+`"}`, body)
	assert.Empty(t, resp.Cookies(), "the resolver never sets cookies")
	_, err := env.adminPool.Exec(ctx, `UPDATE artefacts_artefacts SET public_access_expires_at = now() - interval '1 minute' WHERE id = $1`, artID)
	require.NoError(t, err)
	resp, _ = resolveSlug(t, env, anon, "board-pack", anonHeaders("203.0.113.10"))
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "expired public access is none")
	resp, _ = resolveSlug(t, env, bob, "board-pack", nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	// Anonymous resolution is rate limited per client.
	limited := false
	for i := 0; i < 70; i++ {
		resp, _ = resolveSlug(t, env, anon, "never-used-slug", anonHeaders("198.51.100.99"))
		if resp.StatusCode == http.StatusTooManyRequests {
			limited = true
			assert.NotEmpty(t, resp.Header.Get("Retry-After"))
			break
		}
		require.Equal(t, http.StatusNotFound, resp.StatusCode)
	}
	assert.True(t, limited, "anonymous slug resolution must be rate limited")
	resp, _ = resolveSlug(t, env, anon, "never-used-slug", anonHeaders("198.51.100.100"))
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "other clients keep their budget")

	// Trash frees the slug; restoring does not take it back.
	resp, _ = doJSON(t, alice, http.MethodDelete, artURL, nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	resp, _ = resolveSlug(t, env, alice, "board-pack", nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp, raw = doJSON(t, alice, http.MethodPut, otherURL+"/slug", artv1.SetSlugRequest{Slug: "board-pack"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/trash/"+artID+"/restore", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.NotContains(t, string(raw), `"slug"`)
	resp, body = resolveSlug(t, env, alice, "board-pack", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.JSONEq(t, `{"id":"`+otherID+`"}`, body)

	// Removal, and the owner-only event log.
	resp, raw = doJSON(t, alice, http.MethodDelete, otherURL+"/slug", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.NotContains(t, string(raw), `"slug"`)
	resp, _ = resolveSlug(t, env, alice, "board-pack", nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp, page := listEvents(t, env, alice, otherID, "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, []string{"slug.remove", "slug.set"}, eventActions(page)[:2])
	assert.Equal(t, "board-pack", page.Items[0].Details["slug"])
	resp, page = listEvents(t, env, alice, artID, "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, eventActions(page), "slug.set")
}
