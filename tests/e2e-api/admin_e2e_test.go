package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

	adminv1 "github.com/JLugagne/capsilo/pkg/admin/http/v1"
	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	idv1 "github.com/JLugagne/capsilo/pkg/identity/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func devLoginGroups(t *testing.T, env *testEnv, email string, groups ...string) *http.Client {
	t.Helper()
	c := newClient(t)
	resp, raw := doJSON(t, c, http.MethodPost, env.backendURL+"/auth/dev/login", idv1.DevLoginRequest{Email: email, DisplayName: email, Groups: groups}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	return c
}

func TestAdminGuardE2E(t *testing.T) {
	env := startEnv(t)
	root := devLoginGroups(t, env, "root@corp.io", "eng", "oa-admins")
	bob := devLoginGroups(t, env, "bob@corp.io", "eng")
	auditURL := env.backendURL + "/api/v1/admin/audit"

	var me idv1.User
	resp, raw := doJSON(t, root, http.MethodGet, env.backendURL+"/api/v1/me", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	require.NoError(t, json.Unmarshal(raw, &me))
	assert.True(t, me.IsAdmin)
	resp, raw = doJSON(t, bob, http.MethodGet, env.backendURL+"/api/v1/me", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.NotContains(t, string(raw), "is_admin")

	resp, raw = doJSON(t, root, http.MethodGet, auditURL, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.JSONEq(t, `{"items":[]}`, string(raw))
	assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
	assert.Equal(t, "same-origin", resp.Header.Get("Cross-Origin-Resource-Policy"))

	resp, raw = doJSON(t, bob, http.MethodGet, auditURL, nil, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	assert.Contains(t, string(raw), "ADMIN_REQUIRED")

	pat := mintPAT(t, env, root)
	resp, raw = doJSON(t, newClient(t), http.MethodGet, auditURL, nil, map[string]string{"Authorization": "Bearer " + pat})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "an admin's PAT never carries admin power")
	assert.Contains(t, string(raw), "ADMIN_SESSION_REQUIRED")
	resp, raw = doJSON(t, newClient(t), http.MethodGet, env.backendURL+"/api/v1/me", nil, map[string]string{"Authorization": "Bearer " + pat})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.NotContains(t, string(raw), "is_admin")

	resp, _ = doJSON(t, root, http.MethodGet, auditURL, nil, map[string]string{"Origin": "null"})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp, _ = doJSON(t, root, http.MethodGet, auditURL, nil, map[string]string{"Sec-Fetch-Site": "cross-site"})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp, _ = doJSON(t, newClient(t), http.MethodGet, auditURL, nil, nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	bob = devLoginGroups(t, env, "bob@corp.io", "eng", "oa-admins")
	resp, _ = doJSON(t, bob, http.MethodGet, auditURL, nil, nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode, "group membership is re-evaluated at each login")
	root = devLoginGroups(t, env, "root@corp.io", "eng")
	resp, _ = doJSON(t, root, http.MethodGet, auditURL, nil, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "removing the group at the IdP revokes admin at the next login")
}

func TestAdminStatsAndConfigE2E(t *testing.T) {
	env := startEnv(t)
	root := devLoginGroups(t, env, "root@corp.io", "oa-admins")
	alice := devLogin(t, env, "alice@corp.io")
	api := env.backendURL + "/api/v1"

	create := func(title string, db bool) string {
		resp, raw := doJSON(t, alice, http.MethodPost, api+"/artefacts", artv1.CreateArtefactRequest{
			Title: title, DBEnabled: db, Files: []artv1.FileInput{{Path: "index.html", Content: "<p>" + title + "</p>"}},
		}, nil)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
		var art artv1.ArtefactDetail
		require.NoError(t, json.Unmarshal(raw, &art))
		return art.Artefact.ID
	}
	secretTitle := "Confidential merger plan"
	dbID := create(secretTitle, true)
	pubID := create("Public page", false)
	gone := create("Old draft", false)

	resp, raw := doJSON(t, alice, http.MethodPut, api+"/artefacts/"+dbID+"/db/collections/notes/documents/n1", map[string]any{"data": map[string]any{"text": "hello"}}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, alice, http.MethodPut, api+"/artefacts/"+pubID+"/public-access", artv1.SetPublicAccessRequest{PublicAccess: "read", OrgAccess: "none"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, _ = doJSON(t, alice, http.MethodDelete, api+"/artefacts/"+gone, nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	resp, raw = doJSON(t, root, http.MethodGet, api+"/admin/stats", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	for _, leak := range []string{dbID, pubID, gone, secretTitle, "Public page", "alice@corp.io", "hello"} {
		assert.NotContains(t, string(raw), leak, "stats carry aggregates only")
	}
	var st adminv1.Stats
	require.NoError(t, json.Unmarshal(raw, &st))
	assert.Equal(t, int64(2), st.Users.Total)
	assert.Equal(t, int64(2), st.Users.Active30d)
	assert.Equal(t, int64(2), st.Artefacts.Total)
	assert.Equal(t, int64(1), st.Artefacts.Trashed)
	assert.Equal(t, map[string]int64{"code": 2}, st.Artefacts.ByKind)
	assert.Equal(t, int64(1), st.Artefacts.DBEnabled)
	assert.Equal(t, int64(3), st.Artefacts.Versions)
	assert.Positive(t, st.Artefacts.StoredBytes)
	assert.Equal(t, int64(1), st.Exposure.PublicRead)
	assert.Zero(t, st.Exposure.PublicWrite)
	assert.Equal(t, int64(1), st.DocDB.Databases)
	assert.Positive(t, st.DocDB.UsedBytes)
	assert.Equal(t, int64(512<<10), st.DocDB.QuotaBytes)
	assert.Equal(t, 30, st.Events.WindowDays)
	assert.Equal(t, map[string]int64{"version.publish": 3, "public_access.set": 1, "artefact.trash": 1}, st.Events.Artefacts)
	assert.Equal(t, map[string]int64{"login": 2}, st.Events.Security)

	resp, raw = doJSON(t, root, http.MethodGet, api+"/admin/config", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	for _, secret := range []string{"postgres://", "0123456789abcdef", "fe_secret_pass"} {
		assert.NotContains(t, string(raw), secret)
	}
	var settings adminv1.Settings
	require.NoError(t, json.Unmarshal(raw, &settings))
	found := map[string]string{}
	for _, s := range settings.Settings {
		found[s.Env] = s.Value
	}
	assert.Equal(t, "oa-admins", found["CAPSILO_AUTH__ADMIN_GROUPS"])
	assert.Equal(t, "524288", found["CAPSILO_DOCDB__DEFAULT_MAX_SIZE_BYTES"])

	for _, path := range []string{"/admin/stats", "/admin/config"} {
		resp, _ = doJSON(t, alice, http.MethodGet, api+path, nil, nil)
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, path)
	}
	resp, _ = doJSON(t, root, http.MethodGet, api+"/artefacts/"+dbID, nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "an admin cannot open an artefact they were not granted")
	resp, _ = doJSON(t, root, http.MethodGet, api+"/artefacts/"+dbID+"/db/collections/notes/documents", nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "nor read its DocumentDB")
}
