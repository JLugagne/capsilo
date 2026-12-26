package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	adminv1 "github.com/JLugagne/capsilo/pkg/admin/http/v1"
	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func listUserTemplates(t *testing.T, env *testEnv, c *http.Client) map[string]artv1.Template {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodGet, env.backendURL+"/api/v1/templates", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var list []artv1.Template
	require.NoError(t, json.Unmarshal(raw, &list))
	out := make(map[string]artv1.Template, len(list))
	for _, tpl := range list {
		out[tpl.Key] = tpl
	}
	return out
}

func TestTemplateGalleryE2E(t *testing.T) {
	env := startEnv(t)
	api := env.backendURL + "/api/v1"
	alice := devLoginGroups(t, env, "alice@corp.io", "design")
	bob := devLoginGroups(t, env, "bob@corp.io", "sales")
	carol := devLoginGroups(t, env, "carol@corp.io")
	dave := devLoginGroups(t, env, "dave@corp.io", "design")
	root := devLoginGroups(t, env, "root@corp.io", "oa-admins")
	anon := &http.Client{}

	xss := `<img src=x onerror=alert(1)>`
	resp, raw := doJSON(t, alice, http.MethodPost, api+"/artefacts", artv1.CreateArtefactRequest{
		Title: "Kit " + xss, Description: "Desc " + xss,
		Files: []artv1.FileInput{{Path: "index.html", Content: "<p>snapshot-v1</p>"}, {Path: "app.js", Content: "console.log('v1')"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var src artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &src))
	artID := src.Artefact.ID
	tplURL := api + "/artefacts/" + artID + "/templates"
	resp, raw = doJSON(t, alice, http.MethodPut, api+"/artefacts/"+artID+"/shares",
		artv1.SetShareRequest{PrincipalType: "user", Principal: "carol@corp.io", Role: "editor"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

	org := artv1.PublishTemplateRequest{Scope: "org"}
	resp, _ = doJSON(t, bob, http.MethodPost, tplURL, org, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "strangers get 404")
	resp, _ = doJSON(t, carol, http.MethodPost, tplURL, org, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "editors cannot publish")
	resp, _ = doJSON(t, anon, http.MethodPost, tplURL, org, nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	resp, _ = doJSON(t, bob, http.MethodGet, tplURL, nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp, _ = doJSON(t, carol, http.MethodGet, tplURL, nil, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	for _, origin := range []string{"null", "http://" + artID + ".usercontent.localhost:8080", "http://evil.example.org"} {
		resp, _ = doJSON(t, alice, http.MethodPost, tplURL, org, map[string]string{"Origin": origin})
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, origin)
		resp, _ = doJSON(t, alice, http.MethodGet, tplURL, nil, map[string]string{"Origin": origin})
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, origin)
	}
	resp, _ = doJSON(t, alice, http.MethodPost, tplURL, org, map[string]string{"Sec-Fetch-Site": "cross-site"})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "cross-site cookie requests are refused")

	resp, raw = doJSON(t, alice, http.MethodPost, tplURL, artv1.PublishTemplateRequest{Scope: "group", GroupName: "sales"}, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), "GROUP_NOT_MEMBER")
	for _, bad := range []artv1.PublishTemplateRequest{{Scope: "admin"}, {Scope: "public"}, {Scope: "group"}, {Scope: "org", GroupName: "design"}} {
		resp, raw = doJSON(t, alice, http.MethodPost, tplURL, bad, nil)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))
		assert.Contains(t, string(raw), "INVALID_TEMPLATE_SCOPE")
	}
	resp, _ = doJSON(t, alice, http.MethodPost, tplURL, artv1.PublishTemplateRequest{Scope: "org", Label: strings.Repeat("x", 81)}, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	resp, raw = doJSON(t, alice, http.MethodPost, tplURL, org, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	assert.Equal(t, "same-origin", resp.Header.Get("Cross-Origin-Resource-Policy"))
	assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
	assert.Contains(t, resp.Header.Get("X-Robots-Tag"), "noindex")
	assert.NotContains(t, string(raw), "snapshot-v1", "publication responses carry no content")
	var orgTpl artv1.PublishedTemplate
	require.NoError(t, json.Unmarshal(raw, &orgTpl))
	assert.True(t, strings.HasPrefix(orgTpl.Key, "u-"), orgTpl.Key)
	assert.Equal(t, "org", orgTpl.Scope)
	assert.Equal(t, "Kit "+xss, orgTpl.Label, "the label defaults to the title, as text")
	assert.Equal(t, []string{"app.js", "index.html"}, orgTpl.Files)

	resp, raw = doJSON(t, alice, http.MethodPost, tplURL, artv1.PublishTemplateRequest{
		Scope: "group", GroupName: "design", Label: "Design " + xss, Description: "Only for design",
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var grpTpl artv1.PublishedTemplate
	require.NoError(t, json.Unmarshal(raw, &grpTpl))
	assert.Equal(t, "design", grpTpl.GroupName)

	resp, raw = doJSON(t, alice, http.MethodGet, tplURL, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var published []artv1.PublishedTemplate
	require.NoError(t, json.Unmarshal(raw, &published))
	require.Len(t, published, 2)
	assert.Equal(t, grpTpl.Key, published[0].Key, "newest first")

	// Later versions do not change the published snapshot.
	resp, raw = doJSON(t, alice, http.MethodPost, api+"/artefacts/"+artID+"/versions", artv1.PublishVersionRequest{
		Files: []artv1.FileInput{{Path: "index.html", Content: "<p>snapshot-v2</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))

	// Visibility: org for everybody, group for current members only.
	bobView := listUserTemplates(t, env, bob)
	require.Contains(t, bobView, orgTpl.Key)
	assert.Equal(t, "org", bobView[orgTpl.Key].Scope)
	assert.Equal(t, "builtin", bobView["blank"].Scope)
	assert.NotContains(t, bobView, grpTpl.Key)
	assert.Contains(t, listUserTemplates(t, env, dave), grpTpl.Key)
	assert.Equal(t, "design", listUserTemplates(t, env, dave)[grpTpl.Key].GroupName)
	assert.NotContains(t, listUserTemplates(t, env, carol), grpTpl.Key)

	resp, raw = doJSON(t, bob, http.MethodPost, api+"/artefacts", artv1.CreateArtefactRequest{Template: grpTpl.Key, Title: "x"}, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "non-members cannot use a group template by key: %s", raw)
	resp, raw = doJSON(t, bob, http.MethodPost, api+"/artefacts", artv1.CreateArtefactRequest{Template: orgTpl.Key, Title: "Bob copy"}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var copied artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &copied))
	assert.Equal(t, "owner", copied.Artefact.Role)
	contents := map[string]string{}
	for _, f := range copied.Files {
		contents[f.Path] = f.Content
	}
	assert.Equal(t, "<p>snapshot-v1</p>", contents["index.html"], "templates are snapshots of the version at publish time")
	resp, raw = doJSON(t, dave, http.MethodPost, api+"/artefacts", artv1.CreateArtefactRequest{Template: grpTpl.Key, Title: "Dave copy"}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	resp, _ = doJSON(t, bob, http.MethodGet, api+"/artefacts/"+artID, nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "using a template grants no access to its source")

	// MCP applies the same visibility.
	bobPAT := mintPAT(t, env, bob)
	isErr, text := mcpTool(t, env, bobPAT, "list_templates", map[string]any{})
	require.False(t, isErr, text)
	assert.Contains(t, text, orgTpl.Key)
	assert.Contains(t, text, `"scope":"org"`)
	assert.NotContains(t, text, grpTpl.Key)
	isErr, _ = mcpTool(t, env, bobPAT, "create_from_template", map[string]any{"template": grpTpl.Key, "title": "x"})
	assert.True(t, isErr)
	davePAT := mintPAT(t, env, dave)
	isErr, text = mcpTool(t, env, davePAT, "list_templates", map[string]any{})
	require.False(t, isErr, text)
	assert.Contains(t, text, grpTpl.Key)
	assert.Contains(t, text, `"group":"design"`)

	// Membership is evaluated at use time.
	daveLeft := devLoginGroups(t, env, "dave@corp.io")
	assert.NotContains(t, listUserTemplates(t, env, daveLeft), grpTpl.Key)

	// Administrators: org fully, group templates as key/scope/group/size only.
	resp, raw = doJSON(t, root, http.MethodGet, api+"/admin/templates", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.NotContains(t, string(raw), "Only for design")
	assert.NotContains(t, string(raw), "Design ")
	assert.NotContains(t, string(raw), artID, "the source artefact is never exposed to administrators")
	var all adminv1.TemplateList
	require.NoError(t, json.Unmarshal(raw, &all))
	byKey := map[string]adminv1.Template{}
	for _, tpl := range all.Items {
		byKey[tpl.Key] = tpl
	}
	g := byKey[grpTpl.Key]
	assert.Equal(t, "group", g.Scope)
	assert.Equal(t, "design", g.GroupName)
	assert.Empty(t, g.Label)
	assert.Empty(t, g.Description)
	assert.Empty(t, g.Files)
	assert.Empty(t, g.EntryFile)
	assert.Positive(t, g.SizeBytes)
	assert.Equal(t, "Kit "+xss, byKey[orgTpl.Key].Label)
	assert.Equal(t, "org", byKey[orgTpl.Key].Scope)
	assert.Equal(t, "builtin", byKey["blank"].Scope)

	resp, raw = doJSON(t, root, http.MethodDelete, api+"/admin/templates/"+orgTpl.Key, nil, nil)
	assert.Equal(t, http.StatusConflict, resp.StatusCode)
	assert.Contains(t, string(raw), "USER_TEMPLATE")
	resp, raw = doJSON(t, root, http.MethodPatch, api+"/admin/templates/"+orgTpl.Key, adminv1.UpdateTemplateRequest{Enabled: false}, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, string(raw))
	assert.NotContains(t, listUserTemplates(t, env, bob), orgTpl.Key, "administrators can disable any template")
	resp, _ = doJSON(t, bob, http.MethodPost, api+"/artefacts", artv1.CreateArtefactRequest{Template: orgTpl.Key, Title: "x"}, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp, raw = doJSON(t, alice, http.MethodGet, tplURL, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.NoError(t, json.Unmarshal(raw, &published))
	for _, p := range published {
		assert.Equal(t, p.Key != orgTpl.Key, p.Enabled, "the owner sees the switch")
	}
	resp, raw = doJSON(t, root, http.MethodPost, api+"/admin/templates", adminv1.CreateTemplateRequest{
		Key: "u-mine", Label: "Mine", ArtefactID: copied.Artefact.ID,
	}, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "admins still cannot promote what they were not granted: %s", raw)
	resp, raw = doJSON(t, root, http.MethodGet, api+"/admin/audit", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.NotContains(t, string(raw), artID)

	// Unpublishing: owner only, then gone for everybody.
	resp, _ = doJSON(t, bob, http.MethodDelete, tplURL+"/"+grpTpl.Key, nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp, _ = doJSON(t, carol, http.MethodDelete, tplURL+"/"+grpTpl.Key, nil, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp, _ = doJSON(t, alice, http.MethodDelete, tplURL+"/blank", nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "built-ins are not publications")
	resp, _ = doJSON(t, alice, http.MethodDelete, api+"/artefacts/"+copied.Artefact.ID+"/templates/"+grpTpl.Key, nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp, _ = doJSON(t, alice, http.MethodDelete, tplURL+"/"+grpTpl.Key, nil, map[string]string{"Origin": "null"})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp, raw = doJSON(t, alice, http.MethodDelete, tplURL+"/"+grpTpl.Key, nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, string(raw))
	assert.NotContains(t, listUserTemplates(t, env, dave), grpTpl.Key)
	resp, _ = doJSON(t, alice, http.MethodDelete, tplURL+"/"+grpTpl.Key, nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	_, page := listEvents(t, env, alice, artID, "", nil)
	actions := eventActions(page)
	assert.Equal(t, 2, countOf(actions, "template.publish"))
	assert.Equal(t, 1, countOf(actions, "template.unpublish"))

	// Trashing the source hides its templates; restoring brings them back.
	resp, raw = doJSON(t, root, http.MethodPatch, api+"/admin/templates/"+orgTpl.Key, adminv1.UpdateTemplateRequest{Enabled: true}, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, string(raw))
	resp, _ = doJSON(t, alice, http.MethodDelete, api+"/artefacts/"+artID, nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	assert.NotContains(t, listUserTemplates(t, env, bob), orgTpl.Key)
	resp, raw = doJSON(t, alice, http.MethodPost, api+"/trash/"+artID+"/restore", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Contains(t, listUserTemplates(t, env, bob), orgTpl.Key)
}

func countOf(list []string, v string) int {
	n := 0
	for _, s := range list {
		if s == v {
			n++
		}
	}
	return n
}
