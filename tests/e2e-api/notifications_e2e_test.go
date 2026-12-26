package e2eapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func inbox(t *testing.T, env *testEnv, c *http.Client) artv1.NotificationInbox {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodGet, env.backendURL+"/api/v1/notifications", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var out artv1.NotificationInbox
	require.NoError(t, json.Unmarshal(raw, &out))
	return out
}

func kinds(in artv1.NotificationInbox) []string {
	out := []string{}
	for _, n := range in.Items {
		out = append(out, n.Kind)
	}
	return out
}

func TestNotificationsMentionsAndReactionsE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")
	carol := devLogin(t, env, "carol@corp.io")

	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Plan", Files: []artv1.FileInput{{Path: "index.html", Content: "<p>plan</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var art artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &art))
	base := env.backendURL + "/api/v1/artefacts/" + art.Artefact.ID
	resp, raw = doJSON(t, alice, http.MethodPut, base+"/shares", artv1.SetShareRequest{PrincipalType: "user", Principal: "bob@corp.io", Role: "read"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

	bobInbox := inbox(t, env, bob)
	assert.Equal(t, []string{"share"}, kinds(bobInbox))
	assert.Equal(t, 1, bobInbox.Unread)
	assert.Equal(t, "Plan", bobInbox.Items[0].ArtefactTitle)
	assert.Equal(t, "alice", bobInbox.Items[0].ActorName)

	resp, raw = doJSON(t, bob, http.MethodGet, base+"/mention-candidates?q=corp", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.NotContains(t, string(raw), "@", "mention candidates never carry emails")
	var cands []artv1.MentionCandidate
	require.NoError(t, json.Unmarshal(raw, &cands))
	require.Len(t, cands, 1, "the caller and users without access are excluded")
	assert.Equal(t, "alice", cands[0].DisplayName)
	resp, _ = doJSON(t, carol, http.MethodGet, base+"/mention-candidates", nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	resp, raw = doJSON(t, bob, http.MethodPost, base+"/comments", artv1.CreateCommentRequest{
		Body: "@alice please review", Mentions: []string{"alice@corp.io", "carol@corp.io", "ghost@corp.io"},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var comment artv1.Comment
	require.NoError(t, json.Unmarshal(raw, &comment))
	require.Len(t, comment.Mentions, 1, "a mention never reaches users without access")
	assert.Equal(t, cands[0].UserID, comment.Mentions[0].UserID)

	aliceInbox := inbox(t, env, alice)
	assert.Equal(t, []string{"mention"}, kinds(aliceInbox), "a mention replaces the comment notification")
	assert.Equal(t, "@alice please review", aliceInbox.Items[0].Excerpt)
	assert.Empty(t, inbox(t, env, carol).Items)

	resp, raw = doJSON(t, bob, http.MethodGet, base+"/watch", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.JSONEq(t, `{"watching":true}`, string(raw), "commenters watch automatically")
	resp, raw = doJSON(t, alice, http.MethodPut, base+"/watch", artv1.WatchState{Watching: false}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, alice, http.MethodGet, base+"/watch", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.JSONEq(t, `{"watching":false}`, string(raw))
	resp, _ = doJSON(t, carol, http.MethodPut, base+"/watch", artv1.WatchState{Watching: true}, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	resp, raw = doJSON(t, bob, http.MethodPost, base+"/comments/"+comment.ID+"/replies", artv1.ReplyCommentRequest{Body: "ping"}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	assert.Len(t, inbox(t, env, alice).Items, 1, "the owner opted out")

	resp, raw = doJSON(t, alice, http.MethodPost, base+"/comments", artv1.CreateCommentRequest{Body: "done"}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	assert.Equal(t, []string{"comment", "share"}, kinds(inbox(t, env, bob)), "watchers get comments")

	reactURL := base + "/comments/" + comment.ID + "/reactions"
	resp, raw = doJSON(t, alice, http.MethodPut, reactURL, artv1.SetReactionRequest{Emoji: "👍", Active: true}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.JSONEq(t, `{"reactions":[{"emoji":"👍","count":1,"mine":true}]}`, string(raw))
	resp, raw = doJSON(t, alice, http.MethodPut, reactURL, artv1.SetReactionRequest{Emoji: "💩", Active: true}, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, string(raw))
	resp, _ = doJSON(t, carol, http.MethodPut, reactURL, artv1.SetReactionRequest{Emoji: "👍", Active: true}, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	resp, raw = doJSON(t, bob, http.MethodGet, base+"/comments", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var listed []artv1.Comment
	require.NoError(t, json.Unmarshal(raw, &listed))
	for _, c := range listed {
		if c.ID == comment.ID {
			assert.Equal(t, []artv1.Reaction{{Emoji: "👍", Count: 1, Mine: false}}, c.Reactions)
		}
	}

	resp, raw = doJSON(t, bob, http.MethodPost, env.backendURL+"/api/v1/notifications/read", artv1.MarkNotificationsReadRequest{}, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, string(raw))
	assert.Zero(t, inbox(t, env, bob).Unread)

	isErr, text := mcpTool(t, env, mintPAT(t, env, alice), "add_comment", map[string]any{
		"artefact_id": art.Artefact.ID, "body": "over to you", "mentions": []string{"bob@corp.io"},
	})
	require.False(t, isErr, text)
	assert.Contains(t, text, `"display_name":"bob"`)
	bobInbox = inbox(t, env, bob)
	assert.Equal(t, 1, bobInbox.Unread)
	assert.Equal(t, "mention", bobInbox.Items[0].Kind)

	resp, raw = doJSON(t, alice, http.MethodDelete, base+"/shares/user/"+comment.AuthorID, nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, string(raw))
	bobInbox = inbox(t, env, bob)
	assert.Empty(t, bobInbox.Items, "entries of artefacts the user lost access to are hidden")
	assert.Zero(t, bobInbox.Unread)
}

func TestNotificationWebhookSettingsE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	url := env.backendURL + "/api/v1/notifications/webhook"

	resp, raw := doJSON(t, alice, http.MethodGet, url, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.JSONEq(t, `{"enabled":true,"allowed_hosts":["hooks.slack.com"]}`, string(raw))

	for _, bad := range []string{
		"http://hooks.slack.com/services/x",
		"https://evil.example.com/hook",
		"https://hooks.slack.com:8443/services/x",
		"https://user:pw@hooks.slack.com/services/x",
		"https://127.0.0.1/hook",
	} {
		resp, raw = doJSON(t, alice, http.MethodPut, url, artv1.SetWebhookRequest{URL: bad}, nil)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "%s: %s", bad, raw)
	}

	resp, raw = doJSON(t, alice, http.MethodPut, url, artv1.SetWebhookRequest{URL: "https://hooks.slack.com/services/T/B/secret"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var got artv1.WebhookSettings
	require.NoError(t, json.Unmarshal(raw, &got))
	require.NotNil(t, got.Webhook)
	assert.Equal(t, "https://hooks.slack.com/services/T/B/secret", got.Webhook.URL)

	bob := devLogin(t, env, "bob@corp.io")
	resp, raw = doJSON(t, bob, http.MethodGet, url, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.NotContains(t, string(raw), "secret", "webhooks are per user")

	resp, _ = doJSON(t, alice, http.MethodDelete, url, nil, nil)
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
	resp, raw = doJSON(t, alice, http.MethodGet, url, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.NotContains(t, string(raw), "webhook\"")

	resp, _ = doJSON(t, newClient(t), http.MethodGet, url, nil, nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}
