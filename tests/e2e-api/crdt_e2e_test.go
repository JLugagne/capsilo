package e2eapi_test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSharedDocumentRelayE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")

	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Whiteboard", Files: []artv1.FileInput{{Path: "index.html", Content: "<h1>board</h1>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var art artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &art))
	artID := art.Artefact.ID
	resp, raw = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/shares",
		artv1.SetShareRequest{PrincipalType: "user", Principal: "bob@corp.io", Role: "read"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

	aliceTab := openTab(t, env, alice, artID)
	bobTab := openTab(t, env, bob, artID)
	base := env.frontendURL + "/_r/" + artID + "/_db/crdt/"
	hdr := func(tok string) map[string]string {
		h := map[string]string{"Host": e2eAppHost, "Origin": "http://" + e2eAppHost}
		if tok != "" {
			h["Authorization"] = "Bearer " + tok
		}
		return h
	}
	plain := &http.Client{}

	bobWS := dialFeed(t, env, artID, map[string]string{"token": bobTab})
	require.NoError(t, bobWS.WriteJSON(map[string]any{"type": "crdt_subscribe", "doc": "board"}))
	assert.Equal(t, map[string]any{"type": "crdt_subscribed", "doc": "board"}, readDocEvent(t, bobWS))

	resp, raw = doJSON(t, plain, http.MethodPost, base+"board/updates", map[string]any{"update": base64.StdEncoding.EncodeToString([]byte("u1"))}, hdr(aliceTab))
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.JSONEq(t, `{"seq":1,"compact":false}`, string(raw))

	evt := readDocEvent(t, bobWS)
	assert.Equal(t, "crdt_update", evt["type"])
	assert.Equal(t, float64(1), evt["seq"])
	assert.Equal(t, base64.StdEncoding.EncodeToString([]byte("u1")), evt["update"])

	resp, raw = doJSON(t, plain, http.MethodPost, base+"board/updates", map[string]any{"update": "dTI="}, hdr(bobTab))
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "read viewers only receive updates: %s", raw)

	resp, raw = doJSON(t, plain, http.MethodGet, base+"board?since=0", nil, hdr(bobTab))
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var st struct {
		Snapshot []byte `json:"snapshot"`
		HeadSeq  int64  `json:"head_seq"`
		Updates  []struct {
			Seq    int64  `json:"seq"`
			Update []byte `json:"update"`
		} `json:"updates"`
	}
	require.NoError(t, json.Unmarshal(raw, &st))
	assert.Equal(t, int64(1), st.HeadSeq)
	require.Len(t, st.Updates, 1)
	assert.Equal(t, []byte("u1"), st.Updates[0].Update)

	resp, raw = doJSON(t, plain, http.MethodPut, base+"board/snapshot", map[string]any{"snapshot": base64.StdEncoding.EncodeToString([]byte("snap")), "upto_seq": 1}, hdr(aliceTab))
	require.Equal(t, http.StatusNoContent, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, plain, http.MethodPut, base+"board/snapshot", map[string]any{"snapshot": "eA==", "upto_seq": 1}, hdr(aliceTab))
	assert.Equal(t, http.StatusConflict, resp.StatusCode)
	assert.Contains(t, string(raw), "CRDT_SNAPSHOT_STALE")

	resp, raw = doJSON(t, plain, http.MethodGet, base+"board", nil, hdr(aliceTab))
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	st.Snapshot, st.Updates = nil, nil
	require.NoError(t, json.Unmarshal(raw, &st))
	assert.Equal(t, []byte("snap"), st.Snapshot)
	assert.Empty(t, st.Updates)

	resp, _ = doJSON(t, plain, http.MethodGet, base+"bad.name", nil, hdr(aliceTab))
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	big := base64.StdEncoding.EncodeToString(make([]byte, 1<<20+1))
	resp, raw = doJSON(t, plain, http.MethodPost, base+"board/updates", map[string]any{"update": big}, hdr(aliceTab))
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Contains(t, string(raw), "CRDT_TOO_LARGE")

	nullOrigin := hdr(aliceTab)
	nullOrigin["Origin"] = "null"
	resp, _ = doJSON(t, plain, http.MethodPost, base+"board/updates", map[string]any{"update": "dTI="}, nullOrigin)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "sandboxed frames never reach the relay directly")

	resp, _ = doJSON(t, plain, http.MethodGet, base+"board", nil, hdr(""))
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, "private artefacts need a tab token")

	artefactHost := hdr(aliceTab)
	artefactHost["Host"] = strings.ToLower(artID) + ".usercontent.localhost:8080"
	resp, _ = doJSON(t, plain, http.MethodGet, base+"board", nil, artefactHost)
	assert.NotEqual(t, http.StatusOK, resp.StatusCode, "the relay is never served on an artefact host")
}
