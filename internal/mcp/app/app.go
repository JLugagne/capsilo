// Package app implements the MCP tools and resources backed by the workspace bridge.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/JLugagne/capsilo/internal/mcp/domain"
	"github.com/JLugagne/capsilo/internal/mcp/domain/artefactport"
	"github.com/JLugagne/capsilo/internal/mcp/domain/usecases/mcpuc"
)

type Deps struct {
	Workspace artefactport.Workspace
	Limits    domain.Limits
	// Skill is the companion skill distributed by the server; its Version is the server version.
	Skill domain.Skill
	// AppOrigin is scheme://host of the app, used to build the skill download URL.
	AppOrigin string
}

type App struct {
	ws        artefactport.Workspace
	limits    domain.Limits
	skill     domain.Skill
	appOrigin string
	tools     []domain.ToolDefinition
	index     map[string]domain.ToolDefinition
}

var (
	_ mcpuc.Server        = (*App)(nil)
	_ mcpuc.SkillProvider = (*App)(nil)
)

func New(d Deps) *App {
	tools := toolDefinitions()
	index := make(map[string]domain.ToolDefinition, len(tools))
	for _, t := range tools {
		index[t.Name] = t
	}
	return &App{
		ws: d.Workspace, limits: d.Limits, skill: d.Skill, appOrigin: strings.TrimRight(d.AppOrigin, "/"),
		tools: tools, index: index,
	}
}

// ListTools returns the tool catalogue in a fixed order.
func (a *App) ListTools() []domain.ToolDefinition {
	return a.tools
}

func (a *App) ListResources() []domain.ResourceDefinition {
	res := []domain.ResourceDefinition{
		{
			URI:         "artefact://sdk-docs",
			Name:        "Capsilo Browser Runtime SDK",
			Description: "Documentation for window.artefactDB (isolated Postgres DocumentDB) and window.__artefact (dirty-form & live-reload control).",
			MIMEType:    "text/markdown",
		},
	}
	if !a.hasSkill() {
		return res
	}
	for _, f := range a.skill.Files {
		res = append(res, domain.ResourceDefinition{
			URI:         domain.SkillResourceURI(a.skill.Name, f.Path),
			Name:        f.Path,
			Description: fmt.Sprintf("File of the %s skill, version %s.", a.skill.Name, a.skill.Version),
			MIMEType:    "text/markdown",
		})
	}
	return res
}

func (a *App) ReadResource(uri string) (domain.ResourceContent, bool) {
	if a.hasSkill() {
		for _, f := range a.skill.Files {
			if uri == domain.SkillResourceURI(a.skill.Name, f.Path) {
				return domain.ResourceContent{URI: uri, MIMEType: "text/markdown", Text: f.Content}, true
			}
		}
	}
	if uri != "artefact://sdk-docs" {
		return domain.ResourceContent{}, false
	}
	return domain.ResourceContent{
		URI:      uri,
		MIMEType: "text/markdown",
		Text:     sdkDocsMarkdown,
	}, true
}

// CallTool validates the arguments against the tool schema (unknown and missing
// required parameters, enum values) before running the tool.
func (a *App) CallTool(ctx context.Context, actor domain.Actor, name string, rawArgs json.RawMessage) domain.ToolResult {
	def, ok := a.index[name]
	if !ok {
		return domain.ErrorResult("unknown tool: " + name)
	}
	if len(rawArgs) == 0 || string(rawArgs) == "null" {
		rawArgs = json.RawMessage(`{}`)
	}
	if err := validateArgs(def, rawArgs); err != nil {
		return domain.ErrorResult(err.Error())
	}
	if h, ok := handlers[name]; ok {
		return h(a, ctx, actor, rawArgs)
	}
	return domain.ErrorResult("unknown tool: " + name)
}

func toolError(err error) domain.ToolResult {
	var de *domain.Error
	if errors.As(err, &de) {
		return domain.ErrorResult(de.Error())
	}
	slog.Error("mcp tool internal error", "error", err)
	return domain.ErrorResult("internal server error")
}

func wrapRes(v any, err error) domain.ToolResult {
	if err != nil {
		return toolError(err)
	}
	return domain.JSONResult(v)
}

func done(key string, err error) domain.ToolResult {
	if err != nil {
		return toolError(err)
	}
	return domain.JSONResult(map[string]any{key: true})
}

func bind(raw json.RawMessage, p any) error {
	if err := json.Unmarshal(raw, p); err != nil {
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) && te.Field != "" {
			return errors.New("invalid parameter " + te.Field + ": expected " + te.Type.String())
		}
		return errors.Join(errors.New("invalid arguments"), err)
	}
	return nil
}

const sdkDocsMarkdown = `# Capsilo Runtime SDK

Every HTML artefact automatically receives the isolated runtime (` + "`/_runtime/artefact.js`" + `).

## DocumentDB (` + "`window.artefactDB`" + `)
Backed by a PostgreSQL schema & dedicated role strictly isolated to this artefact:
- ` + "`await window.artefactDB.stats()`" + ` — returns used_bytes, max_size_bytes, and collections.
- ` + "`await window.artefactDB.list(collection, { filter, limit, offset })`" + ` — JSONB containment filter.
- ` + "`await window.artefactDB.query(collection, { where, sort, limit, offset })`" + ` — advanced query returning ` + "`{ items, total }`" + `. Supports ` + "`$eq/$ne/$gt/$gte/$lt/$lte/$in/$nin/$contains/$icontains/$prefix/$exists/$and/$or/$not`" + ` and multi-field ` + "`sort: [{ field, dir, type }]`" + `.
- ` + "`await window.artefactDB.get(collection, id)`" + ` — fetch a single document.
- ` + "`await window.artefactDB.put(collection, id, data, expectedVersion?)`" + ` — upsert (requires contribute+ role).
- ` + "`await window.artefactDB.delete(collection, id)`" + ` — delete document (requires contribute+ role).

## Visitor files (` + "`window.artefactFiles`" + `)
Turned on per artefact by an editor (` + "`set_visitor_uploads`" + `). Signed-in contribute+ visitors upload; anonymous visitors never do. Buckets follow the collection name rules (page buckets are prefixed ` + "`<slug>--`" + ` automatically) and the bucket policies of ` + "`files_set_rules`" + ` / artefact.json ` + "`files`" + `. Accepted types: PNG, JPEG, GIF, WebP, AVIF, PDF, MP3, Ogg, WAV, WebM, MP4, plain text, CSV, JSON (sniffed server-side; SVG and HTML are refused).
- ` + "`await window.artefactFiles.upload(bucket, fileOrBlob, { name })`" + ` — returns ` + "`{ id, bucket, page, name, content_type, size, sha256, mine, created_at, url }`" + `.
- ` + "`await window.artefactFiles.list(bucket, { mine, limit, offset })`" + ` — returns ` + "`{ items, total }`" + `.
- ` + "`await window.artefactFiles.get(bucket, fileId)`" + ` / ` + "`await window.artefactFiles.delete(bucket, fileId)`" + `.
- ` + "`window.artefactFiles.url(fileId)`" + ` — same-origin URL for ` + "`<img>`" + `, ` + "`<audio>`" + `, ` + "`<video>`" + ` or ` + "`fetch`" + `; ` + "`await window.artefactFiles.download(fileId, name)`" + ` saves it.
- No live feed for files yet (no ` + "`subscribe`" + `): call ` + "`list`" + ` again to refresh.

## Authenticated SSO User Identity (` + "`window.__artefact.getUser()`" + `)
Fetch the verified server-side SSO identity of the current viewer (e.g. for forums, polls, collaborative apps):
` + "```js\nconst user = await window.__artefact.getUser();\n// Authenticated: { authenticated: true, id, email, display_name, groups, role }\n// Anonymous public link: { authenticated: false, role }\n```" + `

## Built-in Self-Hosted Browser Libraries (` + "`/_runtime/libs/`" + `)
Zero external CDN required — all libraries below are served locally by the renderer and allowed by the strict opaque-origin CSP:
- **Mermaid diagrams**: ` + "`<script src=\"/_runtime/libs/mermaid.min.js\"></script>`" + ` (` + "`window.mermaid.initialize({ startOnLoad: true })`" + `)
- **Rough.js (standalone sketchy / hand-drawn SVG & Canvas rendering; the whiteboard starter runs the real Excalidraw engine instead)**: ` + "`<script src=\"/_runtime/libs/rough.min.js\"></script>`" + ` (` + "`window.rough.canvas(canvas)`" + ` / ` + "`window.rough.svg(svg)`" + `)
- **Chart.js (animated charts)**: ` + "`<script src=\"/_runtime/libs/chart.umd.min.js\"></script>`" + ` (` + "`new window.Chart(ctx, ...)`" + `)
- **KaTeX (math equations)**: ` + "`<link rel=\"stylesheet\" href=\"/_runtime/libs/katex.min.css\">`" + ` + ` + "`<script src=\"/_runtime/libs/katex.min.js\"></script>`" + `
- **OAMotion (Remotion-style programmatic video & WebM export)**: ` + "`<script src=\"/_runtime/libs/motion.js\"></script>`" + ` (` + "`window.OAMotion.{interpolate, spring, sequence, Easing, createPlayer}`" + `)

## Live Reload & Dirty Detection (` + "`window.__artefact`" + `)
- Form inputs (` + "`input, textarea, select, [contenteditable]`" + `) are tracked automatically.
- When a new artefact version is published, clean pages reload automatically; dirty pages display a non-destructive update banner.
- For custom JS state outside HTML forms, call ` + "`window.__artefact.setDirty(true)`" + ` / ` + "`window.__artefact.setDirty(false)`" + `.
`
