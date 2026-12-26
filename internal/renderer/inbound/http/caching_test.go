package http_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/JLugagne/capsilo/internal/renderer/app"
	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport/artefactporttest"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport/identityporttest"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type cachingFixture struct {
	h       http.Handler
	host    string
	public  atomic.Value
	version atomic.Int64
	files   map[string]artefactport.File
}

func newCachingFixture(t *testing.T) *cachingFixture {
	t.Helper()
	artID := uuid.NewString()
	fx := &cachingFixture{
		host: "http://" + artID + ".usercontent.localhost:8080",
		files: map[string]artefactport.File{
			"index.html": {Path: "index.html", MIMEType: "text/html", Content: []byte("<html><head></head><body>cache</body></html>"), SHA256: "aaaa"},
			"style.css":  {Path: "style.css", MIMEType: "text/css", Content: []byte(strings.Repeat("body{color:red}\n", 200)), SHA256: "bbbb"},
			"logo.png":   {Path: "logo.png", MIMEType: "image/png", Content: bytes.Repeat([]byte{0x89, 'P', 'N', 'G'}, 600), SHA256: "cccc"},
		},
	}
	fx.public.Store("read")
	fx.version.Store(1)
	svc := app.New(app.Deps{
		Identity: &identityporttest.MockIdentity{
			ValidateCookieFn: func(context.Context, string, string) (identityport.Session, error) {
				return identityport.Session{}, domain.ErrUnauthorized
			},
		},
		Artefacts: &artefactporttest.MockArtefacts{
			GetPagesFn: func(context.Context, string, int) ([]artefactport.Page, error) { return nil, nil },
			GetPublicAccessFn: func(context.Context, string) (string, error) {
				return fx.public.Load().(string), nil
			},
			GetFileFn: func(_ context.Context, _, p string, _ int) (artefactport.File, error) {
				if p == "" {
					p = "index.html"
				}
				f, ok := fx.files[p]
				if !ok {
					return artefactport.File{}, domain.ErrNotFound
				}
				f.VersionNum = int(fx.version.Load())
				return f, nil
			},
		},
	})
	fx.h = newHandler(t, svc)
	return fx
}

type fetched struct {
	StatusCode int
	Header     http.Header
	Body       *bytes.Reader
}

func (fx *cachingFixture) get(path string, headers map[string]string) fetched {
	all := map[string]string{"Sec-Fetch-Dest": "iframe"}
	for k, v := range headers {
		all[k] = v
	}
	rec := do(fx.h, http.MethodGet, fx.host+"/t/public/"+path, "", all)
	return fetched{StatusCode: rec.Code, Header: rec.Header(), Body: bytes.NewReader(rec.Body.Bytes())}
}

func TestServeFileSendsETagAndRevalidationCacheControl(t *testing.T) {
	fx := newCachingFixture(t)

	res := fx.get("style.css", nil)
	require.Equal(t, http.StatusOK, res.StatusCode)
	etag := res.Header.Get("ETag")
	assert.Equal(t, `W/"bbbb"`, etag)
	assert.Equal(t, "private, no-cache", res.Header.Get("Cache-Control"))

	notModified := fx.get("style.css", map[string]string{"If-None-Match": etag})
	require.Equal(t, http.StatusNotModified, notModified.StatusCode)
	body, _ := io.ReadAll(notModified.Body)
	assert.Empty(t, body)
	assert.Equal(t, etag, notModified.Header.Get("ETag"))
	assert.NotEmpty(t, notModified.Header.Get("Content-Security-Policy"), "304 must refresh the sandbox CSP")
	assert.Equal(t, "private, no-cache", notModified.Header.Get("Cache-Control"))

	assert.Equal(t, http.StatusOK, fx.get("style.css", map[string]string{"If-None-Match": `W/"other"`}).StatusCode)
}

func TestServeFileHTMLETagChangesWithInjectedRuntimeInputs(t *testing.T) {
	fx := newCachingFixture(t)

	v1 := fx.get("", nil).Header.Get("ETag")
	require.NotEmpty(t, v1)
	assert.NotEqual(t, `W/"aaaa"`, v1, "HTML is rewritten on the fly: its ETag must cover the injected runtime")

	fx.version.Store(2)
	v2 := fx.get("", nil).Header.Get("ETag")
	assert.NotEqual(t, v1, v2)
	assert.Equal(t, http.StatusOK, fx.get("", map[string]string{"If-None-Match": v1}).StatusCode)
}

func TestServeFileNeverAnswersNotModifiedOnceAccessIsRevoked(t *testing.T) {
	fx := newCachingFixture(t)
	etag := fx.get("style.css", nil).Header.Get("ETag")

	fx.public.Store("none")

	assert.Equal(t, http.StatusUnauthorized, fx.get("style.css", map[string]string{"If-None-Match": etag}).StatusCode)
}

func TestServeFileGzipsTextualContentOnly(t *testing.T) {
	fx := newCachingFixture(t)

	css := fx.get("style.css", map[string]string{"Accept-Encoding": "br, gzip"})
	require.Equal(t, http.StatusOK, css.StatusCode)
	assert.Equal(t, "gzip", css.Header.Get("Content-Encoding"))
	assert.Contains(t, css.Header.Get("Vary"), "Accept-Encoding")
	zr, err := gzip.NewReader(css.Body)
	require.NoError(t, err)
	plain, err := io.ReadAll(zr)
	require.NoError(t, err)
	assert.Equal(t, fx.files["style.css"].Content, plain)

	png := fx.get("logo.png", map[string]string{"Accept-Encoding": "gzip"})
	require.Equal(t, http.StatusOK, png.StatusCode)
	assert.Empty(t, png.Header.Get("Content-Encoding"))

	identity := fx.get("style.css", nil)
	assert.Empty(t, identity.Header.Get("Content-Encoding"))
	raw, _ := io.ReadAll(identity.Body)
	assert.Equal(t, fx.files["style.css"].Content, raw)
}
