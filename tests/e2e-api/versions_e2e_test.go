package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type pinnedExchange struct {
	AssetToken string `json:"asset_token"`
	TabToken   string `json:"tab_token"`
	Role       string `json:"role"`
	Version    int    `json:"version"`
}

func listVersions(t *testing.T, env *testEnv, c *http.Client, artID string) []artv1.Version {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+artID+"/versions", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var out []artv1.Version
	require.NoError(t, json.Unmarshal(raw, &out))
	return out
}

func diffVersions(t *testing.T, env *testEnv, c *http.Client, artID string, from, to int) (int, artv1.VersionDiff) {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+artID+"/versions/"+strconv.Itoa(from)+"/diff/"+strconv.Itoa(to), nil, nil)
	var out artv1.VersionDiff
	if resp.StatusCode == http.StatusOK {
		require.NoError(t, json.Unmarshal(raw, &out))
	}
	return resp.StatusCode, out
}

func TestVersionHistoryE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")
	mallory := devLogin(t, env, "mallory@corp.io")

	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Versioned", DBEnabled: true,
		Files: []artv1.FileInput{{Path: "index.html", Content: "<h1>first</h1>\n<p>stable</p>\n"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &created))
	artID := created.Artefact.ID
	artURL := env.backendURL + "/api/v1/artefacts/" + artID

	xssLine := `<img src=x onerror="alert(document.domain)"><script>alert(1)</script>`
	resp, raw = doJSON(t, alice, http.MethodPost, artURL+"/versions", artv1.PublishVersionRequest{
		Mode: "replace", Message: "second",
		Files: []artv1.FileInput{
			{Path: "index.html", Content: "<h1>second</h1>\n<p>stable</p>\n" + xssLine + "\n"},
			{Path: "notes.md", Content: "# Notes\n"},
		},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))

	t.Run("diff lists changed files as text lines", func(t *testing.T) {
		code, d := diffVersions(t, env, alice, artID, 1, 2)
		require.Equal(t, http.StatusOK, code)
		assert.Equal(t, 1, d.From)
		assert.Equal(t, 2, d.To)
		assert.False(t, d.Truncated)
		byPath := map[string]artv1.FileDiff{}
		for _, f := range d.Files {
			byPath[f.Path] = f
		}
		assert.Equal(t, "added", byPath["notes.md"].Status)
		idx := byPath["index.html"]
		assert.Equal(t, "modified", idx.Status)
		assert.Equal(t, 2, idx.Additions)
		assert.Equal(t, 1, idx.Deletions)
		var added []string
		for _, h := range idx.Hunks {
			for _, l := range h.Lines {
				if l.Kind == "add" {
					added = append(added, l.Text)
				}
			}
		}
		assert.Contains(t, added, xssLine, "diff lines are raw text data, never pre-rendered markup")

		resp, _ := doJSON(t, alice, http.MethodGet, artURL+"/versions/1/diff/2", nil, nil)
		assert.Contains(t, resp.Header.Get("X-Robots-Tag"), "noindex")
		assert.Equal(t, "same-origin", resp.Header.Get("Cross-Origin-Resource-Policy"))
		assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))

		code, _ = diffVersions(t, env, alice, artID, 1, 42)
		assert.Equal(t, http.StatusNotFound, code)
		code, _ = diffVersions(t, env, alice, artID, 0, 2)
		assert.Equal(t, http.StatusBadRequest, code)
	})

	t.Run("strangers get 404 and readers cannot label", func(t *testing.T) {
		code, _ := diffVersions(t, env, mallory, artID, 1, 2)
		assert.Equal(t, http.StatusNotFound, code)
		resp, _ := doJSON(t, mallory, http.MethodPatch, artURL+"/versions/1", artv1.LabelVersionRequest{Label: new("pwned")}, nil)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
		resp, _ = doJSON(t, mallory, http.MethodPost, artURL+"/render-ticket?version=1", nil, nil)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)

		resp, raw := doJSON(t, alice, http.MethodPut, artURL+"/shares", artv1.SetShareRequest{PrincipalType: "user", Principal: "bob@corp.io", Role: "read"}, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		code, _ = diffVersions(t, env, bob, artID, 1, 2)
		assert.Equal(t, http.StatusOK, code, "readers can compare versions")
		resp, _ = doJSON(t, bob, http.MethodPatch, artURL+"/versions/1", artv1.LabelVersionRequest{Label: new("nope")}, nil)
		assert.Equal(t, http.StatusForbidden, resp.StatusCode)
		resp, _ = doJSON(t, bob, http.MethodPost, artURL+"/rollback", artv1.RollbackVersionRequest{TargetVersion: 1}, nil)
		assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	})

	t.Run("labels are validated, stored verbatim and listed", func(t *testing.T) {
		xssLabel := `<img src=x onerror=alert(1)>`
		resp, raw := doJSON(t, alice, http.MethodPatch, artURL+"/versions/1", artv1.LabelVersionRequest{Label: new(xssLabel)}, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		assert.Contains(t, resp.Header.Get("X-Robots-Tag"), "noindex")
		assert.Equal(t, "same-origin", resp.Header.Get("Cross-Origin-Resource-Policy"))
		var v artv1.Version
		require.NoError(t, json.Unmarshal(raw, &v))
		assert.Equal(t, xssLabel, v.Label)

		resp, _ = doJSON(t, alice, http.MethodPatch, artURL+"/versions/1", artv1.LabelVersionRequest{Label: new(strings.Repeat("a", 81))}, nil)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		resp, _ = doJSON(t, alice, http.MethodPatch, artURL+"/versions/1", map[string]any{}, nil)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		resp, _ = doJSON(t, alice, http.MethodPatch, artURL+"/versions/9", artv1.LabelVersionRequest{Label: new("x")}, nil)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)

		artHost := artID + ".usercontent.localhost:8080"
		for _, origin := range []string{"null", "http://" + artHost} {
			resp, _ = doJSON(t, alice, http.MethodPatch, artURL+"/versions/1", artv1.LabelVersionRequest{Label: new("csrf")}, map[string]string{"Origin": origin})
			assert.Equal(t, http.StatusForbidden, resp.StatusCode, origin)
		}

		vers := listVersions(t, env, bob, artID)
		require.Len(t, vers, 2)
		assert.Equal(t, 2, vers[0].VersionNum)
		assert.Empty(t, vers[0].Label)
		assert.Equal(t, xssLabel, vers[1].Label)
	})

	t.Run("pinned link renders exactly that version read-only", func(t *testing.T) {
		resp, raw := doJSON(t, alice, http.MethodPost, artURL+"/render-ticket?version=1", nil, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var tk artv1.RenderTicketResponse
		require.NoError(t, json.Unmarshal(raw, &tk))
		assert.Equal(t, "read", tk.Role, "pinned tickets are read-only even for the owner")
		assert.Equal(t, 1, tk.Version)

		for _, bad := range []string{"42", "0", "-1", "abc"} {
			resp, _ = doJSON(t, alice, http.MethodPost, artURL+"/render-ticket?version="+bad, nil, nil)
			assert.Equal(t, http.StatusNotFound, resp.StatusCode, bad)
		}

		appHeaders := map[string]string{"Host": e2eAppHost, "Origin": "http://" + e2eAppHost}
		resp, raw = doJSON(t, &http.Client{}, http.MethodPost, env.frontendURL+"/_r/"+artID+"/_auth/exchange", map[string]string{"ticket": tk.Ticket}, appHeaders)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var ex pinnedExchange
		require.NoError(t, json.Unmarshal(raw, &ex))
		assert.Equal(t, "read", ex.Role)
		assert.Equal(t, 1, ex.Version)

		artHost := artID + ".usercontent.localhost:8080"
		resp, raw = doJSON(t, &http.Client{}, http.MethodGet, env.frontendURL+"/t/"+ex.AssetToken+"/", nil, map[string]string{"Host": artHost, "Sec-Fetch-Dest": "iframe"})
		require.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, string(raw), "<h1>first</h1>")
		assert.NotContains(t, string(raw), "<h1>second</h1>")
		resp, _ = doJSON(t, &http.Client{}, http.MethodGet, env.frontendURL+"/t/"+ex.AssetToken+"/notes.md", nil, map[string]string{"Host": artHost, "Sec-Fetch-Dest": "empty"})
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, "files of later versions are not reachable from a pinned session")

		authed := map[string]string{"Host": e2eAppHost, "Origin": "http://" + e2eAppHost, "Authorization": "Bearer " + ex.TabToken}
		resp, raw = doJSON(t, &http.Client{}, http.MethodGet, env.frontendURL+"/_r/"+artID+"/_auth/me", nil, authed)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		assert.Contains(t, string(raw), `"role":"read"`)
		resp, _ = doJSON(t, &http.Client{}, http.MethodPut, env.frontendURL+"/_r/"+artID+"/_db/collections/notes/documents/d1",
			map[string]any{"data": map[string]any{"x": 1}}, authed)
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, "a pinned session never writes the DocumentDB")
		resp, _ = doJSON(t, &http.Client{}, http.MethodPost, env.frontendURL+"/_r/"+artID+"/_db/crdt/board/updates",
			map[string]any{"update": "AAE="}, authed)
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, "a pinned session never writes shared documents")

		live := openTab(t, env, alice, artID)
		resp, raw = doJSON(t, &http.Client{}, http.MethodPut, env.frontendURL+"/_r/"+artID+"/_db/collections/notes/documents/d1",
			map[string]any{"data": map[string]any{"x": 1}},
			map[string]string{"Host": e2eAppHost, "Origin": "http://" + e2eAppHost, "Authorization": "Bearer " + live})
		assert.Equal(t, http.StatusOK, resp.StatusCode, "the owner's live session still writes: "+string(raw))

		resp, raw = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
			Title: "Other", Files: []artv1.FileInput{{Path: "index.html", Content: "<p>other</p>"}},
		}, nil)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
		var other artv1.ArtefactDetail
		require.NoError(t, json.Unmarshal(raw, &other))
		resp, _ = doJSON(t, &http.Client{}, http.MethodGet, env.frontendURL+"/t/"+ex.AssetToken+"/", nil,
			map[string]string{"Host": other.Artefact.ID + ".usercontent.localhost:8080", "Sec-Fetch-Dest": "iframe"})
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, "a pinned asset token is bound to its artefact")
	})

	t.Run("restore publishes a new version", func(t *testing.T) {
		resp, raw := doJSON(t, alice, http.MethodPost, artURL+"/rollback", artv1.RollbackVersionRequest{TargetVersion: 1}, nil)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
		var d artv1.ArtefactDetail
		require.NoError(t, json.Unmarshal(raw, &d))
		assert.Equal(t, 3, d.Version.VersionNum)
		assert.Equal(t, "Restored from v1", d.Version.Message)
		vers := listVersions(t, env, alice, artID)
		require.Len(t, vers, 3, "history is never rewritten")
		code, diff := diffVersions(t, env, alice, artID, 1, 3)
		require.Equal(t, http.StatusOK, code)
		assert.Empty(t, diff.Files, "the restored version is identical to v1")
		assert.Equal(t, 1, diff.Unchanged)
	})

	t.Run("MCP diff_versions and label_version", func(t *testing.T) {
		token := mintPAT(t, env, alice)
		isErr, text := mcpTool(t, env, token, "diff_versions", map[string]any{"artefact_id": artID, "from": 1, "to": 2})
		require.False(t, isErr, text)
		var mcpDiff struct {
			Files []struct {
				Path   string `json:"path"`
				Status string `json:"status"`
				Diff   string `json:"diff"`
			} `json:"files"`
		}
		require.NoError(t, json.Unmarshal([]byte(text), &mcpDiff))
		require.Len(t, mcpDiff.Files, 2)
		assert.Equal(t, "index.html", mcpDiff.Files[0].Path)
		assert.Contains(t, mcpDiff.Files[0].Diff, "-<h1>first</h1>\n+<h1>second</h1>\n")
		assert.Equal(t, "added", mcpDiff.Files[1].Status)

		isErr, text = mcpTool(t, env, token, "label_version", map[string]any{"artefact_id": artID, "version": 2, "label": "Sent to client"})
		require.False(t, isErr, text)
		assert.Contains(t, text, "Sent to client")
		isErr, text = mcpTool(t, env, token, "list_artefact_versions", map[string]any{"artefact_id": artID})
		require.False(t, isErr, text)
		assert.Contains(t, text, "Sent to client")

		malloryToken := mintPAT(t, env, mallory)
		isErr, _ = mcpTool(t, env, malloryToken, "diff_versions", map[string]any{"artefact_id": artID, "from": 1, "to": 2})
		assert.True(t, isErr, "strangers cannot diff")
		isErr, _ = mcpTool(t, env, malloryToken, "label_version", map[string]any{"artefact_id": artID, "version": 1, "label": "x"})
		assert.True(t, isErr, "strangers cannot label")
	})
}
