package app

import (
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strings"

	"github.com/JLugagne/capsilo/internal/mcp/domain"
)

type hint uint8

const (
	readOnly hint = 1 << iota
	destructive
	idempotent
)

func tool(name, title, desc string, h hint, props map[string]any, required ...string) domain.ToolDefinition {
	ro := h&readOnly != 0
	ann := &domain.ToolAnnotations{
		Title:           title,
		ReadOnlyHint:    boolPtr(ro),
		DestructiveHint: boolPtr(!ro && h&destructive != 0),
		IdempotentHint:  boolPtr(ro || h&idempotent != 0),
		OpenWorldHint:   boolPtr(false),
	}
	return domain.ToolDefinition{Name: name, Title: title, Description: desc, InputSchema: objSchema(props, required), Annotations: ann}
}

func boolPtr(b bool) *bool { return &b }

func objSchema(props map[string]any, required []string) map[string]any {
	if props == nil {
		props = map[string]any{}
	}
	s := map[string]any{
		"type":                 "object",
		"properties":           props,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

func strEnum(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "enum": values, "description": desc}
}

func integer(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

func boolean(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

func object(desc string) map[string]any { return map[string]any{"type": "object", "description": desc} }

func array(desc string, items map[string]any) map[string]any {
	return map[string]any{"type": "array", "items": items, "description": desc}
}

func strList(desc string) map[string]any { return array(desc, map[string]any{"type": "string"}) }

func artefactIDParam() map[string]any {
	return str("Artefact UUID or link (/a/<id>, /edit/a/<id>, or its own origin).")
}

func messageParam() map[string]any { return str("Version message shown in the history. Optional.") }

var kinds = []string{"code", "document", "presentation"}

func fileItemSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"path":           str("Relative file path (e.g. index.html, css/app.css, img/logo.png)."),
			"mime_type":      str("MIME type. Optional: guessed from the extension."),
			"content":        str("UTF-8 text content (HTML, CSS, JS, JSON, SVG, Markdown...). Exclusive with content_base64."),
			"content_base64": str("Base64 content for binary files (images, fonts). Exclusive with content."),
		},
		"required": []string{"path"},
	}
}

func filesParam(desc string) map[string]any { return array(desc, fileItemSchema()) }

func pageItemSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"slug":       str("Page slug: 1 to 32 lowercase letters, digits or single '-'. Default: derived from title. The page lives under pages/<slug>/."),
			"title":      str("Page title shown in the page switcher."),
			"template":   str("Template key from list_templates: the page is created from it (exclusive with files)."),
			"kind":       strEnum("Page kind for a page built from files. Default code.", kinds...),
			"entry_file": str("Entry file of a page built from files, relative to the page directory. Default index.html."),
			"files":      filesParam("Page files, paths RELATIVE to the page directory (index.html, not pages/<slug>/index.html)."),
		},
		"required": []string{"title"},
	}
}

func originParam() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"description": "Provenance of this change, visible to owners and editors only. ALWAYS send it when you work from a local project: " +
			"it lets the user find which repository, branch and request produced each version. The channel (mcp) is set by the server.",
		"properties": map[string]any{
			"project":    str("Project or product name. Default: the repository name."),
			"repository": str("Output of `git remote get-url origin` (credentials are stripped by the server)."),
			"branch":     str("Output of `git rev-parse --abbrev-ref HEAD`."),
			"commit":     str("Output of `git rev-parse HEAD` (7 to 64 hex characters)."),
			"request":    str("One sentence summarizing what the user asked for (max 500 characters)."),
			"local_path": str("Absolute path of the working directory the files come from."),
		},
	}
}

func validateArgs(def domain.ToolDefinition, raw json.RawMessage) error {
	var args map[string]json.RawMessage
	if err := json.Unmarshal(raw, &args); err != nil || args == nil {
		return errors.New("invalid arguments: expected a JSON object")
	}
	props, _ := def.InputSchema["properties"].(map[string]any)
	var unknown []string
	for k := range args {
		if _, ok := props[k]; !ok {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		accepted := make([]string, 0, len(props))
		for k := range props {
			accepted = append(accepted, k)
		}
		sort.Strings(accepted)
		msg := "unknown parameter: " + strings.Join(unknown, ", ")
		if len(accepted) > 0 {
			msg += " (accepted: " + strings.Join(accepted, ", ") + ")"
		}
		return errors.New(msg)
	}
	required, _ := def.InputSchema["required"].([]string)
	for _, k := range required {
		if v, ok := args[k]; !ok || string(v) == "null" {
			return errors.New("missing required parameter: " + k)
		}
	}
	for k, v := range args {
		prop, _ := props[k].(map[string]any)
		values, ok := prop["enum"].([]string)
		if !ok || string(v) == "null" {
			continue
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil || !slices.Contains(values, s) {
			return errors.New("invalid parameter " + k + ": must be one of " + strings.Join(values, ", "))
		}
	}
	return nil
}
