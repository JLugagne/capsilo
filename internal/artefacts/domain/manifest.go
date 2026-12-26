package domain

import (
	"bytes"
	"encoding/json"
)

// ManifestPath is the optional artefact manifest file at the bundle root.
const ManifestPath = "artefact.json"

// ErrInvalidManifest reports an artefact.json that is not valid JSON or uses unknown keys.
var ErrInvalidManifest = Wrap(ErrValidation, "INVALID_MANIFEST", "artefact.json must be a JSON object with only known keys (docdb.rules, files)")

// Manifest declares artefact settings next to its files. Both DocumentDB rules and
// visitor file bucket rules apply only when the artefact owner publishes them.
type Manifest struct {
	DocDB *ManifestDocDB    `json:"docdb,omitempty"`
	Files map[string]string `json:"files,omitempty"`
}

type ManifestDocDB struct {
	Rules *ManifestRules `json:"rules,omitempty"`
}

// ManifestRules mirrors the DocumentDB collection rules (policy names are validated
// by the DocumentDB when applied).
type ManifestRules struct {
	Default     string            `json:"default,omitempty"`
	Collections map[string]string `json:"collections,omitempty"`
}

// FindManifest looks for artefact.json in files. found is false without error when
// absent; ErrInvalidManifest when present but malformed.
func FindManifest(files []ArtefactFile) (Manifest, bool, error) {
	return FindManifestAt(files, ManifestPath)
}

// FindManifestAt is FindManifest for the manifest stored at manifestPath (a page's
// pages/<slug>/artefact.json).
func FindManifestAt(files []ArtefactFile, manifestPath string) (Manifest, bool, error) {
	for _, f := range files {
		if f.Path != manifestPath {
			continue
		}
		var m Manifest
		dec := json.NewDecoder(bytes.NewReader(f.Content))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&m); err != nil {
			return Manifest{}, true, ErrInvalidManifest
		}
		return m, true, nil
	}
	return Manifest{}, false, nil
}
