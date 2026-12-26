package e2eapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/pgadapter"
	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type anonExchange struct {
	Code       string `json:"code"`
	AssetToken string `json:"asset_token"`
	TabToken   string `json:"tab_token"`
	Role       string `json:"role"`
	Anonymous  bool   `json:"anonymous"`
}

func frontendExchange(t *testing.T, env *testEnv, artID string, body map[string]string, origin string) (int, anonExchange, string) {
	t.Helper()
	headers := map[string]string{"Host": "app.localhost", "X-Forwarded-For": "203.0.113.50"}
	if origin != "" {
		headers["Origin"] = origin
	}
	resp, raw := doJSON(t, &http.Client{}, http.MethodPost, env.frontendURL+"/_r/"+artID+"/_auth/exchange", body, headers)
	var res anonExchange
	_ = json.Unmarshal(raw, &res)
	if _, withPassword := body["password"]; !withPassword || resp.StatusCode != http.StatusOK {
		assert.Empty(t, resp.Cookies(), "only a correct password ever sets a cookie")
	}
	return resp.StatusCode, res, string(raw)
}

var unlockClients atomic.Int32

func unlockExchange(t *testing.T, env *testEnv, artID string, body map[string]string, headers map[string]string) (*httpRes, anonExchange) {
	t.Helper()
	ip := fmt.Sprintf("198.18.%d.%d", 10+unlockClients.Load()/200, 1+unlockClients.Add(1)%200)
	all := map[string]string{"Host": "app.localhost", "Origin": "http://app.localhost", "X-Forwarded-For": ip}
	for k, v := range headers {
		all[k] = v
	}
	resp, raw := doJSON(t, &http.Client{}, http.MethodPost, env.frontendURL+"/_r/"+artID+"/_auth/exchange", body, all)
	var res anonExchange
	_ = json.Unmarshal(raw, &res)
	return resp, res
}

func unlockCookieOf(t *testing.T, resp *httpRes) *http.Cookie {
	t.Helper()
	for _, c := range resp.Cookies() {
		if c.Name == "__Secure-capsilo_unlock" && c.MaxAge > 0 {
			return c
		}
	}
	t.Fatalf("no unlock cookie: %v", resp.Header.Values("Set-Cookie"))
	return nil
}

func withUnlockCookie(value string) map[string]string {
	return map[string]string{"Cookie": "__Secure-capsilo_unlock=" + value}
}

func assertUnlockCleared(t *testing.T, resp *httpRes, artID string) {
	t.Helper()
	assert.Equal(t, []string{"__Secure-capsilo_unlock=; Path=/_r/" + artID + "/_auth/exchange; Max-Age=0; HttpOnly; Secure; SameSite=Strict"},
		resp.Header.Values("Set-Cookie"))
}

// A correct public link password sets the unlock cookie that re-opens the anonymous
// session after a reload, bound to the artefact, the current password and the link.
func TestPublicLinkUnlockCookieE2E(t *testing.T) {
	env := startEnv(t)
	ctx := context.Background()
	alice := devLogin(t, env, "alice@corp.io")
	const password = "Remember-This-Browser-42"

	create := func(title string) string {
		resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
			Title: title, Files: []artv1.FileInput{{Path: "index.html", Content: "<p>" + title + "</p>"}},
		}, nil)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
		var created artv1.ArtefactDetail
		require.NoError(t, json.Unmarshal(raw, &created))
		id := created.Artefact.ID
		resp, raw = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+id+"/public-access",
			artv1.SetPublicAccessRequest{PublicAccess: "read", OrgAccess: "none"}, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		resp, raw = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+id+"/public-password",
			artv1.SetPublicPasswordRequest{Password: password}, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		return id
	}
	artA, artB := create("UNLOCK-A"), create("UNLOCK-B")
	urlA := env.backendURL + "/api/v1/artefacts/" + artA

	resp, _ := unlockExchange(t, env, artA, map[string]string{"password": "not the password"}, nil)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	assert.Empty(t, resp.Header.Values("Set-Cookie"))

	resp, ex := unlockExchange(t, env, artA, map[string]string{"password": password}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	set := resp.Header.Values("Set-Cookie")
	require.Len(t, set, 1)
	cookie := unlockCookieOf(t, resp)
	assert.Equal(t, "__Secure-capsilo_unlock="+cookie.Value+"; Path=/_r/"+artA+"/_auth/exchange; Max-Age=604800; HttpOnly; Secure; SameSite=Strict", set[0])
	assert.NotContains(t, set[0], password)
	var stored string
	require.NoError(t, env.adminPool.QueryRow(ctx, `SELECT public_password_hash FROM artefacts_artefacts WHERE id = $1`, artA).Scan(&stored))
	assert.NotContains(t, cookie.Value, stored)
	assert.NotEqual(t, ex.TabToken, cookie.Value)

	// A reload: no password, only the cookie.
	resp, ex = unlockExchange(t, env, artA, map[string]string{}, withUnlockCookie(cookie.Value))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Empty(t, resp.Header.Values("Set-Cookie"), "only the password sets the cookie")
	assert.True(t, ex.Anonymous)
	code, page := artefactHostGet(t, env, artA, ex.AssetToken)
	require.Equal(t, http.StatusOK, code)
	assert.Contains(t, page, "UNLOCK-A")
	assert.NotContains(t, page, cookie.Value, "the unlock token never reaches the artefact frame")

	// The other routes and hosts never set cookies.
	meResp, _ := doJSON(t, &http.Client{}, http.MethodGet, env.frontendURL+"/_r/"+artA+"/_auth/me", nil,
		map[string]string{"Host": "app.localhost", "Authorization": "Bearer " + ex.TabToken, "Cookie": "__Secure-capsilo_unlock=" + cookie.Value})
	require.Equal(t, http.StatusOK, meResp.StatusCode)
	assert.Empty(t, meResp.Header.Values("Set-Cookie"))

	// Bound to its artefact, refused tampered, sandbox origins refused before the cookie is read.
	resp, ex = unlockExchange(t, env, artB, map[string]string{}, withUnlockCookie(cookie.Value))
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	assert.Equal(t, "UNAUTHORIZED", ex.Code)
	assertUnlockCleared(t, resp, artB)
	tampered := []byte(cookie.Value)
	tampered[10] ^= 1
	resp, _ = unlockExchange(t, env, artA, map[string]string{}, withUnlockCookie(string(tampered)))
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	assertUnlockCleared(t, resp, artA)
	for _, origin := range []string{"null", "http://" + artA + ".usercontent.localhost:8080", "https://evil.example"} {
		resp, _ = unlockExchange(t, env, artA, map[string]string{}, map[string]string{"Origin": origin, "Cookie": "__Secure-capsilo_unlock=" + cookie.Value})
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, origin)
		assert.Empty(t, resp.Header.Values("Set-Cookie"), origin)
	}

	// Never past the link's own expiry.
	exp := time.Now().Add(2 * time.Hour).UTC()
	resp2, raw := doJSON(t, alice, http.MethodPut, urlA+"/public-access",
		artv1.SetPublicAccessRequest{PublicAccess: "read", OrgAccess: "none", PublicAccessExpiresAt: &exp}, nil)
	require.Equal(t, http.StatusOK, resp2.StatusCode, string(raw))
	resp, _ = unlockExchange(t, env, artA, map[string]string{"password": password}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	capped := unlockCookieOf(t, resp)
	assert.LessOrEqual(t, capped.MaxAge, 7200)
	assert.Greater(t, capped.MaxAge, 7000)
	_, err := env.adminPool.Exec(ctx, `UPDATE artefacts_artefacts SET public_access_expires_at = now() - interval '1 minute' WHERE id = $1`, artA)
	require.NoError(t, err)
	resp, _ = unlockExchange(t, env, artA, map[string]string{}, withUnlockCookie(capped.Value))
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, "an expired link ends the cookie")
	assertUnlockCleared(t, resp, artA)

	// A new password, a removed password or a closed link end it too.
	resp2, raw = doJSON(t, alice, http.MethodPut, urlA+"/public-access", artv1.SetPublicAccessRequest{PublicAccess: "read", OrgAccess: "none"}, nil)
	require.Equal(t, http.StatusOK, resp2.StatusCode, string(raw))
	resp, _ = unlockExchange(t, env, artA, map[string]string{}, withUnlockCookie(cookie.Value))
	require.Equal(t, http.StatusOK, resp.StatusCode, "the link is open again")
	resp2, _ = doJSON(t, alice, http.MethodPut, urlA+"/public-password", artv1.SetPublicPasswordRequest{Password: "Another-Password-77"}, nil)
	require.Equal(t, http.StatusOK, resp2.StatusCode)
	resp, _ = unlockExchange(t, env, artA, map[string]string{}, withUnlockCookie(cookie.Value))
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, "the old password's cookie is refused")
	assertUnlockCleared(t, resp, artA)

	resp, _ = unlockExchange(t, env, artA, map[string]string{"password": "Another-Password-77"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	fresh := unlockCookieOf(t, resp)
	resp2, _ = doJSON(t, alice, http.MethodPut, urlA+"/public-access", artv1.SetPublicAccessRequest{PublicAccess: "none", OrgAccess: "none"}, nil)
	require.Equal(t, http.StatusOK, resp2.StatusCode)
	resp, _ = unlockExchange(t, env, artA, map[string]string{}, withUnlockCookie(fresh.Value))
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, "a closed link ends the cookie")
	assertUnlockCleared(t, resp, artA)

	resp2, _ = doJSON(t, alice, http.MethodPut, urlA+"/public-access", artv1.SetPublicAccessRequest{PublicAccess: "read", OrgAccess: "none"}, nil)
	require.Equal(t, http.StatusOK, resp2.StatusCode)
	resp2, _ = doJSON(t, alice, http.MethodDelete, urlA+"/public-password", nil, nil)
	require.Equal(t, http.StatusOK, resp2.StatusCode)
	resp, _ = unlockExchange(t, env, artA, map[string]string{}, withUnlockCookie(fresh.Value))
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, "a removed password ends the cookie")
	assertUnlockCleared(t, resp, artA)
	resp, ex = unlockExchange(t, env, artA, map[string]string{}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, "the open link needs no cookie")
	assert.Equal(t, "public", ex.AssetToken)
}

func artefactHostGet(t *testing.T, env *testEnv, artID, token string) (int, string) {
	t.Helper()
	resp, raw := doJSON(t, &http.Client{}, http.MethodGet, env.frontendURL+"/t/"+token+"/", nil, map[string]string{
		"Host": artID + ".usercontent.localhost:8080", "Sec-Fetch-Dest": "iframe",
	})
	return resp.StatusCode, string(raw)
}

func viewStats(t *testing.T, env *testEnv, c *http.Client, artID, query string) (*httpRes, artv1.ViewStats) {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+artID+"/views"+query, nil, nil)
	var st artv1.ViewStats
	if resp.StatusCode == http.StatusOK {
		require.NoError(t, json.Unmarshal(raw, &st))
	}
	return resp, st
}

func TestPublicLinkPasswordE2E(t *testing.T) {
	env := startEnv(t)
	ctx := context.Background()
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")
	carol := devLogin(t, env, "carol@corp.io")
	const password = "Correct-Horse-Battery-42"

	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Board pack", DBEnabled: true, Files: []artv1.FileInput{{Path: "index.html", Content: "<p>BOARD-SECRET</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &created))
	artID := created.Artefact.ID
	artURL := env.backendURL + "/api/v1/artefacts/" + artID
	appOrigin := "http://app.localhost"

	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/shares", artv1.SetShareRequest{PrincipalType: "user", Principal: "carol@corp.io", Role: "editor"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/public-access", artv1.SetPublicAccessRequest{PublicAccess: "read", OrgAccess: "none"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

	// Open link: any signed-in user reads it, anonymous visitors too (and each exchange is a view).
	resp, _ = doJSON(t, bob, http.MethodGet, artURL, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	code, ex, body := frontendExchange(t, env, artID, map[string]string{}, appOrigin)
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, "public", ex.AssetToken)
	assert.Empty(t, ex.TabToken)

	// Only the owner sets the password, within bounds.
	resp, _ = doJSON(t, bob, http.MethodPut, artURL+"/public-password", artv1.SetPublicPasswordRequest{Password: password}, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "a reader through the open link gets 403")
	resp, _ = doJSON(t, carol, http.MethodPut, artURL+"/public-password", artv1.SetPublicPasswordRequest{Password: password}, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "an editor gets 403")
	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/public-password", artv1.SetPublicPasswordRequest{Password: "short"}, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Contains(t, string(raw), "INVALID_PUBLIC_PASSWORD")
	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/public-password", artv1.SetPublicPasswordRequest{Password: password},
		map[string]string{"Origin": "null"})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "sandboxed origins are refused: %s", raw)
	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/public-password", artv1.SetPublicPasswordRequest{Password: password},
		map[string]string{"Origin": "http://" + artID + ".usercontent.localhost:8080"})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "artefact origins are refused: %s", raw)

	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/public-password", artv1.SetPublicPasswordRequest{Password: password}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Equal(t, "same-origin", resp.Header.Get("Cross-Origin-Resource-Policy"))
	var summary artv1.ArtefactSummary
	require.NoError(t, json.Unmarshal(raw, &summary))
	assert.True(t, summary.PublicPassword)
	assert.NotContains(t, string(raw), password)
	assert.NotContains(t, string(raw), "argon2")

	var stored string
	require.NoError(t, env.adminPool.QueryRow(ctx, `SELECT public_password_hash FROM artefacts_artefacts WHERE id = $1`, artID).Scan(&stored))
	assert.True(t, strings.HasPrefix(stored, "$argon2id$v=19$"), stored)
	assert.NotContains(t, stored, password)
	resp, raw = doJSON(t, alice, http.MethodGet, artURL, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.NotContains(t, string(raw), "argon2", "no API returns the hash")
	assert.Contains(t, string(raw), `"public_password":true`)

	// A signed-in stranger now needs the password like everybody else.
	resp, _ = doJSON(t, bob, http.MethodGet, artURL, nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp, _ = doJSON(t, bob, http.MethodPost, artURL+"/render-ticket", nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp, _ = doJSON(t, bob, http.MethodGet, artURL+"/db/stats", nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp, _ = doJSON(t, bob, http.MethodDelete, artURL+"/public-password", nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "a stranger gets 404")
	resp, _ = viewStats(t, env, bob, artID, "")
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	// Anonymous: the tabless paths are closed, the exchange asks for the password.
	code, _ = artefactHostGet(t, env, artID, "public")
	assert.Equal(t, http.StatusUnauthorized, code)
	resp, _ = doJSON(t, &http.Client{}, http.MethodGet, env.frontendURL+"/_r/"+artID+"/_db/stats", nil, map[string]string{"Host": "app.localhost"})
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	code, ex, _ = frontendExchange(t, env, artID, map[string]string{}, appOrigin)
	assert.Equal(t, http.StatusUnauthorized, code)
	assert.Equal(t, "PASSWORD_REQUIRED", ex.Code)
	code, ex, body = frontendExchange(t, env, artID, map[string]string{"password": "not the password"}, appOrigin)
	assert.Equal(t, http.StatusUnauthorized, code)
	assert.Equal(t, "PASSWORD_INVALID", ex.Code)
	assert.NotContains(t, body, "not the password")
	for _, origin := range []string{"", "null", "http://" + artID + ".usercontent.localhost:8080", "https://evil.example"} {
		code, _, _ = frontendExchange(t, env, artID, map[string]string{"password": password}, origin)
		assert.Equal(t, http.StatusForbidden, code, "origin %q", origin)
	}

	code, ex, body = frontendExchange(t, env, artID, map[string]string{"password": password}, appOrigin)
	require.Equal(t, http.StatusOK, code, body)
	assert.True(t, ex.Anonymous)
	assert.Equal(t, "read", ex.Role)
	require.NotEmpty(t, ex.TabToken)
	require.NotEqual(t, "public", ex.AssetToken)
	assert.NotContains(t, body, password)
	code, page := artefactHostGet(t, env, artID, ex.AssetToken)
	require.Equal(t, http.StatusOK, code)
	assert.Contains(t, page, "BOARD-SECRET")
	assert.NotContains(t, page, ex.TabToken, "the tab token never reaches the artefact frame")
	assert.NotContains(t, page, password)
	resp, raw = doJSON(t, &http.Client{}, http.MethodGet, env.frontendURL+"/_r/"+artID+"/_auth/me", nil,
		map[string]string{"Host": "app.localhost", "Authorization": "Bearer " + ex.TabToken})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), `"authenticated":false`)
	resp, _ = doJSON(t, &http.Client{}, http.MethodGet, env.frontendURL+"/_r/"+artID+"/_db/stats", nil,
		map[string]string{"Host": "app.localhost", "Authorization": "Bearer " + ex.TabToken})
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	resp, _ = doJSON(t, &http.Client{}, http.MethodPut, env.frontendURL+"/_r/"+artID+"/_db/collections/c/documents/d", map[string]any{"data": map[string]any{"x": 1}},
		map[string]string{"Host": "app.localhost", "Origin": appOrigin, "Authorization": "Bearer " + ex.TabToken})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "a read link never writes")

	// The anonymous session is bound to this artefact only.
	resp, raw = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Private", Files: []artv1.FileInput{{Path: "index.html", Content: "<p>PRIVATE</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var private artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &private))
	resp, _ = doJSON(t, &http.Client{}, http.MethodGet, env.frontendURL+"/_r/"+private.Artefact.ID+"/_auth/me", nil,
		map[string]string{"Host": "app.localhost", "Authorization": "Bearer " + ex.TabToken})
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	code, _ = artefactHostGet(t, env, private.Artefact.ID, ex.AssetToken)
	assert.Equal(t, http.StatusUnauthorized, code)

	// No existence oracle: private and unknown artefacts answer the same generic 401.
	for _, id := range []string{private.Artefact.ID, uuid.NewString()} {
		for _, b := range []map[string]string{{}, {"password": password}} {
			code, res, _ := frontendExchange(t, env, id, b, appOrigin)
			assert.Equal(t, http.StatusUnauthorized, code)
			assert.Equal(t, "UNAUTHORIZED", res.Code)
		}
	}

	// Owners and share holders never need the password.
	resp, raw = doJSON(t, carol, http.MethodPost, artURL+"/render-ticket", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var tk artv1.RenderTicketResponse
	require.NoError(t, json.Unmarshal(raw, &tk))
	code, ex2, body := frontendExchange(t, env, artID, map[string]string{"ticket": tk.Ticket}, appOrigin)
	require.Equal(t, http.StatusOK, code, body)
	assert.False(t, ex2.Anonymous)
	assert.Equal(t, "editor", ex2.Role)

	// A new password ends the anonymous sessions of the old one.
	resp, _ = doJSON(t, alice, http.MethodPut, artURL+"/public-password", artv1.SetPublicPasswordRequest{Password: "Another-Password-77"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp, _ = doJSON(t, &http.Client{}, http.MethodGet, env.frontendURL+"/_r/"+artID+"/_auth/me", nil,
		map[string]string{"Host": "app.localhost", "Authorization": "Bearer " + ex.TabToken})
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	code, _ = artefactHostGet(t, env, artID, ex.AssetToken)
	assert.Equal(t, http.StatusUnauthorized, code)

	// Removing the password reopens the link.
	resp, raw = doJSON(t, alice, http.MethodDelete, artURL+"/public-password", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), `"public_password":false`)
	code, _ = artefactHostGet(t, env, artID, "public")
	assert.Equal(t, http.StatusOK, code)
	resp, _ = doJSON(t, bob, http.MethodGet, artURL, nil, nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	// The event log records the changes, never the password.
	resp, evPage := listEvents(t, env, alice, artID, "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	actions := eventActions(evPage)
	assert.Contains(t, actions, "public_password.set")
	assert.Contains(t, actions, "public_password.remove")
	evRaw, _ := json.Marshal(evPage)
	assert.NotContains(t, string(evRaw), password)
	assert.NotContains(t, string(evRaw), "argon2")
}

func TestViewCountsE2E(t *testing.T) {
	env := startEnv(t)
	ctx := context.Background()
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")
	carol := devLogin(t, env, "carol@corp.io")
	appOrigin := "http://app.localhost"

	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: `<img src=x onerror=alert(1)>`, Files: []artv1.FileInput{{Path: "index.html", Content: "<p>views</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &created))
	artID := created.Artefact.ID
	artURL := env.backendURL + "/api/v1/artefacts/" + artID
	resp, _ = doJSON(t, alice, http.MethodPut, artURL+"/shares", artv1.SetShareRequest{PrincipalType: "user", Principal: "carol@corp.io", Role: "editor"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp, _ = doJSON(t, alice, http.MethodPut, artURL+"/public-access", artv1.SetPublicAccessRequest{PublicAccess: "read", OrgAccess: "none"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp, st := viewStats(t, env, alice, artID, "")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("X-Robots-Tag"), "noindex")
	assert.Equal(t, "same-origin", resp.Header.Get("Cross-Origin-Resource-Policy"))
	assert.Len(t, st.Days, 30)
	assert.Zero(t, st.Total)

	// Each successful exchange is one view: anonymous ones, ticket ones; failures are not.
	for range 3 {
		code, _, body := frontendExchange(t, env, artID, map[string]string{}, appOrigin)
		require.Equal(t, http.StatusOK, code, body)
	}
	resp, raw = doJSON(t, alice, http.MethodPost, artURL+"/render-ticket", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var tk artv1.RenderTicketResponse
	require.NoError(t, json.Unmarshal(raw, &tk))
	code, _, body := frontendExchange(t, env, artID, map[string]string{"ticket": tk.Ticket}, appOrigin)
	require.Equal(t, http.StatusOK, code, body)
	code, _, _ = frontendExchange(t, env, artID, map[string]string{"ticket": tk.Ticket}, appOrigin)
	require.Equal(t, http.StatusUnauthorized, code, "a replayed ticket is no view")
	code, _, _ = frontendExchange(t, env, artID, map[string]string{}, "null")
	require.Equal(t, http.StatusForbidden, code)

	resp, st = viewStats(t, env, alice, artID, "?days=7")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Len(t, st.Days, 7)
	assert.Equal(t, int64(4), st.Total, "the restricted renderer role could upsert the counters")
	assert.Equal(t, int64(4), st.Days[6].Views)

	// Owner only, anti-IDOR, bounded window.
	resp, _ = viewStats(t, env, carol, artID, "")
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp, _ = viewStats(t, env, bob, uuid.NewString(), "")
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp, _ = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Other", Files: []artv1.FileInput{{Path: "index.html", Content: "<p>o</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	for _, q := range []string{"?days=0", "?days=366", "?days=abc"} {
		resp, _ = viewStats(t, env, alice, artID, q)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, q)
	}
	resp, _ = doJSON(t, &http.Client{}, http.MethodGet, artURL+"/views", nil, nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	resp, _ = doJSON(t, alice, http.MethodGet, artURL+"/views", nil, map[string]string{"Origin": "http://" + artID + ".usercontent.localhost:8080"})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// The renderer role upserts the counters (PostgreSQL needs SELECT on the conflict
	// and updated columns for that) but can never delete or truncate them.
	views := pgadapter.NewViewRepository(env.frontendPool)
	aid, err := domain.ParseArtefactID(artID)
	require.NoError(t, err)
	today, err := time.Parse(time.DateOnly, st.Days[6].Day)
	require.NoError(t, err)
	require.NoError(t, views.Increment(ctx, aid, today))
	for _, q := range []string{`DELETE FROM artefacts_view_counts`, `TRUNCATE artefacts_view_counts`} {
		_, err = env.frontendPool.Exec(ctx, q)
		require.Error(t, err, q)
		assert.Contains(t, err.Error(), "permission denied", q)
	}
	_, err = env.frontendPool.Exec(ctx, `UPDATE artefacts_artefacts SET public_password_hash = NULL`)
	require.Error(t, err, "the renderer role never changes a password")
}

func TestPublicLinkChangesEndSignedInPublicSessionsE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	mallory := devLogin(t, env, "mallory@corp.io")
	carol := devLogin(t, env, "carol@corp.io")
	appOrigin := "http://app.localhost"

	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Open board", DBEnabled: true, Files: []artv1.FileInput{{Path: "index.html", Content: "<p>OPEN-BOARD</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &created))
	artID := created.Artefact.ID
	artURL := env.backendURL + "/api/v1/artefacts/" + artID
	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/shares", artv1.SetShareRequest{PrincipalType: "user", Principal: "carol@corp.io", Role: "read"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/public-access", artv1.SetPublicAccessRequest{
		PublicAccess: "contribute", OrgAccess: "none", ConfirmAnonymousWrite: true,
	}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

	open := func(c *http.Client) anonExchange {
		t.Helper()
		resp, raw := doJSON(t, c, http.MethodPost, artURL+"/render-ticket", nil, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var tk artv1.RenderTicketResponse
		require.NoError(t, json.Unmarshal(raw, &tk))
		code, ex, body := frontendExchange(t, env, artID, map[string]string{"ticket": tk.Ticket}, appOrigin)
		require.Equal(t, http.StatusOK, code, body)
		require.False(t, ex.Anonymous)
		return ex
	}
	me := func(ex anonExchange) (int, string) {
		resp, raw := doJSON(t, &http.Client{}, http.MethodGet, env.frontendURL+"/_r/"+artID+"/_auth/me", nil,
			map[string]string{"Host": "app.localhost", "Authorization": "Bearer " + ex.TabToken})
		return resp.StatusCode, string(raw)
	}
	write := func(ex anonExchange, doc string) int {
		resp, _ := doJSON(t, &http.Client{}, http.MethodPut, env.frontendURL+"/_r/"+artID+"/_db/collections/c/documents/"+doc, map[string]any{"data": map[string]any{"x": 1}},
			map[string]string{"Host": "app.localhost", "Origin": appOrigin, "Authorization": "Bearer " + ex.TabToken})
		return resp.StatusCode
	}

	mal := open(mallory)
	assert.Equal(t, "contribute", mal.Role, "the open link gives a signed-in stranger the public role")
	car := open(carol)
	assert.Equal(t, "contribute", car.Role)
	code, body := me(mal)
	require.Equal(t, http.StatusOK, code, body)
	assert.Contains(t, body, `"authenticated":true`)
	require.Equal(t, http.StatusOK, write(mal, "before"))
	code, _ = artefactHostGet(t, env, artID, mal.AssetToken)
	require.Equal(t, http.StatusOK, code)

	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/public-password", artv1.SetPublicPasswordRequest{Password: "Correct-Horse-Battery-42"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

	code, body = me(mal)
	assert.Equal(t, http.StatusUnauthorized, code, "a password on the link ends the public session of a signed-in stranger: %s", body)
	assert.Equal(t, http.StatusUnauthorized, write(mal, "after"), "no more writes through the closed link")
	code, _ = artefactHostGet(t, env, artID, mal.AssetToken)
	assert.Equal(t, http.StatusUnauthorized, code, "no more files through the closed link")
	resp, _ = doJSON(t, &http.Client{}, http.MethodGet, env.frontendURL+"/_r/"+artID+"/_db/stats", nil,
		map[string]string{"Host": "app.localhost", "Authorization": "Bearer " + mal.TabToken})
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	code, body = me(car)
	assert.Equal(t, http.StatusOK, code, "a share holder keeps the session: %s", body)
	assert.Contains(t, body, `"role":"read"`, "but only with the role of the share")

	resp, raw = doJSON(t, alice, http.MethodDelete, artURL+"/public-password", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	mal = open(mallory)
	require.Equal(t, http.StatusOK, write(mal, "reopened"))
	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/public-access", artv1.SetPublicAccessRequest{PublicAccess: "read", OrgAccess: "none"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Equal(t, http.StatusForbidden, write(mal, "downgraded"), "a lowered public level applies at once")
	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/public-access", artv1.SetPublicAccessRequest{PublicAccess: "none", OrgAccess: "none"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	code, _ = me(mal)
	assert.Equal(t, http.StatusUnauthorized, code, "closing the link ends the session")
}
