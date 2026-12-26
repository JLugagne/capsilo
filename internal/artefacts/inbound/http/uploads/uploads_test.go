package uploads

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/pkg/renderhost"
	v1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const goodToken = "good-token"

type stubUploads struct {
	checked   int
	published []domain.ArtefactFile
	err       error
}

func (s *stubUploads) IssueUploadGrant(context.Context, *domain.Actor, domain.ArtefactID, string, string) (artefactuc.UploadGrantView, error) {
	panic("not used")
}

func (s *stubUploads) IssueCreateUploadGrant(context.Context, *domain.Actor, domain.UploadCreateSpec, string) (artefactuc.UploadGrantView, error) {
	panic("not used")
}

func (s *stubUploads) CheckUploadGrant(_ context.Context, tok string) error {
	s.checked++
	if tok != goodToken {
		return domain.ErrUploadGrantNotFound
	}
	return nil
}

func (s *stubUploads) PublishWithUploadGrant(_ context.Context, tok string, files []domain.ArtefactFile) (*artefactuc.ArtefactDetail, error) {
	if tok != goodToken {
		return nil, domain.ErrUploadGrantNotFound
	}
	if s.err != nil {
		return nil, s.err
	}
	s.published = files
	now := time.Now()
	uid := domain.UserID(domain.NewID())
	art, err := domain.NewArtefact(uid, nil, "t", "", "index.html", false, 0, now)
	if err != nil {
		return nil, err
	}
	for i := range files {
		files[i].SizeBytes = int64(len(files[i].Content))
	}
	return &artefactuc.ArtefactDetail{Artefact: art, Version: domain.NewArtefactVersion(art.ID(), 2, "m", uid, files, now), Files: files,
		Warnings: domain.LintFiles(files)}, nil
}

func newRouter(t *testing.T, s *stubUploads) http.Handler {
	t.Helper()
	rh, err := renderhost.Parse("https", "u.example.net")
	require.NoError(t, err)
	r := mux.NewRouter()
	SetupRouter(r.PathPrefix("/api/v1").Subrouter(), s, Config{
		AppOrigin: "https://app.example.com", RenderHost: rh,
		MaxFileSizeBytes: 64, MaxVersionSizeBytes: 256,
	})
	return r
}

type part struct{ name, filename, ctype, body string }

func multipartBody(t *testing.T, parts ...part) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, p := range parts {
		h := make(map[string][]string)
		cd := `form-data; name="` + p.name + `"`
		if p.filename != "" {
			cd += `; filename="` + p.filename + `"`
		}
		h["Content-Disposition"] = []string{cd}
		if p.ctype != "" {
			h["Content-Type"] = []string{p.ctype}
		}
		w, err := mw.CreatePart(h)
		require.NoError(t, err)
		_, _ = w.Write([]byte(p.body))
	}
	require.NoError(t, mw.Close())
	return &buf, mw.FormDataContentType()
}

func do(t *testing.T, h http.Handler, token string, hdr map[string]string, parts ...part) *httptest.ResponseRecorder {
	t.Helper()
	body, ct := multipartBody(t, parts...)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/uploads/"+token, body)
	req.Header.Set("Content-Type", ct)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

var indexPart = part{name: "index.html", filename: "index.html", ctype: "application/octet-stream", body: "<h1>hi</h1>"}

func TestUploadPublishesFilesNamedByFormField(t *testing.T) {
	s := &stubUploads{}
	rec := do(t, newRouter(t, s), goodToken, nil,
		indexPart,
		part{name: "css/app.css", filename: "whatever.css", body: "body{}"},
	)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Equal(t, "same-origin", rec.Header().Get("Cross-Origin-Resource-Policy"))
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Empty(t, rec.Header().Values("Set-Cookie"))

	require.Len(t, s.published, 2)
	assert.Equal(t, "index.html", s.published[0].Path)
	assert.Equal(t, "", s.published[0].MIMEType, "octet-stream must be dropped so the extension decides")
	assert.Equal(t, "css/app.css", s.published[1].Path)

	var out v1.UploadResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	assert.Equal(t, 2, out.Version)
	assert.Equal(t, "https://app.example.com/a/"+out.ArtefactID, out.RenderURL)
	require.Len(t, out.Files, 2)
	assert.NotEmpty(t, out.Files[0].SHA256)
	assert.NotContains(t, rec.Body.String(), "<h1>hi</h1>", "contents must never be echoed")
	assert.Empty(t, out.Warnings, "clean bundle")

	s2 := &stubUploads{}
	rec = do(t, newRouter(t, s2), goodToken, nil, part{name: "index.html", body: `<img src="/logo.png">`})
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var out2 v1.UploadResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out2))
	require.Len(t, out2.Warnings, 1)
	assert.Equal(t, "MISSING_FILE", out2.Warnings[0].Code)
}

func TestUploadRejectsBrowserOrigins(t *testing.T) {
	cases := map[string]map[string]string{
		"opaque null origin": {"Origin": "null"},
		"artefact origin":    {"Origin": "https://0b6f1c1e-9a43-4f5e-8f2a-1c2d3e4f5a6b.u.example.net"},
		"bare artefact host": {"Origin": "https://u.example.net"},
		"foreign origin":     {"Origin": "https://evil.example.org"},
		"even the app":       {"Origin": "https://app.example.com"},
		"cross-site fetch":   {"Sec-Fetch-Site": "cross-site"},
		"same-site fetch":    {"Sec-Fetch-Site": "same-site"},
	}
	for name, hdr := range cases {
		t.Run(name, func(t *testing.T) {
			s := &stubUploads{}
			rec := do(t, newRouter(t, s), goodToken, hdr, indexPart)
			assert.Equal(t, http.StatusForbidden, rec.Code)
			assert.Equal(t, "same-origin", rec.Header().Get("Cross-Origin-Resource-Policy"))
			assert.Zero(t, s.checked, "token must not even be looked up for browser requests")
			assert.Nil(t, s.published)
		})
	}
}

func TestUploadUnknownTokenIs404BeforeReadingBody(t *testing.T) {
	s := &stubUploads{}
	rec := do(t, newRouter(t, s), "bad-token", nil, indexPart)
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Nil(t, s.published)
}

func TestUploadIgnoresCookiesAndBearer(t *testing.T) {
	s := &stubUploads{}
	rec := do(t, newRouter(t, s), "bad-token", map[string]string{
		"Cookie":        "capsilo_session=valid-looking",
		"Authorization": "Bearer oa_pat_whatever",
	}, indexPart)
	assert.Equal(t, http.StatusNotFound, rec.Code, "only the URL token authenticates")
}

func TestUploadRequiresMultipart(t *testing.T) {
	s := &stubUploads{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/uploads/"+goodToken, strings.NewReader(`{"files":[]}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	newRouter(t, s).ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnsupportedMediaType, rec.Code)
}

func TestUploadRejectsDuplicateAndUnnamedParts(t *testing.T) {
	s := &stubUploads{}
	rec := do(t, newRouter(t, s), goodToken, nil, indexPart, indexPart)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	rec = do(t, newRouter(t, s), goodToken, nil, part{name: "", filename: "x.html", body: "x"})
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Nil(t, s.published)
}

func TestUploadEnforcesSizeLimits(t *testing.T) {
	s := &stubUploads{}
	rec := do(t, newRouter(t, s), goodToken, nil, part{name: "big.js", body: strings.Repeat("x", 65)})
	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)

	big := strings.Repeat("x", 2<<20)
	rec = do(t, newRouter(t, s), goodToken, nil, part{name: "a.js", body: "1"}, part{name: "b.js", body: big})
	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	assert.Nil(t, s.published)
}

func TestUploadOnlyAcceptsPost(t *testing.T) {
	for _, m := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		req := httptest.NewRequest(m, "/api/v1/uploads/"+goodToken, nil)
		rec := httptest.NewRecorder()
		newRouter(t, &stubUploads{}).ServeHTTP(rec, req)
		assert.Equal(t, http.StatusMethodNotAllowed, rec.Code, m)
	}
}
