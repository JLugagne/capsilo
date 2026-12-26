package web_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSPANeverFramedAndOnlyFramesArtefacts(t *testing.T) {
	h := web.Handler(web.Options{ArtefactFrameSrc: "https://*.u.example-usercontent.com"})
	for _, p := range []string{"/", "/index.html", "/a/0b0c3f43-5a8e-4f2c-9d7e-1f2a3b4c5d6e", "/edit/a/0b0c3f43-5a8e-4f2c-9d7e-1f2a3b4c5d6e"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		csp := rec.Header().Get("Content-Security-Policy")
		assert.Contains(t, csp, "frame-ancestors 'none'", p)
		assert.Contains(t, csp, "frame-src https://*.u.example-usercontent.com;", p)
		assert.NotContains(t, csp, "frame-src *", p)
		assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"), p)
		assert.Contains(t, rec.Header().Get("X-Robots-Tag"), "noindex", p)
		assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"), p)
	}
}

// Artefact code must never run in the app origin: the SPA CSP allows only its own
// scripts, no eval, no WebAssembly compilation and no CDN library host.
func TestSPACSPForbidsEvalWasmAndForeignScripts(t *testing.T) {
	h := web.Handler(web.Options{ArtefactFrameSrc: "https://*.u.example-usercontent.com"})
	for _, p := range []string{"/", "/a/0b0c3f43-5a8e-4f2c-9d7e-1f2a3b4c5d6e", "/search?q=%3Cscript%3E"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		csp := rec.Header().Get("Content-Security-Policy")
		assert.Contains(t, csp, "script-src 'self';", p)
		assert.Contains(t, csp, "object-src 'none'", p)
		assert.Contains(t, csp, "base-uri 'self'", p)
		assert.Contains(t, csp, "form-action 'self'", p)
		assert.Contains(t, csp, "connect-src 'self';", p)
		assert.NotContains(t, csp, "unsafe-eval", p)
		assert.NotContains(t, csp, "wasm-unsafe-eval", p)
		assert.NotContains(t, csp, "cdn.", p)
		for _, d := range strings.Split(csp, ";") {
			d = strings.TrimSpace(d)
			if strings.HasPrefix(d, "script-src") || strings.HasPrefix(d, "default-src") {
				assert.NotContains(t, d, "'unsafe-inline'", p)
				assert.NotContains(t, d, "data:", p)
				assert.NotContains(t, d, "blob:", p)
			}
		}
	}
}

func TestSPANeverAnswersArtefactFilePaths(t *testing.T) {
	h := web.Handler(web.Options{ArtefactFrameSrc: "https://*.u.example-usercontent.com"})
	for _, p := range []string{
		"/t",
		"/t/public/",
		"/t/public/index.html",
		"/t/public/_files/0b0c3f43-5a8e-4f2c-9d7e-1f2a3b4c5d6e",
		"/t/abcd/_files/x",
		"//t/public/index.html",
		"/x/../t/public/",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		assert.Equal(t, http.StatusNotFound, rec.Code, p)
		assert.NotContains(t, rec.Body.String(), "<html", p)
	}
}

func TestSPADirectoriesAndCacheHeaders(t *testing.T) {
	h := web.Handler(web.Options{ArtefactFrameSrc: "https://*.u.example-usercontent.com"})

	// /assets/ must not expose a directory listing.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.NotContains(t, rec.Body.String(), "<pre>")
	assert.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))

	// index.html (direct and SPA fallback) uses no-cache.
	for _, p := range []string{"/", "/index.html", "/a/0b0c3f43-5a8e-4f2c-9d7e-1f2a3b4c5d6e"} {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		assert.Equal(t, "no-cache", rec.Header().Get("Cache-Control"), p)
	}

	// Real hashed asset under /assets/ gets immutable caching.
	entries, err := os.ReadDir("dist/assets")
	require.NoError(t, err)
	var assetName string
	for _, e := range entries {
		if !e.IsDir() {
			assetName = e.Name()
			break
		}
	}
	require.NotEmpty(t, assetName, "expected at least one file in dist/assets")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/"+assetName, nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "public, max-age=31536000, immutable", rec.Header().Get("Cache-Control"))
}

func TestSPAInvalidArtefactFrameSrcDefaultsToNone(t *testing.T) {
	for _, bad := range []string{
		"",
		"https://*.u.example-usercontent.com https://evil.test",
		"https://*.u.example-usercontent.com; script-src 'unsafe-inline'",
		"https://*.u.example-usercontent.com\r\nX-Injected: 1",
		"https://*.u.example-usercontent.com\nX-Injected: 1",
		"   ",
	} {
		h := web.Handler(web.Options{ArtefactFrameSrc: bad})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		csp := rec.Header().Get("Content-Security-Policy")
		assert.Contains(t, csp, "frame-src 'none';", "bad=%q", bad)
	}
}
