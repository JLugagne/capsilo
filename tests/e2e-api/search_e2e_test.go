package e2eapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func search(t *testing.T, env *testEnv, c *http.Client, q string, extra ...string) artv1.SearchResults {
	t.Helper()
	params := url.Values{"q": {q}}
	for i := 0; i+1 < len(extra); i += 2 {
		params.Set(extra[i], extra[i+1])
	}
	resp, raw := doJSON(t, c, http.MethodGet, env.backendURL+"/api/v1/search?"+params.Encode(), nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var out artv1.SearchResults
	require.NoError(t, json.Unmarshal(raw, &out))
	return out
}

func resultIDs(r artv1.SearchResults) []string {
	out := make([]string, 0, len(r.Results))
	for _, it := range r.Results {
		out = append(out, it.Artefact.ID)
	}
	return out
}

func createSearchable(t *testing.T, env *testEnv, c *http.Client, title, desc, html string) artv1.ArtefactDetail {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: title, Description: desc,
		Files: []artv1.FileInput{{Path: "index.html", Content: html}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var d artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &d))
	return d
}

func TestFullTextSearchE2E(t *testing.T) {
	env := startEnv(t)
	ctx := context.Background()
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")
	carol := devLoginGroups(t, env, "carol@corp.io", "design")
	dave := devLoginGroups(t, env, "dave@corp.io", "design")

	var dummy int
	err := env.frontendPool.QueryRow(ctx, `SELECT count(*) FROM artefacts_search`).Scan(&dummy)
	require.Error(t, err, "the renderer role never reads the search index")
	assert.Contains(t, err.Error(), "permission denied")

	xssTitle := `<img src=x onerror=alert(1)> Quarterly roadmap`
	roadmap := createSearchable(t, env, alice, xssTitle, "Pipeline review",
		`<h1>Revenue forecast</h1><p>The <b>zanzibar</b> initiative launches in Q3 <script>alert("x")</script></p>`)
	notes := createSearchable(t, env, alice, "Private notes", "", `<p>zanzibar secret plans</p>`)
	artURL := env.backendURL + "/api/v1/artefacts/" + roadmap.Artefact.ID

	got := search(t, env, alice, "Zanzibar")
	assert.ElementsMatch(t, []string{roadmap.Artefact.ID, notes.Artefact.ID}, resultIDs(got))

	assert.Empty(t, search(t, env, bob, "zanzibar").Results, "strangers find nothing (anti-IDOR)")
	assert.Empty(t, search(t, env, bob, "quarterly roadmap").Results)

	resp, raw := doJSON(t, alice, http.MethodPut, artURL+"/shares", artv1.SetShareRequest{PrincipalType: "user", Principal: "bob@corp.io", Role: "read"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	got = search(t, env, bob, "zanzibar")
	require.Equal(t, []string{roadmap.Artefact.ID}, resultIDs(got), "a share grants exactly that artefact")
	hit := got.Results[0]
	assert.Equal(t, xssTitle, hit.Artefact.Title, "titles are returned verbatim as data, never as markup")
	assert.Equal(t, "read", hit.Artefact.Role)
	var matched []string
	var snippet strings.Builder
	for _, seg := range hit.Snippet {
		snippet.WriteString(seg.Text)
		if seg.Match {
			matched = append(matched, seg.Text)
		}
	}
	assert.Equal(t, []string{"zanzibar"}, matched)
	assert.Contains(t, snippet.String(), "initiative")
	assert.NotContains(t, snippet.String(), "<b>", "markup is reduced to text before indexing")
	assert.NotContains(t, snippet.String(), "<mark>", "highlights are structured, never HTML")

	designDoc := createSearchable(t, env, carol, "Design system", "", "<p>wombat tokens</p>")
	resp, raw = doJSON(t, carol, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+designDoc.Artefact.ID+"/shares", artv1.SetShareRequest{PrincipalType: "group", Principal: "design", Role: "editor"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	got = search(t, env, dave, "wombat")
	require.Equal(t, []string{designDoc.Artefact.ID}, resultIDs(got), "group shares follow the caller's SSO groups")
	assert.Equal(t, "editor", got.Results[0].Artefact.Role)
	assert.Empty(t, search(t, env, bob, "wombat").Results)

	resp, raw = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+notes.Artefact.ID+"/public-access", artv1.SetPublicAccessRequest{PublicAccess: "read", OrgAccess: "none"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Empty(t, search(t, env, carol, "secret plans").Results, "a public link is not a listing: public-only artefacts are never searchable")
	resp, raw = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+notes.Artefact.ID+"/public-access", artv1.SetPublicAccessRequest{PublicAccess: "none", OrgAccess: "read"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	got = search(t, env, carol, "secret plans")
	require.Equal(t, []string{notes.Artefact.ID}, resultIDs(got), "organization-wide artefacts are searchable by every signed-in user")
	assert.Equal(t, "read", got.Results[0].Artefact.Role)

	resp, raw = doJSON(t, alice, http.MethodPatch, artURL, artv1.UpdateMetadataRequest{Title: "Gazpacho almanac"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Equal(t, []string{roadmap.Artefact.ID}, resultIDs(search(t, env, bob, "gazpacho")), "metadata updates refresh the index")
	assert.Empty(t, search(t, env, bob, "quarterly").Results)

	resp, raw = doJSON(t, alice, http.MethodPost, artURL+"/versions", artv1.PublishVersionRequest{
		Mode: "replace", Message: "v2", Files: []artv1.FileInput{{Path: "index.html", Content: "<p>marmalade only</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	assert.Empty(t, search(t, env, bob, "forecast").Results, "only the current version is indexed")
	assert.Len(t, search(t, env, bob, "marmalade").Results, 1)

	resp, raw = doJSON(t, alice, http.MethodPost, artURL+"/rollback", artv1.RollbackVersionRequest{TargetVersion: 1}, nil)
	require.Less(t, resp.StatusCode, 300, string(raw))
	assert.Len(t, search(t, env, bob, "forecast").Results, 1, "a rollback re-indexes the restored files")
	assert.Empty(t, search(t, env, bob, "marmalade").Results)

	resp, raw = doJSON(t, alice, http.MethodDelete, artURL, nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, string(raw))
	assert.Empty(t, search(t, env, alice, "forecast").Results, "trashed artefacts never match")
	assert.Empty(t, search(t, env, bob, "forecast").Results)
	resp, raw = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/trash/"+roadmap.Artefact.ID+"/restore", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Len(t, search(t, env, alice, "forecast").Results, 1)

	resp, raw = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", map[string]any{"title": "Retro whiteboard xylophone", "template": "whiteboard"}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	assert.Len(t, search(t, env, alice, "xylophone").Results, 1, "template creations are indexed")

	for i := 0; i < 3; i++ {
		createSearchable(t, env, alice, "Paginated quokka "+string(rune('a'+i)), "", "<p>quokka</p>")
	}
	first := search(t, env, alice, "quokka", "limit", "2")
	require.Len(t, first.Results, 2)
	require.NotEmpty(t, first.NextCursor)
	second := search(t, env, alice, "quokka", "limit", "2", "cursor", first.NextCursor)
	require.Len(t, second.Results, 1)
	assert.Empty(t, second.NextCursor)
	assert.NotContains(t, resultIDs(first), second.Results[0].Artefact.ID)

	isErr, text := mcpTool(t, env, mintPAT(t, env, bob), "search_artefacts", map[string]any{"query": "forecast"})
	require.False(t, isErr, text)
	assert.Contains(t, text, roadmap.Artefact.ID)
	assert.Contains(t, text, `"highlights"`)
	assert.NotContains(t, text, notes.Artefact.ID)
	isErr, text = mcpTool(t, env, mintPAT(t, env, bob), "search_artefacts", map[string]any{"query": "secret"})
	require.False(t, isErr, text)
	assert.Contains(t, text, notes.Artefact.ID, "MCP sees the same organization-wide artefacts")
	isErr, text = mcpTool(t, env, mintPAT(t, env, bob), "search_artefacts", map[string]any{"query": "x"})
	assert.True(t, isErr, text)
}

func TestFullTextSearchGuardsE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	art := createSearchable(t, env, alice, "Guarded", "", "<p>sentinel</p>")
	base := env.backendURL + "/api/v1/search?q=sentinel"

	resp, raw := doJSON(t, alice, http.MethodGet, base, nil, map[string]string{"Origin": "http://app.localhost"})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Contains(t, resp.Header.Get("X-Robots-Tag"), "noindex")
	assert.Equal(t, "same-origin", resp.Header.Get("Cross-Origin-Resource-Policy"))
	assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
	assert.Empty(t, resp.Header.Get("Access-Control-Allow-Origin"))

	for _, h := range []map[string]string{
		{"Origin": "null"},
		{"Origin": "http://" + art.Artefact.ID + ".usercontent.localhost:8080"},
		{"Sec-Fetch-Site": "cross-site"},
	} {
		resp, raw := doJSON(t, alice, http.MethodGet, base, nil, h)
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, "%v: %s", h, raw)
		assert.NotContains(t, string(raw), "sentinel")
	}
	resp, _ = doJSON(t, newClient(t), http.MethodGet, base, nil, nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	for _, q := range []string{"", "q=", "q=x", "q=%20%20a%20", "q=" + strings.Repeat("y", 201), "q=sentinel&cursor=bogus", "q=sentinel&limit=abc"} {
		resp, raw := doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/search?"+q, nil, nil)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "%q: %s", q, raw)
	}

	resp, _ = doJSON(t, alice, http.MethodGet, env.frontendURL+"/api/v1/search?q=sentinel", nil, nil)
	assert.NotEqual(t, http.StatusOK, resp.StatusCode, "the renderer pod never serves the search API")
}
