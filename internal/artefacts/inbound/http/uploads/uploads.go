// Package uploads serves POST /api/v1/uploads/{token}: single-use presigned multipart
// uploads for non-browser clients (curl) that cannot or should not hold a PAT.
//
// The URL token IS the credential, so this route is mounted OUTSIDE RequireUser and
// enforces its own guards: browsers are refused outright (any Origin header, including
// "null" and every artefact origin, or a cross-site Sec-Fetch-Site), cookies are ignored
// and never set, responses carry CORP same-origin and no-store, and invalid, expired or
// used tokens all yield the same 404.
package uploads

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/converters"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/shared"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	"github.com/JLugagne/capsilo/internal/pkg/renderhost"
	"github.com/JLugagne/capsilo/internal/pkg/zipbundle"
	v1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	"github.com/gorilla/mux"
)

// PathPrefix is the route prefix; request logging redacts everything after it.
const PathPrefix = "/api/v1/uploads/"

// maxParts bounds the number of multipart parts (files) per upload.
const maxParts = 500

// multipartOverhead is the slack allowed above the version size limit for multipart framing.
const multipartOverhead = 1 << 20

// ZipField is the reserved form field carrying a zip archive (curl -F "zip=@site.zip").
// It must be the only part; the archive is expanded server-side within the same limits
// as plain files.
const ZipField = "zip"

// Config carries the limits and origins the handler enforces.
type Config struct {
	AppOrigin           string
	RenderHost          renderhost.Host
	MaxFileSizeBytes    int64
	MaxVersionSizeBytes int64
}

type svc struct {
	app artefactuc.UploadCommands
	cfg Config
}

// SetupRouter mounts the upload route on the /api/v1 router WITHOUT RequireUser.
func SetupRouter(api *mux.Router, app artefactuc.UploadCommands, cfg Config) {
	if cfg.MaxFileSizeBytes <= 0 {
		cfg.MaxFileSizeBytes = 5 << 20
	}
	if cfg.MaxVersionSizeBytes <= 0 {
		cfg.MaxVersionSizeBytes = 20 << 20
	}
	s := svc{app: app, cfg: cfg}
	api.HandleFunc("/uploads/{token}", s.upload).Methods(http.MethodPost)
}

// rejectBrowser refuses every browser-originated request. The endpoint is meant for
// command-line clients only; a browser (an artefact, a sandboxed frame or any foreign
// site) must never be able to drive it, even holding a leaked token.
func (s svc) rejectBrowser(w http.ResponseWriter, r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	switch {
	case strings.EqualFold(origin, "null"):
		httpjson.Error(w, r, http.StatusForbidden, "SANDBOX_ORIGIN_FORBIDDEN", "sandboxed opaque origin cannot upload")
		return true
	case origin != "" && isArtefactOrigin(origin, s.cfg.RenderHost):
		httpjson.Error(w, r, http.StatusForbidden, "ARTEFACT_ORIGIN_FORBIDDEN", "artefact origins cannot upload")
		return true
	case origin != "":
		httpjson.Error(w, r, http.StatusForbidden, "BROWSER_ORIGIN_FORBIDDEN", "presigned uploads are for non-browser clients only")
		return true
	}
	if site := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); site != "" && site != "none" {
		httpjson.Error(w, r, http.StatusForbidden, "BROWSER_ORIGIN_FORBIDDEN", "presigned uploads are for non-browser clients only")
		return true
	}
	return false
}

func isArtefactOrigin(origin string, rh renderhost.Host) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return rh.IsUnderDomain(u.Host)
}

func notFound(w http.ResponseWriter, r *http.Request) {
	httpjson.Error(w, r, http.StatusNotFound, domain.ErrUploadGrantNotFound.Code, domain.ErrUploadGrantNotFound.Message)
}

func (s svc) upload(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Cache-Control", "no-store")
	if s.rejectBrowser(w, r) {
		return
	}
	token := mux.Vars(r)["token"]
	// Authenticate before reading any body bytes.
	if err := s.app.CheckUploadGrant(r.Context(), token); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			notFound(w, r)
			return
		}
		shared.WriteDomainError(w, r, err)
		return
	}
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		httpjson.Error(w, r, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "body must be multipart/form-data (curl -F \"path=@file\")")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxVersionSizeBytes+multipartOverhead)

	files, status, code, msg := s.readFiles(r)
	if status != 0 {
		httpjson.Error(w, r, status, code, msg)
		return
	}

	d, err := s.app.PublishWithUploadGrant(r.Context(), token, files)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrUploadGrantNotFound):
			notFound(w, r)
		case errors.Is(err, domain.ErrFileTooLarge), errors.Is(err, domain.ErrVersionTooLarge):
			var derr *domain.Error
			errors.As(err, &derr)
			httpjson.Error(w, r, http.StatusRequestEntityTooLarge, derr.Code, derr.Message)
		default:
			shared.WriteDomainError(w, r, err)
		}
		return
	}
	httpjson.Respond(w, r, http.StatusCreated, s.response(d))
}

// readFiles streams the multipart body: each part's form field name is the artefact
// file path (curl -F "css/app.css=@./app.css"), or a lone ZipField part holds them all.
func (s svc) readFiles(r *http.Request) ([]domain.ArtefactFile, int, string, string) {
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, http.StatusBadRequest, "BAD_REQUEST", "malformed multipart body"
	}
	seen := map[string]bool{}
	var (
		files   []domain.ArtefactFile
		archive []byte
	)
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, tooLargeOr(err, http.StatusBadRequest), "BAD_REQUEST", "malformed multipart body"
		}
		name := strings.TrimSpace(part.FormName())
		if archive != nil || (name == ZipField && len(files) > 0) {
			return nil, http.StatusBadRequest, "ZIP_MUST_BE_ALONE", "a zip archive must be the only part of the upload"
		}
		if name == ZipField {
			archive, err = io.ReadAll(io.LimitReader(part, s.cfg.MaxVersionSizeBytes+multipartOverhead+1))
			if err != nil {
				return nil, tooLargeOr(err, http.StatusBadRequest), "BAD_REQUEST", "failed to read multipart body"
			}
			if int64(len(archive)) > s.cfg.MaxVersionSizeBytes+multipartOverhead {
				return nil, http.StatusRequestEntityTooLarge, domain.ErrVersionTooLarge.Code, "the zip archive exceeds the maximum version size"
			}
			continue
		}
		if name == "" {
			return nil, http.StatusBadRequest, "INVALID_FILE_PATH", "every part needs a form field name: the artefact file path"
		}
		if seen[name] {
			return nil, http.StatusBadRequest, "DUPLICATE_FILE_PATH", fmt.Sprintf("duplicate file path %q", name)
		}
		seen[name] = true
		if len(files) >= maxParts {
			return nil, http.StatusRequestEntityTooLarge, "TOO_MANY_FILES", fmt.Sprintf("at most %d files per upload", maxParts)
		}
		data, err := io.ReadAll(io.LimitReader(part, s.cfg.MaxFileSizeBytes+1))
		if err != nil {
			return nil, tooLargeOr(err, http.StatusBadRequest), "BAD_REQUEST", "failed to read multipart body"
		}
		if int64(len(data)) > s.cfg.MaxFileSizeBytes {
			return nil, http.StatusRequestEntityTooLarge, domain.ErrFileTooLarge.Code, fmt.Sprintf("%s exceeds the maximum file size", name)
		}
		ct := strings.TrimSpace(part.Header.Get("Content-Type"))
		if pmt, _, perr := mime.ParseMediaType(ct); perr != nil || pmt == "application/octet-stream" {
			ct = "" // let the domain infer the type from the file extension
		}
		files = append(files, domain.ArtefactFile{Path: name, MIMEType: ct, Content: data})
	}
	if archive != nil {
		return s.expandArchive(archive)
	}
	return files, 0, "", ""
}

func (s svc) expandArchive(archive []byte) ([]domain.ArtefactFile, int, string, string) {
	entries, err := zipbundle.Expand(archive, zipbundle.Limits{
		MaxEntries:    maxParts,
		MaxFileBytes:  s.cfg.MaxFileSizeBytes,
		MaxTotalBytes: s.cfg.MaxVersionSizeBytes,
	})
	switch {
	case errors.Is(err, zipbundle.ErrInvalidPath):
		return nil, http.StatusBadRequest, "INVALID_FILE_PATH", err.Error()
	case errors.Is(err, zipbundle.ErrTooManyEntries):
		return nil, http.StatusRequestEntityTooLarge, "TOO_MANY_FILES", fmt.Sprintf("at most %d files per upload", maxParts)
	case errors.Is(err, zipbundle.ErrFileTooLarge):
		return nil, http.StatusRequestEntityTooLarge, domain.ErrFileTooLarge.Code, err.Error()
	case errors.Is(err, zipbundle.ErrTotalTooLarge):
		return nil, http.StatusRequestEntityTooLarge, domain.ErrVersionTooLarge.Code, err.Error()
	case err != nil:
		return nil, http.StatusBadRequest, "INVALID_ARCHIVE", "the zip field is not a valid zip archive with at least one file"
	}
	files := make([]domain.ArtefactFile, len(entries))
	for i, e := range entries {
		files[i] = domain.ArtefactFile{Path: e.Path, Content: e.Content}
	}
	return files, 0, "", ""
}

func tooLargeOr(err error, fallback int) int {
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		return http.StatusRequestEntityTooLarge
	}
	return fallback
}

func (s svc) response(d *artefactuc.ArtefactDetail) v1.UploadResponse {
	base := strings.TrimRight(s.cfg.AppOrigin, "/")
	id := string(d.Artefact.ID())
	out := v1.UploadResponse{
		ArtefactID: id,
		Version:    d.Version.VersionNum(),
		Message:    d.Version.Message(),
		RenderURL:  base + "/a/" + id,
		AppURL:     base + "/edit/a/" + id,
		Files:      make([]v1.UploadedFile, 0, len(d.Files)),
		Warnings:   converters.ToPublicWarnings(d.Warnings),
	}
	for _, f := range d.Files {
		sum := f.SHA256
		if sum == "" {
			h := sha256.Sum256(f.Content)
			sum = hex.EncodeToString(h[:])
		}
		out.Files = append(out.Files, v1.UploadedFile{Path: f.Path, MIMEType: f.MIMEType, SizeBytes: f.SizeBytes, SHA256: sum})
	}
	return out
}
