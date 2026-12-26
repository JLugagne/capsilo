package e2eapi_test

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type liveEvents struct {
	resp   *http.Response
	cancel context.CancelFunc
	data   chan string
}

func openLiveEvents(t *testing.T, env *testEnv, c *http.Client) *liveEvents {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, env.backendURL+"/api/v1/events", nil)
	require.NoError(t, err)
	resp, err := c.Do(req) //nolint:bodyclose // closed by t.Cleanup
	require.NoError(t, err)
	stream := &liveEvents{resp: resp, cancel: cancel, data: make(chan string, 16)}
	go func() {
		defer close(stream.data)
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if line := sc.Text(); strings.HasPrefix(line, "data: ") {
				stream.data <- strings.TrimPrefix(line, "data: ")
			}
		}
	}()
	t.Cleanup(func() {
		cancel()
		_ = resp.Body.Close()
	})
	return stream
}

func nextLiveEvent(t *testing.T, stream *liveEvents, wait time.Duration) string {
	t.Helper()
	select {
	case data, ok := <-stream.data:
		if !ok {
			return ""
		}
		return data
	case <-time.After(wait):
		return ""
	}
}

func TestDashboardListEventsE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLoginGroups(t, env, "alice@corp.io", "design")
	bob := devLogin(t, env, "bob@corp.io")
	carol := devLoginGroups(t, env, "carol@corp.io", "design")

	aliceStream := openLiveEvents(t, env, alice)
	assert.Equal(t, http.StatusOK, aliceStream.resp.StatusCode)
	assert.Equal(t, "text/event-stream", aliceStream.resp.Header.Get("Content-Type"))
	assert.Equal(t, "no-store", aliceStream.resp.Header.Get("Cache-Control"))
	assert.Equal(t, "no", aliceStream.resp.Header.Get("X-Accel-Buffering"))
	assert.Contains(t, aliceStream.resp.Header.Get("X-Robots-Tag"), "noindex")
	assert.Equal(t, "same-origin", aliceStream.resp.Header.Get("Cross-Origin-Resource-Policy"))
	bobStream := openLiveEvents(t, env, bob)
	carolStream := openLiveEvents(t, env, carol)

	// Creating an artefact notifies only its owner with a content-free invalidation.
	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Live list secret title", Files: []artv1.FileInput{{Path: "index.html", Content: "<p>SECRET-BODY</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &created))
	artID := created.Artefact.ID

	evt := nextLiveEvent(t, aliceStream, 5*time.Second)
	require.NotEmpty(t, evt)
	var payload map[string]string
	require.NoError(t, json.Unmarshal([]byte(evt), &payload))
	assert.Equal(t, "artefacts", payload["kind"])
	assert.Equal(t, "artefact.created", payload["reason"])
	assert.NotContains(t, evt, artID, "events never carry artefact ids")
	assert.NotContains(t, evt, "SECRET-BODY", "events never carry content")
	assert.NotContains(t, evt, "Live list secret title")
	assert.NotContains(t, evt, "alice@corp.io")
	assert.Empty(t, nextLiveEvent(t, bobStream, 250*time.Millisecond), "an unrelated user receives nothing")

	// A direct user share reaches the recipient; the owner keeps the list in sync too.
	resp, raw = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/shares",
		artv1.SetShareRequest{PrincipalType: "user", Principal: "bob@corp.io", Role: "read"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	bobEvt := nextLiveEvent(t, bobStream, 5*time.Second)
	require.NotEmpty(t, bobEvt)
	assert.Contains(t, bobEvt, `"reason":"share.set"`)
	assert.NotContains(t, bobEvt, "bob@corp.io")
	assert.Empty(t, nextLiveEvent(t, carolStream, 250*time.Millisecond), "a user share never reaches another user")

	// Removing the share targets the removed recipient explicitly.
	resp, _ = doJSON(t, alice, http.MethodDelete,
		env.backendURL+"/api/v1/artefacts/"+artID+"/shares/user/"+userIDOf(t, env, bob), nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	removedEvt := nextLiveEvent(t, bobStream, 5*time.Second)
	require.NotEmpty(t, removedEvt)
	assert.Contains(t, removedEvt, `"reason":"share.removed"`)

	// A group share reaches subscribers whose session holds that group.
	resp, raw = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/shares",
		artv1.SetShareRequest{PrincipalType: "group", Principal: "design", Role: "read"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	groupEvt := nextLiveEvent(t, carolStream, 5*time.Second)
	require.NotEmpty(t, groupEvt)
	assert.Contains(t, groupEvt, `"reason":"share.set"`)
	assert.Empty(t, nextLiveEvent(t, bobStream, 250*time.Millisecond), "a group share never reaches non-members")

	// Trashing the artefact invalidates the owner and current shared members.
	resp, _ = doJSON(t, alice, http.MethodDelete, env.backendURL+"/api/v1/artefacts/"+artID, nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	trashEvt := nextLiveEvent(t, carolStream, 5*time.Second)
	require.NotEmpty(t, trashEvt)
	assert.Contains(t, trashEvt, `"reason":"artefact.deleted"`)
}

func TestDashboardEventsRequireAuthenticatedControlPlaneOriginsE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")

	resp, err := http.Get(env.backendURL + "/api/v1/events")
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, "no cookie or token is refused")

	artID := "11111111-1111-4111-8111-111111111111"
	for _, headers := range []map[string]string{
		{"Origin": "null"},
		{"Origin": "http://" + artID + ".usercontent.localhost:8080"},
		{"Origin": "https://evil.example.org"},
		{"Sec-Fetch-Site": "cross-site"},
	} {
		req, err := http.NewRequest(http.MethodGet, env.backendURL+"/api/v1/events", nil)
		require.NoError(t, err)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := alice.Do(req)
		require.NoError(t, err)
		_ = resp.Body.Close()
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, "%v", headers)
	}
}
