package e2eapi_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExportsE2E(t *testing.T) {
	env := startEnv(t)
	alice := devLogin(t, env, "alice@corp.io")
	bob := devLogin(t, env, "bob@corp.io")
	carol := devLogin(t, env, "carol@corp.io")
	mallory := devLogin(t, env, "mallory@corp.io")
	anon := newClient(t)

	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Kind:  "presentation",
		Title: "Q4 <Keynote>",
		Files: []artv1.FileInput{{Path: "slides.json", Content: `{"theme":"light","slides":[
			{"layout":"title","title":"Q4 Keynote","subtitle":"2026"},
			{"layout":"content","title":"Agenda & goals","bodyHtml":"<ul><li>Revenue</li><li><strong>Hiring</strong></li></ul><script>alert(1)</script>","notes":"Keep it short"}
		]}`}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var deck artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &deck))
	deckURL := env.backendURL + "/api/v1/artefacts/" + deck.Artefact.ID

	resp, raw = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Plain page", Files: []artv1.FileInput{{Path: "index.html", Content: "<p>hello</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var plain artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &plain))
	plainURL := env.backendURL + "/api/v1/artefacts/" + plain.Artefact.ID

	for _, u := range []string{deckURL, plainURL} {
		for _, who := range []string{"bob@corp.io", "carol@corp.io"} {
			resp, raw = doJSON(t, alice, http.MethodPut, u+"/shares", artv1.SetShareRequest{PrincipalType: "user", Principal: who, Role: "read"}, nil)
			require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		}
	}

	t.Run("a reader records a browser export and gets the download name", func(t *testing.T) {
		resp, raw := doJSON(t, bob, http.MethodPost, deckURL+"/exports", artv1.RecordExportRequest{Format: "pdf"}, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var rec artv1.ExportRecord
		require.NoError(t, json.Unmarshal(raw, &rec))
		assert.Equal(t, artv1.ExportRecord{Format: "pdf", Page: "main", Version: 1, Filename: "Q4 Keynote.pdf"}, rec)
		assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
		assert.Equal(t, "same-origin", resp.Header.Get("Cross-Origin-Resource-Policy"))
		assert.Contains(t, resp.Header.Get("X-Robots-Tag"), "noindex")
	})

	t.Run("strangers get 404, anonymous callers 401, bad input 400", func(t *testing.T) {
		resp, raw := doJSON(t, mallory, http.MethodPost, deckURL+"/exports", artv1.RecordExportRequest{Format: "pdf"}, nil)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, "anti-IDOR: no access looks like no artefact")
		assert.NotContains(t, string(raw), "Keynote")
		resp, _ = doJSON(t, mallory, http.MethodGet, deckURL+"/export.pptx", nil, nil)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
		resp, _ = doJSON(t, anon, http.MethodPost, deckURL+"/exports", artv1.RecordExportRequest{Format: "pdf"}, nil)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
		resp, _ = doJSON(t, anon, http.MethodGet, deckURL+"/export.pptx", nil, nil)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
		resp, raw = doJSON(t, bob, http.MethodPost, deckURL+"/exports", artv1.RecordExportRequest{Format: "docx"}, nil)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		assert.Contains(t, string(raw), "INVALID_EXPORT_FORMAT")
		resp, _ = doJSON(t, bob, http.MethodPost, deckURL+"/exports", artv1.RecordExportRequest{Format: "pdf", Page: "missing"}, nil)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
		resp, _ = doJSON(t, bob, http.MethodGet, deckURL+"/export.pptx?version=9", nil, nil)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	})

	t.Run("sandboxed and artefact origins are refused even with a session", func(t *testing.T) {
		artOrigin := "http://" + deck.Artefact.ID + ".usercontent.localhost:8080"
		for _, origin := range []string{"null", artOrigin} {
			resp, _ := doJSON(t, bob, http.MethodPost, deckURL+"/exports", artv1.RecordExportRequest{Format: "pdf"}, map[string]string{"Origin": origin})
			assert.Equal(t, http.StatusForbidden, resp.StatusCode, origin)
			resp, _ = doJSON(t, bob, http.MethodGet, deckURL+"/export.pptx", nil, map[string]string{"Origin": origin})
			assert.Equal(t, http.StatusForbidden, resp.StatusCode, origin)
		}
	})

	t.Run("a slides.json presentation downloads as an editable pptx", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodGet, deckURL+"/export.pptx", nil)
		require.NoError(t, err)
		res, err := bob.Do(req)
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()
		body, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, res.StatusCode, string(body))
		assert.Equal(t, "application/vnd.openxmlformats-officedocument.presentationml.presentation", res.Header.Get("Content-Type"))
		assert.Equal(t, `attachment; filename="Q4 Keynote.pptx"`, res.Header.Get("Content-Disposition"))
		assert.Equal(t, "nosniff", res.Header.Get("X-Content-Type-Options"))
		assert.Equal(t, "no-store", res.Header.Get("Cache-Control"))
		assert.Equal(t, "same-origin", res.Header.Get("Cross-Origin-Resource-Policy"))
		require.True(t, bytes.HasPrefix(body, []byte("PK")))

		zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
		require.NoError(t, err)
		parts := map[string]string{}
		for _, f := range zr.File {
			rc, err := f.Open()
			require.NoError(t, err)
			b, err := io.ReadAll(rc)
			require.NoError(t, err)
			parts[f.Name] = string(b)
		}
		assert.Contains(t, parts["ppt/slides/slide2.xml"], "Agenda &amp; goals", "slide titles stay editable text")
		assert.Contains(t, parts["ppt/slides/slide2.xml"], "<a:t>Hiring</a:t>")
		assert.NotContains(t, parts["ppt/slides/slide2.xml"], "alert")
		assert.Contains(t, parts["ppt/notesSlides/notesSlide2.xml"], "Keep it short")
		assert.NotContains(t, parts, "ppt/slides/slide3.xml")
	})

	t.Run("pages that are not slides.json decks have no editable pptx", func(t *testing.T) {
		resp, raw := doJSON(t, bob, http.MethodGet, plainURL+"/export.pptx", nil, nil)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
		assert.Contains(t, string(raw), "PPTX_UNAVAILABLE")
		resp, raw = doJSON(t, bob, http.MethodPost, plainURL+"/exports", artv1.RecordExportRequest{Format: "pptx"}, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		assert.Contains(t, string(raw), `"filename":"Plain page.pptx"`)
	})

	t.Run("the owner sees who exported, never the content", func(t *testing.T) {
		resp, page := listEvents(t, env, alice, deck.Artefact.ID, "", nil)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		byAction := map[string]artv1.Event{}
		for _, ev := range page.Items {
			if _, seen := byAction[ev.Action]; !seen {
				byAction[ev.Action] = ev
			}
		}
		require.Contains(t, byAction, "export.pdf")
		require.Contains(t, byAction, "export.pptx")
		assert.Equal(t, "bob", byAction["export.pdf"].ActorName)
		assert.Equal(t, map[string]string{"page": "main", "version": "1", "mode": "browser"}, byAction["export.pdf"].Details)
		assert.Equal(t, "editable", byAction["export.pptx"].Details["mode"])
		resp, _ = listEvents(t, env, bob, deck.Artefact.ID, "", nil)
		assert.NotEqual(t, http.StatusOK, resp.StatusCode, "readers do not see the event log")
	})

	t.Run("exports are rate limited per user across both routes", func(t *testing.T) {
		for i := range 12 {
			url, method, body := deckURL+"/exports", http.MethodPost, any(artv1.RecordExportRequest{Format: "pdf"})
			if i%2 == 1 {
				url, method, body = deckURL+"/export.pptx", http.MethodGet, nil
			}
			resp, raw := doJSON(t, carol, method, url, body, nil)
			require.Equal(t, http.StatusOK, resp.StatusCode, "call %d: %s", i, raw)
		}
		resp, raw := doJSON(t, carol, http.MethodPost, deckURL+"/exports", artv1.RecordExportRequest{Format: "pdf"}, nil)
		assert.Equal(t, http.StatusTooManyRequests, resp.StatusCode)
		assert.Contains(t, string(raw), "RATE_LIMITED")
		assert.NotEmpty(t, resp.Header.Get("Retry-After"))
		resp, _ = doJSON(t, carol, http.MethodGet, deckURL+"/export.pptx", nil, nil)
		assert.Equal(t, http.StatusTooManyRequests, resp.StatusCode)
		resp, _ = doJSON(t, bob, http.MethodPost, deckURL+"/exports", artv1.RecordExportRequest{Format: "pdf"}, nil)
		assert.Equal(t, http.StatusOK, resp.StatusCode, "another user keeps their own budget")
	})
}
