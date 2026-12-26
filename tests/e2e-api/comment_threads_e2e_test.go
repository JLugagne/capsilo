package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommentThreadsE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")

	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Spec", Files: []artv1.FileInput{{Path: "index.html", Content: "<p>hello world</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var art artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &art))
	base := env.backendURL + "/api/v1/artefacts/" + art.Artefact.ID
	resp, raw = doJSON(t, alice, http.MethodPut, base+"/shares", artv1.SetShareRequest{PrincipalType: "user", Principal: "bob@corp.io", Role: "read"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

	resp, raw = doJSON(t, alice, http.MethodPost, base+"/comments", map[string]any{
		"body": "Is this right?", "anchor_data": map[string]any{"kind": "text", "quote": "hello"},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var root artv1.Comment
	require.NoError(t, json.Unmarshal(raw, &root))

	resp, raw = doJSON(t, bob, http.MethodPost, base+"/comments/"+root.ID+"/replies", artv1.ReplyCommentRequest{Body: "Yes"}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var reply artv1.Comment
	require.NoError(t, json.Unmarshal(raw, &reply))
	require.NotNil(t, reply.ParentID)
	assert.Equal(t, root.ID, *reply.ParentID)
	assert.Nil(t, reply.AnchorData)

	resp, _ = doJSON(t, alice, http.MethodPost, base+"/comments/"+reply.ID+"/replies", artv1.ReplyCommentRequest{Body: "nested"}, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "threads are one level deep")

	isErr, text := mcpTool(t, env, mintPAT(t, env, alice), "reply_comment", map[string]any{"artefact_id": art.Artefact.ID, "comment_id": root.ID, "body": "Thanks"})
	require.False(t, isErr, text)
	assert.Contains(t, text, `"parent_id":"`+root.ID+`"`)

	resp, raw = doJSON(t, alice, http.MethodPatch, base+"/comments/"+reply.ID, map[string]any{"resolved": true}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var resolved artv1.Comment
	require.NoError(t, json.Unmarshal(raw, &resolved))
	assert.Equal(t, root.ID, resolved.ID, "resolving a reply resolves the thread root")
	assert.True(t, resolved.Resolved)

	resp, raw = doJSON(t, bob, http.MethodGet, base+"/comments", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var list []artv1.Comment
	require.NoError(t, json.Unmarshal(raw, &list))
	require.Len(t, list, 3)
	assert.Nil(t, list[0].ParentID)
	assert.True(t, list[0].Resolved)
	for _, c := range list[1:] {
		require.NotNil(t, c.ParentID)
		assert.Equal(t, root.ID, *c.ParentID)
	}

	resp, _ = doJSON(t, alice, http.MethodDelete, base+"/comments/"+root.ID, nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	resp, raw = doJSON(t, alice, http.MethodGet, base+"/comments", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "[]", string(raw[:2]), "deleting a thread root deletes its replies")
}
