package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTemplatesE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")

	resp, raw := doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/templates", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var list []artv1.Template
	require.NoError(t, json.Unmarshal(raw, &list))
	keys := make([]string, 0, len(list))
	for _, tpl := range list {
		keys = append(keys, tpl.Key)
	}
	assert.Equal(t, []string{"whiteboard", "presentation", "document", "motion", "app-db", "kanban", "poll", "retro", "availability", "okr", "mindmap", "csv", "sheet", "calculator", "openapi", "notebook", "status", "postmortem", "adr", "roadmap", "scrolly", "quiz", "tutorial", "review", "blank"}, keys)

	resp, _ = doJSON(t, newClient(t), http.MethodGet, env.backendURL+"/api/v1/templates", nil, nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	title := `Q3 "launch" </script><b>`
	resp, raw = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Template: "motion", Title: title,
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &created))
	assert.Equal(t, title, created.Artefact.Title)
	assert.Equal(t, 1, created.Version.VersionNum)
	contents := map[string]string{}
	for _, f := range created.Files {
		contents[f.Path] = f.Content
	}
	assert.Contains(t, contents["index.html"], "Q3 &#34;launch&#34; &lt;/script&gt;&lt;b&gt;")
	assert.Contains(t, contents["scene.js"], `const TITLE = "Q3 \"launch\" \u003c/script\u003e\u003cb\u003e";`)
	for path, c := range contents {
		assert.False(t, strings.Contains(c, "{{title"), "placeholder left in %s", path)
	}

	resp, raw = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Template: "blank", Title: "x", Files: []artv1.FileInput{{Path: "index.html", Content: "<p>x</p>"}},
	}, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))

	resp, raw = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Template: "nope", Title: "x",
	}, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, string(raw))

	pat := mintPAT(t, env, alice)
	isErr, text := mcpTool(t, env, pat, "list_templates", map[string]any{})
	require.False(t, isErr, text)
	assert.Contains(t, text, `"key":"app-db"`)

	isErr, text = mcpTool(t, env, pat, "create_from_template", map[string]any{"template": "app-db", "title": "Votes"})
	require.False(t, isErr, text)
	assert.Contains(t, text, `"db_enabled":true`, "the template default applies when db_enabled is omitted")
	assert.NotContains(t, text, `"content"`, "MCP returns a manifest without contents")

	isErr, text = mcpTool(t, env, pat, "create_from_template", map[string]any{"template": "app-db", "title": "No DB", "db_enabled": false})
	require.False(t, isErr, text)
	assert.Contains(t, text, `"db_enabled":false`)

	isErr, _ = mcpTool(t, env, pat, "create_from_template", map[string]any{"template": "../etc", "title": "x"})
	assert.True(t, isErr)
}
