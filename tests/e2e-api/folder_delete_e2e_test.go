package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeleteFolderContentsE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")

	mkFolder := func(name string, parent *string) string {
		t.Helper()
		resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/folders", artv1.CreateFolderRequest{Name: name, ParentID: parent}, nil)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
		var f artv1.Folder
		require.NoError(t, json.Unmarshal(raw, &f))
		return f.ID
	}
	mkArtefact := func(title string, folder *string) string {
		t.Helper()
		resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
			Title: title, FolderID: folder,
			Files: []artv1.FileInput{{Path: "index.html", Content: "<h1>" + title + "</h1>"}},
		}, nil)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
		var d artv1.ArtefactDetail
		require.NoError(t, json.Unmarshal(raw, &d))
		return d.Artefact.ID
	}
	status := func(c *http.Client, id string) int {
		resp, _ := doJSON(t, c, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+id, nil, nil)
		return resp.StatusCode
	}
	trashed := func() map[string]bool {
		resp, raw := doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/trash", nil, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var items []artv1.TrashItem
		require.NoError(t, json.Unmarshal(raw, &items))
		out := map[string]bool{}
		for _, it := range items {
			out[it.Artefact.ID] = true
		}
		return out
	}
	folderIDs := func() map[string]bool {
		resp, raw := doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/folders", nil, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var all []artv1.Folder
		require.NoError(t, json.Unmarshal(raw, &all))
		out := map[string]bool{}
		for _, f := range all {
			out[f.ID] = true
		}
		return out
	}

	keep := mkFolder("Keep", nil)
	keptArt := mkArtefact("kept", &keep)
	doomed := mkFolder("Doomed", nil)
	child := mkFolder("Child", &doomed)
	inDoomed := mkArtefact("in doomed", &doomed)
	inChild := mkArtefact("in child", &child)

	t.Run("an unknown contents value is refused", func(t *testing.T) {
		resp, raw := doJSON(t, alice, http.MethodDelete, env.backendURL+"/api/v1/folders/"+doomed+"?contents=purge", nil, nil)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))
		assert.True(t, folderIDs()[doomed])
	})

	t.Run("another user cannot delete the folder or its artefacts", func(t *testing.T) {
		resp, _ := doJSON(t, bob, http.MethodDelete, env.backendURL+"/api/v1/folders/"+doomed+"?contents=delete", nil, nil)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
		assert.Equal(t, http.StatusOK, status(alice, inDoomed))
		assert.Equal(t, http.StatusOK, status(alice, inChild))
	})

	t.Run("deleting with its contents trashes the artefacts of the folder and its subfolders", func(t *testing.T) {
		resp, raw := doJSON(t, alice, http.MethodDelete, env.backendURL+"/api/v1/folders/"+doomed+"?contents=delete", nil, nil)
		require.Equal(t, http.StatusNoContent, resp.StatusCode, string(raw))
		assert.Equal(t, http.StatusNotFound, status(alice, inDoomed))
		assert.Equal(t, http.StatusNotFound, status(alice, inChild))
		tr := trashed()
		assert.True(t, tr[inDoomed])
		assert.True(t, tr[inChild])
		ids := folderIDs()
		assert.False(t, ids[doomed])
		assert.False(t, ids[child])
		assert.True(t, ids[keep])
		assert.Equal(t, http.StatusOK, status(alice, keptArt))
		assert.False(t, tr[keptArt])
	})

	t.Run("restoring a trashed artefact brings it back at the root", func(t *testing.T) {
		resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/trash/"+inChild+"/restore", nil, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		resp, raw = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+inChild, nil, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var d artv1.ArtefactDetail
		require.NoError(t, json.Unmarshal(raw, &d))
		assert.Nil(t, d.Artefact.FolderID)
	})

	t.Run("deleting without contents keeps the artefacts at the root", func(t *testing.T) {
		resp, raw := doJSON(t, alice, http.MethodDelete, env.backendURL+"/api/v1/folders/"+keep, nil, nil)
		require.Equal(t, http.StatusNoContent, resp.StatusCode, string(raw))
		assert.Equal(t, http.StatusOK, status(alice, keptArt))
		assert.False(t, trashed()[keptArt])
	})
}
