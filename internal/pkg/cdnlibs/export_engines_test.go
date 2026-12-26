package cdnlibs_test

import (
	"encoding/json"
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/pkg/cdnlibs"
)

var importRe = regexp.MustCompile(`(^|[;\n}])\s*import\s*[{*"']|import\(\s*["']`)

// TestExportEnginesShipWithTheirLicences locks in the PDF/PPTX export engines that
// runtime.js imports from the CDN: one self-contained ESM file each, their own licence,
// the licences of every package bundled into them, and a manifest entry.
func TestExportEnginesShipWithTheirLicences(t *testing.T) {
	lib := cdnlibs.FS()
	engines := []struct {
		dir, file, spec, licence string
		bundled                  []string
	}{
		{"html2canvas-pro@2.7.0", "html2canvas-pro.mjs", "html2canvas-pro", "MIT", []string{"html2canvas-pro@2.7.0"}},
		{"jspdf@4.2.1", "jspdf.mjs", "jspdf", "MIT", []string{"jspdf@4.2.1", "fflate@", "fast-png@"}},
		{"pptxgenjs@4.0.1", "pptxgen.mjs", "pptxgenjs", "MIT", []string{"pptxgenjs@4.0.1", "jszip@"}},
	}

	raw, err := fs.ReadFile(lib, "manifest.json")
	if err != nil {
		t.Fatalf("read embedded manifest.json: %v", err)
	}
	var m struct {
		Libs []struct {
			Name    string            `json:"name"`
			License string            `json:"license"`
			Dir     string            `json:"dir"`
			Imports map[string]string `json:"imports"`
		} `json:"libs"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("parse embedded manifest.json: %v", err)
	}

	for _, e := range engines {
		code, err := fs.ReadFile(lib, e.dir+"/"+e.file)
		if err != nil {
			t.Errorf("%s/%s is missing: %v", e.dir, e.file, err)
			continue
		}
		if importRe.Match(code) {
			t.Errorf("%s/%s still imports another module: it must be self-contained", e.dir, e.file)
		}
		licence, err := fs.ReadFile(lib, e.dir+"/LICENSE.txt")
		if err != nil || !strings.Contains(string(licence), "MIT") {
			t.Errorf("%s/LICENSE.txt is missing or not the MIT licence", e.dir)
		}
		notices, err := fs.ReadFile(lib, e.dir+"/THIRD_PARTY_LICENSES.txt")
		if err != nil {
			t.Errorf("%s/THIRD_PARTY_LICENSES.txt is missing: %v", e.dir, err)
			continue
		}
		for _, pkg := range e.bundled {
			if !strings.Contains(string(notices), pkg) {
				t.Errorf("%s/THIRD_PARTY_LICENSES.txt does not list %s", e.dir, pkg)
			}
		}
		found := false
		for _, l := range m.Libs {
			if l.Dir != e.dir {
				continue
			}
			found = true
			if l.License != e.licence {
				t.Errorf("manifest licence of %s = %q, want %q", e.dir, l.License, e.licence)
			}
			if l.Imports[e.spec] != e.dir+"/"+e.file {
				t.Errorf("manifest import %q = %q, want %q", e.spec, l.Imports[e.spec], e.dir+"/"+e.file)
			}
		}
		if !found {
			t.Errorf("embedded manifest.json has no entry for %s", e.dir)
		}
		if _, ok := cdnlibs.LibPath("/libs/" + e.dir + "/" + e.file); !ok {
			t.Errorf("/libs/%s/%s is not a servable CDN path", e.dir, e.file)
		}
	}
}
