package uploads

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/pkg/zipbundle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func zipOf(t *testing.T, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	var in []zipbundle.File
	for p, c := range files {
		in = append(in, zipbundle.File{Path: p, Content: []byte(c)})
	}
	require.NoError(t, zipbundle.Write(&buf, in, time.Now()))
	return buf.String()
}

func TestUploadExpandsASingleZipField(t *testing.T) {
	s := &stubUploads{}
	rec := do(t, newRouter(t, s), goodToken, nil, part{
		name: ZipField, filename: "site.zip", ctype: "application/zip",
		body: zipOf(t, map[string]string{"site/index.html": "<h1>z</h1>", "site/app.js": "1"}),
	})
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.Len(t, s.published, 2)
	got := map[string]string{}
	for _, f := range s.published {
		got[f.Path] = string(f.Content)
		assert.Empty(t, f.MIMEType, "the extension decides the type")
	}
	assert.Equal(t, map[string]string{"index.html": "<h1>z</h1>", "app.js": "1"}, got)
}

func TestUploadZipRejections(t *testing.T) {
	cases := map[string]struct {
		parts  []part
		status int
		code   string
	}{
		"zip mixed with files": {[]part{indexPart, {name: ZipField, filename: "a.zip", body: zipOf(t, map[string]string{"a.html": "x"})}}, http.StatusBadRequest, "ZIP_MUST_BE_ALONE"},
		"files then zip":       {[]part{{name: ZipField, filename: "a.zip", body: zipOf(t, map[string]string{"a.html": "x"})}, indexPart}, http.StatusBadRequest, "ZIP_MUST_BE_ALONE"},
		"not a zip":            {[]part{{name: ZipField, filename: "a.zip", body: "hello"}}, http.StatusBadRequest, "INVALID_ARCHIVE"},
		"zip slip":             {[]part{{name: ZipField, filename: "a.zip", body: zipOf(t, map[string]string{"../x.html": "x"})}}, http.StatusBadRequest, "INVALID_FILE_PATH"},
		"file too large":       {[]part{{name: ZipField, filename: "a.zip", body: zipOf(t, map[string]string{"big.txt": strings.Repeat("a", 65)})}}, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE"},
		"archive too large":    {[]part{{name: ZipField, filename: "a.zip", body: zipOf(t, map[string]string{"a": strings.Repeat("a", 60), "b": strings.Repeat("b", 60), "c": strings.Repeat("c", 60), "d": strings.Repeat("d", 60), "e": strings.Repeat("e", 60)})}}, http.StatusRequestEntityTooLarge, "VERSION_TOO_LARGE"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			s := &stubUploads{}
			rec := do(t, newRouter(t, s), goodToken, nil, tc.parts...)
			assert.Equal(t, tc.status, rec.Code, rec.Body.String())
			assert.Contains(t, rec.Body.String(), tc.code)
			assert.Nil(t, s.published, "nothing is published on a rejected archive")
		})
	}
}
