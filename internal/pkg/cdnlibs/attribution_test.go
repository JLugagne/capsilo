package cdnlibs_test

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/pkg/cdnlibs"
)

const excalidrawLibDir = "excalidraw@0.18.1"

func readExcalidrawFile(t *testing.T, fsys fs.FS, name string) string {
	t.Helper()
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		t.Fatalf("read embedded %s: %v", name, err)
	}
	return string(raw)
}

// TestExcalidrawAttributionIsComplete locks in the attribution package that
// tools/cdnlibs/build.mjs copies next to the CSP-patched Excalidraw bundle,
// and the CSP-safe neutralisation of the third-party font fallback.
func TestExcalidrawAttributionIsComplete(t *testing.T) {
	lib := cdnlibs.FS()

	license := readExcalidrawFile(t, lib, excalidrawLibDir+"/LICENSE.txt")
	if !strings.Contains(license, "MIT License") {
		t.Error("excalidraw@0.18.1/LICENSE.txt is missing the MIT License heading")
	}
	if !strings.Contains(license, "Copyright (c) 2020 Excalidraw") {
		t.Error("excalidraw@0.18.1/LICENSE.txt is missing the Excalidraw copyright line")
	}

	notices := readExcalidrawFile(t, lib, excalidrawLibDir+"/THIRD_PARTY_NOTICES.md")
	if strings.TrimSpace(notices) == "" {
		t.Error("excalidraw@0.18.1/THIRD_PARTY_NOTICES.md is empty")
	}
	if !strings.Contains(notices, "react") {
		t.Error("excalidraw@0.18.1/THIRD_PARTY_NOTICES.md does not mention react")
	}

	fontLicenses := readExcalidrawFile(t, lib, excalidrawLibDir+"/FONT_LICENSES.md")
	if strings.TrimSpace(fontLicenses) == "" {
		t.Error("excalidraw@0.18.1/FONT_LICENSES.md is empty")
	}

	// The build replaces the upstream https://esm.sh/ font fallback with a
	// same-origin path. No shipped JS/MJS file may still contain that URL.
	jsFiles := 0
	if err := fs.WalkDir(lib, excalidrawLibDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || (!strings.HasSuffix(p, ".js") && !strings.HasSuffix(p, ".mjs")) {
			return nil
		}
		jsFiles++
		raw, err := fs.ReadFile(lib, p)
		if err != nil {
			return err
		}
		if strings.Contains(string(raw), "https://esm.sh/") {
			t.Errorf("%s still contains the third-party https://esm.sh/ font fallback", p)
		}
		return nil
	}); err != nil {
		t.Fatalf("walk %s: %v", excalidrawLibDir, err)
	}
	if jsFiles == 0 {
		t.Errorf("no .js/.mjs files found under %s; the bundle is missing", excalidrawLibDir)
	}

	// The manifest entry for Excalidraw must carry a non-empty licence.
	raw, err := fs.ReadFile(lib, "manifest.json")
	if err != nil {
		t.Fatalf("read embedded manifest.json: %v", err)
	}
	var m struct {
		Libs []struct {
			Name    string `json:"name"`
			License string `json:"license"`
		} `json:"libs"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("parse embedded manifest.json: %v", err)
	}
	found := false
	for _, l := range m.Libs {
		if strings.Contains(l.Name, "excalidraw") {
			found = true
			if strings.TrimSpace(l.License) == "" {
				t.Error("manifest entry for excalidraw has an empty license")
			}
		}
	}
	if !found {
		t.Error("embedded manifest.json has no entry for excalidraw")
	}
}
