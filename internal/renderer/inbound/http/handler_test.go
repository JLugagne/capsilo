package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/pkg/renderhost"
	"github.com/JLugagne/capsilo/internal/renderer/app"
	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport/artefactporttest"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport/identityporttest"
	renderhttp "github.com/JLugagne/capsilo/internal/renderer/inbound/http"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRendererExchangeSandboxCSPAndOpaqueOriginIsolation(t *testing.T) {
	artA := uuid.NewString()
	artB := uuid.NewString()

	svc := app.New(app.Deps{
		Identity: &identityporttest.MockIdentity{
			ExchangeTicketFn: func(_ context.Context, raw, aid string) (identityport.ExchangedTokens, error) {
				if raw == "tk-a" && aid == artA {
					return identityport.ExchangedTokens{
						Session:     identityport.Session{UserID: "u1", ArtefactID: artA, Role: "contribute", ExpiresAt: time.Now().Add(time.Hour)},
						CookieToken: "asset-tok-a",
						TabToken:    "tab-a",
					}, nil
				}
				return identityport.ExchangedTokens{}, domain.ErrUnauthorized
			},
			ValidateCookieFn: func(_ context.Context, ck, aid string) (identityport.Session, error) {
				if ck == "asset-tok-a" && aid == artA {
					return identityport.Session{UserID: "u1", ArtefactID: artA, Role: "contribute"}, nil
				}
				return identityport.Session{}, domain.ErrUnauthorized
			},
			ValidateTabTokenFn: func(_ context.Context, tok, aid string) (identityport.Session, error) {
				if tok == "tab-a" && aid == artA {
					return identityport.Session{
						UserID:      "u1",
						Email:       "alice@corp.io",
						DisplayName: "Alice Martin",
						Groups:      []string{"engineering", "platform"},
						ArtefactID:  artA,
						Role:        "contribute",
					}, nil
				}
				return identityport.Session{}, domain.ErrUnauthorized
			},
		},
		Artefacts: &artefactporttest.MockArtefacts{
			GetPagesFn:   func(context.Context, string, int) ([]artefactport.Page, error) { return nil, nil },
			RecordViewFn: func(context.Context, string) error { return nil },
			GetPublicAccessFn: func(_ context.Context, _ string) (string, error) {
				return "none", nil
			},
			GetFileFn: func(_ context.Context, aid, path string, _ int) (artefactport.File, error) {
				return artefactport.File{Path: "index.html", MIMEType: "text/html", Content: []byte("<html><head></head><body>OK</body></html>"), VersionNum: 2}, nil
			},
			PutDocumentFn: func(_ context.Context, aid string, _ artefactport.Caller, col, id string, data json.RawMessage, _ *int) (artefactport.Document, error) {
				return artefactport.Document{Collection: col, ID: id, Data: data, Version: 1}, nil
			},
		},
	})

	h := newHandler(t, svc)
	app := "http://app.localhost:8080"
	hostA := "http://" + artA + ".usercontent.localhost:8080"
	hostB := "http://" + artB + ".usercontent.localhost:8080"

	// 1. Exchange on the APP host (Host Shell same-origin) -> asset_token + tab_token + the
	//    artefact's dedicated render_origin, zero cookies.
	rec := do(h, http.MethodPost, app+"/_r/"+artA+"/_auth/exchange", `{"ticket":"tk-a"}`, map[string]string{"Origin": app})
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, rec.Result().Cookies(), "exchange MUST NOT set cookies")
	var exch struct {
		AssetToken   string `json:"asset_token"`
		TabToken     string `json:"tab_token"`
		Role         string `json:"role"`
		RenderOrigin string `json:"render_origin"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &exch))
	assert.Equal(t, "asset-tok-a", exch.AssetToken)
	assert.Equal(t, "tab-a", exch.TabToken)
	assert.Equal(t, hostA, exch.RenderOrigin)

	// Exchange from Origin: null, from an artefact origin, or ON an artefact host MUST fail.
	assert.Equal(t, http.StatusForbidden, do(h, http.MethodPost, app+"/_r/"+artA+"/_auth/exchange", `{"ticket":"tk-a"}`, map[string]string{"Origin": "null"}).Code)
	assert.Equal(t, http.StatusForbidden, do(h, http.MethodPost, app+"/_r/"+artA+"/_auth/exchange", `{"ticket":"tk-a"}`, map[string]string{"Origin": hostA}).Code)
	assert.Equal(t, http.StatusForbidden, do(h, http.MethodPost, app+"/_r/"+artA+"/_auth/exchange", `{"ticket":"tk-a"}`, map[string]string{"Origin": "http://cdn.usercontent.localhost:8080"}).Code)
	assert.Equal(t, http.StatusNotFound, do(h, http.MethodPost, hostA+"/_r/"+artA+"/_auth/exchange", `{"ticket":"tk-a"}`, map[string]string{"Origin": hostA}).Code)

	// 2. Render HTML on the artefact's OWN host, framed by the app.
	rec2 := do(h, http.MethodGet, hostA+"/t/"+exch.AssetToken+"/", "", map[string]string{"Sec-Fetch-Dest": "iframe"})
	require.Equal(t, http.StatusOK, rec2.Code)
	body := rec2.Body.String()
	assert.Contains(t, body, `<script src="/_runtime/artefact.js"`)
	assert.Contains(t, body, `<base href="/t/`+exch.AssetToken+`/">`)
	assert.NotContains(t, body, "/_r/")
	csp := rec2.Header().Get("Content-Security-Policy")
	assert.Contains(t, csp, "sandbox allow-scripts allow-forms allow-popups allow-downloads allow-same-origin;")
	assert.Contains(t, csp, "connect-src "+hostA+"/t/"+exch.AssetToken+"/ http://cdn.usercontent.localhost:8080;")
	assert.Contains(t, csp, "frame-ancestors "+app)
	assert.Contains(t, csp, "form-action 'none'")
	assert.Equal(t, "nosniff", rec2.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "same-origin", rec2.Header().Get("Cross-Origin-Resource-Policy"))
	assert.Empty(t, rec2.Header().Get("Access-Control-Allow-Origin"))
	assert.Empty(t, rec2.Result().Cookies(), "artefact hosts MUST NEVER set cookies")

	// Opening an artefact document top-level is redirected to the app viewer (Host Shell).
	recTop := do(h, http.MethodGet, hostA+"/t/"+exch.AssetToken+"/", "", map[string]string{"Sec-Fetch-Dest": "document"})
	assert.Equal(t, http.StatusSeeOther, recTop.Code)
	assert.Equal(t, app+"/a/"+artA, recTop.Header().Get("Location"))

	// Only GET/HEAD exist on artefact hosts.
	assert.NotEqual(t, http.StatusOK, do(h, http.MethodPost, hostA+"/t/"+exch.AssetToken+"/", "x", nil).Code)

	// 3. The token of A replayed on B's host MUST fail with 401.
	assert.Equal(t, http.StatusUnauthorized, do(h, http.MethodGet, hostB+"/t/"+exch.AssetToken+"/", "", map[string]string{"Sec-Fetch-Dest": "iframe"}).Code)

	// 4. Artefact content is NEVER served from the app host (it would run with the app's origin).
	for _, p := range []string{"/_r/" + artA + "/t/" + exch.AssetToken + "/", "/_r/" + artA + "/_runtime/artefact.js", "/_r/" + artA + "/_runtime/libs/mermaid.min.js"} {
		assert.Equal(t, http.StatusNotFound, do(h, http.MethodGet, app+p, "", nil).Code, p)
	}
	assert.False(t, h.MatchesRequest(httptest.NewRequest(http.MethodGet, app+"/t/"+exch.AssetToken+"/", nil)))

	// 5. Host-Shell-only APIs do not exist on artefact hosts.
	for _, p := range []string{"/_r/" + artA + "/_auth/me", "/_r/" + artA + "/_db/stats", "/_r/" + artA + "/_ws", "/_db/stats", "/_auth/me", "/_ws", "/api/v1/me", "/mcp", "/"} {
		assert.Equal(t, http.StatusNotFound, do(h, http.MethodGet, hostA+p, "", map[string]string{"Authorization": "Bearer tab-a"}).Code, p)
	}

	// 6. Unknown hosts under the artefact domain are owned by the renderer (never the SPA) and 404.
	for _, host := range []string{"http://usercontent.localhost:8080", "http://evil.usercontent.localhost:8080", "http://x." + artA + ".usercontent.localhost:8080"} {
		r := httptest.NewRequest(http.MethodGet, host+"/", nil)
		assert.True(t, h.MatchesRequest(r), host)
		assert.Equal(t, http.StatusNotFound, do(h, http.MethodGet, host+"/t/"+exch.AssetToken+"/", "", nil).Code, host)
	}

	// 7. Cross-artefact tab_token replay on /_db MUST fail with 401.
	assert.Equal(t, http.StatusUnauthorized, do(h, http.MethodPut, app+"/_r/"+artB+"/_db/collections/notes/documents/1", `{"data":{"x":1}}`, map[string]string{"Origin": app, "Authorization": "Bearer tab-a"}).Code)

	// 8. /_db writes from Origin: null, a foreign origin, or an artefact origin MUST fail with 403.
	for _, origin := range []string{"null", "http://evil.example.com", hostA, "http://cdn.usercontent.localhost:8080"} {
		assert.Equal(t, http.StatusForbidden, do(h, http.MethodPut, app+"/_r/"+artA+"/_db/collections/notes/documents/1", `{"data":{"x":1}}`, map[string]string{"Origin": origin, "Authorization": "Bearer tab-a"}).Code, origin)
	}

	// 9. Same-origin Host Shell /_db PUT with tab token succeeds.
	assert.Equal(t, http.StatusOK, do(h, http.MethodPut, app+"/_r/"+artA+"/_db/collections/notes/documents/1", `{"data":{"x":1}}`, map[string]string{"Origin": app, "Authorization": "Bearer tab-a"}).Code)

	// 10. Same-origin Host Shell /_auth/me returns SSO profile snapshot.
	rec6 := do(h, http.MethodGet, app+"/_r/"+artA+"/_auth/me", "", map[string]string{"Origin": app, "Authorization": "Bearer tab-a"})
	require.Equal(t, http.StatusOK, rec6.Code)
	var meResp struct {
		Authenticated bool     `json:"authenticated"`
		ID            string   `json:"id"`
		Email         string   `json:"email"`
		DisplayName   string   `json:"display_name"`
		Groups        []string `json:"groups"`
		Role          string   `json:"role"`
		RenderOrigin  string   `json:"render_origin"`
	}
	require.NoError(t, json.Unmarshal(rec6.Body.Bytes(), &meResp))
	assert.Equal(t, hostA, meResp.RenderOrigin)
	assert.True(t, meResp.Authenticated)
	assert.Equal(t, "alice@corp.io", meResp.Email)
	assert.Equal(t, "contribute", meResp.Role)
}

func newHandler(t *testing.T, svc *app.App) *renderhttp.Handler {
	t.Helper()
	rh, err := renderhost.Parse("http", "usercontent.localhost:8080")
	require.NoError(t, err)
	return renderhttp.NewHandler(svc, renderhttp.NewHub(), renderhttp.Config{
		AppOrigin:        "http://app.localhost:8080",
		RenderHost:       rh,
		TrustedProxyHops: 1,
	})
}

func do(h http.Handler, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	var rdr *strings.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	} else {
		rdr = strings.NewReader("")
	}
	req := httptest.NewRequest(method, target, rdr)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestRendererPublicAnonymousAccess(t *testing.T) {
	artPub := uuid.NewString()
	artPriv := uuid.NewString()

	svc := app.New(app.Deps{
		Identity: &identityporttest.MockIdentity{
			ValidateCookieFn: func(context.Context, string, string) (identityport.Session, error) {
				return identityport.Session{}, domain.ErrUnauthorized
			},
			ValidateTabTokenFn: func(context.Context, string, string) (identityport.Session, error) {
				return identityport.Session{}, domain.ErrUnauthorized
			},
		},
		Artefacts: &artefactporttest.MockArtefacts{
			GetPagesFn: func(context.Context, string, int) ([]artefactport.Page, error) { return nil, nil },
			GetPublicAccessFn: func(_ context.Context, aid string) (string, error) {
				if aid == artPub {
					return "read", nil
				}
				return "none", nil
			},
			GetFileFn: func(_ context.Context, aid, path string, _ int) (artefactport.File, error) {
				return artefactport.File{Path: "index.html", MIMEType: "text/html", Content: []byte("<html><body>Public OK</body></html>"), VersionNum: 1}, nil
			},
			ListDocumentsFn: func(_ context.Context, aid string, _ artefactport.Caller, col string, _ artefactport.ListOptions) ([]artefactport.Document, error) {
				return []artefactport.Document{{Collection: col, ID: "d1", Data: json.RawMessage(`{"k":1}`), Version: 1}}, nil
			},
			PutDocumentFn: func(_ context.Context, aid string, caller artefactport.Caller, col, id string, data json.RawMessage, _ *int) (artefactport.Document, error) {
				if caller.Role == "read" {
					return artefactport.Document{}, domain.ErrForbidden
				}
				return artefactport.Document{Collection: col, ID: id, Data: data, Version: 1}, nil
			},
		},
	})

	h := newHandler(t, svc)
	app := "http://app.localhost:8080"
	hostPub := "http://" + artPub + ".usercontent.localhost:8080"
	hostPriv := "http://" + artPriv + ".usercontent.localhost:8080"

	// 1. Anonymous GET on a public artefact via its own host /t/public/ succeeds, sandboxed.
	rec := do(h, http.MethodGet, hostPub+"/t/public/", "", map[string]string{"Sec-Fetch-Dest": "iframe"})
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Public OK")
	assert.Contains(t, rec.Header().Get("Content-Security-Policy"), "sandbox allow-scripts allow-forms allow-popups allow-downloads allow-same-origin;")

	// 2. Anonymous GET on a private artefact MUST fail with 401.
	assert.Equal(t, http.StatusUnauthorized, do(h, http.MethodGet, hostPriv+"/t/public/", "", map[string]string{"Sec-Fetch-Dest": "iframe"}).Code)

	// Anonymous Host Shell /_auth/me on a public artefact returns its dedicated render origin.
	anonMe := do(h, http.MethodGet, app+"/_r/"+artPub+"/_auth/me", "", map[string]string{"Origin": app})
	require.Equal(t, http.StatusOK, anonMe.Code)
	assert.Contains(t, anonMe.Body.String(), `"render_origin":"`+hostPub+`"`)

	// 3. Anonymous Host Shell GET /_db on a public read artefact succeeds; PUT returns 403.
	assert.Equal(t, http.StatusOK, do(h, http.MethodGet, app+"/_r/"+artPub+"/_db/collections/notes/documents", "", map[string]string{"Origin": app}).Code)
	assert.Equal(t, http.StatusForbidden, do(h, http.MethodPut, app+"/_r/"+artPub+"/_db/collections/notes/documents/d2", `{"data":{"x":1}}`, map[string]string{"Origin": app}).Code)

	// 4. Built-in runtime libraries are served same-origin from the artefact's own host.
	for _, tc := range []struct {
		libPath string
		wantCT  string
	}{
		{"mermaid.min.js", "application/javascript"},
		{"rough.min.js", "application/javascript"},
		{"chart.umd.min.js", "application/javascript"},
		{"motion.js", "application/javascript"},
		{"katex.min.js", "application/javascript"},
		{"katex.min.css", "text/css"},
		{"oa-ui@1/oa-ui.css", "text/css"},
		{"oa-ui@1/fonts/geist-latin-wght-normal.woff2", "font/woff2"},
		{"oa-ui@1/fonts/geist-mono-latin-wght-normal.woff2", "font/woff2"},
	} {
		libRec := do(h, http.MethodGet, hostPub+"/_runtime/libs/"+tc.libPath, "", nil)
		require.Equal(t, http.StatusOK, libRec.Code, "lib %s must be served", tc.libPath)
		assert.Contains(t, libRec.Header().Get("Content-Type"), tc.wantCT)
		assert.Equal(t, "same-origin", libRec.Header().Get("Cross-Origin-Resource-Policy"))
		assert.Empty(t, libRec.Header().Get("Access-Control-Allow-Origin"))
		assert.NotEmpty(t, libRec.Body.Bytes())
	}
	rt := do(h, http.MethodGet, hostPub+"/_runtime/artefact.js", "", nil)
	require.Equal(t, http.StatusOK, rt.Code)
	assert.Equal(t, "same-origin", rt.Header().Get("Cross-Origin-Resource-Policy"))

	// Unknown library returns 404; traversal never returns 200.
	assert.Equal(t, http.StatusNotFound, do(h, http.MethodGet, hostPub+"/_runtime/libs/nonexistent.js", "", nil).Code)
	assert.NotEqual(t, http.StatusOK, do(h, http.MethodGet, hostPub+"/_runtime/libs/../runtime.js", "", nil).Code)
}

// The runtime hands the private bridge MessagePort to its parent: it MUST target the app
// origin explicitly, never '*' (defence in depth on top of frame-ancestors).
func TestRuntimeNeverPostsTheBridgeToAnyOrigin(t *testing.T) {
	h := newHandler(t, app.New(app.Deps{Identity: &identityporttest.MockIdentity{}, Artefacts: &artefactporttest.MockArtefacts{}}))
	rec := do(h, http.MethodGet, "http://"+uuid.NewString()+".usercontent.localhost:8080/_runtime/artefact.js", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	js := rec.Body.String()
	wildcard := regexp.MustCompile(`postMessage\([^;]*,\s*['"]\*['"]`)
	assert.Empty(t, wildcard.FindAllString(js, -1), "runtime must never postMessage to '*'")
	assert.Contains(t, js, "resolveAppOrigin()", "bridge init must target the resolved app origin")
}

// The console and CSP relay (S1) travels only over the authenticated bridge port, as
// capped text: the parent window only ever receives the handshake that carries the port.
func TestRuntimeRelaysConsoleOnlyOverTheBridgePort(t *testing.T) {
	h := newHandler(t, app.New(app.Deps{Identity: &identityporttest.MockIdentity{}, Artefacts: &artefactporttest.MockArtefacts{}}))
	rec := do(h, http.MethodGet, "http://"+uuid.NewString()+".usercontent.localhost:8080/_runtime/artefact.js", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	js := rec.Body.String()
	assert.Equal(t, 1, strings.Count(js, "window.parent.postMessage("), "only the bridge handshake may target the parent window")
	assert.Contains(t, js, "const CONSOLE_MAX_TEXT = 2048;")
	assert.Contains(t, js, "const CONSOLE_MAX_PER_SEC = 50;")
	assert.Contains(t, js, "sendBridge({ type: 'oa:console', level: level, text: String(text).slice(0, CONSOLE_MAX_TEXT) });")
	assert.Contains(t, js, "sendBridge({ type: 'oa:console:dropped', count: count });")
	assert.Contains(t, js, "'securitypolicyviolation'")
	assert.NotContains(t, js, "outerHTML")
}

func TestRuntimeSoftReloadStaysWithinTheTokenScope(t *testing.T) {
	h := newHandler(t, app.New(app.Deps{Identity: &identityporttest.MockIdentity{}, Artefacts: &artefactporttest.MockArtefacts{}}))
	rec := do(h, http.MethodGet, "http://"+uuid.NewString()+".usercontent.localhost:8080/_runtime/artefact.js", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	js := rec.Body.String()
	assert.Contains(t, js, "oa:softreload")
	assert.Contains(t, js, "credentials: 'omit'")
	assert.Contains(t, js, "softInScope(")
}

// Visitor files travel only over the bridge port (the Host Shell re-validates and calls
// /_r/<id>/_files/*); bytes are read back from this origin only, without credentials.
func TestRuntimeVisitorFilesGoThroughTheBridgeAndStayOnTheTokenPath(t *testing.T) {
	h := newHandler(t, app.New(app.Deps{Identity: &identityporttest.MockIdentity{}, Artefacts: &artefactporttest.MockArtefacts{}}))
	rec := do(h, http.MethodGet, "http://"+uuid.NewString()+".usercontent.localhost:8080/_runtime/artefact.js", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	js := rec.Body.String()
	assert.Contains(t, js, "window.artefactFiles = Object.freeze(")
	for _, m := range []string{"files:upload", "files:list", "files:get", "files:delete"} {
		assert.Contains(t, js, "rpcCall('"+m+"'", m)
	}
	assert.Contains(t, js, "return basePath + '/_files/' + fileId.toLowerCase();", "file URLs stay under the asset token path")
	assert.Contains(t, js, "fetch(href, { credentials: 'omit' })")
	assert.NotContains(t, js, "/_r/' + artefactId + '/_files", "the artefact never calls the app-host file API itself")
	assert.Equal(t, 1, strings.Count(js, "window.parent.postMessage("))
}

func TestAppOriginValidationRejectsSchemeMismatchHostSpoofAndSameSite(t *testing.T) {
	rh, err := renderhost.Parse("https", "u.example.net")
	require.NoError(t, err)
	h := renderhttp.NewHandler(
		app.New(app.Deps{Identity: &identityporttest.MockIdentity{}, Artefacts: &artefactporttest.MockArtefacts{}}),
		renderhttp.NewHub(),
		renderhttp.Config{AppOrigin: "https://app.example.com", RenderHost: rh},
	)
	art := uuid.NewString()

	// Scheme mismatch: Origin is http:// while AppOrigin is https://.
	rec := do(h, http.MethodPost, "https://app.example.com/_r/"+art+"/_auth/exchange", `{}`,
		map[string]string{"Origin": "http://app.example.com", "Sec-Fetch-Site": "same-origin"})
	assert.Equal(t, http.StatusForbidden, rec.Code, "http origin must not match https AppOrigin")

	// Foreign Host spoofing (DNS rebinding / catch-all proxy).
	rec = do(h, http.MethodPost, "https://evil.example/_r/"+art+"/_auth/exchange", `{}`,
		map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "same-origin"})
	assert.Equal(t, http.StatusNotFound, rec.Code, "unknown Host must be rejected before appRouter")

	// Trailing-dot artefact host must never reach appRouter.
	rec = do(h, http.MethodPost, "https://"+art+".u.example.net./_r/"+art+"/_auth/exchange", `{}`,
		map[string]string{"Origin": "https://" + art + ".u.example.net.", "Sec-Fetch-Site": "same-origin"})
	assert.Equal(t, http.StatusNotFound, rec.Code, "trailing-dot artefact host must 404")

	// Sec-Fetch-Site: same-site on _db/stats must be rejected.
	rec = do(h, http.MethodGet, "https://app.example.com/_r/"+art+"/_db/stats", "",
		map[string]string{"Origin": "https://app.example.com", "Sec-Fetch-Site": "same-site"})
	assert.Equal(t, http.StatusForbidden, rec.Code, "same-site Sec-Fetch-Site must be refused")
}

func TestDBPutSizeLimitAndPreAuthWriteCheckAndWSHeaders(t *testing.T) {
	art := uuid.NewString()
	appOrig := "http://app.localhost:8080"
	host := "http://" + art + ".usercontent.localhost:8080"
	svc := app.New(app.Deps{
		Identity: &identityporttest.MockIdentity{
			ValidateTabTokenFn: func(_ context.Context, tok, aid string) (identityport.Session, error) {
				switch tok {
				case "tab-reader":
					return identityport.Session{UserID: "u-read", ArtefactID: aid, Role: "read"}, nil
				case "tab-contrib":
					return identityport.Session{UserID: "u-contrib", ArtefactID: aid, Role: "contribute"}, nil
				default:
					return identityport.Session{}, domain.ErrUnauthorized
				}
			},
		},
		Artefacts: &artefactporttest.MockArtefacts{
			GetPublicAccessFn: func(context.Context, string) (string, error) { return "read", nil },
			GetFileFn: func(context.Context, string, string, int) (artefactport.File, error) {
				return artefactport.File{Path: "index.html", MIMEType: "text/html", Content: []byte("<html></html>")}, nil
			},
		},
	})
	h := newHandler(t, svc)

	// Read-only caller with malformed/huge body must get 403 BEFORE body decoding.
	for _, tc := range []struct{ method, url string }{
		{http.MethodPut, appOrig + "/_r/" + art + "/_db/collections/c/documents/d"},
		{http.MethodPost, appOrig + "/_r/" + art + "/_db/crdt/doc/updates"},
		{http.MethodPut, appOrig + "/_r/" + art + "/_db/crdt/doc/snapshot"},
	} {
		rec := do(h, tc.method, tc.url, "{not-json", map[string]string{"Origin": appOrig, "Authorization": "Bearer tab-reader"})
		assert.Equal(t, http.StatusForbidden, rec.Code, tc.url)
	}

	// Authorized contributor exceeding 2 MiB + 4096 gets 413.
	hugePut := `{"data":{"blob":"` + strings.Repeat("a", (2<<20)+5000) + `"}}`
	rec := do(h, http.MethodPut, appOrig+"/_r/"+art+"/_db/collections/c/documents/d", hugePut,
		map[string]string{"Origin": appOrig, "Authorization": "Bearer tab-contrib"})
	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)

	// 303 redirect carries Cache-Control: no-store.
	redir := do(h, http.MethodGet, host+"/t/public/", "", map[string]string{"Sec-Fetch-Dest": "document"})
	assert.Equal(t, http.StatusSeeOther, redir.Code)
	assert.Equal(t, "no-store", redir.Header().Get("Cache-Control"))

	// Rejected WS upgrade carries isolation headers.
	ws := do(h, http.MethodGet, appOrig+"/_r/"+art+"/_ws", "", map[string]string{"Sec-Fetch-Site": "cross-site"})
	assert.Equal(t, http.StatusForbidden, ws.Code)
	assert.Equal(t, "same-origin", ws.Header().Get("Cross-Origin-Resource-Policy"))
	assert.Equal(t, "no-store", ws.Header().Get("Cache-Control"))
	assert.Equal(t, "nosniff", ws.Header().Get("X-Content-Type-Options"))
}
