package http

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
)

const minGzipBytes = 1024

var compressibleMIMEs = map[string]bool{
	"application/javascript":    true,
	"application/json":          true,
	"application/manifest+json": true,
	"application/xml":           true,
	"application/wasm":          true,
	"image/svg+xml":             true,
}

func weakETag(fileSHA256 string, body []byte, rewritten bool) string {
	if rewritten || fileSHA256 == "" {
		sum := sha256.Sum256(body)
		return `W/"` + hex.EncodeToString(sum[:16]) + `"`
	}
	return `W/"` + fileSHA256 + `"`
}

func etagMatches(ifNoneMatch, etag string) bool {
	if ifNoneMatch == "" {
		return false
	}
	want := strings.TrimPrefix(etag, "W/")
	for _, candidate := range strings.Split(ifNoneMatch, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" || strings.TrimPrefix(candidate, "W/") == want {
			return true
		}
	}
	return false
}

func isCompressible(mimeType string) bool {
	base, _, _ := strings.Cut(mimeType, ";")
	base = strings.ToLower(strings.TrimSpace(base))
	return strings.HasPrefix(base, "text/") || compressibleMIMEs[base]
}

func acceptsGzip(acceptEncoding string) bool {
	for _, part := range strings.Split(acceptEncoding, ",") {
		coding, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			continue
		}
		q := strings.TrimSpace(params)
		if v, ok := strings.CutPrefix(q, "q="); ok {
			if f, err := strconv.ParseFloat(v, 64); err == nil && f == 0 {
				return false
			}
		}
		return true
	}
	return false
}

func writeMaybeGzipped(w http.ResponseWriter, r *http.Request, mimeType string, body []byte) {
	compressible := isCompressible(mimeType) && len(body) >= minGzipBytes
	if compressible {
		w.Header().Add("Vary", "Accept-Encoding")
	}
	if !compressible || !acceptsGzip(r.Header.Get("Accept-Encoding")) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body) // #nosec G705 -- intentional sandboxed artefact rendering on its dedicated origin
		return
	}
	w.Header().Set("Content-Encoding", "gzip")
	w.WriteHeader(http.StatusOK)
	zw := gzip.NewWriter(w)
	_, _ = zw.Write(body)
	_ = zw.Close()
}
