package http

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	"github.com/JLugagne/capsilo/internal/pkg/ratelimit"
	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport"
	"github.com/gorilla/mux"
)

const (
	defaultVisitorFileMaxBytes = 10 << 20
	maxFileNameHeaderBytes     = 1024
	uploadsPerUserPerMinute    = 30
	uploadsPerArtefactPerMin   = 120

	// FileNameHeader carries the percent-encoded original name of an uploaded visitor file.
	FileNameHeader = "X-OA-File-Name"

	// VisitorFileCSP is sent with every served visitor file: the bytes are only ever data
	// for the artefact's own <img>/<audio>/<video>/fetch, never a document. Media elements
	// ignore the CSP of the media response, so nothing more is needed for playback.
	VisitorFileCSP = "sandbox; default-src 'none'"
)

type uploadLimiter struct {
	perUser     *ratelimit.Limiter
	perArtefact *ratelimit.Limiter
}

func newUploadLimiter() uploadLimiter {
	return uploadLimiter{perUser: ratelimit.New(uploadsPerUserPerMinute, time.Minute), perArtefact: ratelimit.New(uploadsPerArtefactPerMin, time.Minute)}
}

func (h *Handler) visitorFileMaxBytes() int64 {
	if h.cfg.VisitorFileMaxBytes > 0 {
		return h.cfg.VisitorFileMaxBytes
	}
	return defaultVisitorFileMaxBytes
}

func (h *Handler) limitUpload(w http.ResponseWriter, r *http.Request, artID, userID string) bool {
	ok, retry := h.uploads.perUser.Allow(userID)
	if ok {
		ok, retry = h.uploads.perArtefact.Allow(artID)
	}
	if ok {
		return true
	}
	secs := max(int(retry.Round(time.Second)/time.Second), 1)
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	httpjson.Error(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "too many uploads, retry later")
	return false
}

func uploadFileName(r *http.Request) (string, error) {
	raw := r.Header.Get(FileNameHeader)
	if len(raw) > maxFileNameHeaderBytes {
		return "", domain.ErrInvalidFileName
	}
	name, err := url.PathUnescape(raw)
	if err != nil || !utf8.ValidString(name) {
		return "", domain.ErrInvalidFileName
	}
	return name, nil
}

func (h *Handler) filesUpload(w http.ResponseWriter, r *http.Request) {
	setDBIsolationHeaders(w)
	artID, tok, err := h.extractTabAuth(r, true)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	if tok == "" {
		writeRenderError(w, r, domain.ErrSignInRequired)
		return
	}
	sess, err := h.svc.ValidateTabToken(r.Context(), tok, artID)
	if err != nil || sess.UserID == "" {
		writeRenderError(w, r, domain.ErrSignInRequired)
		return
	}
	if !h.limitUpload(w, r, artID, sess.UserID) {
		return
	}
	name, err := uploadFileName(r)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	limit := h.visitorFileMaxBytes()
	if r.ContentLength > limit {
		writeRenderError(w, r, domain.ErrFileTooLarge)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit+1))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeRenderError(w, r, domain.ErrFileTooLarge)
			return
		}
		httpjson.Error(w, r, http.StatusBadRequest, "INVALID_BODY", "could not read the uploaded file")
		return
	}
	if int64(len(data)) > limit {
		writeRenderError(w, r, domain.ErrFileTooLarge)
		return
	}
	f, err := h.svc.UploadVisitorFile(r.Context(), tabAuth(r, tok), artID, mux.Vars(r)["bucket"], name, data)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusCreated, f)
}

func (h *Handler) filesList(w http.ResponseWriter, r *http.Request) {
	setDBIsolationHeaders(w)
	artID, tok, err := h.extractTabAuth(r, false)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	if !h.limitAnonymousRead(w, r, artID, tok) {
		return
	}
	q := r.URL.Query()
	opts := artefactport.FileListOptions{Mine: q.Get("mine") == "true" || q.Get("mine") == "1"}
	opts.Limit, _ = strconv.Atoi(q.Get("limit"))
	opts.Offset, _ = strconv.Atoi(q.Get("offset"))
	list, err := h.svc.ListVisitorFiles(r.Context(), tabAuth(r, tok), artID, mux.Vars(r)["bucket"], opts)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, list)
}

func (h *Handler) filesGet(w http.ResponseWriter, r *http.Request) {
	setDBIsolationHeaders(w)
	artID, tok, err := h.extractTabAuth(r, false)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	if !h.limitAnonymousRead(w, r, artID, tok) {
		return
	}
	vars := mux.Vars(r)
	f, err := h.svc.GetVisitorFile(r.Context(), tabAuth(r, tok), artID, vars["bucket"], vars["fileId"])
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, f)
}

func (h *Handler) filesDelete(w http.ResponseWriter, r *http.Request) {
	setDBIsolationHeaders(w)
	artID, tok, err := h.extractTabAuth(r, true)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	vars := mux.Vars(r)
	if err := h.svc.DeleteVisitorFile(r.Context(), tabAuth(r, tok), artID, vars["bucket"], vars["fileId"]); err != nil {
		writeRenderError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func contentDisposition(f artefactport.VisitorFile) string {
	kind := "attachment"
	base, _, _ := strings.Cut(f.ContentType, ";")
	if strings.HasPrefix(base, "image/") || strings.HasPrefix(base, "audio/") || strings.HasPrefix(base, "video/") {
		kind = "inline"
	}
	return kind + "; filename*=UTF-8''" + encodeRFC8187(f.Name)
}

// encodeRFC8187 percent-encodes s per RFC 8187 attr-char so delimiters such as ';'
// and '=' can never inject extra Content-Disposition parameters.
func encodeRFC8187(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '!' || c == '#' || c == '$' || c == '&' || c == '+' || c == '-' || c == '.' ||
			c == '^' || c == '_' || c == '`' || c == '|' || c == '~' {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&0x0f])
	}
	return b.String()
}

func (h *Handler) serveVisitorFile(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	artID, ok := h.artefactID(r)
	if !ok {
		httpjson.Error(w, r, http.StatusNotFound, "NOT_FOUND", "not found")
		return
	}
	token := mux.Vars(r)["token"]
	if !safeAssetTokenRe.MatchString(token) {
		httpjson.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "invalid render token")
		return
	}
	if strings.EqualFold(r.Header.Get("Sec-Fetch-Dest"), "document") {
		// #nosec G710 -- fixed destination: configured app origin + canonical UUID validated from the Host.
		http.Redirect(w, r, h.appOrigin()+"/a/"+artID, http.StatusSeeOther)
		return
	}
	rawAssetToken := token
	if token == "public" {
		rawAssetToken = ""
		if !h.limit(h.anonReadLimiter, w, r, artID, "too many anonymous reads, retry later") {
			return
		}
	}
	fileID := mux.Vars(r)["fileId"]
	meta, err := h.svc.StatVisitorFile(r.Context(), rawAssetToken, artID, fileID)
	if err != nil {
		if errors.Is(err, domain.ErrUnauthorized) {
			httpjson.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "open this artefact from the dashboard to establish a sandboxed session")
			return
		}
		writeRenderError(w, r, err)
		return
	}
	etag := `"` + meta.SHA256 + `"`
	hdr := w.Header()
	hdr.Set("Content-Type", meta.ContentType)
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Content-Security-Policy", VisitorFileCSP)
	hdr.Set("Cross-Origin-Resource-Policy", "same-origin")
	hdr.Set("Referrer-Policy", "no-referrer")
	hdr.Set("Cache-Control", "private, no-cache")
	hdr.Set("Content-Disposition", contentDisposition(meta))
	hdr.Set("ETag", etag)
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	hdr.Set("Accept-Ranges", "bytes")
	size := meta.Size
	rawRange := r.Header.Get("Range")
	if ifRange := r.Header.Get("If-Range"); ifRange != "" && ifRange != etag {
		rawRange = ""
	}
	start, end, kind := parseByteRange(rawRange, size)
	switch kind {
	case rangeUnsatisfiable:
		hdr.Set("Content-Range", "bytes */"+strconv.FormatInt(size, 10))
		http.Error(w, "requested range not satisfiable", http.StatusRequestedRangeNotSatisfiable)
		return
	case rangeSingle:
		length := end - start + 1
		hdr.Set("Content-Range", "bytes "+strconv.FormatInt(start, 10)+"-"+strconv.FormatInt(end, 10)+"/"+strconv.FormatInt(size, 10))
		hdr.Set("Content-Length", strconv.FormatInt(length, 10))
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusPartialContent)
			return
		}
		f, err := h.svc.OpenVisitorFileRange(r.Context(), rawAssetToken, artID, fileID, start, length)
		if err != nil {
			if errors.Is(err, domain.ErrUnauthorized) {
				httpjson.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "open this artefact from the dashboard to establish a sandboxed session")
				return
			}
			writeRenderError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(f.Content) // #nosec G705 -- sniffed allowlisted bytes served with nosniff, CSP sandbox and attachment for non-media
		return
	}
	hdr.Set("Content-Length", strconv.FormatInt(size, 10))
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	f, err := h.svc.ServeVisitorFile(r.Context(), rawAssetToken, artID, fileID)
	if err != nil {
		if errors.Is(err, domain.ErrUnauthorized) {
			httpjson.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "open this artefact from the dashboard to establish a sandboxed session")
			return
		}
		writeRenderError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(f.Content) // #nosec G705 -- sniffed allowlisted bytes served with nosniff, CSP sandbox and attachment for non-media
}

type rangeKind int

const (
	rangeNone rangeKind = iota
	rangeSingle
	rangeUnsatisfiable
)

func parseByteRange(header string, size int64) (start, end int64, kind rangeKind) {
	spec, ok := strings.CutPrefix(strings.TrimSpace(header), "bytes=")
	if !ok || strings.Contains(spec, ",") {
		return 0, 0, rangeNone
	}
	first, last, ok := strings.Cut(strings.TrimSpace(spec), "-")
	if !ok {
		return 0, 0, rangeNone
	}
	first, last = strings.TrimSpace(first), strings.TrimSpace(last)
	if first == "" {
		n, err := strconv.ParseInt(last, 10, 64)
		if err != nil || n < 0 {
			return 0, 0, rangeNone
		}
		if n == 0 || size == 0 {
			return 0, 0, rangeUnsatisfiable
		}
		return max(size-n, 0), size - 1, rangeSingle
	}
	start, err := strconv.ParseInt(first, 10, 64)
	if err != nil || start < 0 {
		return 0, 0, rangeNone
	}
	end = size - 1
	if last != "" {
		e, err := strconv.ParseInt(last, 10, 64)
		if err != nil || e < start {
			return 0, 0, rangeNone
		}
		end = min(e, size-1)
	}
	if start >= size {
		return 0, 0, rangeUnsatisfiable
	}
	return start, end, rangeSingle
}

func reservedFilesPath(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	httpjson.Error(w, r, http.StatusNotFound, "NOT_FOUND", "not found")
}
