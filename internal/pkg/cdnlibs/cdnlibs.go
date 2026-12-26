// Package cdnlibs holds the platform's own static runtime libraries (built by
// tools/cdnlibs, embedded in the binary) and their import specifiers. It is the single
// source of truth for what the cdn.<artefact_host> origin serves, for the import map the
// renderer injects in artefact documents and for the bare imports a TSX build may use.
package cdnlibs

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"regexp"
	"strings"
)

//go:embed libs
var embedded embed.FS

var (
	libDirRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*@[0-9][0-9A-Za-z.+-]*$`)
	segmentRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+@-]*$`)
)

// FS returns the embedded libraries rooted at the library directories
// (<name>@<version>/...) plus manifest.json.
func FS() fs.FS {
	sub, err := fs.Sub(embedded, "libs")
	if err != nil {
		panic(err)
	}
	return sub
}

// LibPath validates a CDN request path "/libs/<name>@<version>/<file...>" and returns
// the path relative to the library root. Every segment must be a plain name: no
// traversal, no hidden files, no empty segments.
func LibPath(p string) (string, bool) {
	rest, ok := strings.CutPrefix(p, "/libs/")
	if !ok {
		return "", false
	}
	segs := strings.Split(rest, "/")
	if len(segs) < 2 || !libDirRe.MatchString(segs[0]) {
		return "", false
	}
	for _, s := range segs {
		if !segmentRe.MatchString(s) || strings.Contains(s, "..") {
			return "", false
		}
	}
	return rest, true
}

type manifest struct {
	Libs []struct {
		Imports map[string]string `json:"imports"`
	} `json:"libs"`
}

// Imports maps every import specifier of the embedded manifest (e.g. "preact",
// "react/jsx-runtime") to its absolute URL on cdnOrigin. It fails when the manifest
// is unreadable or names a path LibPath refuses.
func Imports(cdnOrigin string) (map[string]string, error) {
	raw, err := fs.ReadFile(embedded, "libs/manifest.json")
	if err != nil {
		return nil, err
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	base := strings.TrimRight(cdnOrigin, "/") + "/libs/"
	out := map[string]string{}
	for _, l := range m.Libs {
		for spec, p := range l.Imports {
			if _, ok := LibPath("/libs/" + p); !ok {
				return nil, errors.New("cdn manifest: invalid library path " + p)
			}
			out[spec] = base + p
		}
	}
	return out, nil
}
