package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgentLoopMCPToolsE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")
	carol := devLogin(t, env, "carol@corp.io")
	aliceTok, bobTok, carolTok := mintPAT(t, env, alice), mintPAT(t, env, bob), mintPAT(t, env, carol)

	create := func(title string) string {
		resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
			Title: title, Files: []artv1.FileInput{{Path: "index.html", Content: "<p>" + title + "</p>"}},
		}, nil)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
		var art artv1.ArtefactDetail
		require.NoError(t, json.Unmarshal(raw, &art))
		return art.Artefact.ID
	}
	share := func(id, who, role string) {
		resp, raw := doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+id+"/shares",
			artv1.SetShareRequest{PrincipalType: "user", Principal: who, Role: role}, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	}
	comment := func(c *http.Client, id, body string) string {
		resp, raw := doJSON(t, c, http.MethodPost, env.backendURL+"/api/v1/artefacts/"+id+"/comments", map[string]any{"body": body}, nil)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
		var cm artv1.Comment
		require.NoError(t, json.Unmarshal(raw, &cm))
		return cm.ID
	}
	type thread struct {
		ArtefactID string `json:"artefact_id"`
		Comment    struct {
			ID   string `json:"id"`
			Body string `json:"body"`
		} `json:"comment"`
		Replies []struct {
			Body string `json:"body"`
		} `json:"replies"`
	}
	type page struct {
		Threads    []thread `json:"threads"`
		NextCursor string   `json:"next_cursor"`
	}
	read := func(tok string, args map[string]any) (bool, page, string) {
		isErr, text := mcpTool(t, env, tok, "read_all_comments", args)
		var p page
		if !isErr {
			require.NoError(t, json.Unmarshal([]byte(text), &p), text)
		}
		return isErr, p, text
	}

	owned := create("Owned")
	editable := create("Editable")
	readonly := create("ReadOnly")
	share(editable, "bob@corp.io", "editor")
	share(readonly, "bob@corp.io", "read")
	share(owned, "bob@corp.io", "read")

	first := comment(bob, owned, "owned feedback")
	comment(bob, editable, "editable feedback")
	comment(alice, readonly, "readonly feedback")
	resolvedID := comment(bob, owned, "already fixed")
	resp, raw := doJSON(t, alice, http.MethodPatch, env.backendURL+"/api/v1/artefacts/"+owned+"/comments/"+resolvedID, map[string]any{"resolved": true}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts/"+owned+"/comments/"+first+"/replies", artv1.ReplyCommentRequest{Body: "on it"}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))

	t.Run("owner sees unresolved threads of editable artefacts only, newest activity first", func(t *testing.T) {
		isErr, p, text := read(aliceTok, nil)
		require.False(t, isErr, text)
		bodies := []string{}
		for _, th := range p.Threads {
			bodies = append(bodies, th.Comment.Body)
		}
		assert.Equal(t, []string{"owned feedback", "readonly feedback", "editable feedback"}, bodies, "the reply bumps its thread to the top, resolved threads are hidden")
		require.Len(t, p.Threads[0].Replies, 1)
		assert.Equal(t, "on it", p.Threads[0].Replies[0].Body)
	})

	t.Run("editor sees shared editable artefacts but never read-only ones", func(t *testing.T) {
		isErr, p, text := read(bobTok, nil)
		require.False(t, isErr, text)
		require.Len(t, p.Threads, 1, text)
		assert.Equal(t, editable, p.Threads[0].ArtefactID)
		assert.NotContains(t, text, "readonly feedback")
	})

	t.Run("filters, pagination and anti-IDOR", func(t *testing.T) {
		_, p, _ := read(aliceTok, map[string]any{"artefact_id": editable})
		require.Len(t, p.Threads, 1)
		isErr, _, _ := read(bobTok, map[string]any{"artefact_id": readonly})
		assert.True(t, isErr, "a read-only artefact is not found for read_all_comments")
		isErr, p2, _ := read(carolTok, nil)
		assert.False(t, isErr)
		assert.Empty(t, p2.Threads)
		isErr, _, _ = read(carolTok, map[string]any{"artefact_id": owned})
		assert.True(t, isErr)

		_, p, _ = read(aliceTok, map[string]any{"limit": 1})
		require.Len(t, p.Threads, 1)
		require.NotEmpty(t, p.NextCursor)
		_, p, _ = read(aliceTok, map[string]any{"limit": 1, "cursor": p.NextCursor})
		require.Len(t, p.Threads, 1)
		assert.Equal(t, "readonly feedback", p.Threads[0].Comment.Body)

		_, p, _ = read(aliceTok, map[string]any{"since": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)})
		assert.Empty(t, p.Threads)
		isErr, _, _ = read(aliceTok, map[string]any{"since": "yesterday"})
		assert.True(t, isErr)
		isErr, _, _ = read(aliceTok, map[string]any{"cursor": "garbage"})
		assert.True(t, isErr)
	})

	t.Run("watch, unwatch and notifications", func(t *testing.T) {
		isErr, text := mcpTool(t, env, carolTok, "watch_artefact", map[string]any{"artefact_id": owned})
		assert.True(t, isErr, "no access: %s", text)

		isErr, text = mcpTool(t, env, bobTok, "unwatch_artefact", map[string]any{"artefact_id": readonly})
		require.False(t, isErr, text)
		assert.Contains(t, text, `"watching":false`)
		resp, raw := doJSON(t, bob, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+readonly+"/watch", nil, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		assert.Contains(t, string(raw), `"watching":false`)
		isErr, text = mcpTool(t, env, bobTok, "watch_artefact", map[string]any{"artefact_id": readonly})
		require.False(t, isErr, text)
		assert.Contains(t, text, `"watching":true`)

		isErr, text = mcpTool(t, env, bobTok, "list_notifications", map[string]any{"unread_only": true, "mark_read": true})
		require.False(t, isErr, text)
		var inboxOut struct {
			Notifications []struct {
				Kind string `json:"kind"`
			} `json:"notifications"`
			Unread int `json:"unread"`
		}
		require.NoError(t, json.Unmarshal([]byte(text), &inboxOut), text)
		assert.NotEmpty(t, inboxOut.Notifications)
		assert.Equal(t, 0, inboxOut.Unread)
		isErr, text = mcpTool(t, env, bobTok, "list_notifications", map[string]any{"unread_only": true})
		require.False(t, isErr, text)
		require.NoError(t, json.Unmarshal([]byte(text), &inboxOut), text)
		assert.Empty(t, inboxOut.Notifications)
	})
}
