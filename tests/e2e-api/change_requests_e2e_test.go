package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChangeRequestLifecycleE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")
	carol := devLogin(t, env, "carol@corp.io")
	mallory := devLogin(t, env, "mallory@corp.io")

	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Landing", Files: []artv1.FileInput{{Path: "index.html", Content: "<h1>Welcome to our product</h1>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var art artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &art))
	id := art.Artefact.ID
	base := env.backendURL + "/api/v1/artefacts/" + id
	for email, role := range map[string]string{"bob@corp.io": "read", "carol@corp.io": "editor"} {
		resp, raw = doJSON(t, alice, http.MethodPut, base+"/shares", artv1.SetShareRequest{PrincipalType: "user", Principal: email, Role: role}, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	}

	hostile := `<img src=x onerror=alert(1)> make it shorter`
	resp, raw = doJSON(t, bob, http.MethodPost, base+"/comments", map[string]any{
		"kind": "request", "body": hostile, "anchor_data": map[string]any{"kind": "text", "quote": "Welcome"},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var req artv1.Comment
	require.NoError(t, json.Unmarshal(raw, &req))
	assert.Equal(t, "request", req.Kind)
	require.NotNil(t, req.Request)
	assert.Equal(t, "open", req.Request.Status)
	assert.Equal(t, "any_agent", req.Request.Assignee)
	assert.Equal(t, hostile, req.Body)
	reqURL := base + "/comments/" + req.ID + "/request"

	resp, raw = doJSON(t, bob, http.MethodPost, base+"/comments", map[string]any{"kind": "request", "body": "x", "assignee": "carol@corp.io"}, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "readers cannot assign a user: "+string(raw))
	resp, raw = doJSON(t, alice, http.MethodPost, base+"/comments", map[string]any{"kind": "request", "body": "x", "assignee": "bob@corp.io"}, nil)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), "INVALID_ASSIGNEE")
	resp, _ = doJSON(t, alice, http.MethodPost, base+"/comments", map[string]any{"kind": "task", "body": "x"}, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	resp, _ = doJSON(t, mallory, http.MethodPost, reqURL+"/claim", nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "strangers cannot see the artefact")
	resp, _ = doJSON(t, mallory, http.MethodPost, base+"/comments", map[string]any{"kind": "request", "body": "x"}, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	for _, step := range []string{"/claim", "/reopen"} {
		resp, _ = doJSON(t, bob, http.MethodPost, reqURL+step, nil, nil)
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, "a reader cannot "+step)
	}
	resp, _ = doJSON(t, bob, http.MethodPost, reqURL+"/decline", map[string]any{"reason": "no"}, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp, _ = doJSON(t, alice, http.MethodPatch, base+"/comments/"+req.ID, map[string]any{"resolved": true}, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "plain resolve is refused for requests")

	token := mintPAT(t, env, carol)
	isErr, text := mcpTool(t, env, token, "list_change_requests", map[string]any{"artefact_id": id})
	require.False(t, isErr, text)
	assert.Contains(t, text, `"id":"`+req.ID+`"`)
	assert.Contains(t, text, "onerror=alert(1)", "the body is returned verbatim as data")
	isErr, text = mcpTool(t, env, token, "claim_change_request", map[string]any{"artefact_id": id, "comment_id": req.ID})
	require.False(t, isErr, text)
	assert.Contains(t, text, `"status":"in_progress"`)

	isErr, text = mcpTool(t, env, token, "complete_change_request", map[string]any{"artefact_id": id, "comment_id": req.ID, "resolved_version": 9})
	assert.True(t, isErr, "an unpublished version cannot complete a request")
	assert.Contains(t, text, "INVALID_RESOLVED_VERSION")
	isErr, text = mcpTool(t, env, token, "edit_artefact_file", map[string]any{
		"artefact_id": id, "path": "index.html", "old_string": "Welcome to our product", "new_string": "Welcome",
	})
	require.False(t, isErr, text)
	isErr, text = mcpTool(t, env, token, "complete_change_request", map[string]any{"artefact_id": id, "comment_id": req.ID, "resolved_version": 2})
	require.False(t, isErr, text)
	assert.Contains(t, text, `"status":"done"`)
	assert.Contains(t, text, `"resolved_version":2`)

	isErr, text = mcpTool(t, env, token, "list_change_requests", map[string]any{})
	require.False(t, isErr, text)
	assert.NotContains(t, text, req.ID, "done requests leave the agent inbox")
	isErr, text = mcpTool(t, env, token, "list_change_requests", map[string]any{"artefact_id": id, "status": "done"})
	require.False(t, isErr, text)
	assert.Contains(t, text, `"resolved_version":2`, "done requests are opt-in history")

	resp, raw = doJSON(t, bob, http.MethodGet, base+"/comments", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var list []artv1.Comment
	require.NoError(t, json.Unmarshal(raw, &list))
	require.Len(t, list, 2)
	assert.True(t, list[0].Resolved)
	require.NotNil(t, list[0].Request.ResolvedVersion)
	assert.Equal(t, 2, *list[0].Request.ResolvedVersion)
	assert.Equal(t, "Done in version 2", list[1].Body)
	require.NotNil(t, list[1].ParentID)

	resp, raw = doJSON(t, bob, http.MethodGet, env.backendURL+"/api/v1/notifications", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), "change_request.done")

	resp, raw = doJSON(t, alice, http.MethodGet, base+"/events", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), "request.claim")
	assert.Contains(t, string(raw), "request.done")
	assert.NotContains(t, string(raw), "onerror", "events carry no request text")

	resp, raw = doJSON(t, carol, http.MethodPost, reqURL+"/reopen", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var reopened artv1.Comment
	require.NoError(t, json.Unmarshal(raw, &reopened))
	assert.Equal(t, "open", reopened.Request.Status)
	assert.False(t, reopened.Resolved)

	resp, raw = doJSON(t, bob, http.MethodPost, reqURL+"/withdraw", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var withdrawn artv1.Comment
	require.NoError(t, json.Unmarshal(raw, &withdrawn))
	assert.Equal(t, "declined", withdrawn.Request.Status)
	assert.Equal(t, "Withdrawn by the author", withdrawn.Request.StatusReason)

	resp, raw = doJSON(t, carol, http.MethodPost, base+"/comments", map[string]any{"kind": "request", "body": "again", "assignee": "alice@corp.io"}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var assigned artv1.Comment
	require.NoError(t, json.Unmarshal(raw, &assigned))
	assert.Equal(t, "alice", assigned.Request.AssigneeName)
	resp, raw = doJSON(t, carol, http.MethodPatch, base+"/comments/"+assigned.ID+"/request", map[string]any{"assignee": "any_agent"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, carol, http.MethodPost, base+"/comments/"+assigned.ID+"/request/decline", map[string]any{"reason": ""}, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), "REQUEST_REASON_REQUIRED")

	isErr, text = mcpTool(t, env, token, "list_change_requests", map[string]any{"artefact_id": id, "status": "declined"})
	require.False(t, isErr, text)
	assert.Contains(t, text, `"status_reason":"Withdrawn by the author"`)

	resp, raw = doJSON(t, carol, http.MethodGet, base+"/assignee-candidates", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var candidates []artv1.AssigneeCandidate
	require.NoError(t, json.Unmarshal(raw, &candidates))
	var emails []string
	for _, c := range candidates {
		emails = append(emails, c.Email)
	}
	assert.ElementsMatch(t, []string{"alice@corp.io", "carol@corp.io"}, emails, "editors only: no readers")
	resp, raw = doJSON(t, carol, http.MethodGet, base+"/assignee-candidates?q=corp.io", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.NotContains(t, string(raw), "bob@corp.io")
	assert.NotContains(t, string(raw), "mallory@corp.io")
	resp, _ = doJSON(t, bob, http.MethodGet, base+"/assignee-candidates", nil, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp, _ = doJSON(t, mallory, http.MethodGet, base+"/assignee-candidates", nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	isErr, _ = mcpTool(t, env, mintPAT(t, env, bob), "claim_change_request", map[string]any{"artefact_id": id, "comment_id": assigned.ID})
	assert.True(t, isErr, "a reader's token cannot claim")
}
