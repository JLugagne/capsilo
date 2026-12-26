package e2eapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/pkg/zipbundle"
	adminv1 "github.com/JLugagne/capsilo/pkg/admin/http/v1"
	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func templateArchive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var list []zipbundle.File
	for p, c := range files {
		list = append(list, zipbundle.File{Path: p, Content: []byte(c)})
	}
	var buf bytes.Buffer
	require.NoError(t, zipbundle.Write(&buf, list, time.Now()))
	return buf.Bytes()
}

func fileContents(d artv1.ArtefactDetail) map[string]string {
	out := map[string]string{}
	for _, f := range d.Files {
		out[f.Path] = f.Content
	}
	return out
}

func getTemplateUpdate(t *testing.T, env *testEnv, c *http.Client, id string) artv1.TemplateUpdate {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+id+"/template-update", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
	var u artv1.TemplateUpdate
	require.NoError(t, json.Unmarshal(raw, &u))
	return u
}

func TestTemplateUpgradeE2E(t *testing.T) {
	env := startEnv(t)
	api := env.backendURL + "/api/v1"
	root := devLoginGroups(t, env, "root@corp.io", "oa-admins")
	alice := devLoginGroups(t, env, "alice@corp.io")
	carol := devLoginGroups(t, env, "carol@corp.io")
	dave := devLoginGroups(t, env, "dave@corp.io")
	bob := devLoginGroups(t, env, "bob@corp.io")

	resp, raw := doJSON(t, root, http.MethodPost, api+"/admin/templates", adminv1.CreateTemplateRequest{
		Key: "kit", Label: "Kit", Kind: "code", Archive: templateArchive(t, map[string]string{
			"index.html": "<title>{{title}}</title><h1>v1</h1>",
			"app.js":     "console.log('v1')\n",
			"style.css":  "body{color:red}\n",
		}),
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))

	resp, raw = doJSON(t, alice, http.MethodPost, api+"/artefacts", artv1.CreateArtefactRequest{Template: "kit", Title: "Sprint"}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var art artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &art))
	id := art.Artefact.ID
	updateURL := api + "/artefacts/" + id + "/template-update"
	for email, role := range map[string]string{"carol@corp.io": "editor", "dave@corp.io": "read"} {
		resp, raw = doJSON(t, alice, http.MethodPut, api+"/artefacts/"+id+"/shares", artv1.SetShareRequest{PrincipalType: "user", Principal: email, Role: role}, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	}

	u := getTemplateUpdate(t, env, alice, id)
	assert.False(t, u.Available)
	require.Len(t, u.Pages, 1)
	assert.Equal(t, "up_to_date", u.Pages[0].Status)
	assert.Equal(t, "kit", u.Pages[0].TemplateKey)

	resp, raw = doJSON(t, alice, http.MethodPost, api+"/artefacts/"+id+"/versions", artv1.PublishVersionRequest{
		Mode: "patch", Files: []artv1.FileInput{{Path: "app.js", Content: "console.log('mine')\n"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))

	next := templateArchive(t, map[string]string{
		"index.html": "<title>{{title}}</title><h1>v1</h1>",
		"app.js":     "console.log('v2')\n",
		"style.css":  "body{color:blue}\n",
		"help.html":  "<p>Help for {{title}}</p>",
	})
	filesURL := api + "/admin/templates/kit/files"
	resp, _ = doJSON(t, alice, http.MethodPut, filesURL, adminv1.ReplaceTemplateFilesRequest{Archive: next}, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "administrators only")
	resp, raw = doJSON(t, root, http.MethodPut, api+"/admin/templates/blank/files", adminv1.ReplaceTemplateFilesRequest{Archive: next}, nil)
	assert.Equal(t, http.StatusConflict, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), "BUILTIN_TEMPLATE", "built-ins upgrade with the server binary")
	resp, _ = doJSON(t, root, http.MethodPut, filesURL, adminv1.ReplaceTemplateFilesRequest{Archive: next, ArtefactID: id}, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "exactly one source")
	resp, _ = doJSON(t, root, http.MethodPut, filesURL, adminv1.ReplaceTemplateFilesRequest{ArtefactID: id}, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "admins only reach the artefacts they were granted")
	resp, raw = doJSON(t, root, http.MethodPut, filesURL, adminv1.ReplaceTemplateFilesRequest{Archive: next}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var replaced adminv1.Template
	require.NoError(t, json.Unmarshal(raw, &replaced))
	assert.Equal(t, "Kit", replaced.Label)
	assert.Equal(t, []string{"app.js", "help.html", "index.html", "style.css"}, replaced.Files)
	assert.NotEmpty(t, replaced.UpdatedAt, "replacements are dated")
	resp, raw = doJSON(t, root, http.MethodGet, api+"/admin/templates", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var adminList adminv1.TemplateList
	require.NoError(t, json.Unmarshal(raw, &adminList))
	for _, e := range adminList.Items {
		if e.Key == "kit" {
			assert.Equal(t, replaced.UpdatedAt, e.UpdatedAt)
			assert.NotEqual(t, e.CreatedAt, "", "the creation date is kept")
		}
	}

	resp, _ = doJSON(t, bob, http.MethodGet, updateURL, nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "strangers get 404")
	resp, _ = doJSON(t, dave, http.MethodGet, updateURL, nil, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "readers get 403")
	resp, _ = doJSON(t, dave, http.MethodPost, updateURL, artv1.ApplyTemplateUpdateRequest{ExpectedVersion: 2}, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	for _, origin := range []string{"null", "http://" + id + ".usercontent.localhost:8080", "http://evil.example.org"} {
		resp, _ = doJSON(t, alice, http.MethodGet, updateURL, nil, map[string]string{"Origin": origin})
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, origin)
	}

	u = getTemplateUpdate(t, env, carol, id)
	require.True(t, u.Available)
	assert.Equal(t, 2, u.Version)
	page := u.Pages[0]
	assert.Equal(t, "update_available", page.Status)
	assert.Equal(t, []string{"help.html"}, page.Added)
	assert.Equal(t, []string{"style.css"}, page.Replaced)
	require.Len(t, page.Conflicts, 1)
	assert.Equal(t, "app.js", page.Conflicts[0].Path)
	assert.Equal(t, "both_changed", page.Conflicts[0].Kind)
	assert.Equal(t, "modified", page.Conflicts[0].Diff.Status)

	resp, raw = doJSON(t, carol, http.MethodPost, updateURL, artv1.ApplyTemplateUpdateRequest{}, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), "EXPECTED_VERSION_REQUIRED")
	resp, raw = doJSON(t, carol, http.MethodPost, updateURL, artv1.ApplyTemplateUpdateRequest{ExpectedVersion: 1}, nil)
	assert.Equal(t, http.StatusConflict, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), "STALE_VERSION")
	resp, raw = doJSON(t, carol, http.MethodPost, updateURL, artv1.ApplyTemplateUpdateRequest{
		ExpectedVersion: 2, Resolutions: map[string]map[string]string{"": {"style.css": "mine"}},
	}, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), "INVALID_TEMPLATE_RESOLUTION")

	resp, raw = doJSON(t, carol, http.MethodPost, updateURL, artv1.ApplyTemplateUpdateRequest{
		ExpectedVersion: 2, Resolutions: map[string]map[string]string{"": {"app.js": "template"}},
	}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var upgraded artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &upgraded))
	assert.Equal(t, 3, upgraded.Version.VersionNum)
	got := fileContents(upgraded)
	assert.Equal(t, "console.log('v2')\n", got["app.js"])
	assert.Equal(t, "body{color:blue}\n", got["style.css"])
	assert.Equal(t, "<p>Help for Sprint</p>", got["help.html"])
	assert.False(t, getTemplateUpdate(t, env, alice, id).Available)
	resp, raw = doJSON(t, carol, http.MethodPost, updateURL, artv1.ApplyTemplateUpdateRequest{ExpectedVersion: 3}, nil)
	assert.Equal(t, http.StatusConflict, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), "NO_TEMPLATE_UPDATE")

	resp, events := listEvents(t, env, alice, id, "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "template.upgrade", events.Items[0].Action)
	assert.Equal(t, map[string]string{
		"version": "3", "template": "kit", "added": "1", "replaced": "1", "removed": "0",
		"rules_added": "0", "conflicts": "1", "kept": "0",
	}, events.Items[0].Details)
	assert.Equal(t, 1, countOf(eventActions(events), "template.upgrade"))

	resp, raw = doJSON(t, root, http.MethodPost, api+"/artefacts", artv1.CreateArtefactRequest{
		Title: "Kit v3", EntryFile: "main.html", Files: []artv1.FileInput{
			{Path: "main.html", Content: "<h1>{{title}} v3</h1>"},
			{Path: "artefact.json", Content: `{"docdb":{"rules":{"default":"open","collections":{"cards":"append_only"}}}}`},
		},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var rootArt artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &rootArt))
	resp, raw = doJSON(t, root, http.MethodPut, filesURL, adminv1.ReplaceTemplateFilesRequest{ArtefactID: rootArt.Artefact.ID}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

	resp, raw = doJSON(t, root, http.MethodGet, api+"/admin/audit", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.NotContains(t, string(raw), rootArt.Artefact.ID, "the audit trail never names artefacts")
	var audit adminv1.AuditLog
	require.NoError(t, json.Unmarshal(raw, &audit))
	var replacements []string
	for _, e := range audit.Items {
		if e.Action == "template.replace_files" {
			replacements = append(replacements, e.Target+" "+e.Details["source"])
		}
	}
	assert.Equal(t, []string{"kit artefact", "kit archive"}, replacements)

	u = getTemplateUpdate(t, env, alice, id)
	require.True(t, u.Available)
	page = u.Pages[0]
	assert.Equal(t, []string{"app.js", "help.html", "style.css"}, page.Removed, "files the template dropped and nobody edited go away")
	assert.ElementsMatch(t, []string{"artefact.json", "main.html"}, page.Added, "the new entry file is added like any other file")
	assert.Equal(t, []string{"cards"}, page.RulesAdded)
	require.Len(t, page.Conflicts, 1)
	assert.Equal(t, "index.html", page.Conflicts[0].Path)
	assert.Equal(t, "entry_file_removed", page.Conflicts[0].Kind, "the entry file is never removed")
	assert.False(t, page.Conflicts[0].Resolvable)
	require.NotNil(t, page.DefaultRule)
	assert.Equal(t, artv1.TemplateDefaultRule{Current: "owner_write", Template: "open"}, *page.DefaultRule)
	assert.False(t, page.DBExpected)
	resp, raw = doJSON(t, alice, http.MethodPost, updateURL, artv1.ApplyTemplateUpdateRequest{
		ExpectedVersion: 3, Resolutions: map[string]map[string]string{"": {"index.html": "template"}},
	}, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), "INVALID_TEMPLATE_RESOLUTION")

	pat := mintPAT(t, env, alice)
	isErr, text := mcpTool(t, env, pat, "check_template_update", map[string]any{"artefact_id": id})
	require.False(t, isErr, text)
	assert.Contains(t, text, `"available":true`)
	assert.Contains(t, text, `"version":3`)
	assert.Contains(t, text, `"kind":"entry_file_removed"`)
	assert.Contains(t, text, `"resolvable":false`)
	assert.Contains(t, text, `"default_rule":{"current":"owner_write","template":"open"}`)
	isErr, text = mcpTool(t, env, pat, "apply_template_update", map[string]any{
		"artefact_id": id, "expected_version": 3, "resolutions": map[string]any{"": map[string]any{"index.html": "template"}},
	})
	require.True(t, isErr)
	assert.Contains(t, text, "INVALID_TEMPLATE_RESOLUTION")
	isErr, text = mcpTool(t, env, pat, "apply_template_update", map[string]any{"artefact_id": id, "expected_version": 2})
	require.True(t, isErr)
	assert.Contains(t, text, "STALE_VERSION")
	isErr, text = mcpTool(t, env, pat, "apply_template_update", map[string]any{"artefact_id": id, "expected_version": 3})
	require.False(t, isErr, text)
	resp, raw = doJSON(t, alice, http.MethodGet, api+"/artefacts/"+id, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var final artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &final))
	assert.Equal(t, 4, final.Version.VersionNum)
	resp, raw = doJSON(t, alice, http.MethodGet, api+"/artefacts/"+id+"/versions", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var versions []artv1.Version
	require.NoError(t, json.Unmarshal(raw, &versions))
	sources := map[int]string{}
	for _, v := range versions {
		if v.Origin != nil {
			sources[v.VersionNum] = v.Origin.Source
		}
	}
	assert.Equal(t, "template-upgrade", sources[3])
	assert.Equal(t, "template-upgrade", sources[4], "upgrades through MCP keep the template-upgrade provenance")
	assert.Equal(t, "<h1>Sprint v3</h1>", fileContents(final)["main.html"])
	assert.NotContains(t, fileContents(final), "help.html")
	assert.Equal(t, "<title>Sprint</title><h1>v1</h1>", fileContents(final)["index.html"], "the entry file is kept")
	assert.Equal(t, "index.html", final.Artefact.EntryFile, "the artefact keeps its entry file")
	assert.NotContains(t, fileContents(final)["artefact.json"], `"default"`, "the default policy is never changed")
	assert.Contains(t, fileContents(final)["artefact.json"], `"cards": "append_only"`)
	assert.False(t, getTemplateUpdate(t, env, alice, id).Available)
}

func TestUpdatePublishedTemplateE2E(t *testing.T) {
	env := startEnv(t)
	api := env.backendURL + "/api/v1"
	alice := devLoginGroups(t, env, "alice@corp.io", "design")
	carol := devLoginGroups(t, env, "carol@corp.io")
	bob := devLoginGroups(t, env, "bob@corp.io")

	resp, raw := doJSON(t, alice, http.MethodPost, api+"/artefacts", artv1.CreateArtefactRequest{
		Title: "Kit", Files: []artv1.FileInput{{Path: "index.html", Content: "<p>{{title}} v1</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var src artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &src))
	id := src.Artefact.ID
	resp, raw = doJSON(t, alice, http.MethodPut, api+"/artefacts/"+id+"/shares", artv1.SetShareRequest{PrincipalType: "user", Principal: "carol@corp.io", Role: "editor"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, alice, http.MethodPost, api+"/artefacts/"+id+"/templates", artv1.PublishTemplateRequest{Scope: "org", Label: "Kit"}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var tpl artv1.PublishedTemplate
	require.NoError(t, json.Unmarshal(raw, &tpl))

	resp, raw = doJSON(t, bob, http.MethodPost, api+"/artefacts", artv1.CreateArtefactRequest{Template: tpl.Key, Title: "Bob copy"}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var copied artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &copied))
	assert.False(t, getTemplateUpdate(t, env, bob, copied.Artefact.ID).Available)

	resp, raw = doJSON(t, alice, http.MethodPost, api+"/artefacts/"+id+"/versions", artv1.PublishVersionRequest{
		Files: []artv1.FileInput{{Path: "index.html", Content: "<p>{{title}} v2</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))

	updateURL := api + "/artefacts/" + id + "/templates/" + tpl.Key
	resp, _ = doJSON(t, bob, http.MethodPut, updateURL, nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp, _ = doJSON(t, carol, http.MethodPut, updateURL, nil, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "owner only")
	resp, _ = doJSON(t, alice, http.MethodPut, api+"/artefacts/"+id+"/templates/kanban", nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "only templates published from this artefact")
	resp, _ = doJSON(t, alice, http.MethodPut, updateURL, nil, map[string]string{"Origin": "null"})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp, raw = doJSON(t, alice, http.MethodPut, updateURL, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.NotContains(t, string(raw), "v2", "publication responses carry no content")
	var updated artv1.PublishedTemplate
	require.NoError(t, json.Unmarshal(raw, &updated))
	assert.Equal(t, tpl.Key, updated.Key)
	assert.Equal(t, "Kit", updated.Label)
	assert.Equal(t, tpl.PublishedAt, updated.PublishedAt, "published_at keeps the first publication")
	assert.NotEmpty(t, updated.UpdatedAt)
	assert.Empty(t, tpl.UpdatedAt, "never updated before")
	resp, raw = doJSON(t, alice, http.MethodGet, api+"/artefacts/"+id+"/templates", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var listed []artv1.PublishedTemplate
	require.NoError(t, json.Unmarshal(raw, &listed))
	require.Len(t, listed, 1)
	assert.Equal(t, updated.UpdatedAt, listed[0].UpdatedAt)
	assert.Equal(t, tpl.PublishedAt, listed[0].PublishedAt)

	resp, events := listEvents(t, env, alice, id, "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "template.update", events.Items[0].Action)
	assert.Equal(t, tpl.Key, events.Items[0].Details["template"])

	u := getTemplateUpdate(t, env, bob, copied.Artefact.ID)
	require.True(t, u.Available, "copies see the new publication")
	assert.Equal(t, []string{"index.html"}, u.Pages[0].Replaced)
	resp, raw = doJSON(t, bob, http.MethodPost, api+"/artefacts/"+copied.Artefact.ID+"/template-update", artv1.ApplyTemplateUpdateRequest{ExpectedVersion: 1}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var applied artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &applied))
	assert.Equal(t, "<p>Bob copy v2</p>", fileContents(applied)["index.html"])
	assert.True(t, strings.HasPrefix(applied.Version.Message, "Updated from the"), applied.Version.Message)
}
