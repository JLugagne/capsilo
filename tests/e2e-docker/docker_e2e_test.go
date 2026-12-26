package e2edocker_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/pkg/crypto"
	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	idv1 "github.com/JLugagne/capsilo/pkg/identity/http/v1"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Run against a live Docker Compose stack with:
//   E2E_FRONTEND_URL=http://127.0.0.1:8080 E2E_BACKEND_URL=http://127.0.0.1:8081 go test -v -race ./tests/e2e-docker/...

type res struct {
	Status  int
	Header  http.Header
	Cookies []*http.Cookie
	Body    []byte
}

func newJarClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return &http.Client{
		Jar:     jar,
		Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func call(t *testing.T, c *http.Client, method, rawURL string, body any, headers map[string]string) res {
	t.Helper()
	var r io.Reader
	ct := ""
	switch v := body.(type) {
	case nil:
	case string:
		r = strings.NewReader(v)
	case url.Values:
		r = strings.NewReader(v.Encode())
		ct = "application/x-www-form-urlencoded"
	default:
		b, err := json.Marshal(v)
		require.NoError(t, err)
		r = bytes.NewReader(b)
		ct = "application/json"
	}
	req, err := http.NewRequest(method, rawURL, r)
	require.NoError(t, err)
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	for k, v := range headers {
		if strings.EqualFold(k, "Host") {
			req.Host = v
		} else {
			req.Header.Set(k, v)
		}
	}
	resp, err := c.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return res{Status: resp.StatusCode, Header: resp.Header, Cookies: resp.Cookies(), Body: raw}
}

type exchangeResp struct {
	AssetToken   string `json:"asset_token"`
	RenderOrigin string `json:"render_origin"`
	TabToken     string `json:"tab_token"`
	Role         string `json:"role"`
}

func exchangeTicket(t *testing.T, c *http.Client, feURL, artID, appHost, ticket string) exchangeResp {
	t.Helper()
	r := call(t, c, http.MethodPost, feURL+"/_r/"+artID+"/_auth/exchange", map[string]string{
		"ticket": ticket,
	}, map[string]string{
		"Host":   appHost,
		"Origin": "http://" + appHost,
	})
	require.Equal(t, http.StatusOK, r.Status, "ticket exchange failed: %s", string(r.Body))
	assert.Empty(t, r.Cookies, "sandboxed exchange MUST NOT set cookies")
	var out exchangeResp
	require.NoError(t, json.Unmarshal(r.Body, &out))
	require.NotEmpty(t, out.AssetToken)
	require.NotEmpty(t, out.TabToken)
	require.NotEmpty(t, out.RenderOrigin, "exchange MUST return the artefact's dedicated render origin")
	return out
}

func TestDockerStackMultiUserIDORAndSPA(t *testing.T) {
	feURL := os.Getenv("E2E_FRONTEND_URL")
	beURL := os.Getenv("E2E_BACKEND_URL")
	if feURL == "" || beURL == "" {
		t.Skip("set E2E_FRONTEND_URL and E2E_BACKEND_URL to run against live Docker Compose stack")
	}

	// Wait until both containers report ready.
	plain := &http.Client{Timeout: 5 * time.Second}
	require.Eventually(t, func() bool {
		r1 := call(t, plain, http.MethodGet, beURL+"/readyz", nil, nil)
		r2 := call(t, plain, http.MethodGet, feURL+"/readyz", nil, nil)
		return r1.Status == http.StatusOK && r2.Status == http.StatusOK
	}, 30*time.Second, 500*time.Millisecond, "docker backend & frontend did not become ready")

	// === 0. Verify embedded React SPA is served on frontend container, and /mcp is ONLY on backend ===
	spaRes := call(t, plain, http.MethodGet, feURL+"/", nil, map[string]string{"Host": "app.localhost:8080"})
	require.Equal(t, http.StatusOK, spaRes.Status)
	assert.Contains(t, string(spaRes.Body), `<div id="root">`)
	assert.Equal(t, "DENY", spaRes.Header.Get("X-Frame-Options"))

	// Calling /mcp on http://localhost:8080/mcp (via gateway) routes directly to backend and returns 401 JSON + RFC 9728 header (NEVER text/html!).
	gwMCP := call(t, plain, http.MethodPost, feURL+"/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}, map[string]string{"Host": "localhost:8080"})
	assert.Equal(t, http.StatusUnauthorized, gwMCP.Status)
	assert.Contains(t, gwMCP.Header.Get("Content-Type"), "application/json")
	assert.Contains(t, gwMCP.Header.Get("WWW-Authenticate"), "oauth-protected-resource")

	// Calling /mcp directly on the backend container also returns 401 JSON.
	beMCP := call(t, plain, http.MethodPost, beURL+"/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}, nil)
	assert.Equal(t, http.StatusUnauthorized, beMCP.Status)
	assert.Contains(t, beMCP.Header.Get("WWW-Authenticate"), "oauth-protected-resource")

	// === 1. Login 4 distinct users with distinct SSO groups through frontend proxy -> backend ===
	alice := newJarClient(t)   // groups: platform, finance
	bob := newJarClient(t)     // groups: engineering
	charlie := newJarClient(t) // groups: design
	eve := newJarClient(t)     // groups: external (attacker)

	appHdr := map[string]string{"Host": "app.localhost:8080"}
	for _, tc := range []struct {
		c      *http.Client
		email  string
		name   string
		groups []string
	}{
		{alice, "alice@corp.io", "Alice", []string{"platform", "finance", "design", "engineering"}},
		{bob, "bob@corp.io", "Bob", []string{"engineering"}},
		{charlie, "charlie@corp.io", "Charlie", []string{"design"}},
		{eve, "eve@corp.io", "Eve", []string{"external"}},
	} {
		r := call(t, tc.c, http.MethodPost, feURL+"/auth/dev/login", idv1.DevLoginRequest{
			Email: tc.email, DisplayName: tc.name, Groups: tc.groups,
		}, appHdr)
		require.Equal(t, http.StatusOK, r.Status, string(r.Body))
		for _, ck := range r.Cookies {
			assert.Empty(t, ck.Domain, "control-plane session cookie MUST be host-only")
			assert.True(t, ck.HttpOnly)
		}
	}

	// === 2. Folder creation & Folder IDOR ===
	r := call(t, alice, http.MethodPost, feURL+"/api/v1/folders", artv1.CreateFolderRequest{Name: "Alice Secret Folder"}, appHdr)
	require.Equal(t, http.StatusCreated, r.Status)
	var aliceFolder artv1.Folder
	require.NoError(t, json.Unmarshal(r.Body, &aliceFolder))

	// Eve & Bob cannot rename, delete, list inside, or create artefacts in Alice's folder -> 404.
	assert.Equal(t, http.StatusNotFound, call(t, eve, http.MethodPatch, feURL+"/api/v1/folders/"+aliceFolder.ID, artv1.UpdateFolderRequest{Name: "Pwned"}, appHdr).Status)
	assert.Equal(t, http.StatusNotFound, call(t, eve, http.MethodDelete, feURL+"/api/v1/folders/"+aliceFolder.ID, nil, appHdr).Status)
	assert.Equal(t, http.StatusNotFound, call(t, bob, http.MethodGet, feURL+"/api/v1/artefacts?folder_id="+aliceFolder.ID, nil, appHdr).Status)
	assert.Equal(t, http.StatusNotFound, call(t, bob, http.MethodPost, feURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Bad", FolderID: &aliceFolder.ID, Files: []artv1.FileInput{{Path: "index.html", Content: "x"}},
	}, appHdr).Status)

	// === 3. Alice creates an SPA Webapp artefact (HTML + ES module + CSS + JSON + PNG + manifest) + DocDB ===
	// 1x1 transparent PNG
	pngBytes, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=")
	require.NoError(t, err)
	smallQuota := int64(96 << 10) // 96 KiB to verify quota enforcement in Docker PG

	r = call(t, alice, http.MethodPost, feURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title:          "Finance SPA Webapp",
		Description:    "Client-side routed SPA with ES modules and DocumentDB",
		FolderID:       &aliceFolder.ID,
		DBEnabled:      true,
		DBMaxSizeBytes: &smallQuota,
		Files: []artv1.FileInput{
			{Path: "index.html", Content: `<!doctype html><html><head><title>Finance SPA</title><link rel="stylesheet" href="/assets/style.css"></head><body><div id="app">SPA Root</div><script type="module" src="/assets/app.mjs"></script></body></html>`},
			{Path: "assets/app.mjs", Content: `export const version = 1; console.log('SPA loaded', version);`},
			{Path: "assets/style.css", Content: `body { background: #111; color: #fff; }`},
			{Path: "assets/config.json", Content: `{"currency":"EUR"}`},
			{Path: "manifest.webmanifest", Content: `{"name":"Finance SPA","display":"standalone"}`},
			{Path: "assets/logo.png", MIMEType: "image/png", ContentBase64: base64.StdEncoding.EncodeToString(pngBytes)},
		},
	}, appHdr)
	require.Equal(t, http.StatusCreated, r.Status, string(r.Body))
	var spaArt artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(r.Body, &spaArt))
	artA := spaArt.Artefact.ID
	t.Cleanup(func() {
		_ = call(t, alice, http.MethodDelete, feURL+"/api/v1/artefacts/"+artA, nil, appHdr)
		_ = call(t, alice, http.MethodDelete, feURL+"/api/v1/folders/"+aliceFolder.ID, nil, appHdr)
	})

	// Bob creates his own artefact B (also with DocDB) so we can verify cross-artefact isolation!
	r = call(t, bob, http.MethodPost, feURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title:     "Bob Private App",
		DBEnabled: true,
		Files:     []artv1.FileInput{{Path: "index.html", Content: "<html><body>Bob Secret</body></html>"}},
	}, appHdr)
	require.Equal(t, http.StatusCreated, r.Status)
	var bobArt artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(r.Body, &bobArt))
	artB := bobArt.Artefact.ID
	t.Cleanup(func() {
		_ = call(t, bob, http.MethodDelete, feURL+"/api/v1/artefacts/"+artB, nil, appHdr)
	})

	// === 4. EXHAUSTIVE ANTI-IDOR MATRIX FOR EVE (unshared stranger) -> EVERY endpoint MUST return 404! ===
	for _, tc := range []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{"get artefact", http.MethodGet, "/api/v1/artefacts/" + artA, nil},
		{"list versions", http.MethodGet, "/api/v1/artefacts/" + artA + "/versions", nil},
		{"render ticket", http.MethodPost, "/api/v1/artefacts/" + artA + "/render-ticket", nil},
		{"update metadata", http.MethodPatch, "/api/v1/artefacts/" + artA, artv1.UpdateMetadataRequest{Title: "Hacked"}},
		{"publish version", http.MethodPost, "/api/v1/artefacts/" + artA + "/versions", artv1.PublishVersionRequest{Files: []artv1.FileInput{{Path: "index.html", Content: "x"}}}},
		{"rollback", http.MethodPost, "/api/v1/artefacts/" + artA + "/rollback", artv1.RollbackVersionRequest{TargetVersion: 1}},
		{"delete artefact", http.MethodDelete, "/api/v1/artefacts/" + artA, nil},
		{"list shares", http.MethodGet, "/api/v1/artefacts/" + artA + "/shares", nil},
		{"set share", http.MethodPut, "/api/v1/artefacts/" + artA + "/shares", artv1.SetShareRequest{PrincipalType: "user", Principal: "eve@corp.io", Role: "owner"}},
		{"remove share", http.MethodDelete, "/api/v1/artefacts/" + artA + "/shares/group/engineering", nil},
		{"enable docdb", http.MethodPost, "/api/v1/artefacts/" + artA + "/db/enable", nil},
		{"docdb stats", http.MethodGet, "/api/v1/artefacts/" + artA + "/db/stats", nil},
		{"docdb list", http.MethodGet, "/api/v1/artefacts/" + artA + "/db/collections/ledger/documents", nil},
		{"docdb get", http.MethodGet, "/api/v1/artefacts/" + artA + "/db/collections/ledger/documents/d1", nil},
		{"docdb put", http.MethodPut, "/api/v1/artefacts/" + artA + "/db/collections/ledger/documents/d1", artv1.PutDocumentRequest{Data: json.RawMessage(`{"hack":true}`)}},
		{"docdb delete", http.MethodDelete, "/api/v1/artefacts/" + artA + "/db/collections/ledger/documents/d1", nil},
	} {
		resp := call(t, eve, tc.method, feURL+tc.path, tc.body, appHdr)
		assert.Equal(t, http.StatusNotFound, resp.Status, "IDOR check failed for Eve on %s (got %d: %s)", tc.name, resp.Status, string(resp.Body))
	}

	// === 5. 4-Level Sharing Matrix (read / contribute / editor / owner) via User & SSO Group ===
	// Share artA with group "design" (Charlie) = read, and group "engineering" (Bob) = contribute.
	require.Equal(t, http.StatusOK, call(t, alice, http.MethodPut, feURL+"/api/v1/artefacts/"+artA+"/shares", artv1.SetShareRequest{
		PrincipalType: "group", Principal: "design", Role: "read",
	}, appHdr).Status)
	require.Equal(t, http.StatusOK, call(t, alice, http.MethodPut, feURL+"/api/v1/artefacts/"+artA+"/shares", artv1.SetShareRequest{
		PrincipalType: "group", Principal: "engineering", Role: "contribute",
	}, appHdr).Status)

	// Charlie (read): sees artA in shared, reads stats, gets 403 on DB write, 403 on code publish, 403 on share list.
	r = call(t, charlie, http.MethodGet, feURL+"/api/v1/artefacts/shared", nil, appHdr)
	require.Equal(t, http.StatusOK, r.Status)
	assert.Contains(t, string(r.Body), artA)
	assert.Equal(t, http.StatusOK, call(t, charlie, http.MethodGet, feURL+"/api/v1/artefacts/"+artA+"/db/stats", nil, appHdr).Status)
	assert.Equal(t, http.StatusForbidden, call(t, charlie, http.MethodPut, feURL+"/api/v1/artefacts/"+artA+"/db/collections/ledger/documents/c1", artv1.PutDocumentRequest{Data: json.RawMessage(`{"v":1}`)}, appHdr).Status)
	assert.Equal(t, http.StatusForbidden, call(t, charlie, http.MethodPost, feURL+"/api/v1/artefacts/"+artA+"/versions", artv1.PublishVersionRequest{Files: []artv1.FileInput{{Path: "index.html", Content: "x"}}}, appHdr).Status)
	assert.Equal(t, http.StatusForbidden, call(t, charlie, http.MethodGet, feURL+"/api/v1/artefacts/"+artA+"/shares", nil, appHdr).Status)

	// Bob (contribute): CAN write DocDB, gets 403 on code publish and 403 on shares.
	require.Equal(t, http.StatusOK, call(t, bob, http.MethodPut, feURL+"/api/v1/artefacts/"+artA+"/db/collections/ledger/documents/b1", artv1.PutDocumentRequest{Data: json.RawMessage(`{"by":"bob","amount":120}`)}, appHdr).Status)
	assert.Equal(t, http.StatusForbidden, call(t, bob, http.MethodPost, feURL+"/api/v1/artefacts/"+artA+"/versions", artv1.PublishVersionRequest{Files: []artv1.FileInput{{Path: "index.html", Content: "x"}}}, appHdr).Status)
	assert.Equal(t, http.StatusForbidden, call(t, bob, http.MethodGet, feURL+"/api/v1/artefacts/"+artA+"/shares", nil, appHdr).Status)

	// Upgrade Bob directly (by email!) to "editor" -> effective role is max(group:contribute, user:editor) = editor!
	require.Equal(t, http.StatusOK, call(t, alice, http.MethodPut, feURL+"/api/v1/artefacts/"+artA+"/shares", artv1.SetShareRequest{
		PrincipalType: "user", Principal: "bob@corp.io", Role: "editor",
	}, appHdr).Status)
	// Bob can publish v2 (patch mode), still 403 on shares & metadata & delete!
	require.Equal(t, http.StatusCreated, call(t, bob, http.MethodPost, feURL+"/api/v1/artefacts/"+artA+"/versions", artv1.PublishVersionRequest{
		Mode:    "patch",
		Message: "Bob edited SPA",
		Files:   []artv1.FileInput{{Path: "assets/app.mjs", Content: `export const version = 2;`}},
	}, appHdr).Status)
	assert.Equal(t, http.StatusForbidden, call(t, bob, http.MethodGet, feURL+"/api/v1/artefacts/"+artA+"/shares", nil, appHdr).Status)
	assert.Equal(t, http.StatusForbidden, call(t, bob, http.MethodDelete, feURL+"/api/v1/artefacts/"+artA, nil, appHdr).Status)

	// === 6. Per-artefact origins on a separate domain: Deep Routes, Binary Assets & Cross-Artefact Isolation ===
	tkA := call(t, bob, http.MethodPost, feURL+"/api/v1/artefacts/"+artA+"/render-ticket", nil, appHdr)
	require.Equal(t, http.StatusOK, tkA.Status)
	var ticketA artv1.RenderTicketResponse
	require.NoError(t, json.Unmarshal(tkA.Body, &ticketA))
	assert.Equal(t, "http://app.localhost:8080/a/"+artA, ticketA.RenderURL)

	appHost := "app.localhost:8080"
	baseA := "/_r/" + artA
	baseB := "/_r/" + artB
	// Each artefact is served from its own origin on the SEPARATE artefact domain.
	artHostA := artA + ".usercontent.localhost:8080"
	artHostB := artB + ".usercontent.localhost:8080"
	renderOriginA := "http://" + artHostA
	artHdrA := map[string]string{"Host": artHostA, "Sec-Fetch-Dest": "iframe"}
	artHdrB := map[string]string{"Host": artHostB, "Sec-Fetch-Dest": "iframe"}

	// Replay ticketA against artB MUST fail (401)!
	assert.Equal(t, http.StatusUnauthorized, call(t, plain, http.MethodPost, feURL+baseB+"/_auth/exchange", map[string]string{
		"ticket": ticketA.Ticket,
	}, map[string]string{"Host": appHost, "Origin": "http://" + appHost}).Status)

	// Redeem ticketA on artA -> returns {asset_token, render_origin, tab_token} with ZERO cookies!
	exA := exchangeTicket(t, plain, feURL, artA, appHost, ticketA.Ticket)
	tabTokenA := exA.TabToken
	assert.Equal(t, renderOriginA, exA.RenderOrigin)
	assetPrefixA := "/t/" + exA.AssetToken

	// SPA root, ES module, PNG image, webmanifest, AND client-side deep route (/dashboard/42) all work!
	idxRes := call(t, plain, http.MethodGet, feURL+assetPrefixA+"/", nil, artHdrA)
	require.Equal(t, http.StatusOK, idxRes.Status)
	assert.Contains(t, string(idxRes.Body), `/_runtime/artefact.js`)
	assert.Contains(t, string(idxRes.Body), `<base href="`+assetPrefixA+`/">`)
	assert.NotContains(t, string(idxRes.Body), "/_r/")
	cspA := idxRes.Header.Get("Content-Security-Policy")
	assert.Contains(t, cspA, "sandbox allow-scripts allow-forms allow-popups allow-downloads allow-same-origin;")
	assert.Contains(t, cspA, "default-src "+renderOriginA+assetPrefixA+"/")
	assert.Contains(t, cspA, "worker-src "+renderOriginA+assetPrefixA+"/ blob:")
	assert.Contains(t, cspA, "frame-src 'none'")
	assert.Contains(t, cspA, "object-src 'none'")
	assert.Contains(t, cspA, "form-action 'none'")
	assert.NotContains(t, cspA, "allow-top-navigation")

	// Artefact content MUST NEVER be served from the app host (only /_r/<id>/_auth|_db|_ws exist there).
	assert.Equal(t, http.StatusNotFound, call(t, plain, http.MethodGet, feURL+baseA+assetPrefixA+"/", nil, appHdr).Status)

	// Deep SPA route /t/<tok>/dashboard/42 falls back cleanly to index.html on the artefact origin!
	deepRes := call(t, plain, http.MethodGet, feURL+assetPrefixA+"/dashboard/42", nil, artHdrA)
	require.Equal(t, http.StatusOK, deepRes.Status)
	assert.Contains(t, string(deepRes.Body), `Finance SPA`)
	assert.Contains(t, string(deepRes.Body), `/_runtime/artefact.js`)

	// Missing static asset returns 404 (not index.html!).
	assert.Equal(t, http.StatusNotFound, call(t, plain, http.MethodGet, feURL+assetPrefixA+"/assets/missing.js", nil, artHdrA).Status)

	// ES module & PNG image served with exact MIME types + same-origin CORP (same origin as the document) + nosniff!
	mjsRes := call(t, plain, http.MethodGet, feURL+assetPrefixA+"/assets/app.mjs", nil, artHdrA)
	require.Equal(t, http.StatusOK, mjsRes.Status)
	assert.Contains(t, mjsRes.Header.Get("Content-Type"), "application/javascript")
	assert.Equal(t, "same-origin", mjsRes.Header.Get("Cross-Origin-Resource-Policy"))
	assert.Contains(t, string(mjsRes.Body), "version = 2")

	pngRes := call(t, plain, http.MethodGet, feURL+assetPrefixA+"/assets/logo.png", nil, artHdrA)
	require.Equal(t, http.StatusOK, pngRes.Status)
	assert.Equal(t, "image/png", pngRes.Header.Get("Content-Type"))
	assert.Equal(t, pngBytes, pngRes.Body)

	// CROSS-ARTEFACT & CROSS-SITE ATTACKS:
	// 1) Replaying assetTokenA on artB's origin -> 401!
	assert.Equal(t, http.StatusUnauthorized, call(t, plain, http.MethodGet, feURL+"/t/"+exA.AssetToken+"/", nil, artHdrB).Status)
	// 2) Replaying tabTokenA on artB's /_db -> 401!
	assert.Equal(t, http.StatusUnauthorized, call(t, plain, http.MethodGet, feURL+baseB+"/_db/stats", nil, map[string]string{
		"Host": appHost, "Authorization": "Bearer " + tabTokenA,
	}).Status)
	// 3) Origin: null MUST be rejected (403) on BOTH backend /api/v1/* AND renderer /_r/*/_db/*!
	assert.Equal(t, http.StatusForbidden, call(t, alice, http.MethodGet, feURL+"/api/v1/artefacts", nil, map[string]string{
		"Host": appHost, "Origin": "null",
	}).Status)
	assert.Equal(t, http.StatusForbidden, call(t, plain, http.MethodPut, feURL+baseA+"/_db/collections/ledger/documents/csrf", map[string]any{"data": map[string]any{"x": 1}}, map[string]string{
		"Host": appHost, "Origin": "null", "Authorization": "Bearer " + tabTokenA,
	}).Status)
	// 4) Cross-origin CSRF from evil origin calling artA's /_db PUT -> 403!
	assert.Equal(t, http.StatusForbidden, call(t, plain, http.MethodPut, feURL+baseA+"/_db/collections/ledger/documents/csrf", map[string]any{"data": map[string]any{"x": 1}}, map[string]string{
		"Host": appHost, "Origin": "http://evil.example.com", "Authorization": "Bearer " + tabTokenA,
	}).Status)
	// 5) Charlie's read-only render tab token CANNOT write to /_db -> 403!
	tkCharlie := call(t, charlie, http.MethodPost, feURL+"/api/v1/artefacts/"+artA+"/render-ticket", nil, appHdr)
	require.Equal(t, http.StatusOK, tkCharlie.Status)
	var ticketC artv1.RenderTicketResponse
	require.NoError(t, json.Unmarshal(tkCharlie.Body, &ticketC))
	exC := exchangeTicket(t, plain, feURL, artA, appHost, ticketC.Ticket)
	tabTokenC := exC.TabToken
	assert.Equal(t, http.StatusOK, call(t, plain, http.MethodGet, feURL+baseA+"/_db/collections/ledger/documents", nil, map[string]string{
		"Host": appHost, "Authorization": "Bearer " + tabTokenC,
	}).Status)
	assert.Equal(t, http.StatusForbidden, call(t, plain, http.MethodPut, feURL+baseA+"/_db/collections/ledger/documents/c2", map[string]any{"data": map[string]any{"x": 1}}, map[string]string{
		"Host": appHost, "Origin": "http://" + appHost, "Authorization": "Bearer " + tabTokenC,
	}).Status)

	// 6) DocumentDB Quota enforcement in Docker PG (> 96 KiB -> 413 Payload Too Large)!
	bigDoc := map[string]any{"data": map[string]any{"blob": strings.Repeat("Z", 100<<10)}}
	assert.Equal(t, http.StatusRequestEntityTooLarge, call(t, plain, http.MethodPut, feURL+baseA+"/_db/collections/ledger/documents/huge", bigDoc, map[string]string{
		"Host": appHost, "Origin": "http://" + appHost, "Authorization": "Bearer " + tabTokenA,
	}).Status)

	// === 7. PAT IDOR + Full OAuth 2.1 PKCE Flow + MCP IDOR + Cross-Pod Live WebSocket Reload ===
	patAliceRes := call(t, alice, http.MethodPost, feURL+"/api/v1/pats", idv1.CreatePATRequest{Name: "Alice MCP"}, appHdr)
	require.Equal(t, http.StatusCreated, patAliceRes.Status)
	var patAlice idv1.CreatePATResponse
	require.NoError(t, json.Unmarshal(patAliceRes.Body, &patAlice))

	// Bob CANNOT revoke Alice's PAT (PAT IDOR -> 404)!
	assert.Equal(t, http.StatusNotFound, call(t, bob, http.MethodDelete, feURL+"/api/v1/pats/"+patAlice.PAT.ID, nil, appHdr).Status)

	// Eve creates her own PAT and tries MCP get_artefact on Alice's artA via http://localhost:8080/mcp -> MCP error ARTEFACT_NOT_FOUND!
	patEveRes := call(t, eve, http.MethodPost, feURL+"/api/v1/pats", idv1.CreatePATRequest{Name: "Eve MCP"}, appHdr)
	require.Equal(t, http.StatusCreated, patEveRes.Status)
	var patEve idv1.CreatePATResponse
	require.NoError(t, json.Unmarshal(patEveRes.Body, &patEve))

	// Verify GET /mcp with valid PAT returns 405 JSON (not text/html), and POST /mcp initializes + calls tools cleanly on :8080/mcp!
	getMCP := call(t, plain, http.MethodGet, feURL+"/mcp", nil, map[string]string{"Host": "localhost:8080", "Authorization": "Bearer " + patAlice.Token})
	assert.Equal(t, http.StatusMethodNotAllowed, getMCP.Status)
	assert.Contains(t, getMCP.Header.Get("Content-Type"), "application/json")

	initMCP := call(t, plain, http.MethodPost, feURL+"/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 9, "method": "initialize",
		"params": map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "test", "version": "1.0"}},
	}, map[string]string{"Host": "localhost:8080", "Authorization": "Bearer " + patAlice.Token})
	require.Equal(t, http.StatusOK, initMCP.Status, string(initMCP.Body))
	assert.Contains(t, initMCP.Header.Get("Content-Type"), "application/json")
	assert.Contains(t, string(initMCP.Body), `"protocolVersion":"2025-03-26"`)

	// Verify /mcp strictly rejects Origin: null (opaque/sandboxed callers) with 403!
	nullMCP := call(t, plain, http.MethodPost, feURL+"/mcp", map[string]any{"jsonrpc": "2.0", "id": 99, "method": "tools/list"}, map[string]string{
		"Host": appHost, "Origin": "null", "Authorization": "Bearer " + patAlice.Token,
	})
	assert.Equal(t, http.StatusForbidden, nullMCP.Status)

	eveMCP := call(t, plain, http.MethodPost, feURL+"/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 10, "method": "tools/call",
		"params": map[string]any{"name": "get_artefact", "arguments": map[string]any{"artefact_id": artA}},
	}, map[string]string{"Host": "localhost:8080", "Authorization": "Bearer " + patEve.Token})
	require.Equal(t, http.StatusOK, eveMCP.Status)
	assert.Contains(t, string(eveMCP.Body), `"isError":true`)
	assert.Contains(t, string(eveMCP.Body), `ARTEFACT_NOT_FOUND`)

	// Full OAuth 2.1 + PKCE S256 flow for Alice on Backend pod!
	regRes := call(t, plain, http.MethodPost, beURL+"/oauth/register", idv1.OAuthRegisterRequest{
		ClientName: "Claude Desktop", RedirectURIs: []string{"http://127.0.0.1:4321/cb"},
	}, nil)
	require.Equal(t, http.StatusCreated, regRes.Status)
	var oauthClient idv1.OAuthRegisterResponse
	require.NoError(t, json.Unmarshal(regRes.Body, &oauthClient))

	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk-extra-entropy-123"
	challenge := crypto.SHA256Base64URL(verifier)
	authForm := url.Values{
		"client_id":             {oauthClient.ClientID},
		"redirect_uri":          {"http://127.0.0.1:4321/cb"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"scope":                 {"mcp"},
		"state":                 {"st-42"},
	}
	// Fetch consent form to obtain the session-bound CSRF token.
	consentRes := call(t, alice, http.MethodGet, feURL+"/oauth/authorize?"+authForm.Encode(), nil, appHdr)
	require.Equal(t, http.StatusOK, consentRes.Status)
	csrfMatch := regexp.MustCompile(`name="csrf_token"\s+value="([^"]+)"`).FindSubmatch(consentRes.Body)
	require.Len(t, csrfMatch, 2, "consent form must contain csrf_token")
	authForm.Set("csrf_token", string(csrfMatch[1]))

	authRes := call(t, alice, http.MethodPost, feURL+"/oauth/authorize", authForm, appHdr)
	require.Equal(t, http.StatusFound, authRes.Status)
	loc, err := url.Parse(authRes.Header.Get("Location"))
	require.NoError(t, err)
	assert.Equal(t, "st-42", loc.Query().Get("state"))
	authCode := loc.Query().Get("code")
	require.NotEmpty(t, authCode)

	tokRes := call(t, plain, http.MethodPost, beURL+"/oauth/token", url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {oauthClient.ClientID},
		"redirect_uri":  {"http://127.0.0.1:4321/cb"},
		"code":          {authCode},
		"code_verifier": {verifier},
	}, nil)
	require.Equal(t, http.StatusOK, tokRes.Status, string(tokRes.Body))
	var oauthTok idv1.OAuthTokenResponse
	require.NoError(t, json.Unmarshal(tokRes.Body, &oauthTok))
	require.NotEmpty(t, oauthTok.AccessToken)

	// Connect WebSocket to the Frontend container for artA, authenticate with tabTokenA.
	wsURL := "ws" + strings.TrimPrefix(feURL, "http") + baseA + "/_ws"
	wsConn, wsResp, err := websocket.DefaultDialer.Dial(wsURL, http.Header{
		"Host":   []string{appHost},
		"Origin": []string{"http://" + appHost},
	})
	require.NoError(t, err)
	if wsResp != nil && wsResp.Body != nil {
		_ = wsResp.Body.Close()
	}
	defer func() { _ = wsConn.Close() }()
	require.NoError(t, wsConn.WriteJSON(map[string]string{"type": "auth", "token": tabTokenA}))
	require.NoError(t, wsConn.SetReadDeadline(time.Now().Add(5*time.Second)))
	_, readyPayload, err := wsConn.ReadMessage()
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"ready"}`, string(readyPayload))

	// Alice publishes v3 via MCP on the Backend container using her OAuth 2.1 access token!
	mcpUpdate := call(t, plain, http.MethodPost, beURL+"/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 11, "method": "tools/call",
		"params": map[string]any{
			"name": "update_artefact_files",
			"arguments": map[string]any{
				"artefact_id": artA,
				"mode":        "patch",
				"message":     "OAuth 2.1 MCP update v3",
				"files":       []map[string]any{{"path": "assets/app.mjs", "content": "export const version = 3;"}},
			},
		},
	}, map[string]string{"Authorization": "Bearer " + oauthTok.AccessToken})
	require.Equal(t, http.StatusOK, mcpUpdate.Status, string(mcpUpdate.Body))
	assert.Contains(t, string(mcpUpdate.Body), `\"version\": 3`)

	// Frontend container receives PG LISTEN/NOTIFY and pushes v3 over WebSocket!
	require.NoError(t, wsConn.SetReadDeadline(time.Now().Add(5*time.Second)))
	_, wsPayload, err := wsConn.ReadMessage()
	require.NoError(t, err)
	assert.JSONEq(t, fmt.Sprintf(`{"type":"version_updated","version":%d}`, 3), string(wsPayload))
}
