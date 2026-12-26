package http_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	stdhttp "net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/mcp/app"
	"github.com/JLugagne/capsilo/internal/mcp/domain"
	"github.com/JLugagne/capsilo/internal/mcp/domain/artefactport/artefactporttest"
	"github.com/JLugagne/capsilo/internal/mcp/domain/usecases/mcpuc"
	mcphttp "github.com/JLugagne/capsilo/internal/mcp/inbound/http"
	"github.com/JLugagne/capsilo/internal/pkg/authctx"
	"github.com/JLugagne/capsilo/internal/pkg/renderhost"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testApp() *app.App {
	return app.New(app.Deps{
		Workspace: &artefactporttest.MockWorkspace{},
		AppOrigin: "https://artefacts.corp.io",
		Skill: domain.Skill{
			Name:        "capsilo-mcp",
			Version:     "2.1.0",
			Description: "d",
			Files: []domain.SkillFile{
				{Path: "SKILL.md", Content: "---\nname: capsilo-mcp\nmetadata:\n  version: \"2.1.0\"\n---\nbody\n"},
				{Path: "references/b.md", Content: "b"},
				{Path: "references/a.md", Content: "a"},
			},
		},
	})
}

func fakeAuth(next stdhttp.Handler) stdhttp.Handler {
	return stdhttp.HandlerFunc(func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		if r.Header.Get("X-Test-User") == "" {
			stdhttp.Error(w, "unauthorized", stdhttp.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(authctx.WithPrincipal(r.Context(), authctx.Principal{UserID: "u1"})))
	})
}

func TestInitializeReturnsSkillVersionAndInstructions(t *testing.T) {
	r := mux.NewRouter()
	mcphttp.SetupRouter(r, testApp(), fakeAuth)
	req := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
	req.Header.Set("X-Test-User", "u1")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, 200, rec.Code)

	var resp struct {
		Result struct {
			ServerInfo   struct{ Name, Version string } `json:"serverInfo"`
			Instructions string                         `json:"instructions"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, "capsilo", resp.Result.ServerInfo.Name)
	assert.Equal(t, "2.1.0", resp.Result.ServerInfo.Version)
	assert.NotEmpty(t, resp.Result.Instructions)
	assert.Contains(t, resp.Result.Instructions, "get_skill")
	assert.Contains(t, resp.Result.Instructions, "2.1.0")
}

func skillRouter() *mux.Router {
	r := mux.NewRouter()
	api := r.PathPrefix("/api/v1").Subrouter()
	rh, err := renderhost.Parse("https", "u.example.net")
	if err != nil {
		panic(err)
	}
	mcphttp.SetupSkillRouter(api, testApp(), rh)
	return r
}

func TestSkillMetadataEndpoint(t *testing.T) {
	req := httptest.NewRequest("GET", "/api/v1/skills", nil)
	rec := httptest.NewRecorder()
	skillRouter().ServeHTTP(rec, req)
	require.Equal(t, 200, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")
	var got map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	assert.Equal(t, "capsilo-mcp", got["name"])
	assert.Equal(t, "2.1.0", got["version"])
	assert.Equal(t, "https://artefacts.corp.io/api/v1/skills/capsilo-mcp.zip", got["download_url"])
}

func TestSkillZipEndpoint(t *testing.T) {
	req := httptest.NewRequest("GET", "/api/v1/skills/capsilo-mcp.zip", nil)
	rec := httptest.NewRecorder()
	skillRouter().ServeHTTP(rec, req)
	require.Equal(t, 200, rec.Code)
	h := rec.Header()
	assert.Equal(t, "application/zip", h.Get("Content-Type"))
	assert.Equal(t, `attachment; filename="capsilo-mcp-2.1.0.zip"`, h.Get("Content-Disposition"))
	assert.Equal(t, "no-store", h.Get("Cache-Control"))
	assert.Equal(t, "nosniff", h.Get("X-Content-Type-Options"))

	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	require.NoError(t, err)
	var names []string
	contents := map[string]string{}
	for _, f := range zr.File {
		names = append(names, f.Name)
		assert.True(t, f.Modified.Equal(zr.File[0].Modified), "fixed mtime")
		rc, err := f.Open()
		require.NoError(t, err)
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		contents[f.Name] = string(b)
	}
	assert.Equal(t, []string{
		"capsilo-mcp/SKILL.md",
		"capsilo-mcp/references/a.md",
		"capsilo-mcp/references/b.md",
	}, names)
	assert.Contains(t, contents["capsilo-mcp/SKILL.md"], `version: "2.1.0"`)

	// Deterministic output.
	rec2 := httptest.NewRecorder()
	skillRouter().ServeHTTP(rec2, req)
	assert.Equal(t, rec.Body.Bytes(), rec2.Body.Bytes())
}

func TestSkillEndpointsArePublicButRefuseSandboxOrigins(t *testing.T) {
	for _, path := range []string{"/api/v1/skills", "/api/v1/skills/capsilo-mcp.zip"} {
		rec := httptest.NewRecorder()
		skillRouter().ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		assert.Equal(t, 200, rec.Code, path)
		assert.Equal(t, "same-origin", rec.Header().Get("Cross-Origin-Resource-Policy"), path)

		for _, origin := range []string{"null", "https://0b6f1c1e-9a43-4f5e-8f2a-1c2d3e4f5a6b.u.example.net"} {
			req := httptest.NewRequest("GET", path, nil)
			req.Header.Set("Origin", origin)
			rec := httptest.NewRecorder()
			skillRouter().ServeHTTP(rec, req)
			assert.Equal(t, 403, rec.Code, path+" "+origin)
		}
	}
}

type fakeServer struct {
	callTool     func(name string) domain.ToolResult
	readResource func(uri string) (domain.ResourceContent, bool)
}

func (f *fakeServer) ListTools() []domain.ToolDefinition {
	return []domain.ToolDefinition{{Name: "known", Description: "d", InputSchema: map[string]any{"type": "object"}}}
}

func (f *fakeServer) CallTool(_ context.Context, _ domain.Actor, name string, _ json.RawMessage) domain.ToolResult {
	if f.callTool == nil {
		panic("fakeServer.callTool is nil")
	}
	return f.callTool(name)
}

func (f *fakeServer) ListResources() []domain.ResourceDefinition { return nil }

func (f *fakeServer) ReadResource(uri string) (domain.ResourceContent, bool) {
	if f.readResource == nil {
		panic("fakeServer.readResource is nil")
	}
	return f.readResource(uri)
}

func (f *fakeServer) ServerInfo() (string, string) { return "fake", "9.9.9" }

func (f *fakeServer) Instructions() string { return "use me" }

func post(t *testing.T, srv mcpuc.Server, body string, headers map[string]string) (int, map[string]any) {
	t.Helper()
	r := mux.NewRouter()
	mcphttp.SetupRouter(r, srv, fakeAuth)
	req := httptest.NewRequest("POST", "/mcp", strings.NewReader(body))
	req.Header.Set("X-Test-User", "u1")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	var out map[string]any
	if rec.Body.Len() > 0 {
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out), rec.Body.String())
	}
	return rec.Code, out
}

func modernBody(id int, method, params string) string {
	return `{"jsonrpc":"2.0","id":` + strconv.Itoa(id) + `,"method":"` + method + `","params":{` + params + `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`
}

func errCode(t *testing.T, out map[string]any) float64 {
	t.Helper()
	e, ok := out["error"].(map[string]any)
	require.True(t, ok, "expected error in %v", out)
	return e["code"].(float64)
}

func TestDiscover(t *testing.T) {
	code, out := post(t, &fakeServer{}, `{"jsonrpc":"2.0","id":1,"method":"server/discover"}`, nil)
	require.Equal(t, 200, code)
	res := out["result"].(map[string]any)
	assert.Equal(t, "complete", res["resultType"])
	assert.Equal(t, []any{"2026-07-28", "2025-11-25", "2025-06-18", "2025-03-26"}, res["supportedVersions"])
	assert.Equal(t, "use me", res["instructions"])
	assert.Equal(t, "private", res["cacheScope"])
	assert.NotNil(t, res["ttlMs"])
	caps := res["capabilities"].(map[string]any)
	assert.Contains(t, caps, "tools")
	assert.NotContains(t, caps, "prompts")
	info := res["_meta"].(map[string]any)["io.modelcontextprotocol/serverInfo"].(map[string]any)
	assert.Equal(t, "fake", info["name"])
	assert.Equal(t, "9.9.9", info["version"])
}

func TestModernRequestCarriesResultTypeAndCache(t *testing.T) {
	code, out := post(t, &fakeServer{}, modernBody(1, "tools/list", ""), map[string]string{"MCP-Protocol-Version": "2026-07-28"})
	require.Equal(t, 200, code)
	res := out["result"].(map[string]any)
	assert.Equal(t, "complete", res["resultType"])
	assert.Equal(t, "private", res["cacheScope"])
	assert.NotNil(t, res["ttlMs"])
	assert.Contains(t, res["_meta"], "io.modelcontextprotocol/serverInfo")
}

func TestModernVersionFromMetaOnly(t *testing.T) {
	_, out := post(t, &fakeServer{}, modernBody(1, "tools/list", ""), nil)
	assert.Equal(t, "complete", out["result"].(map[string]any)["resultType"])
}

func TestLegacyRequestHasNoResultType(t *testing.T) {
	for _, hdr := range []map[string]string{nil, {"MCP-Protocol-Version": "2025-06-18"}} {
		_, out := post(t, &fakeServer{}, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, hdr)
		res := out["result"].(map[string]any)
		assert.NotContains(t, res, "resultType")
		assert.NotContains(t, res, "ttlMs")
		assert.NotContains(t, res, "_meta")
	}
}

func TestUnsupportedVersion(t *testing.T) {
	code, out := post(t, &fakeServer{}, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"1900-01-01"}}}`, nil)
	assert.Equal(t, 400, code)
	assert.EqualValues(t, -32022, errCode(t, out))
	data := out["error"].(map[string]any)["data"].(map[string]any)
	assert.Equal(t, "1900-01-01", data["requested"])
	assert.Contains(t, data["supported"], "2026-07-28")

	code, out = post(t, &fakeServer{}, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, map[string]string{"MCP-Protocol-Version": "1900-01-01"})
	assert.Equal(t, 400, code)
	assert.EqualValues(t, -32022, errCode(t, out))
}

func TestHeaderMismatch(t *testing.T) {
	cases := map[string]struct {
		body    string
		headers map[string]string
	}{
		"version": {modernBody(1, "tools/list", ""), map[string]string{"MCP-Protocol-Version": "2025-11-25"}},
		"method":  {modernBody(1, "tools/list", ""), map[string]string{"Mcp-Method": "tools/call"}},
		"name":    {modernBody(1, "tools/call", `"name":"known",`), map[string]string{"Mcp-Name": "other"}},
		"badb64":  {modernBody(1, "tools/call", `"name":"known",`), map[string]string{"Mcp-Name": "=?base64?!!?="}},
	}
	for name, tc := range cases {
		code, out := post(t, &fakeServer{}, tc.body, tc.headers)
		assert.Equal(t, 400, code, name)
		assert.EqualValues(t, -32020, errCode(t, out), name)
	}
}

func TestMirrorHeadersAcceptedWhenMatching(t *testing.T) {
	srv := &fakeServer{callTool: func(string) domain.ToolResult { return domain.JSONResult(map[string]any{"a": 1}) }}
	hdr := map[string]string{
		"MCP-Protocol-Version": "2026-07-28",
		"Mcp-Method":           "tools/call",
		"Mcp-Name":             "=?base64?" + base64.StdEncoding.EncodeToString([]byte("known")) + "?=",
	}
	code, out := post(t, srv, modernBody(1, "tools/call", `"name":"known",`), hdr)
	require.Equal(t, 200, code)
	res := out["result"].(map[string]any)
	assert.Equal(t, "complete", res["resultType"])
	assert.Equal(t, map[string]any{"a": float64(1)}, res["structuredContent"])
}

func TestInitializeNegotiation(t *testing.T) {
	cases := map[string]string{
		"2025-11-25": "2025-11-25",
		"2025-06-18": "2025-06-18",
		"2025-03-26": "2025-03-26",
		"2024-11-05": "2025-11-25",
		"2099-01-01": "2025-11-25",
		"":           "2025-11-25",
	}
	for requested, want := range cases {
		body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"` + requested + `"}}`
		code, out := post(t, &fakeServer{}, body, nil)
		require.Equal(t, 200, code, requested)
		res := out["result"].(map[string]any)
		assert.Equal(t, want, res["protocolVersion"], requested)
		assert.NotContains(t, res, "resultType")
		caps := res["capabilities"].(map[string]any)
		assert.NotContains(t, caps, "prompts")
	}
}

func TestInitializeAndPingRemovedInModern(t *testing.T) {
	for _, m := range []string{"initialize", "ping"} {
		code, out := post(t, &fakeServer{}, modernBody(1, m, ""), nil)
		assert.Equal(t, 404, code, m)
		assert.EqualValues(t, -32601, errCode(t, out), m)
	}
	code, out := post(t, &fakeServer{}, `{"jsonrpc":"2.0","id":1,"method":"ping"}`, nil)
	assert.Equal(t, 200, code)
	assert.NotNil(t, out["result"])
}

func TestPromptsListNotFound(t *testing.T) {
	_, out := post(t, &fakeServer{}, `{"jsonrpc":"2.0","id":1,"method":"prompts/list"}`, nil)
	assert.EqualValues(t, -32601, errCode(t, out))
}

func TestUnknownToolIsInvalidParams(t *testing.T) {
	_, out := post(t, &fakeServer{}, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"nope"}}`, nil)
	assert.EqualValues(t, -32602, errCode(t, out))
}

func TestNullIDIsInvalidRequest(t *testing.T) {
	code, out := post(t, &fakeServer{}, `{"jsonrpc":"2.0","id":null,"method":"tools/list"}`, nil)
	assert.Equal(t, 400, code)
	assert.EqualValues(t, -32600, errCode(t, out))
	assert.Contains(t, out, "id")
	assert.Nil(t, out["id"])
}

func TestParseErrorHasExplicitNullID(t *testing.T) {
	r := mux.NewRouter()
	mcphttp.SetupRouter(r, &fakeServer{}, fakeAuth)
	req := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{not json`))
	req.Header.Set("X-Test-User", "u1")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, 400, rec.Code)
	assert.Contains(t, rec.Body.String(), `"id":null`)
	assert.Contains(t, rec.Body.String(), "-32700")
}

func TestMissingMethodAndNotifications(t *testing.T) {
	code, out := post(t, &fakeServer{}, `{"jsonrpc":"2.0","id":1}`, nil)
	assert.Equal(t, 400, code)
	assert.EqualValues(t, -32600, errCode(t, out))

	code, _ = post(t, &fakeServer{}, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, nil)
	assert.Equal(t, 202, code)

	code, _ = post(t, &fakeServer{}, `{"jsonrpc":"2.0","id":1,"result":{}}`, nil)
	assert.Equal(t, 202, code)
}

func TestToolPanicIsInternalError(t *testing.T) {
	srv := &fakeServer{callTool: func(string) domain.ToolResult { panic("boom") }}
	code, out := post(t, srv, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"known"}}`, nil)
	assert.Equal(t, 200, code)
	assert.EqualValues(t, -32603, errCode(t, out))
	assert.NotContains(t, out["error"].(map[string]any)["message"], "boom")
}

func TestResourceNotFoundCodes(t *testing.T) {
	srv := &fakeServer{readResource: func(string) (domain.ResourceContent, bool) { return domain.ResourceContent{}, false }}
	_, out := post(t, srv, `{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":"x://y"}}`, nil)
	assert.EqualValues(t, -32002, errCode(t, out))
	_, out = post(t, srv, modernBody(1, "resources/read", `"uri":"x://y",`), nil)
	assert.EqualValues(t, -32602, errCode(t, out))
}

func TestGetAndDelete(t *testing.T) {
	r := mux.NewRouter()
	mcphttp.SetupRouter(r, &fakeServer{}, fakeAuth)
	do := func(method string, hdr map[string]string) int {
		req := httptest.NewRequest(method, "/mcp", nil)
		req.Header.Set("X-Test-User", "u1")
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}
	assert.Equal(t, 405, do("GET", nil))
	assert.Equal(t, 204, do("DELETE", nil))
	assert.Equal(t, 405, do("DELETE", map[string]string{"MCP-Protocol-Version": "2026-07-28"}))
}

func TestJSONResultCompactAndStructured(t *testing.T) {
	res := domain.JSONResult(map[string]any{"a": 1})
	assert.Equal(t, `{"a":1}`, res.Content[0].Text)
	assert.NotNil(t, res.StructuredContent)
	assert.Nil(t, domain.JSONResult([]int{1}).StructuredContent)
}
