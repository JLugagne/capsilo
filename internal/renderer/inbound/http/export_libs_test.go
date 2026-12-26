package http_test

import (
	"net/http"
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRuntimeExportEnginesAreServedByTheCDN(t *testing.T) {
	raw, err := os.ReadFile("runtime.js")
	require.NoError(t, err)
	block := regexp.MustCompile(`(?s)const EXPORT_LIBS = Object\.freeze\(\{(.*?)\}\);`).FindSubmatch(raw)
	require.NotNil(t, block, "runtime.js declares its export engines in EXPORT_LIBS")
	paths := regexp.MustCompile(`'([^']+)'`).FindAllSubmatch(block[1], -1)
	require.Len(t, paths, 3, "html2canvas-pro, jsPDF and pptxgenjs")

	served := map[string]bool{}
	for _, p := range embeddedManifest(t) {
		served[p] = true
	}
	h := newCDNHandler(t, nil)
	for _, m := range paths {
		p := string(m[1])
		assert.True(t, served[p], "%s is not an import of the embedded manifest", p)
		rec := do(h, http.MethodGet, cdnHost+"/libs/"+p, "", nil)
		require.Equal(t, http.StatusOK, rec.Code, p)
		assert.Equal(t, "text/javascript; charset=utf-8", rec.Header().Get("Content-Type"), p)
		assert.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"), p)
		assert.Empty(t, rec.Result().Cookies(), p)
	}
}

func TestRuntimeExportNeverBypassesTheSandbox(t *testing.T) {
	raw, err := os.ReadFile("runtime.js")
	require.NoError(t, err)
	src := string(raw)
	assert.NotContains(t, src, "window.print(", "printing is blocked by the sandbox (no allow-modals)")
	assert.Contains(t, src, "export: exportFromSDK,", "the SDK exposes __artefact.export")
	assert.Regexp(t, `rpcCall\('export:start'`, src, "SDK exports are recorded by the Host Shell before they run")
	assert.NotRegexp(t, `fetch\([^)]*/api/v1`, src, "the frame never calls the app API")
}

func TestRuntimeAndMotionDownloadsUseHostBridge(t *testing.T) {
	rawRuntime, err := os.ReadFile("runtime.js")
	require.NoError(t, err)
	rt := string(rawRuntime)
	assert.Contains(t, rt, "type: 'oa:download'", "runtime transfers downloads over the authenticated bridge")
	assert.Contains(t, rt, "download: function (data, name) { return sendDownload(data, name); }", "the SDK exposes __artefact.download")
	dlBlock := regexp.MustCompile(`(?s)function downloadFile\(.*?\n  \}`).FindString(rt)
	require.NotEmpty(t, dlBlock)
	assert.NotContains(t, dlBlock, "URL.createObjectURL", "downloadFile delegates saving instead of creating a blob anchor directly")
	assert.Contains(t, dlBlock, "transferDownload(buf, filename, ct)", "downloadFile transfers fetched bytes to the host")
	assert.Contains(t, dlBlock, "saveExport(blob, filename)", "downloadFile falls back to saveExport standalone")

	rawMotion, err := os.ReadFile("libs/motion.js")
	require.NoError(t, err)
	motion := string(rawMotion)
	assert.Contains(t, motion, "oa.download(blob, filename)", "motion.js routes WebM downloads through __artefact.download when available")
}
