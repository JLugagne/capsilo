package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestForkE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")
	carol := devLogin(t, env, "carol@corp.io")

	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Board", Description: "Team board", DBEnabled: true, EntryFile: "board.html",
		Files: []artv1.FileInput{{Path: "board.html", Content: "<h1>board</h1>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var src artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &src))
	srcURL := env.backendURL + "/api/v1/artefacts/" + src.Artefact.ID
	assert.False(t, src.Artefact.AllowRemix)

	resp, raw = doJSON(t, alice, http.MethodPut, srcURL+"/db/collections/cards/documents/c1", map[string]any{"data": map[string]any{"t": "secret"}}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, alice, http.MethodPut, srcURL+"/db/rules", artv1.DocDBRules{Collections: map[string]string{"cards": "open"}}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, alice, http.MethodPut, srcURL+"/shares", artv1.SetShareRequest{PrincipalType: "user", Principal: "bob@corp.io", Role: "read"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

	resp, _ = doJSON(t, carol, http.MethodPost, srcURL+"/fork", nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "strangers cannot even see the source")
	resp, _ = doJSON(t, bob, http.MethodPost, srcURL+"/fork", nil, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "readers need allow_remix")

	isErr, text := mcpTool(t, env, mintPAT(t, env, alice), "update_artefact_metadata", map[string]any{"artefact_id": src.Artefact.ID, "allow_remix": true})
	require.False(t, isErr, text)
	assert.Contains(t, text, `"allow_remix":true`)
	assert.Contains(t, text, `"description":"Team board"`, "toggling remix keeps the other fields")

	resp, raw = doJSON(t, bob, http.MethodPost, srcURL+"/fork", artv1.ForkRequest{Title: "Bob's board"}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var fork artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &fork))
	assert.NotEqual(t, src.Artefact.ID, fork.Artefact.ID)
	assert.Equal(t, "Bob's board", fork.Artefact.Title)
	assert.Equal(t, "owner", fork.Artefact.Role)
	assert.Equal(t, "board.html", fork.Artefact.EntryFile)
	assert.Equal(t, 1, fork.Version.VersionNum)
	assert.Equal(t, "none", fork.Artefact.PublicAccess)
	require.NotNil(t, fork.Artefact.ForkedFrom)
	assert.Equal(t, src.Artefact.ID, *fork.Artefact.ForkedFrom)
	assert.True(t, fork.Artefact.DBEnabled)
	require.Len(t, fork.Files, 1)
	assert.Equal(t, "<h1>board</h1>", fork.Files[0].Content)

	forkURL := env.backendURL + "/api/v1/artefacts/" + fork.Artefact.ID
	resp, raw = doJSON(t, bob, http.MethodGet, forkURL+"/db/collections/cards/documents", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.NotContains(t, string(raw), "secret", "DocumentDB data never follows a fork")
	resp, raw = doJSON(t, bob, http.MethodGet, forkURL+"/db/rules", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), `"cards":"open"`, "DocumentDB rules follow the fork")
	resp, raw = doJSON(t, bob, http.MethodGet, forkURL+"/shares", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.NotContains(t, string(raw), "alice@corp.io", "shares never follow a fork")

	isErr, text = mcpTool(t, env, mintPAT(t, env, bob), "fork_artefact", map[string]any{"artefact_id": src.Artefact.ID})
	require.False(t, isErr, text)
	assert.Contains(t, text, "Board (fork)")
}
