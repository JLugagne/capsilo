---
watches:
  - "internal/artefacts/**"
ignore:
  - "**/*_test.go"
  - "**/testdata/**"
  - "**/*test/**"
  - "**/migrations/**"
hash_mode: surface
code_hash: sha256:1ce464a4d7cc66da53632e2e8c653df907589f0c947f39d9d36413659bb68a4e
---
# Artefacts bounded context

## Role
Owns the main business domain: folders, artefacts, versions, deduplicated blobs, shares and RBAC (anti-IDOR), public/org access and passwords, comments and change requests, CRDT shared documents, notifications/webhooks, full-text search, tags/slugs, trash, templates and template upgrades, visitor files, exports, and presigned uploads.

## Layout
- Domain: `internal/artefacts/domain/` (artefact, roles, sharing, public access, password, manifest, bundle builder, pages, templates, quota, visitor files, snapshot/CRDT)
- Use-case ports: `internal/artefacts/domain/usecases/artefactuc/artefact.go`, `export.go`, `visitor_file.go`
- App services: `internal/artefacts/app/` (`artefact.go`, `share.go`, `comment.go`, `docdb.go`, `upload.go`, `visitor_files.go`, `template*.go`, `trash.go`, `notify.go`, `search.go`, `instance_policy.go`)
- Inbound HTTP: `internal/artefacts/inbound/http/router.go` plus `commands/`, `queries/`, `uploads/`, `events/`, `slugs/`, `examples/`, `exports/`
- Outbound: `internal/artefacts/outbound/pgadapter/`, `tsxbuild/`, `templatefs/`, `webhook/`, `changebus/`
- Composition root: `internal/artefacts/init.go`; background build worker: `internal/artefacts/build_worker.go`
- Migrations: `internal/artefacts/outbound/pgadapter/migrations/`

## Public contracts and wiring
- `artefacts.Module` exposes command/query ports to `mcp`, `renderer`, and `admin`; `NewRenderOnlyModule` wires only read-only render queries plus visitor-file/CRDT/view repos on the frontend pool.
- REST is under `/api/v1` with `RequireUser`/`OptionalUser`; presigned uploads live at `/api/v1/uploads/{token}` outside auth and validate token + origin themselves.
- `buildURLBuilder` produces app-host render URLs; renderer consumes `RenderQueries` (`GetPublicAccessForRender`, `GetFileForRender`, `GetPagesForRender`, `GetTitleForRender`, DocDB/file/CRDT render methods).
- `RunChangeFeed`, `RunSearchBackfill`, `RunTemplateOriginBackfill`, `RunTrashPurger`, `RunNotificationWorker` are backend background jobs started in `cmd/capsilo/root.go`.

## Non-obvious gotchas
- Anti-IDOR: unauthorized users get `404`, never `403`; `PublicAccessAt`/`OpenPublicAccessAt` and expiry rules are centralized in domain code — reuse them.
- TSX/JSX builds run in a one-shot child worker (`internal/artefacts/outbound/tsxbuild/worker.go`) with an empty environment and resource limits; never run esbuild in-process.
- Visitor files are stored in `artefacts_visitor_files` (BYTEA), sniffed by allowlist in `internal/artefacts/domain/visitor_file_sniff.go`; never allow SVG/HTML/XML/script types or serve them from app host.
- Public-link passwords are argon2id PHC hashes only; never return hashes or bypass the generic `401` contract.
- Template and example seeding use `artefacts_templates`, `artefacts_template_files`, `artefacts_example_seeds`; the renderer role must not gain access to these tables.
