package http

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/mcp/domain"
	"github.com/JLugagne/capsilo/internal/mcp/domain/usecases/mcpuc"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	"github.com/JLugagne/capsilo/internal/pkg/renderhost"
	"github.com/gorilla/mux"
)

// zipModTime is the fixed modification time of every zip entry so downloads are reproducible.
var zipModTime = time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC)

// SetupSkillRouter mounts the PUBLIC skill download routes on the /api/v1 router. The
// skill is documentation, not a secret, so no authentication is required; like every
// /api/v1 route they still send CORP same-origin and refuse opaque (Origin: null) and
// artefact origins, and never read or set cookies.
func SetupSkillRouter(api *mux.Router, p mcpuc.SkillProvider, rh renderhost.Host) {
	s := p.Skill()
	zipBytes, zipErr := buildSkillZip(s)
	public := api.NewRoute().Subrouter()
	public.Use(rejectSandboxOrigins(rh))
	public.HandleFunc("/skills", handleSkillMeta(p)).Methods(http.MethodGet)
	public.HandleFunc("/skills/"+skillZipName(p), handleSkillZip(s, zipBytes, zipErr)).Methods(http.MethodGet)
}

func rejectSandboxOrigins(rh renderhost.Host) mux.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
			origin := strings.TrimSpace(r.Header.Get("Origin"))
			if strings.EqualFold(origin, "null") {
				httpjson.Error(w, r, http.StatusForbidden, "SANDBOX_ORIGIN_FORBIDDEN", "sandboxed opaque origin cannot access the API")
				return
			}
			if u, err := url.Parse(origin); origin != "" && err == nil && u.Host != "" && rh.IsUnderDomain(u.Host) {
				httpjson.Error(w, r, http.StatusForbidden, "ARTEFACT_ORIGIN_FORBIDDEN", "artefact origins cannot access the API")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func skillZipName(p mcpuc.SkillProvider) string { return p.Skill().Name + ".zip" }

func handleSkillMeta(p mcpuc.SkillProvider) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s := p.Skill()
		httpjson.Respond(w, r, http.StatusOK, map[string]string{
			"name":         s.Name,
			"version":      s.Version,
			"download_url": p.SkillDownloadURL(),
		})
	}
}

func handleSkillZip(s domain.Skill, data []byte, buildErr error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if buildErr != nil {
			httpjson.Error(w, r, http.StatusInternalServerError, "INTERNAL", "could not build skill archive")
			return
		}
		h := w.Header()
		h.Set("Content-Type", "application/zip")
		h.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.zip"`, s.Name, s.Version))
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Length", fmt.Sprint(len(data)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	}
}

func buildSkillZip(s domain.Skill) ([]byte, error) {
	files := append([]domain.SkillFile(nil), s.Files...)
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		hdr := &zip.FileHeader{Name: s.Name + "/" + f.Path, Method: zip.Deflate, Modified: zipModTime}
		hdr.SetMode(0o644)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(f.Content)); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
