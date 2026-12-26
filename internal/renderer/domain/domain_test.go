package domain_test

import (
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestParseArtefactID(t *testing.T) {
	id := uuid.NewString()
	got, ok := domain.ParseArtefactID(id)
	assert.True(t, ok)
	assert.Equal(t, id, got)

	_, ok = domain.ParseArtefactID("not-a-uuid")
	assert.False(t, ok)
}

func TestArtefactCSPOnDedicatedOrigin(t *testing.T) {
	artID := uuid.NewString()
	renderOrigin := "https://" + artID + ".usercontent.example-usercontent.com"
	cdn := "https://cdn.usercontent.example-usercontent.com"
	csp := domain.BuildArtefactCSP(renderOrigin, "tok123", "https://app.example.com", cdn, domain.ExtraCSP{
		ImgSrc: "https://cdn.example.com",
	})
	prefix := renderOrigin + "/t/tok123/"
	runtime := renderOrigin + "/_runtime/"

	// The artefact keeps its own dedicated origin (allow-same-origin is safe: the origin is
	// unique per artefact and on a different site than the app) but stays sandboxed.
	assert.Contains(t, csp, "sandbox allow-scripts allow-forms allow-popups allow-downloads allow-same-origin;")
	for _, forbidden := range []string{"allow-top-navigation", "allow-popups-to-escape-sandbox", "allow-modals", "allow-storage-access", "app.example.com/api", "'self'"} {
		assert.NotContains(t, csp, forbidden)
	}
	assert.Contains(t, csp, "default-src "+prefix+";")
	assert.Contains(t, csp, "script-src "+prefix+" "+runtime+" "+cdn+" 'unsafe-inline' 'wasm-unsafe-eval' blob:;")
	assert.Contains(t, csp, "connect-src "+prefix+" "+cdn+";")
	assert.Contains(t, csp, "worker-src "+prefix+" blob:;")
	assert.Contains(t, csp, "style-src "+prefix+" "+runtime+" "+cdn+" 'unsafe-inline';")
	assert.Contains(t, csp, "font-src "+prefix+" "+runtime+" "+cdn+" data:;")
	assert.Contains(t, csp, "img-src "+prefix+" "+cdn+" data: blob: https://cdn.example.com;")
	assert.NotContains(t, csp, "'unsafe-eval'")
	assert.Contains(t, csp, "frame-src 'none'")
	assert.Contains(t, csp, "object-src 'none'")
	assert.Contains(t, csp, "form-action 'none'")
	assert.Contains(t, csp, "base-uri "+prefix)
	assert.Contains(t, csp, "frame-ancestors https://app.example.com")
}

func TestFrameAncestorsOnlyAllowsTheApp(t *testing.T) {
	assert.Equal(t, "https://app.example.com", domain.FrameAncestors("https://app.example.com/"))
	fa := domain.FrameAncestors("http://app.localhost:8080")
	assert.Equal(t, "http://app.localhost:8080 http://localhost:8080", fa)
	assert.NotContains(t, fa, "'self'")
}

func TestRuntimeInjectionUsesOriginRelativePaths(t *testing.T) {
	artID := uuid.NewString()
	in := []byte(`<html><head><title>Demo</title><link rel="stylesheet" href="/style.css"><link rel="stylesheet" href="/_runtime/libs/katex.min.css"></head><body><script src="/_runtime/libs/mermaid.min.js"></script><script src="/app.js"></script><img src="/t/tok123/logo.png"></body></html>`)
	out := string(domain.InjectRuntimeScript(in, domain.RuntimeInjection{
		ArtefactID: artID, AssetToken: "tok123", Version: 3, AppOrigin: "http://app.localhost:8080",
		CDNOrigin: "http://cdn.usercontent.localhost:8080",
		ImportMap: []byte(`{"imports":{"preact":"http://cdn.usercontent.localhost:8080/libs/preact@11.3.0/preact.mjs"}}`),
	}))
	assert.Contains(t, out, `href="/t/tok123/style.css"`)
	assert.Contains(t, out, `href="/_runtime/libs/katex.min.css"`)
	assert.Contains(t, out, `src="/_runtime/libs/mermaid.min.js"`)
	assert.Contains(t, out, `src="/t/tok123/app.js"`)
	assert.Contains(t, out, `src="/t/tok123/logo.png"`)
	assert.NotContains(t, out, "/_r/")
	assert.Contains(t, out, `<head><base href="/t/tok123/"><script type="importmap" data-oa-importmap>{"imports":{"preact":"http://cdn.usercontent.localhost:8080/libs/preact@11.3.0/preact.mjs"}}</script><script src="/_runtime/artefact.js" data-oa-version="3" data-oa-artefact="`+artID+`" data-oa-base="/t/tok123" data-oa-app-origin="http://app.localhost:8080" data-oa-cdn="http://cdn.usercontent.localhost:8080/libs/"></script>`)
}

func TestArtefactCSPNeverAllowsUnsafeEvalAndLocksFetchToKnownOrigins(t *testing.T) {
	renderOrigin := "https://" + uuid.NewString() + ".u.example.net"
	cdn := "https://cdn.u.example.net"
	csp := domain.BuildArtefactCSP(renderOrigin, "tok", "https://app.example.com", cdn, domain.ExtraCSP{})
	prefix := renderOrigin + "/t/tok/"
	allowed := map[string]bool{prefix: true, renderOrigin + "/_runtime/": true, cdn: true, "blob:": true}
	for _, dir := range strings.Split(csp, "; ") {
		fields := strings.Fields(dir)
		if fields[0] != "connect-src" && fields[0] != "worker-src" {
			continue
		}
		for _, src := range fields[1:] {
			assert.True(t, allowed[src], "%s source %q", fields[0], src)
		}
	}
	assert.NotContains(t, csp, "'unsafe-eval'")
	assert.Equal(t, 1, strings.Count(csp, "'wasm-unsafe-eval'"))
}

func TestRuntimeInjectionKeepsTheArtefactImportMap(t *testing.T) {
	in := []byte(`<html><head><script type="importmap">{"imports":{"x":"./x.js"}}</script></head><body></body></html>`)
	out := string(domain.InjectRuntimeScript(in, domain.RuntimeInjection{
		ArtefactID: uuid.NewString(), AssetToken: "tok", Version: 1, AppOrigin: "https://app.example.com",
		CDNOrigin: "https://cdn.u.example.net", ImportMap: []byte(`{"imports":{}}`),
	}))
	assert.NotContains(t, out, "data-oa-importmap")
	assert.Equal(t, 1, strings.Count(out, "importmap"))
	assert.Contains(t, out, `data-oa-cdn="https://cdn.u.example.net/libs/"`)
}

func TestRuntimeInjectionScopesPagesToTheirDirectory(t *testing.T) {
	artID := uuid.NewString()
	in := []byte(`<html><head><link rel="stylesheet" href="/style.css"></head><body><script src="/_runtime/libs/mermaid.min.js"></script><a href="../../shared.css"></a></body></html>`)
	out := string(domain.InjectRuntimeScript(in, domain.RuntimeInjection{
		ArtefactID: artID, AssetToken: "tok", Version: 1, AppOrigin: "https://app.example.com",
		CDNOrigin: "https://cdn.u.example.net", PageDir: "pages/design-b", PageSlug: "design-b", DataPrefix: "design-b--",
	}))
	assert.Contains(t, out, `<base href="/t/tok/pages/design-b/">`)
	assert.Contains(t, out, `href="/t/tok/pages/design-b/style.css"`)
	assert.Contains(t, out, `src="/_runtime/libs/mermaid.min.js"`)
	assert.Contains(t, out, `href="../../shared.css"`)
	assert.Contains(t, out, `data-oa-base="/t/tok" data-oa-page="design-b" data-oa-data-prefix="design-b--"`)
}

func TestRuntimeInjectionIgnoresAnInvalidPageDir(t *testing.T) {
	for _, dir := range []string{"../etc", "pages/../x", "pages/a/b", "pages/A", `pages/a"><script>`} {
		out := string(domain.InjectRuntimeScript([]byte(`<html><head></head><body><img src="/x.png"></body></html>`), domain.RuntimeInjection{
			ArtefactID: uuid.NewString(), AssetToken: "tok", Version: 1, AppOrigin: "https://app.example.com",
			CDNOrigin: "https://cdn.u.example.net", PageDir: dir,
		}))
		assert.Contains(t, out, `<base href="/t/tok/">`, dir)
		assert.Contains(t, out, `src="/t/tok/x.png"`, dir)
		assert.NotContains(t, out, "<script>", dir)
	}
}

func TestRuntimeInjectionHandlesUnicodeCaseExpansionBeforeHead(t *testing.T) {
	// Turkish dotted capital İ (U+0130, 2 UTF-8 bytes) expands to 3 bytes under Unicode
	// bytes.ToLower, which previously shifted <head> offsets past len(html) and panicked.
	html := []byte("<!-- " + strings.Repeat("İ", 40) + " --><HEAD></HEAD>")
	out := string(domain.InjectRuntimeScript(html, domain.RuntimeInjection{
		ArtefactID: uuid.NewString(), AssetToken: "tok", Version: 1, AppOrigin: "https://app.example.com",
		CDNOrigin: "https://cdn.u.example.net",
	}))
	headIdx := strings.Index(out, "<HEAD>")
	endHeadIdx := strings.Index(out, "</HEAD>")
	baseIdx := strings.Index(out, `<base href="/t/tok/">`)
	assert.GreaterOrEqual(t, headIdx, 0)
	assert.Greater(t, baseIdx, headIdx, "runtime block must be injected right after <HEAD>")
	assert.Less(t, baseIdx, endHeadIdx, "runtime block must land before </HEAD>")
}

func TestRuntimeInjectionMatchesHeadWithAttributesAndIgnoresHeader(t *testing.T) {
	in := domain.RuntimeInjection{
		ArtefactID: uuid.NewString(), AssetToken: "tok", Version: 1,
		AppOrigin: "https://app.example.com", CDNOrigin: "https://cdn.u.example.net",
	}

	out := string(domain.InjectRuntimeScript([]byte(`<html><HEAD lang="en" data-x="1"><title>Hi</title></HEAD><body></body></html>`), in))
	headEnd := strings.Index(out, `data-x="1">`) + len(`data-x="1">`)
	baseIdx := strings.Index(out, `<base href="/t/tok/">`)
	assert.Equal(t, headEnd, baseIdx, "runtime block must be injected right after <HEAD ...>")

	frag := string(domain.InjectRuntimeScript([]byte(`<header>Title</header><p>Body</p>`), in))
	assert.True(t, strings.HasPrefix(frag, `<base href="/t/tok/">`), "<header> must not be mistaken for <head>")
}
