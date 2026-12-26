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

func TestPresenceE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")

	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Board", Files: []artv1.FileInput{{Path: "index.html", Content: "<h1>board</h1>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var art artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &art))
	artID := art.Artefact.ID
	resp, raw = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/shares",
		artv1.SetShareRequest{PrincipalType: "user", Principal: "bob@corp.io", Role: "read"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

	wsURL := "ws" + strings.TrimPrefix(env.frontendURL, "http") + "/_r/" + artID + "/_ws"
	aliceWS, aliceReady := dialFeedReady(t, wsURL, map[string]string{"token": openTab(t, env, alice, artID)})
	aliceSelf := aliceReady["self"].(map[string]any)
	assert.Equal(t, "alice", aliceSelf["name"], "presence never exposes the email")
	assert.NotContains(t, string(mustJSON(t, aliceReady)), "alice@corp.io")
	assert.Equal(t, "presence_sync", readFeed(t, aliceWS)["type"])

	bobWS, bobReady := dialFeedReady(t, wsURL, map[string]string{"token": openTab(t, env, bob, artID)})
	bobID := bobReady["self"].(map[string]any)["id"]
	sync := readFeed(t, bobWS)
	require.Equal(t, "presence_sync", sync["type"])
	require.Len(t, sync["peers"], 1)
	assert.Equal(t, "alice", sync["peers"].([]any)[0].(map[string]any)["name"])
	joined := readFeed(t, aliceWS)
	assert.Equal(t, "presence_join", joined["type"])
	assert.Equal(t, bobID, joined["peer"].(map[string]any)["id"])

	require.NoError(t, bobWS.WriteJSON(map[string]any{"type": "presence", "state": map[string]any{"cursor": map[string]any{"x": 10, "y": 20}}}))
	upd := readFeed(t, aliceWS)
	assert.Equal(t, "presence_update", upd["type"])
	assert.Equal(t, bobID, upd["id"])
	assert.Equal(t, map[string]any{"cursor": map[string]any{"x": float64(10), "y": float64(20)}}, upd["state"])

	require.NoError(t, aliceWS.WriteJSON(map[string]any{"type": "broadcast", "data": map[string]any{"emoji": "🎉"}}))
	msg := readFeed(t, bobWS)
	assert.Equal(t, "broadcast", msg["type"])
	assert.Equal(t, aliceSelf["id"], msg["from"])

	require.NoError(t, aliceWS.WriteJSON(map[string]any{"type": "broadcast", "data": strings.Repeat("x", 5000)}))
	rejected := readFeed(t, aliceWS)
	assert.Equal(t, "BROADCAST_REJECTED", rejected["code"])

	resp, raw = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/public-access",
		map[string]any{"public_access": "read", "org_access": "none"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	guestWS, guestReady := dialFeedReady(t, wsURL, map[string]string{"anon_key": strings.Repeat("k", 40)})
	guest := guestReady["self"].(map[string]any)
	assert.Equal(t, true, guest["anonymous"])
	assert.Regexp(t, `^Guest \d{4}$`, guest["name"])
	assert.Len(t, readFeed(t, guestWS)["peers"], 2)
	assert.Equal(t, "presence_join", readFeed(t, aliceWS)["type"])

	require.NoError(t, bobWS.Close())
	left := readFeed(t, aliceWS)
	assert.Equal(t, map[string]any{"type": "presence_leave", "id": bobID}, left)
}

func dialFeedReady(t *testing.T, wsURL string, auth map[string]string) (*websocketConn, map[string]any) {
	t.Helper()
	conn := dialRaw(t, wsURL)
	msg := map[string]string{"type": "auth"}
	for k, v := range auth {
		msg[k] = v
	}
	require.NoError(t, conn.WriteJSON(msg))
	ready := readFeed(t, conn)
	require.Equal(t, "ready", ready["type"], ready)
	return conn, ready
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return b
}
