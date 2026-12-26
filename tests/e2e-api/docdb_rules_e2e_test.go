package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	idv1 "github.com/JLugagne/capsilo/pkg/identity/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocDBCollectionRulesE2E(t *testing.T) {
	env := startEnv(t)
	alice := newClient(t)
	resp, _ := doJSON(t, alice, http.MethodPost, env.backendURL+"/auth/dev/login", idv1.DevLoginRequest{
		Email: "alice@corp.io", DisplayName: "Alice",
	}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Poll", DBEnabled: true,
		Files: []artv1.FileInput{
			{Path: "index.html", Content: "<h1>poll</h1>"},
			{Path: "artefact.json", Content: `{"docdb":{"rules":{"collections":{"log":"append_only"}}}}`},
		},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &created))
	artID := created.Artefact.ID
	for _, w := range created.Warnings {
		assert.NotContains(t, w.Code, "MANIFEST", "owner manifest must apply cleanly: %+v", w)
	}

	resp, raw = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+artID+"/db/rules", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var rules artv1.DocDBRules
	require.NoError(t, json.Unmarshal(raw, &rules))
	assert.Equal(t, "owner_write", rules.Default)
	assert.Equal(t, "append_only", rules.Collections["log"])

	resp, raw = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/public-access",
		map[string]any{"public_access": "contribute", "org_access": "none", "confirm_anonymous_write": true}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

	fe := &http.Client{}
	anonKeyA := strings.Repeat("a", 43)
	anonKeyB := strings.Repeat("b", 43)
	anonPut := func(col, id, key string) (int, string) {
		headers := map[string]string{"Host": "app.localhost", "Origin": "http://app.localhost"}
		if key != "" {
			headers["X-OA-Anon-Key"] = key
		}
		resp, raw := doJSON(t, fe, http.MethodPut, env.frontendURL+"/_r/"+artID+"/_db/collections/"+col+"/documents/"+id,
			map[string]any{"data": map[string]any{"choice": "a"}}, headers)
		return resp.StatusCode, string(raw)
	}

	code, body := anonPut("votes", "v1", anonKeyA)
	require.Equal(t, http.StatusOK, code, body)
	assert.Contains(t, body, `"mine":true`)
	code, body = anonPut("votes", "v1", anonKeyA)
	require.Equal(t, http.StatusOK, code, "the same tab may update its own vote: %s", body)
	code, body = anonPut("votes", "v1", anonKeyB)
	assert.Equal(t, http.StatusForbidden, code)
	assert.Contains(t, body, "DOCDB_POLICY_DENIED", "another visitor cannot overwrite the vote")
	code, _ = anonPut("votes", "v1", "")
	assert.Equal(t, http.StatusForbidden, code, "nor an anonymous visitor without identity")

	code, _ = anonPut("log", "e1", anonKeyA)
	require.Equal(t, http.StatusOK, code)
	code, _ = anonPut("log", "e1", anonKeyA)
	assert.Equal(t, http.StatusForbidden, code, "append_only forbids updates")

	resp, raw = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/db/rules",
		artv1.DocDBRules{Default: "open"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	code, body = anonPut("votes", "v1", anonKeyB)
	assert.Equal(t, http.StatusOK, code, "open collections accept any contributor: %s", body)

	resp, raw = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/db/rules",
		artv1.DocDBRules{Default: "everyone"}, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))

	resp, raw = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+artID+"/db/collections/votes/documents", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), `"created_by":"anon:`, "owners see who wrote each document")
}
