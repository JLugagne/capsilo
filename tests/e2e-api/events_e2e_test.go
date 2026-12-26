package e2eapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	idv1 "github.com/JLugagne/capsilo/pkg/identity/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func listEvents(t *testing.T, env *testEnv, c *http.Client, artID, query string, headers map[string]string) (*httpRes, artv1.EventPage) {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+artID+"/events"+query, nil, headers)
	var page artv1.EventPage
	if resp.StatusCode == http.StatusOK {
		require.NoError(t, json.Unmarshal(raw, &page))
	}
	return resp, page
}

func eventActions(page artv1.EventPage) []string {
	out := make([]string, 0, len(page.Items))
	for _, ev := range page.Items {
		out = append(out, ev.Action)
	}
	return out
}

func uploadFiles(t *testing.T, env *testEnv, uploadURL string, files map[string]string) {
	t.Helper()
	u, err := url.Parse(uploadURL)
	require.NoError(t, err)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for name, body := range files {
		w, err := mw.CreateFormFile(name, name)
		require.NoError(t, err)
		_, _ = w.Write([]byte(body))
	}
	require.NoError(t, mw.Close())
	req, err := http.NewRequest(http.MethodPost, env.backendURL+u.Path, &buf)
	require.NoError(t, err)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	body, _ := io.ReadAll(res.Body)
	require.Equal(t, http.StatusCreated, res.StatusCode, string(body))
}

func TestArtefactEventLogE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")
	mallory := devLogin(t, env, "mallory@corp.io")

	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Audited", Files: []artv1.FileInput{{Path: "index.html", Content: "<p>SECRET-CONTENT v1</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &created))
	artID := created.Artefact.ID
	artURL := env.backendURL + "/api/v1/artefacts/" + artID

	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/shares", artv1.SetShareRequest{PrincipalType: "user", Principal: "bob@corp.io", Role: "editor"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, alice, http.MethodPut, artURL+"/public-access", artv1.SetPublicAccessRequest{PublicAccess: "read", OrgAccess: "none"}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, bob, http.MethodPost, artURL+"/versions", artv1.PublishVersionRequest{
		Mode: "replace", Files: []artv1.FileInput{{Path: "index.html", Content: "<p>SECRET-CONTENT v2</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	xss := `<img src=x onerror=alert(1)><script>alert(2)</script>`
	resp, raw = doJSON(t, bob, http.MethodPatch, artURL+"/versions/1", artv1.LabelVersionRequest{Label: new(xss)}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, raw = doJSON(t, alice, http.MethodPost, artURL+"/rollback", artv1.RollbackVersionRequest{TargetVersion: 1}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))

	pat := mintPAT(t, env, alice)
	isErr, text := mcpTool(t, env, pat, "create_upload_url", map[string]any{"artefact_id": artID})
	require.False(t, isErr, text)
	var grant struct {
		UploadURL string `json:"upload_url"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &grant))
	uploadFiles(t, env, grant.UploadURL, map[string]string{"index.html": "<p>SECRET-CONTENT v4</p>"})

	resp, _ = doJSON(t, alice, http.MethodDelete, artURL, nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	resp, raw = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/trash/"+artID+"/restore", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	resp, _ = doJSON(t, alice, http.MethodDelete, artURL+"/shares/user/"+userIDOf(t, env, bob), nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	t.Run("the owner sees every change newest first, as plain data", func(t *testing.T) {
		resp, page := listEvents(t, env, alice, artID, "", nil)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, resp.Header.Get("X-Robots-Tag"), "noindex")
		assert.Equal(t, "same-origin", resp.Header.Get("Cross-Origin-Resource-Policy"))
		assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
		assert.Equal(t, []string{
			"share.remove", "artefact.restore", "artefact.trash", "upload_grant.consume", "upload_grant.create",
			"version.restore", "version.label", "version.publish", "public_access.set", "share.set", "version.publish",
		}, eventActions(page))
		assert.Empty(t, page.NextBefore)

		byAction := map[string]artv1.Event{}
		for _, ev := range page.Items {
			if _, seen := byAction[ev.Action]; !seen {
				byAction[ev.Action] = ev
			}
		}
		assert.Equal(t, map[string]string{"principal_type": "user", "principal": "bob@corp.io", "role": "editor"}, byAction["share.set"].Details)
		assert.Equal(t, "bob@corp.io", byAction["share.remove"].Details["principal"])
		assert.Equal(t, "read", byAction["public_access.set"].Details["public_access"])
		assert.Equal(t, xss, byAction["version.label"].Details["label"], "labels come back verbatim for the SPA to render as text")
		assert.Equal(t, "bob", byAction["version.label"].ActorName)
		assert.Equal(t, map[string]string{"version": "3", "from": "1"}, byAction["version.restore"].Details)
		assert.Equal(t, "4", byAction["upload_grant.consume"].Details["version"])
		assert.Equal(t, "alice", byAction["artefact.trash"].ActorName)
		assert.NotEmpty(t, byAction["artefact.trash"].ActorID)

		_, raw := doJSON(t, alice, http.MethodGet, artURL+"/events", nil, nil)
		assert.NotContains(t, string(raw), "SECRET-CONTENT", "events never carry content")
		u, err := url.Parse(grant.UploadURL)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), u.Path[len("/api/v1/uploads/"):], "nor the upload token")
		assert.NotContains(t, string(raw), pat)
	})

	t.Run("pages are cursor based", func(t *testing.T) {
		_, first := listEvents(t, env, alice, artID, "?limit=4", nil)
		require.Len(t, first.Items, 4)
		require.NotEmpty(t, first.NextBefore)
		_, second := listEvents(t, env, alice, artID, "?limit=4&before="+first.NextBefore, nil)
		require.Len(t, second.Items, 4)
		assert.Equal(t, "upload_grant.create", second.Items[0].Action)
		_, last := listEvents(t, env, alice, artID, "?limit=4&before="+second.NextBefore, nil)
		assert.Len(t, last.Items, 3)
		assert.Empty(t, last.NextBefore)

		resp, _ := listEvents(t, env, alice, artID, "?before=not-a-uuid", nil)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		resp, _ = listEvents(t, env, alice, artID, "?limit=abc", nil)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("only the owner may read the log", func(t *testing.T) {
		resp, _ := doJSON(t, alice, http.MethodPut, artURL+"/shares", artv1.SetShareRequest{PrincipalType: "user", Principal: "bob@corp.io", Role: "editor"}, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		resp, _ = listEvents(t, env, bob, artID, "", nil)
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, "editors can read the artefact but not its log")
		resp, _ = listEvents(t, env, mallory, artID, "", nil)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, "anti-IDOR")
		resp, _ = listEvents(t, env, mallory, artID, "?before=not-a-uuid", nil)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, "access is checked before the cursor")
		resp, _ = listEvents(t, env, alice, "00000000-0000-4000-8000-000000000000", "", nil)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
		resp, _ = listEvents(t, env, newClient(t), artID, "", nil)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, "public read access never exposes the log")

		resp, page := listEvents(t, env, newClient(t), artID, "", map[string]string{"Authorization": "Bearer " + pat})
		require.Equal(t, http.StatusOK, resp.StatusCode, "the owner's token works like the owner")
		assert.NotEmpty(t, page.Items)
	})

	t.Run("sandboxed and artefact origins are refused", func(t *testing.T) {
		for _, h := range []map[string]string{
			{"Origin": "null"},
			{"Origin": "http://" + artID + ".usercontent.localhost:8080"},
			{"Origin": "https://evil.example.org"},
			{"Sec-Fetch-Site": "cross-site"},
		} {
			resp, _ := listEvents(t, env, alice, artID, "", h)
			assert.Equal(t, http.StatusForbidden, resp.StatusCode, "%v", h)
		}
		resp, _ := listEvents(t, env, newClient(t), artID, "", map[string]string{
			"Authorization": "Bearer " + pat, "Origin": "http://" + artID + ".usercontent.localhost:8080",
		})
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, "an artefact holding a token is refused too")
	})
}

func userIDOf(t *testing.T, env *testEnv, c *http.Client) string {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodGet, env.backendURL+"/api/v1/me", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var me idv1.User
	require.NoError(t, json.Unmarshal(raw, &me))
	return me.ID
}

func listSecurityEvents(t *testing.T, env *testEnv, c *http.Client, query string, headers map[string]string) (*httpRes, idv1.SecurityEventPage) {
	t.Helper()
	resp, raw := doJSON(t, c, http.MethodGet, env.backendURL+"/api/v1/me/security-events"+query, nil, headers)
	var page idv1.SecurityEventPage
	if resp.StatusCode == http.StatusOK {
		require.NoError(t, json.Unmarshal(raw, &page))
	}
	return resp, page
}

func TestUserSecurityEventsE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")

	xss := `<img src=x onerror=alert(1)>`
	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/pats", idv1.CreatePATRequest{Name: xss}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created idv1.CreatePATResponse
	require.NoError(t, json.Unmarshal(raw, &created))
	resp, _ = doJSON(t, alice, http.MethodDelete, env.backendURL+"/api/v1/pats/"+created.PAT.ID, nil, nil)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	resp, page := listSecurityEvents(t, env, alice, "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("X-Robots-Tag"), "noindex")
	assert.Equal(t, "same-origin", resp.Header.Get("Cross-Origin-Resource-Policy"))
	assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
	require.Equal(t, []string{"pat.revoke", "pat.create", "login"}, func() []string {
		out := []string{}
		for _, ev := range page.Items {
			out = append(out, ev.Action)
		}
		return out
	}())
	assert.Equal(t, xss, page.Items[1].Details["name"], "names come back verbatim for the SPA to render as text")
	assert.Equal(t, created.PAT.ID, page.Items[0].Details["pat_id"])
	assert.Equal(t, map[string]string{"provider": "dev", "method": "dev"}, page.Items[2].Details, "no IP address is stored")

	_, raw = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/me/security-events", nil, nil)
	assert.NotContains(t, string(raw), created.Token, "token secrets never reach the log")
	assert.NotContains(t, string(raw), "127.0.0.1")

	_, first := listSecurityEvents(t, env, alice, "?limit=2", nil)
	require.Len(t, first.Items, 2)
	require.NotEmpty(t, first.NextBefore)
	_, rest := listSecurityEvents(t, env, alice, "?before="+first.NextBefore, nil)
	require.Len(t, rest.Items, 1)
	assert.Equal(t, "login", rest.Items[0].Action)

	resp, page = listSecurityEvents(t, env, bob, "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Len(t, page.Items, 1, "each user only sees their own events")
	assert.Equal(t, "login", page.Items[0].Action)
	resp, page = listSecurityEvents(t, env, bob, "?before="+first.Items[1].ID, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	for _, ev := range page.Items {
		assert.NotEqual(t, created.PAT.ID, ev.Details["pat_id"], "a cursor never reaches another user's events")
	}

	resp, _ = listSecurityEvents(t, env, alice, "?before=nope", nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	resp, _ = listSecurityEvents(t, env, newClient(t), "", nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	for _, h := range []map[string]string{
		{"Origin": "null"},
		{"Origin": "http://00000000-0000-4000-8000-000000000000.usercontent.localhost:8080"},
		{"Sec-Fetch-Site": "cross-site"},
	} {
		resp, _ = listSecurityEvents(t, env, alice, "", h)
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, "%v", h)
	}
}
