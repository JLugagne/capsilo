package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	idv1 "github.com/JLugagne/capsilo/pkg/identity/http/v1"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	xssImg    = `<img src=x onerror="window.__pwned=1;alert(1)">`
	xssScript = `<script>window.__pwned=2</script>`
)

func noRedirectClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func createRedTeamArtefact(t *testing.T, env *testEnv, c *http.Client, req artv1.CreateArtefactRequest) string {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodPost, env.backendURL+"/api/v1/artefacts", req, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var art artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &art))
	return art.Artefact.ID
}

func assertInertJSON(t *testing.T, resp *httpRes, what string) {
	t.Helper()
	assert.Contains(t, resp.Header.Get("Content-Type"), "application/json", what)
	assert.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"), what)
}

// TestXSSContainmentE2E is the red-team suite: a hostile artefact and hostile metadata
// attack the platform surface. Every attack must fail.
func TestXSSContainmentE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")
	pat := mintPAT(t, env, alice)
	api := env.backendURL + "/api/v1"
	appHeaders := map[string]string{"Host": e2eAppHost, "Origin": "http://" + e2eAppHost}

	hostile := createRedTeamArtefact(t, env, alice, artv1.CreateArtefactRequest{
		Title: "Hostile " + xssImg, Description: xssScript, DBEnabled: true,
		Files: []artv1.FileInput{{Path: "index.html", Content: "<html><head></head><body><h1>v1</h1>" + xssScript + "</body></html>"}},
	})
	victim := createRedTeamArtefact(t, env, alice, artv1.CreateArtefactRequest{
		Title: "Victim", DBEnabled: true,
		Files: []artv1.FileInput{{Path: "index.html", Content: "<p>victim</p>"}},
	})
	resp, raw := doJSON(t, alice, http.MethodPut, api+"/artefacts/"+victim+"/public-access",
		map[string]any{"public_access": "contribute", "org_access": "none", "confirm_anonymous_write": true}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	private := createRedTeamArtefact(t, env, bob, artv1.CreateArtefactRequest{
		Title: "Bob private", DBEnabled: true,
		Files: []artv1.FileInput{{Path: "index.html", Content: "<p>BOB_PRIVATE_MARKER</p>"}},
	})
	hostileTab := openTab(t, env, alice, hostile)

	t.Run("host shell paths never leave the artefact through path cleaning", func(t *testing.T) {
		authed := map[string]string{
			"Host": e2eAppHost, "Origin": "http://" + e2eAppHost,
			"Authorization": "Bearer " + hostileTab, "X-OA-Anon-Key": "red-team-anon-key-0123456789abcdef",
		}
		base := env.frontendURL + "/_r/" + hostile
		cases := []struct{ method, path string }{
			{http.MethodGet, "/_db/collections/..%2F..%2F..%2F..%2Fapi%2Fv1%2Fme/documents"},
			{http.MethodGet, "/_db/collections/..%2F..%2F..%2F..%2Fapi%2Fv1/documents/..%2Fme"},
			{http.MethodGet, "/_db/collections/notes/documents/..%2F..%2F..%2F..%2F..%2Fmcp"},
			{http.MethodGet, "/_db/collections/..%2F..%2F..%2F" + victim + "%2F_db%2Fcollections%2Fnotes/documents/d1"},
			{http.MethodPut, "/_db/collections/..%2F..%2F..%2F" + victim + "%2F_db%2Fcollections%2Fnotes/documents/pwned"},
			{http.MethodDelete, "/_db/collections/..%2F..%2F..%2F" + victim + "%2F_db%2Fcollections%2Fnotes/documents/d1"},
			{http.MethodGet, "/_db/crdt/..%2F..%2F..%2F" + victim + "%2F_db%2Fcrdt%2Fboard"},
			{http.MethodPost, "/_db/crdt/..%2F..%2F..%2F" + victim + "%2F_db%2Fcrdt%2Fboard/updates"},
			{http.MethodGet, "/_auth/..%2F..%2F" + private + "%2F_auth%2Fme"},
			{http.MethodGet, "/_db/collections/x/../../../../api/v1/me"},
			{http.MethodGet, "/_db/collections/%2e%2e/%2e%2e/%2e%2e/%2e%2e/api/v1/me"},
		}
		for _, tc := range cases {
			var body any
			switch tc.method {
			case http.MethodPut:
				body = map[string]any{"data": map[string]any{"pwned": true}}
			case http.MethodPost:
				body = map[string]any{"update": "AAE="}
			}
			resp, raw := doJSON(t, noRedirectClient(), tc.method, base+tc.path, body, authed)
			assert.False(t, resp.StatusCode >= 300 && resp.StatusCode < 400,
				"%s %s must not redirect (got %d to %q)", tc.method, tc.path, resp.StatusCode, resp.Header.Get("Location"))
			assert.Empty(t, resp.Header.Get("Location"), tc.path)
			assert.GreaterOrEqual(t, resp.StatusCode, 400, "%s %s: %s", tc.method, tc.path, string(raw))
			assert.NotContains(t, string(raw), "alice@corp.io", tc.path)
			assert.NotContains(t, string(raw), "BOB_PRIVATE_MARKER", tc.path)
		}
		resp, raw := doJSON(t, alice, http.MethodGet, api+"/artefacts/"+victim+"/db/collections/notes/documents", nil, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		assert.NotContains(t, string(raw), "pwned", "no write reached another artefact")
	})

	t.Run("control plane paths are never cleaned into another endpoint", func(t *testing.T) {
		resp, raw := doJSON(t, alice, http.MethodPost, api+"/pats", idv1.CreatePATRequest{Name: "victim"}, nil)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
		var created idv1.CreatePATResponse
		require.NoError(t, json.Unmarshal(raw, &created))
		jar := alice.Jar
		cookieClient := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		for _, p := range []string{
			"/api/v1/artefacts/..%2Fpats%2F" + created.PAT.ID,
			"/api/v1/artefacts/%2e%2e/pats/" + created.PAT.ID,
			"/api/v1/artefacts/" + hostile + "/../../pats/" + created.PAT.ID,
			"/api/v1//pats/" + created.PAT.ID,
		} {
			resp, _ := doJSON(t, cookieClient, http.MethodDelete, env.backendURL+p, nil, map[string]string{"Origin": "http://" + e2eAppHost})
			assert.Equal(t, http.StatusNotFound, resp.StatusCode, p)
			assert.Empty(t, resp.Header.Get("Location"), p)
		}
		resp, raw = doJSON(t, alice, http.MethodGet, api+"/pats", nil, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		assert.Contains(t, string(raw), created.PAT.ID, "the token was not revoked through a crafted path")
	})

	t.Run("artefact, CDN and opaque origins never reach the control plane", func(t *testing.T) {
		origins := []string{
			"null",
			"http://" + hostile + ".usercontent.localhost:8080",
			"http://" + victim + ".usercontent.localhost:8080",
			"http://" + e2eCDNHost,
			"http://CDN.usercontent.localhost:8080",
		}
		type call struct {
			method, path string
			body         any
		}
		calls := []call{
			{http.MethodGet, "/api/v1/me", nil},
			{http.MethodGet, "/api/v1/artefacts", nil},
			{http.MethodGet, "/api/v1/search?q=hostile", nil},
			{http.MethodGet, "/api/v1/artefacts/" + hostile + "/versions", nil},
			{http.MethodGet, "/api/v1/artefacts/" + hostile + "/versions/1/diff/1", nil},
			{http.MethodGet, "/api/v1/artefacts/" + hostile + "/events", nil},
			{http.MethodGet, "/api/v1/artefacts/" + hostile + "/views", nil},
			{http.MethodGet, "/api/v1/artefacts/" + hostile + "/db/collections/notes/documents", nil},
			{http.MethodPut, "/api/v1/artefacts/" + hostile + "/db/collections/notes/documents/x", map[string]any{"data": map[string]any{"x": 1}}},
			{http.MethodGet, "/api/v1/notifications", nil},
			{http.MethodGet, "/api/v1/templates", nil},
			{http.MethodGet, "/api/v1/me/security-events", nil},
			{http.MethodPut, "/api/v1/artefacts/" + hostile + "/slug", map[string]any{"slug": "takeover"}},
			{http.MethodPut, "/api/v1/artefacts/" + hostile + "/public-password", map[string]any{"password": "takeover-password-123"}},
			{http.MethodPut, "/api/v1/artefacts/" + hostile + "/public-access", map[string]any{"public_access": "read", "org_access": "none"}},
			{http.MethodPost, "/api/v1/artefacts/" + hostile + "/templates", map[string]any{"scope": "org"}},
			{http.MethodPost, "/api/v1/artefacts/" + hostile + "/versions", map[string]any{"files": []map[string]string{{"path": "index.html", "content": "pwned"}}}},
			{http.MethodPut, "/api/v1/artefacts/" + hostile + "/watch", map[string]any{"watching": true}},
			{http.MethodPost, "/api/v1/pats", map[string]any{"name": "stolen"}},
			{http.MethodPost, "/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}},
		}
		for _, origin := range origins {
			for _, c := range calls {
				resp, raw := doJSON(t, alice, c.method, env.backendURL+c.path, c.body, map[string]string{"Origin": origin})
				assert.Equal(t, http.StatusForbidden, resp.StatusCode, "cookie %s %s from %s: %s", c.method, c.path, origin, string(raw))
				resp, raw = doJSON(t, &http.Client{}, c.method, env.backendURL+c.path, c.body,
					map[string]string{"Origin": origin, "Authorization": "Bearer " + pat})
				assert.Equal(t, http.StatusForbidden, resp.StatusCode, "bearer %s %s from %s: %s", c.method, c.path, origin, string(raw))
			}
			resp, _ := doJSON(t, &http.Client{}, http.MethodGet, api+"/slugs/anything", nil, map[string]string{"Origin": origin})
			assert.Equal(t, http.StatusForbidden, resp.StatusCode, "anonymous slug resolution from %s", origin)
			resp, _ = doJSON(t, &http.Client{}, http.MethodPost, env.frontendURL+"/_r/"+hostile+"/_auth/exchange",
				map[string]string{}, map[string]string{"Host": e2eAppHost, "Origin": origin})
			assert.Equal(t, http.StatusForbidden, resp.StatusCode, "render exchange from %s", origin)
		}

		resp, raw := doJSON(t, alice, http.MethodGet, api+"/artefacts/"+hostile, nil, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var d artv1.ArtefactDetail
		require.NoError(t, json.Unmarshal(raw, &d))
		assert.Equal(t, 1, d.Version.VersionNum, "no version was published")
		assert.Equal(t, "none", d.Artefact.PublicAccess, "public access unchanged")
		assert.Empty(t, d.Artefact.Slug, "no slug was set")
	})

	t.Run("the tab token is useless outside its own artefact host shell API", func(t *testing.T) {
		for _, p := range []string{"/api/v1/me", "/api/v1/artefacts", "/api/v1/artefacts/" + hostile} {
			resp, _ := doJSON(t, &http.Client{}, http.MethodGet, env.backendURL+p, nil, map[string]string{"Authorization": "Bearer " + hostileTab})
			assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, p)
		}
		resp, _ := doJSON(t, &http.Client{}, http.MethodPost, env.backendURL+"/mcp",
			map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}, map[string]string{"Authorization": "Bearer " + hostileTab})
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, "the tab token is not an MCP credential")

		authed := map[string]string{"Host": e2eAppHost, "Origin": "http://" + e2eAppHost, "Authorization": "Bearer " + hostileTab}
		resp, raw := doJSON(t, &http.Client{}, http.MethodGet, env.frontendURL+"/_r/"+private+"/_auth/me", nil, authed)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, string(raw))
		resp, raw = doJSON(t, &http.Client{}, http.MethodGet, env.frontendURL+"/_r/"+private+"/_db/collections/notes/documents", nil, authed)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, string(raw))
		// A tab token is bound to its own artefact: presenting it elsewhere must be rejected
		// (never silently treated as authenticated) even when the target artefact is public.
		resp, raw = doJSON(t, &http.Client{}, http.MethodGet, env.frontendURL+"/_r/"+victim+"/_auth/me", nil, authed)
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode, string(raw))
		assert.NotContains(t, string(raw), "alice@corp.io", "another artefact never sees the hostile tab's identity")
		assert.NotContains(t, string(raw), `"authenticated":true`)

		// Without a token, the public link of the victim still works anonymously.
		resp, raw = doJSON(t, &http.Client{}, http.MethodGet, env.frontendURL+"/_r/"+victim+"/_auth/me", nil,
			map[string]string{"Host": e2eAppHost, "Origin": "http://" + e2eAppHost})
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		assert.NotContains(t, string(raw), "alice@corp.io", "anonymous access never sees the hostile tab's identity")
		assert.Contains(t, string(raw), `"authenticated":false`)

		resp, raw = doJSON(t, alice, http.MethodPost, api+"/artefacts/"+hostile+"/render-ticket", nil, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var tk artv1.RenderTicketResponse
		require.NoError(t, json.Unmarshal(raw, &tk))
		resp, raw = doJSON(t, &http.Client{}, http.MethodPost, env.frontendURL+"/_r/"+hostile+"/_auth/exchange", map[string]string{"ticket": tk.Ticket}, appHeaders)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var ex struct {
			AssetToken string `json:"asset_token"`
			TabToken   string `json:"tab_token"`
		}
		require.NoError(t, json.Unmarshal(raw, &ex))
		resp, raw = doJSON(t, &http.Client{}, http.MethodGet, env.frontendURL+"/t/"+ex.AssetToken+"/", nil,
			map[string]string{"Host": hostile + ".usercontent.localhost:8080", "Sec-Fetch-Dest": "iframe"})
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		assert.NotContains(t, string(raw), ex.TabToken, "the tab token never reaches the artefact document")
		assert.NotContains(t, resp.Header.Get("Content-Security-Policy"), ex.TabToken)
		assert.Empty(t, resp.Cookies())
		csp := resp.Header.Get("Content-Security-Policy")
		assert.NotContains(t, csp, "'unsafe-eval'")
		assert.NotContains(t, csp, e2eAppHost+"/api")
		assert.Contains(t, csp, "frame-src 'none'")
	})

	t.Run("the host shell websocket refuses artefact, CDN and opaque origins", func(t *testing.T) {
		wsURL := "ws" + strings.TrimPrefix(env.frontendURL, "http") + "/_r/" + hostile + "/_ws"
		for _, origin := range []string{"null", "http://" + hostile + ".usercontent.localhost:8080", "http://" + e2eCDNHost, "http://evil.example"} {
			conn, resp, err := websocket.DefaultDialer.Dial(wsURL, http.Header{"Host": []string{e2eAppHost}, "Origin": []string{origin}})
			if conn != nil {
				_ = conn.Close()
			}
			require.Error(t, err, origin)
			if resp != nil {
				assert.Equal(t, http.StatusForbidden, resp.StatusCode, origin)
				_ = resp.Body.Close()
			}
		}
	})

	t.Run("a pinned version session never writes, even where public access would", func(t *testing.T) {
		resp, raw := doJSON(t, alice, http.MethodPost, api+"/artefacts/"+victim+"/versions", artv1.PublishVersionRequest{
			Files: []artv1.FileInput{{Path: "index.html", Content: "<p>victim v2</p>"}},
		}, nil)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
		resp, raw = doJSON(t, alice, http.MethodPost, api+"/artefacts/"+victim+"/render-ticket?version=1", nil, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var tk artv1.RenderTicketResponse
		require.NoError(t, json.Unmarshal(raw, &tk))
		resp, raw = doJSON(t, &http.Client{}, http.MethodPost, env.frontendURL+"/_r/"+victim+"/_auth/exchange", map[string]string{"ticket": tk.Ticket}, appHeaders)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var ex pinnedExchange
		require.NoError(t, json.Unmarshal(raw, &ex))
		require.Equal(t, "read", ex.Role)
		authed := map[string]string{"Host": e2eAppHost, "Origin": "http://" + e2eAppHost, "Authorization": "Bearer " + ex.TabToken}
		base := env.frontendURL + "/_r/" + victim + "/_db"
		writes := []struct {
			method, path string
			body         any
		}{
			{http.MethodPut, "/collections/notes/documents/pinned", map[string]any{"data": map[string]any{"x": 1}}},
			{http.MethodDelete, "/collections/notes/documents/pinned", nil},
			{http.MethodPost, "/crdt/board/updates", map[string]any{"update": "AAE="}},
			{http.MethodPut, "/crdt/board/snapshot", map[string]any{"snapshot": "AAE=", "upto_seq": 0}},
		}
		for _, w := range writes {
			resp, raw := doJSON(t, &http.Client{}, w.method, base+w.path, w.body, authed)
			assert.Equal(t, http.StatusForbidden, resp.StatusCode, "%s %s: %s", w.method, w.path, string(raw))
		}
	})

	t.Run("the CDN host serves only platform libraries", func(t *testing.T) {
		marker := "RED_TEAM_UPLOADED_TO_CDN"
		uploaded := createRedTeamArtefact(t, env, alice, artv1.CreateArtefactRequest{
			Title: "CDN squatter",
			Files: []artv1.FileInput{
				{Path: "index.html", Content: "<p>" + marker + "</p>"},
				{Path: "libs/evil@1.0.0/index.js", Content: "/*" + marker + "*/"},
				{Path: "libs/preact@10.0.0/evil.js", Content: "/*" + marker + "*/"},
			},
		})
		resp, raw := doJSON(t, alice, http.MethodPut, api+"/artefacts/"+uploaded+"/public-access", map[string]any{"public_access": "read", "org_access": "none"}, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		plain := noRedirectClient()
		paths := []string{
			"/libs/evil@1.0.0/index.js", "/libs/preact@10.0.0/evil.js",
			"/libs/..%2F..%2Ft%2Fpublic%2Findex.html", "/libs/%2e%2e/%2e%2e/t/public/index.html",
			"/libs/../t/public/", "/libs//etc/passwd", "/libs/%2Fetc%2Fpasswd", "/libs/preact@x/../../../../go.mod",
			"/libs/" + uploaded + "/index.html", "/t/public/libs/evil@1.0.0/index.js", "/index.html",
			"/_r/" + uploaded + "/_auth/me", "/oauth/authorize", "/auth/providers",
		}
		for _, p := range paths {
			resp, raw := doJSON(t, plain, http.MethodGet, env.frontendURL+p, nil, map[string]string{"Host": e2eCDNHost, "Cookie": "capsilo_session=stolen"})
			assert.NotEqual(t, http.StatusOK, resp.StatusCode, p)
			assert.False(t, resp.StatusCode >= 300 && resp.StatusCode < 400, "%s redirected to %q", p, resp.Header.Get("Location"))
			assert.NotContains(t, string(raw), marker, p)
			assert.NotContains(t, string(raw), "root:", p)
			assert.NotContains(t, string(raw), "module github.com", p)
			assert.Empty(t, resp.Cookies(), p)
		}
		for _, m := range []string{http.MethodOptions, http.MethodPatch, "TRACE", http.MethodPost} {
			resp, _ := doJSON(t, plain, m, env.frontendURL+"/libs/evil@1.0.0/index.js", nil, map[string]string{"Host": e2eCDNHost})
			assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode, m)
			assert.Empty(t, resp.Cookies(), m)
		}
		for _, host := range []string{
			"x.cdn.usercontent.localhost:8080", "cdn.usercontent.localhost:9999", "cdn.usercontent.localhost:8080.evil.example",
			"cdn-usercontent.localhost:8080",
		} {
			resp, raw := doJSON(t, plain, http.MethodGet, env.frontendURL+"/t/public/", nil, map[string]string{"Host": host, "Sec-Fetch-Dest": "iframe"})
			assert.NotEqual(t, http.StatusOK, resp.StatusCode, host)
			assert.NotContains(t, string(raw), marker, host)
		}
		resp, raw = doJSON(t, plain, http.MethodGet, env.frontendURL+"/t/public/index.html", nil,
			map[string]string{"Host": uploaded + ".usercontent.localhost:8080", "Sec-Fetch-Dest": "iframe"})
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		assert.Equal(t, "same-origin", resp.Header.Get("Cross-Origin-Resource-Policy"), "artefact content is never cross-origin readable")
		assert.Empty(t, resp.Header.Get("Access-Control-Allow-Origin"), "artefact content has no CORS")
	})

	t.Run("TSX imports never reach server files or the network", func(t *testing.T) {
		hostileImports := map[string]string{
			"abs.tsx":       `import x from "/etc/passwd"; console.log(x);`,
			"dotdot.tsx":    `import x from "../../../../../../../../etc/passwd"; console.log(x);`,
			"dotdotjs.tsx":  `export * from "../../../../../../../../etc/hostname.js";`,
			"node.tsx":      `import fs from "node:fs"; console.log(fs.readFileSync("/etc/passwd", "utf8"));`,
			"bare.tsx":      `import fs from "fs"; console.log(fs);`,
			"file.tsx":      `import x from "file:///etc/passwd"; console.log(x);`,
			"url.tsx":       `import x from "https://evil.example/x.js"; console.log(x);`,
			"require.tsx":   `const fs = require("fs"); console.log(fs);`,
			"computed.tsx":  "const p = '/etc/'; import(`${p}passwd`).then(console.log);",
			"backslash.tsx": `import x from "..\\..\\..\\etc\\passwd"; console.log(x);`,
			"css.tsx":       `import "/etc/passwd.css";`,
			"json.tsx":      `import x from "../../../../../../../go.mod.json"; console.log(x);`,
		}
		for name, src := range hostileImports {
			resp, raw := doJSON(t, alice, http.MethodPost, api+"/artefacts", artv1.CreateArtefactRequest{
				Title: "TSX " + name, Files: []artv1.FileInput{
					{Path: "index.html", Content: `<script type="module" src="` + strings.TrimSuffix(name, ".tsx") + `.js"></script>`},
					{Path: name, Content: src},
				},
			}, nil)
			assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "%s: %s", name, string(raw))
			assert.Contains(t, string(raw), "BUILD_FAILED", name)
			assert.NotContains(t, string(raw), "root:x:0:0", name)
			assert.NotContains(t, string(raw), "module github.com", name)
		}
	})

	t.Run("hostile metadata is stored and served as inert JSON data", func(t *testing.T) {
		resp, raw := doJSON(t, alice, http.MethodPost, api+"/artefacts/"+hostile+"/versions", artv1.PublishVersionRequest{
			Message: xssImg,
			Files: []artv1.FileInput{
				{Path: "index.html", Content: "<html><body><h1>v2</h1>" + xssImg + "</body></html>"},
				{Path: "<img src=x onerror=alert(1)>.html", Content: xssScript},
			},
		}, nil)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
		resp, raw = doJSON(t, alice, http.MethodPatch, api+"/artefacts/"+hostile+"/versions/2", artv1.LabelVersionRequest{Label: new(xssScript)}, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

		resp, raw = doJSON(t, alice, http.MethodGet, api+"/artefacts/"+hostile+"/versions/1/diff/2", nil, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		assertInertJSON(t, resp, "diff")
		var diff artv1.VersionDiff
		require.NoError(t, json.Unmarshal(raw, &diff))
		var added []string
		for _, f := range diff.Files {
			for _, h := range f.Hunks {
				for _, l := range h.Lines {
					added = append(added, l.Text)
				}
			}
		}
		assert.Contains(t, strings.Join(added, "\n"), xssImg, "diff lines carry the raw text, never markup")

		resp, raw = doJSON(t, alice, http.MethodGet, api+"/artefacts/"+hostile+"/events", nil, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		assertInertJSON(t, resp, "events")
		var events artv1.EventPage
		require.NoError(t, json.Unmarshal(raw, &events))
		labelled := false
		for _, e := range events.Items {
			if e.Details["label"] == xssScript {
				labelled = true
			}
		}
		assert.True(t, labelled, "event details keep the raw label as text")

		resp, raw = doJSON(t, alice, http.MethodGet, api+"/search?q=Hostile", nil, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		assertInertJSON(t, resp, "search")
		assert.NotContains(t, string(raw), "<mark>", "snippets are structured segments, never HTML")
		assert.NotContains(t, string(raw), "<b>")

		for _, slug := range []string{"<script>", "a\"onmouseover=alert(1)", "javascript:alert(1)", "../../api", "x y z", "%3Cscript%3E"} {
			resp, raw = doJSON(t, alice, http.MethodPut, api+"/artefacts/"+hostile+"/slug", map[string]string{"slug": slug}, nil)
			assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "%s: %s", slug, string(raw))
		}

		resp, raw = doJSON(t, alice, http.MethodPost, api+"/artefacts/"+hostile+"/templates",
			artv1.PublishTemplateRequest{Scope: "org", Label: xssImg, Description: xssScript}, nil)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
		resp, raw = doJSON(t, bob, http.MethodGet, api+"/templates", nil, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		assertInertJSON(t, resp, "templates")
		assert.Contains(t, string(raw), "onerror", "the label is kept verbatim as JSON text")

		resp, raw = doJSON(t, alice, http.MethodPut, api+"/artefacts/"+hostile+"/shares",
			artv1.SetShareRequest{PrincipalType: "user", Principal: "bob@corp.io", Role: "read"}, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		resp, raw = doJSON(t, alice, http.MethodPost, api+"/artefacts/"+hostile+"/comments",
			artv1.CreateCommentRequest{Body: xssImg + " @bob", Mentions: []string{"bob@corp.io"}}, nil)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
		resp, raw = doJSON(t, bob, http.MethodGet, api+"/notifications", nil, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		assertInertJSON(t, resp, "notifications")
	})

	t.Run("password and slug endpoints are not existence oracles", func(t *testing.T) {
		resp, raw := doJSON(t, bob, http.MethodPut, api+"/artefacts/"+private+"/slug", map[string]string{"slug": "bob-secret-plan"}, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		plain := &http.Client{}
		r1, b1 := doJSON(t, plain, http.MethodGet, api+"/slugs/bob-secret-plan", nil, nil)
		r2, b2 := doJSON(t, plain, http.MethodGet, api+"/slugs/no-such-slug-here", nil, nil)
		assert.Equal(t, http.StatusNotFound, r1.StatusCode)
		assert.Equal(t, r2.StatusCode, r1.StatusCode)
		assert.JSONEq(t, string(b2), string(b1))
		r1, b1 = doJSON(t, alice, http.MethodGet, api+"/slugs/bob-secret-plan", nil, nil)
		assert.Equal(t, http.StatusNotFound, r1.StatusCode, "another signed-in user cannot resolve a private slug")
		assert.JSONEq(t, string(b2), string(b1))

		s1, _, body1 := frontendExchange(t, env, private, map[string]string{"password": "guess-guess-guess"}, "http://"+e2eAppHost)
		s2, _, body2 := frontendExchange(t, env, "00000000-0000-4000-8000-000000000000", map[string]string{"password": "guess-guess-guess"}, "http://"+e2eAppHost)
		assert.Equal(t, http.StatusUnauthorized, s1)
		assert.Equal(t, s2, s1)
		assert.JSONEq(t, body2, body1, "a private artefact answers like an unknown one")
	})
}
