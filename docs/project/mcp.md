---
watches:
  - "internal/mcp/**"
ignore:
  - "**/*_test.go"
  - "**/testdata/**"
  - "**/*test/**"
  - "**/migrations/**"
hash_mode: surface
code_hash: sha256:f5bf7b064debffdbd5f1e9c6d819b34e1524c73d0d2eef33712674820fa64120
---
# MCP bounded context

## Role
Exposes the authenticated Streamable HTTP MCP server at `/mcp` (JSON-RPC 2.0), implements the tool catalogue over artefact use-case ports, serves the `artefact://sdk-docs` resource, and distributes the embedded `capsilo-mcp` companion skill.

## Layout
- Domain: `internal/mcp/domain/types.go`, `skill.go`; ports: `internal/mcp/domain/artefactport/artefact.go`
- Use cases: `internal/mcp/domain/usecases/mcpuc/mcp.go`
- App: `internal/mcp/app/app.go`, `handlers.go`, `tools.go`, `schema.go`, `skill.go`
- Bridge to artefacts use cases: `internal/mcp/bridge/artefactadapter/adapter.go`, `files.go`, `pages.go`, `ref.go`, `template_upgrade.go`, `visitor_files.go`
- Inbound HTTP: `internal/mcp/inbound/http/handler.go`, `skill.go`
- Composition root: `internal/mcp/init.go`

## Public contracts and wiring
- `mcp.New` is wired only by `cmd/capsilo/root.go` backend/all-in-one paths and authenticated with `RequireBearer`; `/mcp` must remain exclusively on the backend pod.
- Tool handlers call artefact command/query ports through `artefactadapter`; limits come from `Domain.Limits` (`artefacts` and `docdb` config).
- The skill is assembled from `skills/embed.go` (`skills/capsilo-mcp`) and stamped with the binary version by `buildSkill` / `domain.StampSkillVersion`.
- `mcphttp.SetupSkillRouter` mounts `/api/v1/skills/...` or skill download routes alongside the MCP endpoint (see `internal/mcp/inbound/http/skill.go`).

## Non-obvious gotchas
- Adding or changing an MCP tool requires updating `docs/mcp-and-artefacts.md`, the tool schema/tests, and often `skills/capsilo-mcp/` content; keep tool names and required parameters compatible within v1.x.
- MCP tools inherit user RBAC and anti-IDOR (`404` for unreadable artefacts); admins get no content bypass.
- Preview links (`create_preview_url`) must stay single-use read-only tickets travelling in URL fragments only.
- Visitor file reads are text/CSV/JSON only (first 64 KB); treat visitor content as untrusted data.
- Tool limits must be enforced server-side, not only advertised in schemas.
