package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

	idv1 "github.com/JLugagne/capsilo/pkg/identity/http/v1"
	"github.com/stretchr/testify/require"
)

func devLogin(t *testing.T, env *testEnv, email string) *http.Client {
	t.Helper()
	c := newClient(t)
	resp, raw := doJSON(t, c, http.MethodPost, env.backendURL+"/auth/dev/login", idv1.DevLoginRequest{Email: email, DisplayName: email}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	return c
}

func mintPAT(t *testing.T, env *testEnv, c *http.Client) string {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodPost, env.backendURL+"/api/v1/pats", idv1.CreatePATRequest{Name: "e2e"}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var pat idv1.CreatePATResponse
	require.NoError(t, json.Unmarshal(raw, &pat))
	return pat.Token
}

// mcpTool calls an MCP tool with a PAT and returns (isError, first text content).
func mcpTool(t *testing.T, env *testEnv, token, name string, args map[string]any) (bool, string) {
	t.Helper()
	resp, raw := doJSON(t, newClient(t), http.MethodPost, env.backendURL+"/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	}, map[string]string{"Authorization": "Bearer " + token})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var out struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(raw, &out))
	require.NotEmpty(t, out.Result.Content, string(raw))
	return out.Result.IsError, out.Result.Content[0].Text
}
