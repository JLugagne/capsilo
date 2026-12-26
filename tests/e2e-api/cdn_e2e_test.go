package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const e2eCDNHost = "cdn.usercontent.localhost:8080"

func TestCDNLibraryHostE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	marker := "CDN_NEVER_SERVES_ARTEFACT_CONTENT"
	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "CDN", Files: []artv1.FileInput{{Path: "index.html", Content: "<html><head></head><body>" + marker + "</body></html>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var art artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &art))
	artID := art.Artefact.ID
	resp, raw = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/public-access",
		map[string]any{"public_access": "read", "org_access": "none"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

	artHost := artID + ".usercontent.localhost:8080"
	plain := &http.Client{}
	resp, raw = doJSON(t, plain, http.MethodGet, env.frontendURL+"/t/public/", nil, map[string]string{"Host": artHost, "Sec-Fetch-Dest": "iframe"})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	m := regexp.MustCompile(`<script type="importmap" data-oa-importmap>(.*?)</script>`).FindSubmatch(raw)
	require.Len(t, m, 2, "the artefact document carries the CDN import map")
	var im struct {
		Imports map[string]string `json:"imports"`
	}
	require.NoError(t, json.Unmarshal(m[1], &im))
	libURL := im.Imports["preact"]
	require.True(t, strings.HasPrefix(libURL, "http://"+e2eCDNHost+"/libs/"), libURL)
	csp := resp.Header.Get("Content-Security-Policy")
	assert.Contains(t, csp, "connect-src http://"+artHost+"/t/public/ http://"+e2eCDNHost+";")
	assert.Contains(t, csp, "'wasm-unsafe-eval'")
	assert.NotContains(t, csp, "'unsafe-eval'")
	libPath := strings.TrimPrefix(libURL, "http://"+e2eCDNHost)

	resp, raw = doJSON(t, plain, http.MethodGet, env.frontendURL+libPath, nil, map[string]string{"Host": e2eCDNHost, "Cookie": "capsilo_session=x"})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Equal(t, "*", resp.Header.Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "cross-origin", resp.Header.Get("Cross-Origin-Resource-Policy"))
	assert.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"))
	assert.Contains(t, resp.Header.Get("X-Robots-Tag"), "noindex")
	assert.Contains(t, resp.Header.Get("Cache-Control"), "immutable")
	assert.Empty(t, resp.Cookies())

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		resp, _ = doJSON(t, plain, method, env.frontendURL+libPath, map[string]string{"x": "y"}, map[string]string{"Host": e2eCDNHost})
		assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode, method)
	}

	for _, p := range []string{
		"/t/public/", "/t/public/index.html", "/_r/" + artID + "/_auth/me", "/_r/" + artID + "/_db/stats",
		"/_runtime/artefact.js", "/api/v1/me", "/mcp", "/", "/libs/" + artID + "/index.html",
		"/libs/pyodide@314.0.8/pyodide.mjs",
	} {
		resp, raw = doJSON(t, plain, http.MethodGet, env.frontendURL+p, nil, map[string]string{"Host": e2eCDNHost})
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, p)
		assert.NotContains(t, string(raw), marker, p)
		assert.Empty(t, resp.Cookies(), p)
	}

	resp, _ = doJSON(t, plain, http.MethodGet, env.frontendURL+libPath, nil, map[string]string{"Host": artHost})
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "libraries are never served from an artefact host")

	resp, _ = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/artefacts", nil, map[string]string{"Origin": "http://" + e2eCDNHost})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "the control plane rejects the CDN origin")
	resp, _ = doJSON(t, plain, http.MethodPost, env.frontendURL+"/_r/"+artID+"/_auth/exchange", map[string]string{},
		map[string]string{"Host": e2eAppHost, "Origin": "http://" + e2eCDNHost})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "the Host-Shell render APIs reject the CDN origin")
}
