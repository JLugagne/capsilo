package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocDBChangeFeedE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")
	carol := devLogin(t, env, "carol@corp.io")

	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Poll", DBEnabled: true, Files: []artv1.FileInput{{Path: "index.html", Content: "<h1>poll</h1>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var art artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &art))
	artID := art.Artefact.ID
	base := env.backendURL + "/api/v1/artefacts/" + artID
	resp, raw = doJSON(t, alice, http.MethodPut, base+"/db/rules", artv1.DocDBRules{Collections: map[string]string{"answers": "read_own"}}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	for email, role := range map[string]string{"bob@corp.io": "contribute", "carol@corp.io": "read"} {
		resp, raw = doJSON(t, alice, http.MethodPut, base+"/shares", artv1.SetShareRequest{PrincipalType: "user", Principal: email, Role: role}, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	}

	bobTab := openTab(t, env, bob, artID)
	bobFeed := dialFeed(t, env, artID, map[string]string{"token": bobTab})
	carolFeed := dialFeed(t, env, artID, map[string]string{"token": openTab(t, env, carol, artID)})
	for _, c := range []*websocket.Conn{bobFeed, carolFeed} {
		sendFeed(t, c,
			map[string]any{"type": "subscribe", "collection": "answers"},
			map[string]any{"type": "subscribe", "collection": "votes"},
		)
	}

	resp, raw = doJSON(t, alice, http.MethodPut, base+"/db/collections/answers/documents/a1", map[string]any{"data": map[string]any{"pick": "A"}}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, &http.Client{}, http.MethodPut, env.frontendURL+"/_r/"+artID+"/_db/collections/answers/documents/b1",
		map[string]any{"data": map[string]any{"pick": "B"}},
		map[string]string{"Host": e2eAppHost, "Origin": "http://" + e2eAppHost, "Authorization": "Bearer " + bobTab})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, alice, http.MethodPut, base+"/db/collections/votes/documents/v1", map[string]any{"data": map[string]any{"n": 1}}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

	got := readDocEvent(t, bobFeed)
	assert.Equal(t, "doc_changed", got["type"])
	assert.Equal(t, "b1", got["id"], "read_own hides alice's answer from bob, so his own write comes first")
	doc := got["document"].(map[string]any)
	assert.Equal(t, true, doc["mine"])
	assert.Equal(t, map[string]any{"pick": "B"}, doc["data"])
	assert.NotContains(t, doc, "created_by")

	for _, c := range []*websocket.Conn{bobFeed, carolFeed} {
		got = readDocEvent(t, c)
		assert.Equal(t, "v1", got["id"], "readers never see read_own answers")
		assert.Equal(t, "put", got["op"])
		assert.Equal(t, false, got["document"].(map[string]any)["mine"])
	}
	resp, raw = doJSON(t, alice, http.MethodDelete, base+"/db/collections/votes/documents/v1", nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, string(raw))
	for _, c := range []*websocket.Conn{bobFeed, carolFeed} {
		got = readDocEvent(t, c)
		assert.Equal(t, map[string]any{"type": "doc_changed", "collection": "votes", "id": "v1", "op": "delete"}, got)
	}

	sendFeed(t, carolFeed, map[string]any{"type": "unsubscribe", "collection": "votes"})
	resp, raw = doJSON(t, alice, http.MethodPut, base+"/db/collections/votes/documents/v2", map[string]any{"data": map[string]any{"n": 2}}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Equal(t, "v2", readDocEvent(t, bobFeed)["id"])
	sendFeed(t, carolFeed)
}
