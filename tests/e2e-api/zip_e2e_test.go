package e2eapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"testing"

	"github.com/JLugagne/capsilo/internal/pkg/zipbundle"
	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestZipExportAndImportE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")
	carol := devLogin(t, env, "carol@corp.io")

	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Q4 Report!",
		Files: []artv1.FileInput{{Path: "index.html", Content: "<h1>report</h1>"}, {Path: "css/app.css", Content: "h1{}"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var art artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &art))
	base := env.backendURL + "/api/v1/artefacts/" + art.Artefact.ID
	resp, raw = doJSON(t, alice, http.MethodPut, base+"/shares", artv1.SetShareRequest{PrincipalType: "user", Principal: "bob@corp.io", Role: "read"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

	type fetched struct {
		StatusCode int
		Header     http.Header
	}
	get := func(c *http.Client, u string) (fetched, []byte) {
		res, err := c.Get(u)
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()
		b, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		return fetched{StatusCode: res.StatusCode, Header: res.Header}, b
	}

	res, body := get(alice, base+"/versions/1/export.zip")
	require.Equal(t, http.StatusOK, res.StatusCode, string(body))
	assert.Equal(t, "application/zip", res.Header.Get("Content-Type"))
	assert.Equal(t, `attachment; filename="q4-report-v1.zip"`, res.Header.Get("Content-Disposition"))
	assert.Equal(t, "no-store", res.Header.Get("Cache-Control"))
	entries, err := zipbundle.Expand(body, zipbundle.Limits{MaxEntries: 10, MaxFileBytes: 1 << 20, MaxTotalBytes: 1 << 20})
	require.NoError(t, err)
	got := map[string]string{}
	for _, e := range entries {
		got[e.Path] = string(e.Content)
	}
	assert.Equal(t, map[string]string{"index.html": "<h1>report</h1>", "css/app.css": "h1{}"}, got)

	res, _ = get(bob, base+"/versions/1/export.zip")
	assert.Equal(t, http.StatusForbidden, res.StatusCode, "readers cannot export sources")
	res, _ = get(carol, base+"/versions/1/export.zip")
	assert.Equal(t, http.StatusNotFound, res.StatusCode)
	res, _ = get(alice, base+"/versions/9/export.zip")
	assert.Equal(t, http.StatusNotFound, res.StatusCode)

	isErr, text := mcpTool(t, env, mintPAT(t, env, alice), "create_upload_url", map[string]any{"title": "Imported"})
	require.False(t, isErr, text)
	var grant struct {
		UploadURL string `json:"upload_url"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &grant))
	u, err := url.Parse(grant.UploadURL)
	require.NoError(t, err)

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	w, err := mw.CreateFormFile("zip", "q4-report-v1.zip")
	require.NoError(t, err)
	_, _ = w.Write(body)
	require.NoError(t, mw.Close())
	req, err := http.NewRequest(http.MethodPost, env.backendURL+u.Path, &buf)
	require.NoError(t, err)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	up, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	upBody, _ := io.ReadAll(up.Body)
	_ = up.Body.Close()
	require.Equal(t, http.StatusCreated, up.StatusCode, string(upBody))
	var created artv1.UploadResponse
	require.NoError(t, json.Unmarshal(upBody, &created))
	require.Len(t, created.Files, 2)

	resp, raw = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+created.ArtefactID, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var imported artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &imported))
	assert.Equal(t, "Imported", imported.Artefact.Title)
	assert.Len(t, imported.Files, 2)
}
