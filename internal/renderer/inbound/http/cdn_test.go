package http_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/pkg/renderhost"
	"github.com/JLugagne/capsilo/internal/renderer/app"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport/artefactporttest"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport/identityporttest"
	renderhttp "github.com/JLugagne/capsilo/internal/renderer/inbound/http"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const cdnHost = "http://cdn.usercontent.localhost:8080"

func newCDNHandler(t *testing.T, extra fs.FS) *renderhttp.Handler {
	t.Helper()
	rh, err := renderhost.Parse("http", "usercontent.localhost:8080")
	require.NoError(t, err)
	svc := app.New(app.Deps{Identity: &identityporttest.MockIdentity{}, Artefacts: &artefactporttest.MockArtefacts{}})
	return renderhttp.NewHandler(svc, renderhttp.NewHub(), renderhttp.Config{
		AppOrigin:  "http://app.localhost:8080",
		RenderHost: rh,
		ExtraLibs:  extra,
	})
}

func embeddedManifest(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile("../../../pkg/cdnlibs/libs/manifest.json")
	require.NoError(t, err)
	var m struct {
		Libs []struct {
			Name    string            `json:"name"`
			License string            `json:"license"`
			Dir     string            `json:"dir"`
			Imports map[string]string `json:"imports"`
		} `json:"libs"`
	}
	require.NoError(t, json.Unmarshal(raw, &m))
	out := map[string]string{}
	for _, l := range m.Libs {
		require.NotEmpty(t, l.License, l.Name)
		require.FileExists(t, filepath.Join("../../../pkg/cdnlibs/libs", l.Dir, "LICENSE.txt"), l.Name)
		for spec, p := range l.Imports {
			out[spec] = p
		}
	}
	return out
}

func TestCDNServesEmbeddedLibrariesWithStaticHeaders(t *testing.T) {
	h := newCDNHandler(t, nil)
	imports := embeddedManifest(t)
	for _, spec := range []string{"preact", "preact/hooks", "htm/preact", "d3", "@observablehq/plot", "marked", "dompurify", "papaparse", "lucide", "three", "leaflet", "pdfjs-dist", "shiki", "apache-arrow", "react", "react/jsx-runtime", "oa-ui"} {
		p, ok := imports[spec]
		require.True(t, ok, spec)
		rec := do(h, http.MethodGet, cdnHost+"/libs/"+p, "", map[string]string{"Cookie": "capsilo_session=stolen", "Origin": "http://" + uuid.NewString() + ".usercontent.localhost:8080"})
		require.Equal(t, http.StatusOK, rec.Code, spec)
		assert.Equal(t, "text/javascript; charset=utf-8", rec.Header().Get("Content-Type"), spec)
		assert.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
		assert.Empty(t, rec.Header().Get("Access-Control-Allow-Credentials"))
		assert.Equal(t, "cross-origin", rec.Header().Get("Cross-Origin-Resource-Policy"))
		assert.Equal(t, "public, max-age=31536000, immutable", rec.Header().Get("Cache-Control"))
		assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
		assert.Contains(t, rec.Header().Get("X-Robots-Tag"), "noindex")
		assert.Contains(t, rec.Header().Get("Content-Security-Policy"), "sandbox")
		assert.Empty(t, rec.Result().Cookies(), "the CDN host MUST NEVER set cookies")
	}

	wasm := do(h, http.MethodGet, cdnHost+"/libs/sql.js@1.17.0/sql-wasm.wasm", "", nil)
	require.Equal(t, http.StatusOK, wasm.Code)
	assert.Equal(t, "application/wasm", wasm.Header().Get("Content-Type"))

	css := do(h, http.MethodHead, cdnHost+"/libs/leaflet@1.9.4/leaflet.css", "", nil)
	require.Equal(t, http.StatusOK, css.Code)
	assert.Equal(t, "text/css; charset=utf-8", css.Header().Get("Content-Type"))
	assert.Empty(t, css.Body.String())
}

func TestCDNRefusesEverythingButLibraryReads(t *testing.T) {
	h := newCDNHandler(t, nil)
	lib := cdnHost + "/libs/preact@11.3.0/preact.mjs"
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodOptions} {
		rec := do(h, m, lib, "x", nil)
		assert.Equal(t, http.StatusMethodNotAllowed, rec.Code, m)
		assert.Equal(t, "GET, HEAD", rec.Header().Get("Allow"))
		assert.Empty(t, rec.Result().Cookies())
	}

	art := uuid.NewString()
	for _, p := range []string{
		"/", "/libs/", "/libs/manifest.json", "/libs/preact.mjs", "/libs/preact/preact.mjs",
		"/t/public/", "/t/public/index.html", "/t/" + strings.Repeat("a", 32) + "/index.html",
		"/_r/" + art + "/_auth/exchange", "/_r/" + art + "/_db/stats", "/_r/" + art + "/_ws",
		"/_runtime/artefact.js", "/_runtime/libs/mermaid.min.js", "/api/v1/me", "/mcp", "/auth/login", "/a/" + art,
		"/libs/preact@11.3.0/../../cdn.go", "/libs/preact@11.3.0/%2e%2e/htm@3.1.1/htm.mjs", "/libs/preact@11.3.0/.hidden.js",
		"/libs/preact@11.3.0//preact.mjs", "/libs/preact@11.3.0/missing.mjs", "/libs/preact@11.3.0", "/libs/preact@11.3.0/",
		"/libs/three@0.187.0/addons", "/libs/preact@11.3.0/preact.mjs.map", "/libs/../handler.go",
	} {
		rec := do(h, http.MethodGet, cdnHost+p, "", nil)
		assert.Equal(t, http.StatusNotFound, rec.Code, p)
		assert.NotContains(t, rec.Body.String(), "<html", p)
		assert.Empty(t, rec.Result().Cookies(), p)
		assert.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"), "a missing library is readable as a 404, %s", p)
	}

	app := "http://app.localhost:8080"
	exch := do(h, http.MethodPost, cdnHost+"/_r/"+art+"/_auth/exchange", `{"ticket":"x"}`, map[string]string{"Origin": app})
	assert.Equal(t, http.StatusMethodNotAllowed, exch.Code)
	assert.NotContains(t, exch.Body.String(), "tab_token")
}

func TestCDNLibrariesAreNeverServedFromArtefactOrAppHosts(t *testing.T) {
	h := newCDNHandler(t, nil)
	p := "/libs/preact@11.3.0/preact.mjs"
	for _, host := range []string{
		"http://" + uuid.NewString() + ".usercontent.localhost:8080",
		"http://usercontent.localhost:8080",
		"http://x.cdn.usercontent.localhost:8080",
		"http://cdn.usercontent.localhost:9090",
	} {
		rec := do(h, http.MethodGet, host+p, "", nil)
		assert.Equal(t, http.StatusNotFound, rec.Code, host)
		assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"), host)
	}
	assert.False(t, h.MatchesRequest(httptestRequest(http.MethodGet, "http://app.localhost:8080"+p)), "the app host never serves libraries")
}

func TestCDNServesTheExtraLibrariesDirectoryOnly(t *testing.T) {
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "secret.js"), []byte("SECRET"), 0o600))

	dir := t.TempDir()
	lib := filepath.Join(dir, "pyodide@314.0.8")
	require.NoError(t, os.MkdirAll(lib, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(lib, "pyodide.mjs"), []byte("export const ok = 1;"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(lib, "pyodide.asm.wasm"), []byte("\x00asm"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(lib, "index.html"), []byte("<script>alert(1)</script>"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(lib, "logo.svg"), []byte("<svg onload=alert(1)>"), 0o600))
	require.NoError(t, os.Symlink(filepath.Join(outside, "secret.js"), filepath.Join(lib, "escape.js")))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "evil@1.0.0")))

	root, err := os.OpenRoot(dir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = root.Close() })
	h := newCDNHandler(t, root.FS())

	rec := do(h, http.MethodGet, cdnHost+"/libs/pyodide@314.0.8/pyodide.mjs", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "export const ok = 1;", rec.Body.String())
	assert.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))

	wasm := do(h, http.MethodGet, cdnHost+"/libs/pyodide@314.0.8/pyodide.asm.wasm", "", map[string]string{"Range": "bytes=0-1"})
	assert.Equal(t, http.StatusPartialContent, wasm.Code)
	assert.Equal(t, "application/wasm", wasm.Header().Get("Content-Type"))

	for _, p := range []string{"index.html", "logo.svg", "escape.js"} {
		assert.Equal(t, http.StatusNotFound, do(h, http.MethodGet, cdnHost+"/libs/pyodide@314.0.8/"+p, "", nil).Code, p)
	}
	escaped := do(h, http.MethodGet, cdnHost+"/libs/evil@1.0.0/secret.js", "", nil)
	assert.Equal(t, http.StatusNotFound, escaped.Code)
	assert.NotContains(t, escaped.Body.String(), "SECRET")

	embedded := do(h, http.MethodGet, cdnHost+"/libs/preact@11.3.0/preact.mjs", "", nil)
	assert.Equal(t, http.StatusOK, embedded.Code)
}

func TestCDNHeavyLibrariesAreNotAvailableWithoutTheDirectory(t *testing.T) {
	h := newCDNHandler(t, nil)
	rec := do(h, http.MethodGet, cdnHost+"/libs/pyodide@314.0.8/pyodide.mjs", "", nil)
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Contains(t, rec.Body.String(), "not available")
}

type publicHTMLHandler struct {
	*renderhttp.Handler
	host string
}

func newPublicHTMLHandler(t *testing.T, html string) publicHTMLHandler {
	t.Helper()
	art := uuid.NewString()
	svc := app.New(app.Deps{
		Identity: &identityporttest.MockIdentity{},
		Artefacts: &artefactporttest.MockArtefacts{
			GetPagesFn: func(context.Context, string, int) ([]artefactport.Page, error) { return nil, nil },
			GetPublicAccessFn: func(_ context.Context, aid string) (string, error) {
				if aid == art {
					return "read", nil
				}
				return "none", nil
			},
			GetFileFn: func(context.Context, string, string, int) (artefactport.File, error) {
				return artefactport.File{Path: "index.html", MIMEType: "text/html", Content: []byte(html), VersionNum: 1}, nil
			},
		},
	})
	return publicHTMLHandler{Handler: newHandler(t, svc), host: "http://" + art + ".usercontent.localhost:8080"}
}

func httptestRequest(method, target string) *http.Request {
	return httptest.NewRequest(method, target, nil)
}

func TestArtefactDocumentGetsTheCDNImportMapAndCSP(t *testing.T) {
	h := newPublicHTMLHandler(t, `<html><head></head><body><script type="module">import { h } from "preact";</script></body></html>`)
	rec := do(h, http.MethodGet, h.host+"/t/public/", "", map[string]string{"Sec-Fetch-Dest": "iframe"})
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	m := regexp.MustCompile(`<script type="importmap" data-oa-importmap>(.*?)</script>`).FindStringSubmatch(body)
	require.Len(t, m, 2)
	var im struct {
		Imports map[string]string `json:"imports"`
	}
	require.NoError(t, json.Unmarshal([]byte(m[1]), &im))
	require.NotEmpty(t, im.Imports)
	for spec, u := range im.Imports {
		assert.True(t, strings.HasPrefix(u, cdnHost+"/libs/"), "%s -> %s", spec, u)
	}
	assert.Contains(t, body, `data-oa-cdn="`+cdnHost+`/libs/"`)

	csp := rec.Header().Get("Content-Security-Policy")
	prefix := h.host + "/t/public/"
	assert.Contains(t, csp, "connect-src "+prefix+" "+cdnHost+";")
	assert.Contains(t, csp, "'wasm-unsafe-eval'")
	assert.NotContains(t, csp, "'unsafe-eval'")
}
