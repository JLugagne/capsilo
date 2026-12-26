package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMCPMetadataUpdateKeepsOmittedFields(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	token := mintPAT(t, env, alice)

	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/folders", artv1.CreateFolderRequest{Name: "Reports"}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var folder artv1.Folder
	require.NoError(t, json.Unmarshal(raw, &folder))
	resp, raw = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Q4", Description: "Quarterly numbers", FolderID: &folder.ID,
		Files: []artv1.FileInput{{Path: "index.html", Content: "<h1>q4</h1>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &created))
	artID := created.Artefact.ID

	isErr, text := mcpTool(t, env, token, "update_artefact_metadata", map[string]any{"artefact_id": artID, "title": "Q4 final"})
	require.False(t, isErr, text)

	resp, raw = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+artID, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var got artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &got))
	assert.Equal(t, "Q4 final", got.Artefact.Title)
	assert.Equal(t, "Quarterly numbers", got.Artefact.Description, "an omitted description is kept")
	require.NotNil(t, got.Artefact.FolderID, "an omitted folder_id keeps the folder")
	assert.Equal(t, folder.ID, *got.Artefact.FolderID)

	isErr, text = mcpTool(t, env, token, "update_artefact_metadata", map[string]any{"artefact_id": artID, "folder_id": ""})
	require.False(t, isErr, text)
	resp, raw = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+artID, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	got = artv1.ArtefactDetail{}
	require.NoError(t, json.Unmarshal(raw, &got))
	assert.Nil(t, got.Artefact.FolderID, "an empty folder_id moves the artefact to the root")
	assert.Equal(t, "Q4 final", got.Artefact.Title)
}
