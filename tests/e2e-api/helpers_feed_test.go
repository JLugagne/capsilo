package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
)

const e2eAppHost = "app.localhost"

// openTab exchanges a render ticket for c on the frontend pod and returns its tab token.
func openTab(t *testing.T, env *testEnv, c *http.Client, artID string) string {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodPost, env.backendURL+"/api/v1/artefacts/"+artID+"/render-ticket", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var tk artv1.RenderTicketResponse
	require.NoError(t, json.Unmarshal(raw, &tk))
	resp, raw = doJSON(t, &http.Client{}, http.MethodPost, env.frontendURL+"/_r/"+artID+"/_auth/exchange",
		map[string]string{"ticket": tk.Ticket},
		map[string]string{"Host": e2eAppHost, "Origin": "http://" + e2eAppHost})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var ex struct {
		TabToken string `json:"tab_token"`
	}
	require.NoError(t, json.Unmarshal(raw, &ex))
	require.NotEmpty(t, ex.TabToken)
	return ex.TabToken
}

type websocketConn = websocket.Conn

func dialRaw(t *testing.T, wsURL string) *websocket.Conn {
	t.Helper()
	conn, resp, err := websocket.DefaultDialer.Dial(wsURL, http.Header{
		"Host":   []string{e2eAppHost},
		"Origin": []string{"http://" + e2eAppHost},
	})
	require.NoError(t, err)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// dialFeed opens the Host Shell WebSocket of artID on the frontend pod, authenticates
// it and consumes the ready and presence_sync messages.
func dialFeed(t *testing.T, env *testEnv, artID string, auth map[string]string) *websocket.Conn {
	t.Helper()
	conn := dialRaw(t, "ws"+strings.TrimPrefix(env.frontendURL, "http")+"/_r/"+artID+"/_ws")
	msg := map[string]string{"type": "auth"}
	for k, v := range auth {
		msg[k] = v
	}
	require.NoError(t, conn.WriteJSON(msg))
	require.Equal(t, "ready", readFeed(t, conn)["type"])
	require.Equal(t, "presence_sync", readFeed(t, conn)["type"])
	return conn
}

func readFeed(t *testing.T, conn *websocket.Conn) map[string]any {
	t.Helper()
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	var m map[string]any
	require.NoError(t, conn.ReadJSON(&m))
	return m
}

// readDocEvent returns the next message that is not presence traffic.
func readDocEvent(t *testing.T, conn *websocket.Conn) map[string]any {
	t.Helper()
	for {
		m := readFeed(t, conn)
		if typ, _ := m["type"].(string); !strings.HasPrefix(typ, "presence_") {
			return m
		}
	}
}

// sendFeed writes every message, then waits until the server has processed them: it
// answers an invalid subscription with an error, in order, after the earlier messages.
func sendFeed(t *testing.T, conn *websocket.Conn, msgs ...map[string]any) {
	t.Helper()
	for _, m := range msgs {
		require.NoError(t, conn.WriteJSON(m))
	}
	require.NoError(t, conn.WriteJSON(map[string]any{"type": "subscribe", "collection": "_barrier"}))
	got := readDocEvent(t, conn)
	require.Equal(t, "error", got["type"], got)
	require.Equal(t, "INVALID_COLLECTION", got["code"])
}
