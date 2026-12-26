package e2eapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/pkg/zipbundle"
	adminv1 "github.com/JLugagne/capsilo/pkg/admin/http/v1"
	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdminTemplatesE2E(t *testing.T) {
	env := startEnv(t)
	root := devLoginGroups(t, env, "root@corp.io", "oa-admins")
	alice := devLogin(t, env, "alice@corp.io")
	api := env.backendURL + "/api/v1"

	userKeys := func() []string {
		resp, raw := doJSON(t, alice, http.MethodGet, api+"/templates", nil, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var list []artv1.Template
		require.NoError(t, json.Unmarshal(raw, &list))
		keys := make([]string, len(list))
		for i, tpl := range list {
			keys[i] = tpl.Key
		}
		return keys
	}

	var archive bytes.Buffer
	require.NoError(t, zipbundle.Write(&archive, []zipbundle.File{
		{Path: "index.html", Content: []byte("<h1>{{title}}</h1><script src=\"app.js\"></script>")},
		{Path: "app.js", Content: []byte("console.log(1)")},
	}, time.Now()))
	resp, raw := doJSON(t, root, http.MethodPost, api+"/admin/templates", adminv1.CreateTemplateRequest{
		Key: "teamboard", Label: "Team board", Description: "Team board", Kind: "code", Order: 1, Archive: archive.Bytes(),
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created adminv1.Template
	require.NoError(t, json.Unmarshal(raw, &created))
	assert.Equal(t, []string{"app.js", "index.html"}, created.Files)
	assert.True(t, created.Enabled)
	assert.False(t, created.Builtin)
	assert.NotContains(t, string(raw), "console.log", "admin listings never carry content")

	assert.Equal(t, "teamboard", userKeys()[0], "custom templates join the user catalogue in order")
	resp, raw = doJSON(t, alice, http.MethodPost, api+"/artefacts", artv1.CreateArtefactRequest{Template: "teamboard", Title: "Sprint <1>"}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), "Sprint \\u0026lt;1\\u0026gt;")
	pat := mintPAT(t, env, alice)
	isErr, text := mcpTool(t, env, pat, "list_templates", map[string]any{})
	require.False(t, isErr, text)
	assert.Contains(t, text, `"key":"teamboard"`)

	resp, raw = doJSON(t, root, http.MethodPost, api+"/admin/templates", adminv1.CreateTemplateRequest{Key: "blank", Label: "Mine", Archive: archive.Bytes()}, nil)
	assert.Equal(t, http.StatusConflict, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, root, http.MethodPost, api+"/admin/templates", adminv1.CreateTemplateRequest{Key: "x", Label: "X"}, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), "TEMPLATE_SOURCE")

	resp, raw = doJSON(t, alice, http.MethodPost, api+"/artefacts", artv1.CreateArtefactRequest{
		Title: "Secret plan", Files: []artv1.FileInput{{Path: "index.html", Content: "<p>secret</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var secret artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &secret))
	promote := func() (*httpRes, []byte) {
		return doJSON(t, root, http.MethodPost, api+"/admin/templates", adminv1.CreateTemplateRequest{
			Key: "plan", Label: "Plan", ArtefactID: secret.Artefact.ID,
		}, nil)
	}
	r, b := promote()
	assert.Equal(t, http.StatusNotFound, r.StatusCode, "an admin cannot promote an artefact they were not granted: %s", b)
	share := func(role string) {
		resp, raw := doJSON(t, alice, http.MethodPut, api+"/artefacts/"+secret.Artefact.ID+"/shares",
			artv1.SetShareRequest{PrincipalType: "user", Principal: "root@corp.io", Role: role}, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	}
	share("read")
	r, b = promote()
	assert.Equal(t, http.StatusForbidden, r.StatusCode, "reading is not enough to copy the sources: %s", b)
	share("editor")
	r, b = promote()
	require.Equal(t, http.StatusCreated, r.StatusCode, string(b))

	resp, raw = doJSON(t, root, http.MethodPatch, api+"/admin/templates/blank", adminv1.UpdateTemplateRequest{Enabled: false}, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, string(raw))
	assert.False(t, slices.Contains(userKeys(), "blank"))
	resp, _ = doJSON(t, alice, http.MethodPost, api+"/artefacts", artv1.CreateArtefactRequest{Template: "blank", Title: "x"}, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "disabled templates cannot be used")
	resp, raw = doJSON(t, root, http.MethodPatch, api+"/admin/templates/blank", adminv1.UpdateTemplateRequest{Enabled: true}, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, string(raw))
	assert.True(t, slices.Contains(userKeys(), "blank"))
	resp, _ = doJSON(t, root, http.MethodPatch, api+"/admin/templates/ghost", adminv1.UpdateTemplateRequest{Enabled: false}, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	resp, raw = doJSON(t, root, http.MethodDelete, api+"/admin/templates/blank", nil, nil)
	assert.Equal(t, http.StatusConflict, resp.StatusCode)
	assert.Contains(t, string(raw), "BUILTIN_TEMPLATE")
	resp, _ = doJSON(t, root, http.MethodDelete, api+"/admin/templates/teamboard", nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	assert.False(t, slices.Contains(userKeys(), "teamboard"))

	resp, raw = doJSON(t, root, http.MethodGet, api+"/admin/templates", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var all adminv1.TemplateList
	require.NoError(t, json.Unmarshal(raw, &all))
	byKey := map[string]adminv1.Template{}
	for _, tpl := range all.Items {
		byKey[tpl.Key] = tpl
	}
	assert.True(t, byKey["blank"].Builtin)
	assert.Equal(t, []string{"index.html"}, byKey["plan"].Files)
	assert.NotEmpty(t, byKey["plan"].CreatedAt)

	resp, raw = doJSON(t, root, http.MethodGet, api+"/admin/audit", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.NotContains(t, string(raw), secret.Artefact.ID, "the audit trail never names artefacts")
	var audit adminv1.AuditLog
	require.NoError(t, json.Unmarshal(raw, &audit))
	actions := make([]string, len(audit.Items))
	for i, e := range audit.Items {
		actions[i] = e.Action + " " + e.Target
	}
	assert.Equal(t, []string{
		"template.delete teamboard", "template.enable blank", "template.disable blank", "template.create plan", "template.create teamboard",
	}, actions)

	for _, call := range []struct{ method, path string }{
		{http.MethodGet, "/admin/templates"},
		{http.MethodPost, "/admin/templates"},
		{http.MethodPatch, "/admin/templates/blank"},
		{http.MethodDelete, "/admin/templates/plan"},
	} {
		resp, _ = doJSON(t, alice, call.method, api+call.path, adminv1.UpdateTemplateRequest{}, nil)
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, call.method+" "+call.path)
	}
}
