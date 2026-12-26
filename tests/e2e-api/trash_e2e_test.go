package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	idv1 "github.com/JLugagne/capsilo/pkg/identity/http/v1"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTrashAndRestoreE2E(t *testing.T) {
	env := startEnv(t)
	login := func(email string) *http.Client {
		c := newClient(t)
		resp, _ := doJSON(t, c, http.MethodPost, env.backendURL+"/auth/dev/login", idv1.DevLoginRequest{Email: email, DisplayName: email}, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		return c
	}
	alice := login("alice@corp.io")
	bob := login("bob@corp.io")

	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Doomed", DBEnabled: true,
		Files: []artv1.FileInput{{Path: "index.html", Content: "<h1>bye</h1>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &created))
	artID := created.Artefact.ID
	artURL := env.backendURL + "/api/v1/artefacts/" + artID

	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/db/collections/notes/documents/n1", map[string]any{"data": map[string]any{"keep": true}}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/public-access",
		map[string]any{"public_access": "contribute", "org_access": "none", "confirm_anonymous_write": true}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

	fe := &http.Client{}
	anonPut := func(id string) int {
		resp, _ := doJSON(t, fe, http.MethodPut, env.frontendURL+"/_r/"+id+"/_db/collections/votes/documents/v1",
			map[string]any{"data": map[string]any{"x": 1}},
			map[string]string{"Host": "app.localhost", "Origin": "http://app.localhost", "X-OA-Anon-Key": strings.Repeat("k", 43)})
		return resp.StatusCode
	}
	require.Equal(t, http.StatusOK, anonPut(artID))

	resp, raw = doJSON(t, bob, http.MethodDelete, artURL, nil, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "public contributors cannot delete: %s", raw)
	resp, raw = doJSON(t, alice, http.MethodDelete, artURL, nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, string(raw))

	resp, _ = doJSON(t, alice, http.MethodGet, artURL, nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "trashed artefacts are gone from the API")
	assert.Equal(t, anonPut(uuid.NewString()), anonPut(artID), "public access is cut immediately: the frontend pod treats it as unknown")
	resp, raw = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/artefacts", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.NotContains(t, string(raw), artID)

	resp, raw = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/trash", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var trash []artv1.TrashItem
	require.NoError(t, json.Unmarshal(raw, &trash))
	require.Len(t, trash, 1)
	assert.Equal(t, artID, trash[0].Artefact.ID)
	deleted, err := time.Parse(time.RFC3339, trash[0].DeletedAt)
	require.NoError(t, err)
	purge, err := time.Parse(time.RFC3339, trash[0].PurgeAt)
	require.NoError(t, err)
	assert.Equal(t, 30*24*time.Hour, purge.Sub(deleted))

	resp, raw = doJSON(t, bob, http.MethodGet, env.backendURL+"/api/v1/trash", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "[]", strings.TrimSpace(string(raw)))
	resp, _ = doJSON(t, bob, http.MethodPost, env.backendURL+"/api/v1/trash/"+artID+"/restore", nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "only the owner restores")
	resp, _ = doJSON(t, bob, http.MethodDelete, env.backendURL+"/api/v1/trash/"+artID, nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "only the owner purges")

	resp, raw = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/trash/"+artID+"/restore", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var restored artv1.ArtefactSummary
	require.NoError(t, json.Unmarshal(raw, &restored))
	assert.Equal(t, "none", restored.PublicAccess, "restoring never re-exposes the artefact")
	resp, raw = doJSON(t, alice, http.MethodGet, artURL+"/db/collections/notes/documents/n1", nil, nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode, "DocumentDB data survives the trash: %s", raw)

	resp, _ = doJSON(t, alice, http.MethodDelete, artURL, nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	resp, raw = doJSON(t, alice, http.MethodDelete, env.backendURL+"/api/v1/trash/"+artID, nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, string(raw))
	resp, _ = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/trash/"+artID+"/restore", nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "purged artefacts are gone for good")
	var rows int
	require.NoError(t, env.adminPool.QueryRow(t.Context(), `SELECT count(*) FROM artefacts_artefacts WHERE id = $1`, artID).Scan(&rows))
	assert.Zero(t, rows)
}

func TestEmptyTrashE2E(t *testing.T) {
	env := startEnv(t)
	login := func(email string) *http.Client {
		c := newClient(t)
		resp, _ := doJSON(t, c, http.MethodPost, env.backendURL+"/auth/dev/login", idv1.DevLoginRequest{Email: email, DisplayName: email}, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		return c
	}
	alice := login("alice@corp.io")
	bob := login("bob@corp.io")
	create := func(c *http.Client, title string, db bool) string {
		resp, raw := doJSON(t, c, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
			Title: title, DBEnabled: db,
			Files: []artv1.FileInput{{Path: "index.html", Content: "<p>x</p>"}},
		}, nil)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
		var d artv1.ArtefactDetail
		require.NoError(t, json.Unmarshal(raw, &d))
		return d.Artefact.ID
	}
	trash := func(c *http.Client, id string) {
		resp, raw := doJSON(t, c, http.MethodDelete, env.backendURL+"/api/v1/artefacts/"+id, nil, nil)
		require.Equal(t, http.StatusNoContent, resp.StatusCode, string(raw))
	}
	schemas := func(ids ...string) int {
		var n int
		require.NoError(t, env.adminPool.QueryRow(t.Context(), `SELECT count(*) FROM docdb_schemas WHERE artefact_id::text = ANY($1)`, ids).Scan(&n))
		return n
	}

	withDB := create(alice, "With DB", true)
	plain := create(alice, "Plain", false)
	live := create(alice, "Live", true)
	bobs := create(bob, "Bob's", true)
	trash(alice, withDB)
	trash(alice, plain)
	trash(bob, bobs)
	require.Equal(t, 3, schemas(withDB, live, bobs))

	resp, raw := doJSON(t, alice, http.MethodDelete, env.backendURL+"/api/v1/trash", nil, map[string]string{"Origin": "null"})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, string(raw))

	resp, raw = doJSON(t, alice, http.MethodDelete, env.backendURL+"/api/v1/trash", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var out artv1.EmptyTrashResponse
	require.NoError(t, json.Unmarshal(raw, &out))
	assert.Equal(t, 2, out.Purged)

	resp, raw = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/trash", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "[]", strings.TrimSpace(string(raw)))
	assert.Zero(t, schemas(withDB), "the trashed artefact's DocumentDB is dropped")
	assert.Equal(t, 1, schemas(live), "live artefacts keep their DocumentDB")
	assert.Equal(t, 1, schemas(bobs), "another user's trash is untouched")
	resp, _ = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+live, nil, nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	resp, raw = doJSON(t, bob, http.MethodGet, env.backendURL+"/api/v1/trash", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, string(raw), bobs)

	resp, raw = doJSON(t, alice, http.MethodDelete, env.backendURL+"/api/v1/trash", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	require.NoError(t, json.Unmarshal(raw, &out))
	assert.Zero(t, out.Purged)
}
