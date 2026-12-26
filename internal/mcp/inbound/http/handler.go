// Package http implements the authenticated MCP Streamable HTTP JSON-RPC 2.0 endpoint (/mcp).
package http

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/JLugagne/capsilo/internal/mcp/domain"
	"github.com/JLugagne/capsilo/internal/mcp/domain/usecases/mcpuc"
	"github.com/JLugagne/capsilo/internal/pkg/authctx"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	"github.com/gorilla/mux"
)

const (
	versionModern        = "2026-07-28"
	versionLegacyDefault = "2025-03-26"
	metaVersionKey       = "io.modelcontextprotocol/protocolVersion"
	metaServerInfoKey    = "io.modelcontextprotocol/serverInfo"
	versionHeader        = "MCP-Protocol-Version"
	cacheTTLMs           = 60000
	cacheScopePrivate    = "private"
	resultComplete       = "complete"

	codeParse              = -32700
	codeInvalidRequest     = -32600
	codeMethodNotFound     = -32601
	codeInvalidParams      = -32602
	codeInternal           = -32603
	codeResourceNotFound   = -32002
	codeHeaderMismatch     = -32020
	codeUnsupportedVersion = -32022
)

var legacyVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

var supportedVersions = append([]string{versionModern}, legacyVersions...)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type outcome struct {
	result any
	err    *rpcError
	status int
}

// SetupRouter mounts /mcp behind requireBearer (OAuth 2.1 + PAT).
// POST serves both the stateless 2026-07-28 revision and the handshake-based
// 2025-11-25, 2025-06-18 and 2025-03-26 revisions; GET is never served (no SSE).
func SetupRouter(root *mux.Router, srv mcpuc.Server, requireBearer func(http.Handler) http.Handler) {
	sub := root.PathPrefix("/mcp").Subrouter()
	sub.Use(mux.MiddlewareFunc(requireBearer))
	sub.HandleFunc("", handleMCP(srv)).Methods(http.MethodPost)
	sub.HandleFunc("/", handleMCP(srv)).Methods(http.MethodPost)
	sub.HandleFunc("", handleMethodNotAllowed).Methods(http.MethodGet)
	sub.HandleFunc("/", handleMethodNotAllowed).Methods(http.MethodGet)
	sub.HandleFunc("", handleDeleteSession).Methods(http.MethodDelete)
	sub.HandleFunc("/", handleDeleteSession).Methods(http.MethodDelete)
}

func handleMethodNotAllowed(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Allow", "POST")
	httpjson.Error(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "use POST for MCP JSON-RPC requests")
}

func handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get(versionHeader) == versionModern {
		w.Header().Set("Allow", "POST")
		httpjson.Error(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "sessions are not supported")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func nullID() json.RawMessage { return json.RawMessage("null") }

func failure(w http.ResponseWriter, r *http.Request, status int, id json.RawMessage, e *rpcError) {
	if len(id) == 0 {
		id = nullID()
	}
	httpjson.Respond(w, r, status, rpcResponse{JSONRPC: "2.0", ID: id, Error: e})
}

func paramsMeta(params json.RawMessage) map[string]json.RawMessage {
	var p struct {
		Meta map[string]json.RawMessage `json:"_meta"`
	}
	_ = json.Unmarshal(params, &p)
	return p.Meta
}

func resolveVersion(r *http.Request, req rpcRequest) (version string, e *rpcError, status int) {
	meta := paramsMeta(req.Params)
	var metaVersion string
	if raw, ok := meta[metaVersionKey]; ok {
		if err := json.Unmarshal(raw, &metaVersion); err != nil || metaVersion == "" {
			return "", &rpcError{Code: codeInvalidParams, Message: "invalid " + metaVersionKey}, http.StatusBadRequest
		}
	}
	header := strings.TrimSpace(r.Header.Get(versionHeader))
	if metaVersion != "" && header != "" && metaVersion != header {
		return "", &rpcError{
			Code:    codeHeaderMismatch,
			Message: "Header mismatch: " + versionHeader + " header value '" + header + "' does not match _meta value '" + metaVersion + "'",
		}, http.StatusBadRequest
	}
	version = metaVersion
	if version == "" {
		version = header
	}
	if version == "" {
		if req.Method == "server/discover" {
			return versionModern, nil, 0
		}
		return versionLegacyDefault, nil, 0
	}
	for _, v := range supportedVersions {
		if v == version {
			return version, nil, 0
		}
	}
	return "", &rpcError{
		Code:    codeUnsupportedVersion,
		Message: "Unsupported protocol version",
		Data:    map[string]any{"supported": supportedVersions, "requested": version},
	}, http.StatusBadRequest
}

func decodeHeaderValue(v string) (string, bool) {
	const prefix, suffix = "=?base64?", "?="
	if strings.HasPrefix(v, prefix) && strings.HasSuffix(v, suffix) && len(v) >= len(prefix)+len(suffix) {
		b, err := base64.StdEncoding.DecodeString(v[len(prefix) : len(v)-len(suffix)])
		if err != nil {
			return "", false
		}
		return string(b), true
	}
	return v, true
}

func validateMirrorHeaders(r *http.Request, req rpcRequest) *rpcError {
	if m := r.Header.Get("Mcp-Method"); m != "" && m != req.Method {
		return &rpcError{Code: codeHeaderMismatch, Message: "Header mismatch: Mcp-Method header value '" + m + "' does not match body value '" + req.Method + "'"}
	}
	raw := r.Header.Get("Mcp-Name")
	if raw == "" {
		return nil
	}
	var field string
	switch req.Method {
	case "tools/call":
		field = "name"
	case "resources/read":
		field = "uri"
	default:
		return nil
	}
	var params map[string]json.RawMessage
	_ = json.Unmarshal(req.Params, &params)
	var bodyValue string
	_ = json.Unmarshal(params[field], &bodyValue)
	decoded, ok := decodeHeaderValue(raw)
	if !ok || decoded != bodyValue {
		return &rpcError{Code: codeHeaderMismatch, Message: "Header mismatch: Mcp-Name header does not match body value"}
	}
	return nil
}

func handleMCP(srv mcpuc.Server) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := authctx.FromContext(r.Context())
		if !ok {
			httpjson.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
			return
		}
		actor := domain.Actor{
			UserID:      p.UserID,
			Email:       p.Email,
			DisplayName: p.DisplayName,
			Groups:      p.Groups,
			AuthMethod:  p.AuthMethod,
		}

		var req rpcRequest
		if err := httpjson.Decode(w, r, &req); err != nil {
			failure(w, r, http.StatusBadRequest, nil, &rpcError{Code: codeParse, Message: "parse error"})
			return
		}
		if req.JSONRPC != "2.0" {
			failure(w, r, http.StatusBadRequest, nil, &rpcError{Code: codeInvalidRequest, Message: "invalid jsonrpc version"})
			return
		}
		if req.Method == "" {
			if len(req.Result) > 0 || len(req.Error) > 0 {
				w.WriteHeader(http.StatusAccepted)
				return
			}
			failure(w, r, http.StatusBadRequest, nil, &rpcError{Code: codeInvalidRequest, Message: "missing method"})
			return
		}
		if len(req.ID) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		if string(req.ID) == "null" {
			failure(w, r, http.StatusBadRequest, nil, &rpcError{Code: codeInvalidRequest, Message: "id must not be null"})
			return
		}

		version, verr, status := resolveVersion(r, req)
		if verr != nil {
			failure(w, r, status, req.ID, verr)
			return
		}
		if herr := validateMirrorHeaders(r, req); herr != nil {
			failure(w, r, http.StatusBadRequest, req.ID, herr)
			return
		}

		out := dispatch(r, srv, actor, req, version)
		if out.status == 0 {
			out.status = http.StatusOK
		}
		httpjson.Respond(w, r, out.status, rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: out.result, Error: out.err})
	}
}

func dispatch(r *http.Request, srv mcpuc.Server, actor domain.Actor, req rpcRequest, version string) (out outcome) {
	defer func() {
		if rec := recover(); rec != nil {
			out = outcome{err: &rpcError{Code: codeInternal, Message: "internal error"}}
		}
	}()

	modern := version == versionModern
	notFound := func() outcome {
		o := outcome{err: &rpcError{Code: codeMethodNotFound, Message: "method not found: " + req.Method}}
		if modern {
			o.status = http.StatusNotFound
		}
		return o
	}
	finish := func(result any, cacheable bool) outcome {
		if !modern {
			return outcome{result: result}
		}
		return outcome{result: modernResult(srv, result, cacheable)}
	}

	switch req.Method {
	case "server/discover":
		return outcome{result: discoverResult(srv)}
	case "initialize":
		if modern {
			return notFound()
		}
		return outcome{result: initializeResult(srv, req.Params)}
	case "ping":
		if modern {
			return notFound()
		}
		return outcome{result: map[string]any{}}
	case "tools/list":
		return finish(map[string]any{"tools": srv.ListTools()}, true)
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil || params.Name == "" {
			return outcome{err: &rpcError{Code: codeInvalidParams, Message: "invalid tools/call params"}}
		}
		if !toolExists(srv, params.Name) {
			return outcome{err: &rpcError{Code: codeInvalidParams, Message: "unknown tool: " + params.Name}}
		}
		return finish(srv.CallTool(r.Context(), actor, params.Name, params.Arguments), false)
	case "resources/list":
		return finish(map[string]any{"resources": srv.ListResources()}, true)
	case "resources/read":
		var params struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil || params.URI == "" {
			return outcome{err: &rpcError{Code: codeInvalidParams, Message: "invalid resources/read params"}}
		}
		content, found := srv.ReadResource(params.URI)
		if !found {
			code := codeResourceNotFound
			if modern {
				code = codeInvalidParams
			}
			return outcome{err: &rpcError{Code: code, Message: "resource not found"}}
		}
		return finish(map[string]any{"contents": []domain.ResourceContent{content}}, true)
	default:
		return notFound()
	}
}

func toolExists(srv mcpuc.Server, name string) bool {
	for _, t := range srv.ListTools() {
		if t.Name == name {
			return true
		}
	}
	return false
}

func capabilities() map[string]any {
	return map[string]any{"tools": map[string]any{}, "resources": map[string]any{}}
}

func serverInfoMap(srv mcpuc.Server) map[string]any {
	name, version := srv.ServerInfo()
	return map[string]any{"name": name, "version": version}
}

func discoverResult(srv mcpuc.Server) map[string]any {
	return map[string]any{
		"resultType":        resultComplete,
		"supportedVersions": supportedVersions,
		"capabilities":      capabilities(),
		"instructions":      srv.Instructions(),
		"ttlMs":             cacheTTLMs,
		"cacheScope":        cacheScopePrivate,
		"_meta":             map[string]any{metaServerInfoKey: serverInfoMap(srv)},
	}
}

func initializeResult(srv mcpuc.Server, params json.RawMessage) map[string]any {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(params, &p)
	negotiated := legacyVersions[0]
	for _, v := range legacyVersions {
		if v == p.ProtocolVersion {
			negotiated = v
		}
	}
	return map[string]any{
		"protocolVersion": negotiated,
		"serverInfo":      serverInfoMap(srv),
		"instructions":    srv.Instructions(),
		"capabilities":    capabilities(),
	}
}

func modernResult(srv mcpuc.Server, result any, cacheable bool) map[string]any {
	m, ok := result.(map[string]any)
	if !ok {
		m = map[string]any{}
		if b, err := json.Marshal(result); err == nil {
			_ = json.Unmarshal(b, &m)
		}
	}
	m["resultType"] = resultComplete
	m["_meta"] = map[string]any{metaServerInfoKey: serverInfoMap(srv)}
	if cacheable {
		m["ttlMs"] = cacheTTLMs
		m["cacheScope"] = cacheScopePrivate
	}
	return m
}
