package e2eapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var visitorPNG = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 64)...)

type visitorSession struct {
	asset string
	tab   string
}

type visitorFileDTO struct {
	ID            string `json:"id"`
	Bucket        string `json:"bucket"`
	Name          string `json:"name"`
	ContentType   string `json:"content_type"`
	Size          int64  `json:"size"`
	SHA256        string `json:"sha256"`
	Mine          bool   `json:"mine"`
	CreatedByName string `json:"created_by_name"`
}

type visitorFileListDTO struct {
	Items []visitorFileDTO `json:"items"`
	Total int64            `json:"total"`
}

func openVisitorSession(t *testing.T, env *testEnv, c *http.Client, artID string) visitorSession {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodPost, env.backendURL+"/api/v1/artefacts/"+artID+"/render-ticket", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var tk artv1.RenderTicketResponse
	require.NoError(t, json.Unmarshal(raw, &tk))
	resp, raw = doJSON(t, &http.Client{}, http.MethodPost, env.frontendURL+"/_r/"+artID+"/_auth/exchange",
		map[string]string{"ticket": tk.Ticket},
		map[string]string{"Host": e2eAppHost, "Origin": "http://" + e2eAppHost})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var ex struct {
		AssetToken   string `json:"asset_token"`
		TabToken     string `json:"tab_token"`
		FileMaxBytes int64  `json:"file_max_bytes"`
	}
	require.NoError(t, json.Unmarshal(raw, &ex))
	require.NotEmpty(t, ex.TabToken)
	assert.Equal(t, int64(256<<10), ex.FileMaxBytes, "the exchange tells the Host Shell the upload cap")
	return visitorSession{asset: ex.AssetToken, tab: ex.TabToken}
}

type rawResponse struct {
	StatusCode int
	Header     http.Header
	cookies    []*http.Cookie
}

func (r rawResponse) Cookies() []*http.Cookie { return r.cookies }

func rawRequest(t *testing.T, method, target string, body []byte, headers map[string]string) (rawResponse, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, target, bytes.NewReader(body))
	require.NoError(t, err)
	for k, v := range headers {
		if strings.EqualFold(k, "Host") {
			req.Host = v
		} else {
			req.Header.Set(k, v)
		}
	}
	resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return rawResponse{StatusCode: resp.StatusCode, Header: resp.Header, cookies: resp.Cookies()}, raw
}

func appHostHeaders(tab string, extra map[string]string) map[string]string {
	h := map[string]string{"Host": e2eAppHost, "Origin": "http://" + e2eAppHost}
	if tab != "" {
		h["Authorization"] = "Bearer " + tab
	}
	for k, v := range extra {
		h[k] = v
	}
	return h
}

func uploadVisitorFile(t *testing.T, env *testEnv, artID, tab, bucket, name string, data []byte) (int, visitorFileDTO, string) {
	t.Helper()
	resp, raw := rawRequest(t, http.MethodPost, env.frontendURL+"/_r/"+artID+"/_files/"+bucket, data,
		appHostHeaders(tab, map[string]string{"X-OA-File-Name": url.PathEscape(name)}))
	assert.Empty(t, resp.Cookies(), "file APIs never set cookies")
	var f visitorFileDTO
	if resp.StatusCode == http.StatusCreated {
		require.NoError(t, json.Unmarshal(raw, &f))
	}
	return resp.StatusCode, f, string(raw)
}

func listVisitorFilesRender(t *testing.T, env *testEnv, artID, tab, bucket, query string) (int, visitorFileListDTO) {
	t.Helper()
	resp, raw := rawRequest(t, http.MethodGet, env.frontendURL+"/_r/"+artID+"/_files/"+bucket+query, nil, appHostHeaders(tab, nil))
	var l visitorFileListDTO
	if resp.StatusCode == http.StatusOK {
		require.NoError(t, json.Unmarshal(raw, &l))
	}
	return resp.StatusCode, l
}

func serveVisitorFile(t *testing.T, env *testEnv, artID, token, fileID string, extra map[string]string) (rawResponse, []byte) {
	t.Helper()
	h := map[string]string{"Host": artID + ".usercontent.localhost:8080", "Sec-Fetch-Dest": "image"}
	for k, v := range extra {
		h[k] = v
	}
	return rawRequest(t, http.MethodGet, env.frontendURL+"/t/"+token+"/_files/"+fileID, nil, h)
}

func errorCode(raw string) string {
	var e struct {
		Code  string `json:"code"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal([]byte(raw), &e)
	if e.Error.Code != "" {
		return e.Error.Code
	}
	return e.Code
}

func TestVisitorFilesLifecycleE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLoginGroups(t, env, "alice@corp.io", "owners", "visitors", "readers")
	bob := devLoginGroups(t, env, "bob@corp.io", "visitors")
	carol := devLoginGroups(t, env, "carol@corp.io", "visitors")
	eve := devLoginGroups(t, env, "eve@corp.io", "external")
	dave := devLoginGroups(t, env, "dave@corp.io", "readers")

	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Photo wall",
		Files: []artv1.FileInput{
			{Path: "index.html", Content: "<!doctype html><p>wall</p>"},
			{Path: "artefact.json", Content: `{"files":{"private":"read_own"}}`},
		},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &created))
	artID := created.Artefact.ID
	artURL := env.backendURL + "/api/v1/artefacts/" + artID
	assert.False(t, created.Artefact.UploadsEnabled, "uploads are off by default")

	resp, raw = doJSON(t, alice, http.MethodGet, artURL+"/visitor-files/rules", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var rules artv1.FileRules
	require.NoError(t, json.Unmarshal(raw, &rules))
	assert.Equal(t, "owner_write", rules.Default)
	assert.Equal(t, map[string]string{"private": "read_own"}, rules.Buckets, "artefact.json files rules apply on publish")

	for _, share := range []artv1.SetShareRequest{
		{PrincipalType: "group", Principal: "visitors", Role: "contribute"},
		{PrincipalType: "group", Principal: "readers", Role: "read"},
	} {
		resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/shares", share, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	}

	resp, _ = doJSON(t, eve, http.MethodPut, artURL+"/visitor-uploads", artv1.SetVisitorUploadsRequest{Enabled: true}, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "strangers never learn the artefact exists")
	resp, _ = doJSON(t, bob, http.MethodPut, artURL+"/visitor-uploads", artv1.SetVisitorUploadsRequest{Enabled: true}, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "contributors cannot turn uploads on")

	bobTab := openVisitorSession(t, env, bob, artID)
	code, _, body := uploadVisitorFile(t, env, artID, bobTab.tab, "photos", "a.png", visitorPNG)
	assert.Equal(t, http.StatusConflict, code)
	assert.Equal(t, "UPLOADS_DISABLED", errorCode(body))

	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/visitor-uploads", artv1.SetVisitorUploadsRequest{Enabled: true}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.JSONEq(t, `{"uploads_enabled":true}`, string(raw))

	resp, raw = doJSON(t, alice, http.MethodGet, artURL, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, string(raw), `"uploads_enabled":true`)

	code, png, body := uploadVisitorFile(t, env, artID, bobTab.tab, "photos", "été.png", visitorPNG)
	require.Equal(t, http.StatusCreated, code, body)
	assert.Equal(t, "image/png", png.ContentType)
	assert.Equal(t, "été.png", png.Name)
	assert.True(t, png.Mine)
	assert.Empty(t, png.CreatedByName, "visitors never see uploader names")

	code, txt, body := uploadVisitorFile(t, env, artID, bobTab.tab, "private", "notes.txt", []byte("hello world"))
	require.Equal(t, http.StatusCreated, code, body)
	assert.Equal(t, "text/plain; charset=utf-8", txt.ContentType)

	for name, data := range map[string][]byte{
		"x.svg":  []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"x.html": []byte("<!doctype html><script>alert(1)</script>"),
		"x.xml":  []byte(`<?xml version="1.0"?><a/>`),
		"x.png":  append([]byte("\x89PNG\r\n\x1a\n"), []byte("<script>alert(1)</script>")...),
		"x.bin":  {0x00, 0x01, 0x02, 0x03, 0xFE},
	} {
		code, _, body = uploadVisitorFile(t, env, artID, bobTab.tab, "photos", name, data)
		assert.Equal(t, http.StatusUnsupportedMediaType, code, name)
		assert.Equal(t, "UNSUPPORTED_FILE_TYPE", errorCode(body), name)
	}
	code, _, body = uploadVisitorFile(t, env, artID, bobTab.tab, "photos", "big.txt", bytes.Repeat([]byte("a"), 256<<10+1))
	assert.Equal(t, http.StatusRequestEntityTooLarge, code)
	assert.Equal(t, "FILE_TOO_LARGE", errorCode(body))
	code, _, _ = uploadVisitorFile(t, env, artID, bobTab.tab, "bad.bucket", "a.txt", []byte("x"))
	assert.Equal(t, http.StatusBadRequest, code)

	code, _, body = uploadVisitorFile(t, env, artID, "", "photos", "a.png", visitorPNG)
	assert.Equal(t, http.StatusUnauthorized, code)
	assert.Equal(t, "SIGN_IN_REQUIRED", errorCode(body))
	daveTab := openVisitorSession(t, env, dave, artID)
	code, _, _ = uploadVisitorFile(t, env, artID, daveTab.tab, "photos", "a.png", visitorPNG)
	assert.Equal(t, http.StatusForbidden, code, "readers never upload")

	carolTab := openVisitorSession(t, env, carol, artID)
	code, _, body = uploadVisitorFile(t, env, artID, carolTab.tab, "private", "carol.txt", []byte("carol's secret"))
	require.Equal(t, http.StatusCreated, code, body)

	code, list := listVisitorFilesRender(t, env, artID, carolTab.tab, "private", "")
	require.Equal(t, http.StatusOK, code)
	require.Len(t, list.Items, 1, "read_own buckets list the caller's own files only")
	assert.Equal(t, "carol.txt", list.Items[0].Name)
	code, list = listVisitorFilesRender(t, env, artID, daveTab.tab, "private", "")
	require.Equal(t, http.StatusOK, code)
	assert.Empty(t, list.Items)
	code, list = listVisitorFilesRender(t, env, artID, daveTab.tab, "photos", "")
	require.Equal(t, http.StatusOK, code)
	require.Len(t, list.Items, 1, "readers see open buckets")
	assert.False(t, list.Items[0].Mine)
	code, list = listVisitorFilesRender(t, env, artID, bobTab.tab, "photos", "?mine=true&limit=1")
	require.Equal(t, http.StatusOK, code)
	assert.Len(t, list.Items, 1)

	resp, raw = doJSON(t, alice, http.MethodGet, artURL+"/visitor-files?bucket=private", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var ownerList artv1.VisitorFileList
	require.NoError(t, json.Unmarshal(raw, &ownerList))
	assert.Len(t, ownerList.Items, 2, "owners bypass read_own")
	assert.NotEmpty(t, ownerList.Items[0].CreatedByName, "owners see uploaders")
	resp, raw = doJSON(t, alice, http.MethodGet, artURL+"/visitor-files/buckets", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), `"bucket":"private"`)
	assert.Contains(t, string(raw), `"policy":"read_own"`)
	resp, _ = doJSON(t, bob, http.MethodGet, artURL+"/visitor-files/buckets", nil, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp, _ = doJSON(t, eve, http.MethodGet, artURL+"/visitor-files?bucket=photos", nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	fresp, fbody := serveVisitorFile(t, env, artID, bobTab.asset, png.ID, nil)
	require.Equal(t, http.StatusOK, fresp.StatusCode, string(fbody))
	assert.Equal(t, visitorPNG, fbody)
	h := fresp.Header
	assert.Equal(t, "image/png", h.Get("Content-Type"))
	assert.Equal(t, "nosniff", h.Get("X-Content-Type-Options"))
	assert.Equal(t, "sandbox; default-src 'none'", h.Get("Content-Security-Policy"))
	assert.Equal(t, "same-origin", h.Get("Cross-Origin-Resource-Policy"))
	assert.Equal(t, "private, no-cache", h.Get("Cache-Control"))
	assert.Equal(t, `"`+png.SHA256+`"`, h.Get("ETag"))
	assert.Contains(t, h.Get("X-Robots-Tag"), "noindex")
	assert.Equal(t, "inline; filename*=UTF-8''%C3%A9t%C3%A9.png", h.Get("Content-Disposition"))
	assert.Empty(t, fresp.Cookies())

	fresp, _ = serveVisitorFile(t, env, artID, bobTab.asset, txt.ID, nil)
	require.Equal(t, http.StatusOK, fresp.StatusCode)
	assert.True(t, strings.HasPrefix(fresp.Header.Get("Content-Disposition"), "attachment;"), "text is always a download")

	fresp, _ = serveVisitorFile(t, env, artID, bobTab.asset, png.ID, map[string]string{"Sec-Fetch-Dest": "document"})
	assert.Equal(t, http.StatusSeeOther, fresp.StatusCode)
	assert.Equal(t, "http://app.localhost/a/"+artID, fresp.Header.Get("Location"))

	fresp, _ = serveVisitorFile(t, env, artID, carolTab.asset, txt.ID, nil)
	assert.Equal(t, http.StatusNotFound, fresp.StatusCode, "read_own is enforced when serving")
	fresp, _ = serveVisitorFile(t, env, artID, "public", png.ID, nil)
	assert.Equal(t, http.StatusUnauthorized, fresp.StatusCode, "private artefacts never serve files without a session")

	appResp, appBody := rawRequest(t, http.MethodGet, env.frontendURL+"/_r/"+artID+"/t/"+bobTab.asset+"/_files/"+png.ID, nil, map[string]string{"Host": e2eAppHost})
	assert.Equal(t, http.StatusNotFound, appResp.StatusCode)
	assert.NotContains(t, string(appBody), "PNG")
	cdnResp, cdnBody := rawRequest(t, http.MethodGet, env.frontendURL+"/t/"+bobTab.asset+"/_files/"+png.ID, nil, map[string]string{"Host": "cdn.usercontent.localhost:8080"})
	assert.Equal(t, http.StatusNotFound, cdnResp.StatusCode)
	assert.NotContains(t, string(cdnBody), "PNG")

	for _, origin := range []string{"null", "http://" + artID + ".usercontent.localhost:8080", "http://cdn.usercontent.localhost:8080", "https://evil.example"} {
		for _, c := range []struct{ method, path string }{
			{http.MethodPost, "/_files/photos"},
			{http.MethodGet, "/_files/photos"},
			{http.MethodGet, "/_files/photos/" + png.ID},
			{http.MethodDelete, "/_files/photos/" + png.ID},
		} {
			r, _ := rawRequest(t, c.method, env.frontendURL+"/_r/"+artID+c.path, []byte("hello"),
				map[string]string{"Host": e2eAppHost, "Origin": origin, "Authorization": "Bearer " + bobTab.tab})
			assert.Equal(t, http.StatusForbidden, r.StatusCode, "%s %s from %s", c.method, c.path, origin)
		}
	}

	resp, raw = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/me/usage", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var usage artv1.StorageUsage
	require.NoError(t, json.Unmarshal(raw, &usage))
	assert.Positive(t, usage.VisitorFilesBytes, "visitor files count toward the owner's usage")

	pat := mintPAT(t, env, alice)
	isErr, text := mcpTool(t, env, pat, "list_visitor_files", map[string]any{"artefact_id": artID, "bucket": "private"})
	require.False(t, isErr, text)
	assert.Contains(t, text, "carol.txt")
	isErr, text = mcpTool(t, env, pat, "read_visitor_file", map[string]any{"artefact_id": artID, "file_id": txt.ID})
	require.False(t, isErr, text)
	assert.Contains(t, text, "hello world")
	isErr, text = mcpTool(t, env, pat, "read_visitor_file", map[string]any{"artefact_id": artID, "file_id": png.ID})
	require.False(t, isErr, text)
	assert.Contains(t, text, "content_omitted")
	isErr, text = mcpTool(t, env, pat, "files_get_rules", map[string]any{"artefact_id": artID})
	require.False(t, isErr, text)
	assert.Contains(t, text, "read_own")

	r, _ := rawRequest(t, http.MethodDelete, env.frontendURL+"/_r/"+artID+"/_files/photos/"+png.ID, nil, appHostHeaders(carolTab.tab, nil))
	assert.Equal(t, http.StatusForbidden, r.StatusCode, "owner_write: contributors delete their own files only")

	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/visitor-uploads", artv1.SetVisitorUploadsRequest{Enabled: false}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	code, _, body = uploadVisitorFile(t, env, artID, bobTab.tab, "photos", "late.png", visitorPNG)
	assert.Equal(t, http.StatusConflict, code)
	assert.Equal(t, "UPLOADS_DISABLED", errorCode(body))
	r, _ = rawRequest(t, http.MethodDelete, env.frontendURL+"/_r/"+artID+"/_files/photos/"+png.ID, nil, appHostHeaders(bobTab.tab, nil))
	assert.Equal(t, http.StatusConflict, r.StatusCode, "visitors stop deleting once uploads are off")
	fresp, _ = serveVisitorFile(t, env, artID, bobTab.asset, png.ID, nil)
	assert.Equal(t, http.StatusOK, fresp.StatusCode, "existing files stay readable")
	resp, raw = doJSON(t, alice, http.MethodDelete, artURL+"/visitor-files/"+png.ID, nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, string(raw))
	fresp, _ = serveVisitorFile(t, env, artID, bobTab.asset, png.ID, nil)
	assert.Equal(t, http.StatusNotFound, fresp.StatusCode)
	resp, _ = doJSON(t, bob, http.MethodDelete, artURL+"/visitor-files/"+txt.ID, nil, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "REST deletion is editor+")

	resp, _ = doJSON(t, alice, http.MethodDelete, artURL, nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	fresp, _ = serveVisitorFile(t, env, artID, bobTab.asset, txt.ID, nil)
	assert.NotEqual(t, http.StatusOK, fresp.StatusCode, "trashed artefacts never serve files")
	code, _ = listVisitorFilesRender(t, env, artID, bobTab.tab, "private", "")
	assert.NotEqual(t, http.StatusOK, code, "trashed artefacts never list files")
	resp, _ = doJSON(t, alice, http.MethodGet, artURL+"/visitor-files?bucket=private", nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	resp, raw = doJSON(t, alice, http.MethodDelete, env.backendURL+"/api/v1/trash/"+artID, nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, string(raw))
	var rows int
	require.NoError(t, env.adminPool.QueryRow(t.Context(), `SELECT count(*) FROM artefacts_visitor_files WHERE artefact_id = $1`, artID).Scan(&rows))
	assert.Zero(t, rows, "purging an artefact deletes its visitor files")
}

func TestVisitorFilesDataQuotaE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLoginGroups(t, env, "alice@corp.io", "owners", "editors")
	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Quota", Files: []artv1.FileInput{{Path: "index.html", Content: "<p>q</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &created))
	artID := created.Artefact.ID
	resp, raw = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/visitor-uploads", artv1.SetVisitorUploadsRequest{Enabled: true}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	tab := openVisitorSession(t, env, alice, artID)

	chunk := bytes.Repeat([]byte("q"), 200<<10)
	code, _, body := uploadVisitorFile(t, env, artID, tab.tab, "data", "1.txt", chunk)
	require.Equal(t, http.StatusCreated, code, body)
	code, _, body = uploadVisitorFile(t, env, artID, tab.tab, "data", "2.txt", chunk)
	require.Equal(t, http.StatusCreated, code, body)
	code, _, body = uploadVisitorFile(t, env, artID, tab.tab, "data", "3.txt", chunk)
	assert.Equal(t, http.StatusRequestEntityTooLarge, code, "the 512 KiB data quota is shared by every upload")
	assert.Equal(t, "QUOTA_EXCEEDED", errorCode(body))

	quotaURL := env.backendURL + "/api/v1/artefacts/" + artID + "/data-quota"
	bob := devLoginGroups(t, env, "bob@corp.io", "editors")
	resp, raw = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/shares",
		artv1.SetShareRequest{PrincipalType: "group", Principal: "editors", Role: "editor"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, _ = doJSON(t, bob, http.MethodPut, quotaURL, artv1.SetDataQuotaRequest{MaxSizeBytes: 1 << 20}, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "the data quota is owner only")
	resp, raw = doJSON(t, alice, http.MethodPut, quotaURL, artv1.SetDataQuotaRequest{MaxSizeBytes: 3 << 20}, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "above the hard maximum: %s", raw)
	resp, raw = doJSON(t, alice, http.MethodPut, quotaURL, artv1.SetDataQuotaRequest{MaxSizeBytes: 1 << 20}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.JSONEq(t, `{"db_max_size_bytes":1048576}`, string(raw), "settable without a DocumentDB")
	code, _, body = uploadVisitorFile(t, env, artID, tab.tab, "data", "3.txt", chunk)
	require.Equal(t, http.StatusCreated, code, body)

	tight := int64(600<<10) + 1024
	resp, raw = doJSON(t, alice, http.MethodPut, quotaURL, artv1.SetDataQuotaRequest{MaxSizeBytes: tight}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts/"+artID+"/db/enable", map[string]any{}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), fmt.Sprintf(`"db_max_size_bytes":%d`, tight), "enabling the DocumentDB keeps the data quota")

	putDoc := func() (int, string) {
		resp, raw := doJSON(t, &http.Client{}, http.MethodPut, env.frontendURL+"/_r/"+artID+"/_db/collections/notes/documents/n1",
			map[string]any{"data": map[string]any{"text": "hello"}}, appHostHeaders(tab.tab, nil))
		return resp.StatusCode, string(raw)
	}
	code, body = putDoc()
	assert.NotEqual(t, http.StatusOK, code, "visitor files already fill the data quota: %s", body)
	assert.Contains(t, body, "QUOTA_EXCEEDED")
	code, _, body = uploadVisitorFile(t, env, artID, tab.tab, "data", "4.txt", []byte("x"))
	assert.Equal(t, http.StatusRequestEntityTooLarge, code, "uploads count the DocumentDB: %s", body)

	resp, raw = doJSON(t, alice, http.MethodPut, quotaURL, artv1.SetDataQuotaRequest{MaxSizeBytes: 2 << 20}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	code, body = putDoc()
	assert.Equal(t, http.StatusOK, code, "raising the quota updates the DocumentDB trigger: %s", body)
}
