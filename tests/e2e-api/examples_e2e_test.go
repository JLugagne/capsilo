package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func postExamples(t *testing.T, env *testEnv, c *http.Client, path string, headers map[string]string) (*httpRes, artv1.ExamplesResponse) {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodPost, env.backendURL+"/api/v1/examples"+path, nil, headers)
	var out artv1.ExamplesResponse
	if resp.StatusCode == http.StatusOK {
		require.NoError(t, json.Unmarshal(raw, &out), string(raw))
	}
	return resp, out
}

func examplesFolders(t *testing.T, env *testEnv, c *http.Client) []artv1.Folder {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodGet, env.backendURL+"/api/v1/folders", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var all []artv1.Folder
	require.NoError(t, json.Unmarshal(raw, &all))
	var out []artv1.Folder
	for _, f := range all {
		if f.Name == "Examples" && f.ParentID == nil {
			out = append(out, f)
		}
	}
	return out
}

func artefactsInFolder(t *testing.T, env *testEnv, c *http.Client, folderID string) []artv1.ArtefactSummary {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodGet, env.backendURL+"/api/v1/artefacts?folder_id="+folderID, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var out []artv1.ArtefactSummary
	require.NoError(t, json.Unmarshal(raw, &out))
	return out
}

func TestTemplateExamplesE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")

	resp, raw := doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/templates", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var catalogue []artv1.Template
	require.NoError(t, json.Unmarshal(raw, &catalogue))
	labels := map[string]bool{}
	for _, tpl := range catalogue {
		labels[tpl.Label] = true
	}

	var folderID string
	var aliceIDs []string
	t.Run("a new user gets one private example per template, once", func(t *testing.T) {
		resp, res := postExamples(t, env, alice, "/ensure", nil)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
		assert.Equal(t, "same-origin", resp.Header.Get("Cross-Origin-Resource-Policy"))
		assert.Contains(t, resp.Header.Get("X-Robots-Tag"), "noindex")
		assert.True(t, res.Seeded)
		assert.Empty(t, res.Failed)
		assert.Equal(t, len(catalogue), res.Added)

		folders := examplesFolders(t, env, alice)
		require.Len(t, folders, 1)
		folderID = folders[0].ID
		assert.Equal(t, folderID, res.FolderID)

		list := artefactsInFolder(t, env, alice, folderID)
		require.Len(t, list, len(catalogue))
		for _, a := range list {
			assert.True(t, labels[a.Title], "title %q is a template label", a.Title)
			assert.Equal(t, "Example created from the "+a.Title+" template", a.Description)
			assert.Equal(t, "none", a.PublicAccess)
			assert.Equal(t, "none", a.OrgAccess)
			aliceIDs = append(aliceIDs, a.ID)
		}

		resp, res = postExamples(t, env, alice, "/ensure", nil)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, artv1.ExamplesResponse{Failed: []string{}}, res, "the automatic seeding never runs twice")
		resp, res = postExamples(t, env, alice, "", nil)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Zero(t, res.Added, "nothing is missing")
		assert.Len(t, artefactsInFolder(t, env, alice, folderID), len(catalogue))
	})
	require.NotEmpty(t, aliceIDs)

	t.Run("another user never sees the first user's examples", func(t *testing.T) {
		for _, id := range aliceIDs[:3] {
			resp, _ := doJSON(t, bob, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+id, nil, nil)
			assert.Equal(t, http.StatusNotFound, resp.StatusCode, "anti-IDOR")
			resp, _ = doJSON(t, bob, http.MethodDelete, env.backendURL+"/api/v1/artefacts/"+id, nil, nil)
			assert.Equal(t, http.StatusNotFound, resp.StatusCode, "anti-IDOR")
		}
		resp, _ := doJSON(t, bob, http.MethodGet, env.backendURL+"/api/v1/artefacts?folder_id="+folderID, nil, nil)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, "anti-IDOR on the folder")

		resp, res := postExamples(t, env, bob, "/ensure", nil)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		assert.True(t, res.Seeded)
		assert.NotEqual(t, folderID, res.FolderID)
		for _, a := range artefactsInFolder(t, env, bob, res.FolderID) {
			assert.NotContains(t, aliceIDs, a.ID)
		}
	})

	t.Run("the button re-adds only the missing examples", func(t *testing.T) {
		resp, _ := doJSON(t, alice, http.MethodDelete, env.backendURL+"/api/v1/artefacts/"+aliceIDs[0], nil, nil)
		require.Equal(t, http.StatusNoContent, resp.StatusCode)

		resp, res := postExamples(t, env, alice, "", nil)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, 1, res.Added)
		assert.Equal(t, folderID, res.FolderID, "the existing Examples folder is reused")
		assert.Len(t, artefactsInFolder(t, env, alice, folderID), len(catalogue))
	})

	t.Run("a deleted folder is never recreated automatically", func(t *testing.T) {
		resp, _ := doJSON(t, alice, http.MethodDelete, env.backendURL+"/api/v1/folders/"+folderID, nil, nil)
		require.Equal(t, http.StatusNoContent, resp.StatusCode)
		resp, res := postExamples(t, env, alice, "/ensure", nil)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		assert.False(t, res.Seeded)
		assert.Empty(t, examplesFolders(t, env, alice))
	})

	t.Run("the button restores the deleted folder with its examples", func(t *testing.T) {
		resp, res := postExamples(t, env, alice, "", nil)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Zero(t, res.Added, "the examples left at the root are still live")
		assert.Equal(t, len(catalogue), res.Restored)
		require.Len(t, examplesFolders(t, env, alice), 1)
		assert.Len(t, artefactsInFolder(t, env, alice, res.FolderID), len(catalogue))
	})

	t.Run("personal access tokens may call the endpoints", func(t *testing.T) {
		pat := mintPAT(t, env, alice)
		resp, _ := postExamples(t, env, newClient(t), "", map[string]string{"Authorization": "Bearer " + pat})
		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("sandboxed, artefact and cross-site origins are refused", func(t *testing.T) {
		artOrigin := "http://" + aliceIDs[1] + ".usercontent.localhost:8080"
		for _, path := range []string{"", "/ensure"} {
			for _, h := range []map[string]string{
				{"Origin": "null"},
				{"Origin": artOrigin},
				{"Origin": "https://evil.example.org"},
				{"Sec-Fetch-Site": "cross-site"},
			} {
				resp, _ := postExamples(t, env, alice, path, h)
				assert.Equal(t, http.StatusForbidden, resp.StatusCode, "%s %v", path, h)
			}
			resp, _ := postExamples(t, env, newClient(t), path, nil)
			assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, path)
		}
		pat := mintPAT(t, env, alice)
		resp, _ := postExamples(t, env, newClient(t), "/ensure", map[string]string{"Authorization": "Bearer " + pat, "Origin": artOrigin})
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, "an artefact holding a token is refused too")
	})

	t.Run("the renderer role has no access to the example tables", func(t *testing.T) {
		var n int
		for _, q := range []string{
			`SELECT COUNT(*) FROM artefacts_example_seeds`,
			`SELECT COUNT(*) FROM artefacts_examples`,
		} {
			err := env.frontendPool.QueryRow(t.Context(), q).Scan(&n)
			require.Error(t, err, q)
			assert.Contains(t, err.Error(), "permission denied")
		}
	})
}
