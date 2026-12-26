package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/pkg/renderhost"
	"github.com/JLugagne/capsilo/internal/renderer/app"
	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport/artefactporttest"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport/identityporttest"
	renderhttp "github.com/JLugagne/capsilo/internal/renderer/inbound/http"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	filesApp     = "http://app.localhost:8080"
	filesMaxSize = 64
	fileSHA      = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
)

type filesFixture struct {
	art      string
	host     string
	public   string
	uploads  []artefactport.FileCaller
	names    []string
	opened   []artefactport.FileCaller
	statted  []artefactport.FileCaller
	ranged   []struct{ start, length int64 }
	served   artefactport.VisitorFile
	uploadEr error
	h        *renderhttp.Handler
}

func newFilesFixture(t *testing.T) *filesFixture {
	t.Helper()
	fx := &filesFixture{art: uuid.NewString(), public: "none"}
	fx.host = "http://" + fx.art + ".usercontent.localhost:8080"
	fx.served = artefactport.VisitorFile{ID: uuid.NewString(), Bucket: "photos", Name: "été 1.png", ContentType: "image/png", Size: 4, SHA256: fileSHA, Content: []byte("\x89PNG")}
	sessions := map[string]identityport.Session{
		"tab-contrib": {UserID: "u-contrib", DisplayName: "Carol", ArtefactID: fx.art, Role: "contribute"},
		"tab-reader":  {UserID: "u-reader", ArtefactID: fx.art, Role: "read"},
	}
	svc := app.New(app.Deps{
		Identity: &identityporttest.MockIdentity{
			ValidateTabTokenFn: func(_ context.Context, tok, aid string) (identityport.Session, error) {
				if s, ok := sessions[tok]; ok && aid == fx.art {
					return s, nil
				}
				return identityport.Session{}, domain.ErrUnauthorized
			},
			ValidateCookieFn: func(_ context.Context, ck, aid string) (identityport.Session, error) {
				if ck == "asset-reader" && aid == fx.art {
					return sessions["tab-reader"], nil
				}
				return identityport.Session{}, domain.ErrUnauthorized
			},
		},
		Artefacts: &artefactporttest.MockArtefacts{
			GetPublicAccessFn: func(context.Context, string) (string, error) { return fx.public, nil },
			UploadFileFn: func(_ context.Context, aid string, c artefactport.FileCaller, bucket, name string, data []byte) (artefactport.VisitorFile, error) {
				fx.uploads = append(fx.uploads, c)
				fx.names = append(fx.names, name)
				if fx.uploadEr != nil {
					return artefactport.VisitorFile{}, fx.uploadEr
				}
				return artefactport.VisitorFile{ID: uuid.NewString(), Bucket: bucket, Name: name, ContentType: "text/plain; charset=utf-8", Size: int64(len(data)), Mine: true}, nil
			},
			ListFilesFn: func(context.Context, string, artefactport.FileCaller, string, artefactport.FileListOptions) (artefactport.FileList, error) {
				return artefactport.FileList{Items: []artefactport.VisitorFile{}}, nil
			},
			GetFileMetaFn: func(context.Context, string, artefactport.FileCaller, string, string) (artefactport.VisitorFile, error) {
				return fx.served, nil
			},
			DeleteFileFn: func(context.Context, string, artefactport.FileCaller, string, string) error { return nil },
			OpenFileFn: func(_ context.Context, aid string, c artefactport.FileCaller, id string) (artefactport.VisitorFile, error) {
				fx.opened = append(fx.opened, c)
				if id != fx.served.ID {
					return artefactport.VisitorFile{}, domain.ErrFileNotFound
				}
				return fx.served, nil
			},
			StatFileFn: func(_ context.Context, aid string, c artefactport.FileCaller, id string) (artefactport.VisitorFile, error) {
				fx.statted = append(fx.statted, c)
				if id != fx.served.ID {
					return artefactport.VisitorFile{}, domain.ErrFileNotFound
				}
				meta := fx.served
				meta.Size = int64(len(fx.served.Content))
				meta.Content = nil
				return meta, nil
			},
			OpenFileRangeFn: func(_ context.Context, aid string, c artefactport.FileCaller, id string, start, length int64) (artefactport.VisitorFile, error) {
				fx.opened = append(fx.opened, c)
				fx.ranged = append(fx.ranged, struct{ start, length int64 }{start, length})
				if id != fx.served.ID {
					return artefactport.VisitorFile{}, domain.ErrFileNotFound
				}
				part := fx.served
				part.Size = int64(len(fx.served.Content))
				end := min(start+length, int64(len(fx.served.Content)))
				part.Content = fx.served.Content[start:end]
				return part, nil
			},
		},
	})
	rh, err := renderhost.Parse("http", "usercontent.localhost:8080")
	require.NoError(t, err)
	fx.h = renderhttp.NewHandler(svc, renderhttp.NewHub(), renderhttp.Config{AppOrigin: filesApp, RenderHost: rh, VisitorFileMaxBytes: filesMaxSize})
	return fx
}

func (fx *filesFixture) upload(body, token string, headers map[string]string) (int, string) {
	hdr := map[string]string{"Origin": filesApp, renderhttp.FileNameHeader: "notes%20%C3%A9t%C3%A9.txt"}
	if token != "" {
		hdr["Authorization"] = "Bearer " + token
	}
	for k, v := range headers {
		hdr[k] = v
	}
	rec := do(fx.h, http.MethodPost, filesApp+"/_r/"+fx.art+"/_files/photos", body, hdr)
	var e struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &e)
	if e.Error.Code != "" {
		return rec.Code, e.Error.Code
	}
	return rec.Code, e.Code
}

func TestVisitorFileAPIsRejectSandboxArtefactAndForeignOrigins(t *testing.T) {
	fx := newFilesFixture(t)
	fx.public = "read"
	fileURL := filesApp + "/_r/" + fx.art + "/_files/photos/" + fx.served.ID
	listURL := filesApp + "/_r/" + fx.art + "/_files/photos"
	bad := []map[string]string{
		{"Origin": "null"},
		{"Origin": fx.host},
		{"Origin": "http://cdn.usercontent.localhost:8080"},
		{"Origin": "https://evil.example"},
		{"Sec-Fetch-Site": "cross-site"},
		{"Origin": filesApp, "Sec-Fetch-Site": "cross-site"},
	}
	for _, hdr := range bad {
		hdr["Authorization"] = "Bearer tab-contrib"
		for _, c := range []struct{ method, url, body string }{
			{http.MethodPost, listURL, "hello"},
			{http.MethodGet, listURL, ""},
			{http.MethodGet, fileURL, ""},
			{http.MethodDelete, fileURL, ""},
		} {
			rec := do(fx.h, c.method, c.url, c.body, hdr)
			assert.Equal(t, http.StatusForbidden, rec.Code, "%s %s %v", c.method, c.url, hdr)
		}
	}
	assert.Empty(t, fx.uploads, "a refused request never reaches storage")
	for _, c := range []struct{ method, url string }{{http.MethodPost, listURL}, {http.MethodDelete, fileURL}} {
		rec := do(fx.h, c.method, c.url, "x", map[string]string{"Authorization": "Bearer tab-contrib"})
		assert.Equal(t, http.StatusForbidden, rec.Code, "writes need the app Origin: %s", c.method)
	}
	for _, p := range []string{"/_r/" + fx.art + "/_files/photos", "/_r/" + fx.art + "/_files/photos/" + fx.served.ID} {
		rec := do(fx.h, http.MethodGet, fx.host+p, "", map[string]string{"Origin": fx.host, "Authorization": "Bearer tab-contrib"})
		assert.Equal(t, http.StatusNotFound, rec.Code, "file APIs never answer on an artefact host: %s", p)
	}
}

func TestVisitorFileUploadNeedsASignedInContributorSession(t *testing.T) {
	fx := newFilesFixture(t)
	fx.public = "contribute"
	code, errCode := fx.upload("hello", "", nil)
	assert.Equal(t, http.StatusUnauthorized, code, "anonymous visitors never upload, even on a contribute link")
	assert.Equal(t, "SIGN_IN_REQUIRED", errCode)
	code, _ = fx.upload("hello", "forged-token", nil)
	assert.Equal(t, http.StatusUnauthorized, code, "an invalid token falls back to the anonymous public role")
	assert.Empty(t, fx.uploads)

	rec := do(fx.h, http.MethodPost, filesApp+"/_r/"+fx.art+"/_files/photos", "hello", map[string]string{
		"Origin": filesApp, "Authorization": "Bearer tab-contrib", renderhttp.FileNameHeader: "notes%20%C3%A9t%C3%A9.txt",
	})
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.Len(t, fx.uploads, 1)
	assert.Equal(t, artefactport.FileCaller{Role: "contribute", UserID: "u-contrib", DisplayName: "Carol"}, fx.uploads[0])
	assert.Equal(t, "notes été.txt", fx.names[0])
	assert.Equal(t, "same-origin", rec.Header().Get("Cross-Origin-Resource-Policy"))
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Contains(t, rec.Header().Get("X-Robots-Tag"), "noindex")
	assert.Empty(t, rec.Result().Cookies())
}

func TestVisitorFileUploadIsCappedBeforeItIsStored(t *testing.T) {
	fx := newFilesFixture(t)
	code, errCode := fx.upload(strings.Repeat("a", filesMaxSize+1), "tab-contrib", nil)
	assert.Equal(t, http.StatusRequestEntityTooLarge, code)
	assert.Equal(t, "FILE_TOO_LARGE", errCode)
	code, errCode = fx.upload("hello", "tab-contrib", map[string]string{renderhttp.FileNameHeader: "%ZZ"})
	assert.Equal(t, http.StatusBadRequest, code)
	assert.Equal(t, "INVALID_FILE_NAME", errCode)
	code, _ = fx.upload("hello", "tab-contrib", map[string]string{renderhttp.FileNameHeader: strings.Repeat("a", 1025)})
	assert.Equal(t, http.StatusBadRequest, code)
	assert.Empty(t, fx.uploads, "oversized bodies and bad names never reach storage")

	code, _ = fx.upload(strings.Repeat("a", filesMaxSize), "tab-contrib", nil)
	assert.Equal(t, http.StatusCreated, code)
}

func TestVisitorFileUploadErrorsMapToStatuses(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrUnsupportedFileType, http.StatusUnsupportedMediaType, "UNSUPPORTED_FILE_TYPE"},
		{domain.ErrDataQuotaExceeded, http.StatusRequestEntityTooLarge, "QUOTA_EXCEEDED"},
		{domain.ErrUploadsDisabled, http.StatusConflict, "UPLOADS_DISABLED"},
		{domain.ErrFilePolicyDenied, http.StatusForbidden, "FILES_POLICY_DENIED"},
		{domain.ErrInvalidBucket, http.StatusBadRequest, "INVALID_BUCKET"},
		{domain.ErrForbidden, http.StatusForbidden, "FORBIDDEN"},
		{domain.ErrNotFound, http.StatusNotFound, "NOT_FOUND"},
	}
	for _, c := range cases {
		fx := newFilesFixture(t)
		fx.uploadEr = c.err
		code, errCode := fx.upload("hello", "tab-contrib", nil)
		assert.Equal(t, c.status, code, c.code)
		assert.Equal(t, c.code, errCode)
	}
}

func TestVisitorFileUploadsAreRateLimitedPerUser(t *testing.T) {
	fx := newFilesFixture(t)
	for i := range 30 {
		code, _ := fx.upload("hello", "tab-contrib", nil)
		require.Equal(t, http.StatusCreated, code, "upload %d", i)
	}
	rec := do(fx.h, http.MethodPost, filesApp+"/_r/"+fx.art+"/_files/photos", "hello", map[string]string{"Origin": filesApp, "Authorization": "Bearer tab-contrib"})
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.NotEmpty(t, rec.Header().Get("Retry-After"))
	assert.Len(t, fx.uploads, 30)
}

func TestVisitorFileServingIsSandboxedOnTheArtefactHostOnly(t *testing.T) {
	fx := newFilesFixture(t)
	fx.public = "read"
	url := fx.host + "/t/public/_files/" + fx.served.ID
	rec := do(fx.h, http.MethodGet, url, "", map[string]string{"Sec-Fetch-Dest": "image", "Cookie": "capsilo_session=x"})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	h := rec.Header()
	assert.Equal(t, "image/png", h.Get("Content-Type"))
	assert.Equal(t, "nosniff", h.Get("X-Content-Type-Options"))
	assert.Equal(t, "sandbox; default-src 'none'", h.Get("Content-Security-Policy"))
	assert.Equal(t, "same-origin", h.Get("Cross-Origin-Resource-Policy"))
	assert.Equal(t, "private, no-cache", h.Get("Cache-Control"))
	assert.Equal(t, `"`+fileSHA+`"`, h.Get("ETag"))
	assert.Equal(t, "inline; filename*=UTF-8''%C3%A9t%C3%A9%201.png", h.Get("Content-Disposition"))
	assert.Contains(t, h.Get("X-Robots-Tag"), "noindex")
	assert.Empty(t, h.Get("Access-Control-Allow-Origin"))
	assert.Empty(t, rec.Result().Cookies())
	assert.Equal(t, "\x89PNG", rec.Body.String())
	assert.Equal(t, artefactport.FileCaller{Role: "read"}, fx.opened[0], "the open public link serves as an anonymous reader")

	assert.Equal(t, http.StatusNotModified, do(fx.h, http.MethodGet, url, "", map[string]string{"If-None-Match": `"` + fileSHA + `"`}).Code)
	assert.Len(t, fx.opened, 1, "304 Not Modified must not load file bytes")
	assert.Equal(t, http.StatusOK, do(fx.h, http.MethodHead, url, "", nil).Code)
	assert.Len(t, fx.opened, 1, "HEAD must not load file bytes")

	top := do(fx.h, http.MethodGet, url, "", map[string]string{"Sec-Fetch-Dest": "document"})
	assert.Equal(t, http.StatusSeeOther, top.Code, "a file opened as a top-level page goes back to the app viewer")
	assert.Equal(t, filesApp+"/a/"+fx.art, top.Header().Get("Location"))

	fx.served.ContentType, fx.served.Name = "application/pdf", "report.pdf"
	rec = do(fx.h, http.MethodGet, url, "", nil)
	assert.Equal(t, "attachment; filename*=UTF-8''report.pdf", rec.Header().Get("Content-Disposition"), "non media files are always downloads")

	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		assert.NotEqual(t, http.StatusOK, do(fx.h, m, url, "x", nil).Code, m)
	}
	for _, p := range []string{"/t/public/_files/", "/t/public/_files/" + fx.served.ID + "/x", "/t/public/_files/a/b", "/t/public/_files"} {
		assert.Equal(t, http.StatusNotFound, do(fx.h, http.MethodGet, fx.host+p, "", nil).Code, p)
	}
	assert.Equal(t, http.StatusNotFound, do(fx.h, http.MethodGet, fx.host+"/t/public/_files/"+uuid.NewString(), "", nil).Code)
}

func TestVisitorFilesAreNeverServedFromTheAppOrCDNHost(t *testing.T) {
	fx := newFilesFixture(t)
	fx.public = "read"
	for _, u := range []string{
		filesApp + "/_r/" + fx.art + "/t/public/_files/" + fx.served.ID,
		"http://cdn.usercontent.localhost:8080/t/public/_files/" + fx.served.ID,
		"http://cdn.usercontent.localhost:8080/_r/" + fx.art + "/_files/photos/" + fx.served.ID,
	} {
		rec := do(fx.h, http.MethodGet, u, "", map[string]string{"Origin": filesApp})
		assert.NotEqual(t, http.StatusOK, rec.Code, u)
		assert.NotContains(t, rec.Body.String(), "PNG", u)
		assert.Empty(t, rec.Result().Cookies(), u)
	}
	assert.Empty(t, fx.opened, "no host but the artefact host ever opens file bytes")

	meta := do(fx.h, http.MethodGet, filesApp+"/_r/"+fx.art+"/_files/photos/"+fx.served.ID, "", map[string]string{"Origin": filesApp})
	require.Equal(t, http.StatusOK, meta.Code)
	assert.Contains(t, meta.Header().Get("Content-Type"), "application/json", "the app host only ever answers metadata")
	assert.NotContains(t, meta.Body.String(), "PNG")
}

func TestVisitorFileServingUsesTheAssetTokenSession(t *testing.T) {
	fx := newFilesFixture(t)
	rec := do(fx.h, http.MethodGet, fx.host+"/t/asset-reader/_files/"+fx.served.ID, "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, artefactport.FileCaller{Role: "read", UserID: "u-reader"}, fx.opened[0], "read_own rules are applied for the session's user")

	rec = do(fx.h, http.MethodGet, fx.host+"/t/public/_files/"+fx.served.ID, "", nil)
	assert.Equal(t, http.StatusUnauthorized, rec.Code, "a private artefact never serves files without a session")
	assert.Len(t, fx.opened, 1)
}

func TestVisitorFileServingHonoursSingleByteRanges(t *testing.T) {
	fx := newFilesFixture(t)
	fx.public = "read"
	fx.served.Content = []byte("0123456789")
	url := fx.host + "/t/public/_files/" + fx.served.ID
	get := func(headers map[string]string) (int, http.Header, string) {
		rec := do(fx.h, http.MethodGet, url, "", headers)
		return rec.Code, rec.Header(), rec.Body.String()
	}

	code, h, body := get(nil)
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, "bytes", h.Get("Accept-Ranges"))
	assert.Equal(t, "10", h.Get("Content-Length"))
	assert.Equal(t, "0123456789", body)

	cases := []struct {
		rng, want, contentRange string
	}{
		{"bytes=2-5", "2345", "bytes 2-5/10"},
		{"bytes=7-", "789", "bytes 7-9/10"},
		{"bytes=-3", "789", "bytes 7-9/10"},
		{"bytes=8-100", "89", "bytes 8-9/10"},
		{"bytes=-100", "0123456789", "bytes 0-9/10"},
	}
	for _, c := range cases {
		code, h, body := get(map[string]string{"Range": c.rng})
		require.Equal(t, http.StatusPartialContent, code, c.rng)
		assert.Equal(t, c.want, body, c.rng)
		assert.Equal(t, c.contentRange, h.Get("Content-Range"), c.rng)
		assert.Equal(t, strconv.Itoa(len(c.want)), h.Get("Content-Length"), c.rng)
		assert.Equal(t, "sandbox; default-src 'none'", h.Get("Content-Security-Policy"), "partial responses keep the sandbox: %s", c.rng)
		assert.Equal(t, "nosniff", h.Get("X-Content-Type-Options"), c.rng)
		assert.Equal(t, "same-origin", h.Get("Cross-Origin-Resource-Policy"), c.rng)
		assert.Equal(t, "image/png", h.Get("Content-Type"), c.rng)
		assert.NotEmpty(t, h.Get("Content-Disposition"), c.rng)
	}

	openedBefore := len(fx.opened)
	for _, rng := range []string{"bytes=10-", "bytes=50-60", "bytes=-0"} {
		code, h, body := get(map[string]string{"Range": rng})
		assert.Equal(t, http.StatusRequestedRangeNotSatisfiable, code, rng)
		assert.Equal(t, "bytes */10", h.Get("Content-Range"), rng)
		assert.NotContains(t, body, "0123", rng)
		assert.Equal(t, "sandbox; default-src 'none'", h.Get("Content-Security-Policy"), rng)
		assert.Equal(t, "nosniff", h.Get("X-Content-Type-Options"), rng)
	}
	assert.Equal(t, openedBefore, len(fx.opened), "416 Range Not Satisfiable must not load file bytes")
	assert.Len(t, fx.ranged, len(cases), "single byte ranges must use OpenVisitorFileRange")

	for _, rng := range []string{"bytes=0-1,4-5", "bytes=5-2", "items=0-1", "bytes=a-b", "bytes=-"} {
		code, h, body := get(map[string]string{"Range": rng})
		assert.Equal(t, http.StatusOK, code, "%s: multi-range and malformed ranges serve the whole body", rng)
		assert.Equal(t, "0123456789", body, rng)
		assert.Empty(t, h.Get("Content-Range"), rng)
	}

	code, _, body = get(map[string]string{"Range": "bytes=0-1", "If-Range": `"stale"`})
	assert.Equal(t, http.StatusOK, code, "a stale If-Range serves the whole body")
	assert.Equal(t, "0123456789", body)
	code, _, body = get(map[string]string{"Range": "bytes=0-1", "If-Range": `"` + fileSHA + `"`})
	assert.Equal(t, http.StatusPartialContent, code)
	assert.Equal(t, "01", body)

	openedBeforeHead := len(fx.opened)
	head := do(fx.h, http.MethodHead, url, "", map[string]string{"Range": "bytes=0-3"})
	assert.Equal(t, http.StatusPartialContent, head.Code)
	assert.Equal(t, "bytes 0-3/10", head.Header().Get("Content-Range"))
	assert.Equal(t, openedBeforeHead, len(fx.opened), "HEAD range request must not load file bytes")

	fx.public = "none"
	assert.Equal(t, http.StatusUnauthorized, do(fx.h, http.MethodGet, url, "", map[string]string{"Range": "bytes=0-1"}).Code, "ranges never bypass the access check")
	top := do(fx.h, http.MethodGet, url, "", map[string]string{"Range": "bytes=0-1", "Sec-Fetch-Dest": "document"})
	assert.Equal(t, http.StatusSeeOther, top.Code)
}

func TestContentDispositionEscapesRFC8187Delimiters(t *testing.T) {
	fx := newFilesFixture(t)
	fx.public = "read"
	fx.served.ID = "vf-2"
	fx.served.Name = "report;filename=evil.html"
	fx.served.ContentType = "application/pdf"
	fx.served.Content = []byte("%PDF")
	rec := do(fx.h, http.MethodGet, fx.host+"/t/public/_files/vf-2", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	cd := rec.Header().Get("Content-Disposition")
	assert.Equal(t, "attachment; filename*=UTF-8''report%3Bfilename%3Devil.html", cd)
}
