// Package web embeds the compiled React/Vite SPA static bundle.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"unicode"
)

//go:embed all:dist
var distFS embed.FS

// Options configures the SPA security headers.
type Options struct {
	// ArtefactFrameSrc is the CSP source allowed in frame-src: the artefact wildcard origin,
	// e.g. "https://*.u.example-usercontent.com". The SPA may frame artefacts and nothing else.
	ArtefactFrameSrc string
}

func validFrameSrc(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r == ';' || r == '\r' || r == '\n' || unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

// Handler serves static SPA assets and falls back to index.html for client-side routes.
// /t/* (artefact files and visitor files) is answered 404: it only exists on artefact
// hosts, never on the app host. Every response forbids being framed (the app is never embeddable, in particular not by an
// artefact navigating its own frame) and only allows framing artefact origins.
func Handler(opts Options) http.Handler {
	frameSrc := opts.ArtefactFrameSrc
	if !validFrameSrc(frameSrc) {
		frameSrc = "'none'"
	}
	csp := "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self'; frame-src " + frameSrc + "; connect-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"
	setHeaders := func(w http.ResponseWriter) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		// The app and the artefact viewer (/a/<id>, including public links) are never indexed.
		w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
		w.Header().Set("Content-Security-Policy", csp)
	}
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cleaned := path.Clean("/" + r.URL.Path)
		if cleaned == "/t" || strings.HasPrefix(cleaned, "/t/") {
			setHeaders(w)
			http.NotFound(w, r)
			return
		}
		p := strings.TrimPrefix(cleaned, "/")
		if p == "" {
			p = "index.html"
		}
		if f, err := sub.Open(p); err == nil {
			fi, statErr := f.Stat()
			_ = f.Close()
			if statErr == nil && !fi.IsDir() {
				setHeaders(w)
				if strings.HasPrefix(p, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else if p == "index.html" {
					w.Header().Set("Cache-Control", "no-cache")
				}
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		// Fallback to SPA entrypoint.
		indexBytes, err := fs.ReadFile(sub, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		setHeaders(w)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(indexBytes)
	})
}
