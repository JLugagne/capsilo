package http

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"path"
	"time"

	"github.com/JLugagne/capsilo/internal/pkg/cdnlibs"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
)

var cdnContentTypes = map[string]string{
	".js":    "text/javascript; charset=utf-8",
	".mjs":   "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".json":  "application/json",
	".wasm":  "application/wasm",
	".png":   "image/png",
	".woff":  "font/woff",
	".woff2": "font/woff2",
	".ttf":   "font/ttf",
	".otf":   "font/otf",
	".pfb":   "application/octet-stream",
	".bcmap": "application/octet-stream",
	".zip":   "application/zip",
	".whl":   "application/zip",
	".tar":   "application/x-tar",
	".txt":   "text/plain; charset=utf-8",
}

type cdnServer struct {
	embedded fs.FS
	extra    fs.FS
}

func newCDNServer(extra fs.FS) *cdnServer {
	return &cdnServer{embedded: cdnlibs.FS(), extra: extra}
}

func (c *cdnServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	hdr := w.Header()
	hdr.Set("Access-Control-Allow-Origin", "*")
	hdr.Set("Cross-Origin-Resource-Policy", "cross-origin")
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Referrer-Policy", "no-referrer")
	hdr.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; sandbox")
	hdr.Set("X-Frame-Options", "DENY")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		hdr.Set("Allow", "GET, HEAD")
		hdr.Set("Cache-Control", "no-store")
		httpjson.Error(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "the library host only serves GET and HEAD")
		return
	}
	rel, ok := cdnlibs.LibPath(r.URL.Path)
	ct := cdnContentTypes[path.Ext(rel)]
	if !ok || ct == "" {
		c.notFound(w, r)
		return
	}
	f, ok := c.open(rel)
	if !ok {
		c.notFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()
	rs, isSeeker := f.(io.ReadSeeker)
	if !isSeeker {
		c.notFound(w, r)
		return
	}
	hdr.Set("Content-Type", ct)
	hdr.Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, path.Base(rel), time.Time{}, rs)
}

func (c *cdnServer) notFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache")
	httpjson.Error(w, r, http.StatusNotFound, "NOT_FOUND", "library not available on this instance")
}

func (c *cdnServer) open(rel string) (fs.File, bool) {
	for _, fsys := range []fs.FS{c.embedded, c.extra} {
		if fsys == nil {
			continue
		}
		f, err := fsys.Open(rel)
		if err != nil {
			continue
		}
		st, err := f.Stat()
		if err != nil || !st.Mode().IsRegular() {
			_ = f.Close()
			continue
		}
		return f, true
	}
	return nil, false
}

func buildImportMap(cdnOrigin string) ([]byte, error) {
	imports, err := cdnlibs.Imports(cdnOrigin)
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"imports": imports})
}
