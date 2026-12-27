---
watches:
  - "internal/admin/**"
ignore:
  - "**/*_test.go"
  - "**/testdata/**"
  - "**/*test/**"
  - "**/migrations/**"
hash_mode: surface
code_hash: sha256:a5ac3b752433acd8b2c11e1bebb9c93016476976c3eab6a7bbcb480a2f261d82
---
# Admin bounded context

## Role
Provides backend-only administration APIs under `/api/v1/admin/*`: aggregate instance statistics, allowlisted public settings, admin audit log, template catalogue management, public-link policy, and per-user storage quota console. Admins are never granted content access.

## Layout
- Domain: `internal/admin/domain/admin.go`, `stats.go`, `controls.go`, `template.go`; ports `internal/admin/domain/statsport/`, `controlport/`, `templateport/`
- Use cases: `internal/admin/domain/usecases/adminuc/admin.go`
- App: `internal/admin/app/app.go`, `stats.go`, `controls.go`, `templates.go`
- Bridges: `internal/admin/bridge/statsadapter/adapter.go`, `internal/admin/bridge/controladapter/adapter.go`, `internal/admin/bridge/templateadapter/adapter.go`
- Inbound HTTP: `internal/admin/inbound/http/http.go`, `controls.go`, `templates.go`
- Outbound: `internal/admin/outbound/pgadapter/pgadapter.go` (audit table)
- Composition root: `internal/admin/init.go`

## Public contracts and wiring
- `admin.New` requires `RequireAdmin` (cookie session only) and mounts routes on the backend router; `Stats`, `Settings`, `ListAudit`, template CRUD, public-access policy, and user quota methods form the `adminuc` interfaces.
- Settings come only from `config.PublicSettings` (allowlist, no secrets/DSNs).
- Every admin write records an `AuditEntry` in `admin_audit` via `admin.NewAuditEntry`; template keys are audited, never source artefact ids.
- Admin bridges to identity/artefacts/docdb use-case ports; the admin context never reaches artefact repositories or document content directly.

## Non-obvious gotchas
- `/api/v1/admin/users` is the only approved exception to aggregates-only data: user id, email, display name, usage and quota only; never artefact ids, titles, descriptions or content.
- Public-access mode (`all`, `read_only`, `off`) caps — never rewrites — owner-configured links; policy checks happen inside artefact queries and renderer admission.
- Template management validates archives like artefact versions and must preserve the renderer role's lack of access to template tables.
- `admin.Migrate` runs as part of `capsilo migrate`; audit writes and reads use the backend pool only.
- Admin write endpoints must remain behind `RequireAdmin`; never expose them through MCP or PAT bearer auth.
