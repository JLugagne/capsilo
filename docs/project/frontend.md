---
watches:
  - "web/src/**"
  - "web/embed.go"
  - "web/index.html"
  - "web/vite.config.ts"
  - "web/package.json"
  - "web/tsconfig.json"
  - "templates/embed.go"
  - "skills/embed.go"
ignore:
  - "**/node_modules/**"
  - "**/dist/**"
  - "**/testdata/**"
  - "web/package-lock.json"
  - "templates/**/app.js"
  - "templates/**/deck.js"
  - "templates/**/scene.js"
  - "templates/**/style.css"
  - "templates/**/index.html"
  - "templates/**/manifest.json"
  - "templates/**/artefact.json"
  - "skills/capsilo-mcp/**"
hash_mode: surface
code_hash: sha256:f52593f9e2604b3aaa111b21f2800c1ef88ff50756372f41051b3ced025e8479
---
# Embedded SPA, templates and skills

## Role
Ships the browser-facing assets embedded into the Go binary: the React/TypeScript SPA (`web/`), starter templates (`templates/`), and MCP companion skill (`skills/`). The SPA talks to `/api/v1/*` and the Host Shell bridges artefacts to app-host `/_r/*` APIs.

## Layout
- Embedded SPA handler: `web/embed.go` (embeds `web/dist`, security headers, `/t/*` 404)
- SPA entry and routes: `web/src/main.tsx`, `web/src/App.tsx`
- API client and preview ticket handling: `web/src/api.ts`, `web/src/preview.ts`
- Sandbox/frame and studio/viewer components: `web/src/components/SandboxedArtefactFrame.tsx`, `ArtefactStudio.tsx`, `ArtefactViewer.tsx`, `CreateModal.tsx`, `AdminView.tsx`, `SharingPanel.tsx`, `CommentsPanel.tsx`, `VersionsPanel.tsx`, `VisitorFilesPanel.tsx`
- Utilities: `web/src/utils/` (slug, pages, findInFiles, zipImport, consoleRelay, presence, password)
- Styles: `web/src/styles.css` and `web/src/styles/`
- Embedded templates registry: `templates/embed.go`; each template is a directory with `manifest.json`, `index.html`, JS/CSS and optional `artefact.json`
- Embedded skill: `skills/embed.go`; sources in `skills/capsilo-mcp/`
- Build outputs live in `web/dist/` (generated, ignored from hashes)

## Wiring and contracts
- `web.Handler` serves static assets with SPA index fallback, `X-Frame-Options: DENY`, `frame-ancestors 'none'`, and `frame-src` limited to the artefact wildcard; `/t/*` returns 404 on the app host.
- `SandboxedArtefactFrame.tsx` mounts artefacts from `render_origin` with the exact sandbox flags and authenticates `MessageChannel` handshakes by source + origin; RPCs are bound to `props.artefactId` and never proxy control-plane endpoints.
- `web/src/preview.ts` strips `#capsilo-preview=` before render and exchanges the ticket once; tickets never reach the artefact frame.
- Templates use `{{title}}`/`{{title_json}}` placeholders handled server-side; `templates/embed.go` embeds all template directories.
- `web/package.json` scripts: `npm run dev`, `npm run build` (`tsc -b && vite build`); CI builds `web` before Go checks.

## Non-obvious gotchas
- `web/dist` must be rebuilt (`make build-web`) after SPA changes; Go embeds it, and missing `dist` breaks `web` package tests/build.
- Never weaken CSP/sandbox/iframe origin validation in `SandboxedArtefactFrame.tsx`; `docs/project/guardrails.md` lists immutable invariants and `tests/e2e-playwright/specs/00-security-invariants.spec.ts` enforces them.
- Template assets must remain offline (no external URLs, no eval/unsafe HTML injection); the templates preview suite lives under `tests/templates-preview/`.
- `skills/capsilo-mcp/SKILL.md` is stamped with the binary version at runtime by `internal/mcp/app/skill.go`; keep frontmatter/description valid.
- Hash ignores keep vendored CDN bundles, build output, and template/skill bodies out of staleness checks; only entrypoint/Go embed contracts are tracked here.
