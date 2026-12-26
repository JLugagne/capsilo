package zipbundle_test

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/pkg/zipbundle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var limits = zipbundle.Limits{MaxEntries: 10, MaxFileBytes: 1 << 10, MaxTotalBytes: 4 << 10}

type entry struct {
	name    string
	content string
	dir     bool
	symlink bool
}

func archive(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		switch {
		case e.dir:
			h.Name = strings.TrimSuffix(e.name, "/") + "/"
		case e.symlink:
			h.SetMode(0o777 | 1<<27)
		}
		w, err := zw.CreateHeader(h)
		require.NoError(t, err)
		if !e.dir {
			_, err = w.Write([]byte(e.content))
			require.NoError(t, err)
		}
	}
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

func paths(files []zipbundle.File) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.Path
	}
	return out
}

func TestWriteThenExpandRoundTrips(t *testing.T) {
	var buf bytes.Buffer
	in := []zipbundle.File{{Path: "index.html", Content: []byte("<h1>hi</h1>")}, {Path: "css/app.css", Content: []byte("a{}")}}
	require.NoError(t, zipbundle.Write(&buf, in, time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)))

	out, err := zipbundle.Expand(buf.Bytes(), limits)
	require.NoError(t, err)
	assert.Equal(t, in, out)
}

func TestExpandStripsASingleTopLevelFolderAndJunk(t *testing.T) {
	data := archive(t,
		entry{name: "site/", dir: true},
		entry{name: "site/index.html", content: "x"},
		entry{name: "site/js/app.js", content: "y"},
		entry{name: "__MACOSX/site/._index.html", content: "junk"},
		entry{name: "site/.DS_Store", content: "junk"},
	)
	out, err := zipbundle.Expand(data, limits)
	require.NoError(t, err)
	assert.Equal(t, []string{"index.html", "js/app.js"}, paths(out))
}

func TestExpandKeepsMixedTopLevels(t *testing.T) {
	out, err := zipbundle.Expand(archive(t, entry{name: "index.html", content: "x"}, entry{name: "css/a.css", content: "y"}), limits)
	require.NoError(t, err)
	assert.Equal(t, []string{"index.html", "css/a.css"}, paths(out))
}

func TestExpandRejectsDangerousArchives(t *testing.T) {
	cases := map[string]struct {
		data []byte
		err  error
	}{
		"zip slip":        {archive(t, entry{name: "../evil.html", content: "x"}), zipbundle.ErrInvalidPath},
		"absolute path":   {archive(t, entry{name: "/etc/passwd", content: "x"}), zipbundle.ErrInvalidPath},
		"backslash slip":  {archive(t, entry{name: "..\\evil.html", content: "x"}), zipbundle.ErrInvalidPath},
		"symlink":         {archive(t, entry{name: "link", content: "/etc/passwd", symlink: true}), zipbundle.ErrInvalidPath},
		"duplicate":       {archive(t, entry{name: "a.html", content: "x"}, entry{name: "a.html", content: "y"}), zipbundle.ErrInvalidPath},
		"file too large":  {archive(t, entry{name: "big.txt", content: strings.Repeat("a", 2<<10)}), zipbundle.ErrFileTooLarge},
		"total too large": {archive(t, entry{name: "a", content: strings.Repeat("a", 1000)}, entry{name: "b", content: strings.Repeat("a", 1000)}, entry{name: "c", content: strings.Repeat("a", 1000)}, entry{name: "d", content: strings.Repeat("a", 1000)}, entry{name: "e", content: strings.Repeat("a", 1000)}), zipbundle.ErrTotalTooLarge},
		"not a zip":       {[]byte("hello"), zipbundle.ErrInvalidArchive},
		"empty":           {archive(t, entry{name: "dir/", dir: true}), zipbundle.ErrInvalidArchive},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := zipbundle.Expand(tc.data, limits)
			assert.ErrorIs(t, err, tc.err)
		})
	}
}

func TestExpandBoundsTheEntryCount(t *testing.T) {
	var entries []entry
	for i := range 11 {
		entries = append(entries, entry{name: strings.Repeat("f", i+1), content: "x"})
	}
	_, err := zipbundle.Expand(archive(t, entries...), limits)
	assert.ErrorIs(t, err, zipbundle.ErrTooManyEntries)
}

func TestExpandDoesNotTrustDeclaredSizes(t *testing.T) {
	data := archive(t, entry{name: "bomb.txt", content: strings.Repeat("0", 64<<10)})
	_, err := zipbundle.Expand(data, zipbundle.Limits{MaxEntries: 10, MaxFileBytes: 1 << 20, MaxTotalBytes: 1 << 10})
	assert.ErrorIs(t, err, zipbundle.ErrTotalTooLarge)
}
