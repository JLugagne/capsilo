// Package templates embeds the starter templates offered when creating an artefact.
// Each directory is one template: a manifest.json plus its files, where text files may
// use {{title}} (HTML-escaped title) and {{title_json}} (title as a JSON string literal).
package templates

import "embed"

// FS holds every template directory at its root.
//
//go:embed *
var FS embed.FS
