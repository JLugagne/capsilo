---
watches:
  - "cmd/**"
  - "main.go"
  - "internal/pkg/**"
  - "pkg/**"
ignore:
  - "internal/pkg/cdnlibs/**"
  - "**/*_test.go"
  - "**/testdata/**"
  - "**/*test/**"
hash_mode: surface
code_hash: sha256:4420f9bd97d8600f6ed70ac4b04c1c4079e04cc1db0cd0235da18668f7dbfda7
---
# Shared kernel, config and CLI

## Role
Provides the cross-cutting technical kernel under `internal/pkg/`, the Cobra CLI under `cmd/capsilo/`, and public HTTP v1 contract types under `pkg/`. It contains no business rules and must stay dependency-free from bounded contexts.

## Key files
- CLI entry: `main.go`, `cmd/capsilo/root.go`, `cmd/capsilo/rotate_key.go`
- Config (`koanf` YAML + `CAPSILO_*` env): `internal/pkg/config/config.go`, `internal/pkg/config/settings.go`
- Crypto and passwords: `internal/pkg/crypto/crypto.go`, `internal/pkg/crypto/password.go`
- PostgreSQL pool, migrations and role provisioning: `internal/pkg/postgres/postgres.go`, `internal/pkg/postgres/frontend_role.go`
- Render host parsing and CSP: `internal/pkg/renderhost/renderhost.go`, `internal/renderer/domain/host.go`
- HTTP server/helpers: `internal/pkg/httpserver/httpserver.go`, `internal/pkg/httpjson/httpjson.go`, `internal/pkg/authctx/authctx.go`, `internal/pkg/ratelimit/ratelimit.go`
- Observability: `internal/pkg/logger/logger.go`, `internal/pkg/metrics/metrics.go`, `internal/pkg/buildinfo/buildinfo.go`
- Embedded runtime libraries: `internal/pkg/cdnlibs/cdnlibs.go` (ignored in hashes; static assets under `internal/pkg/cdnlibs/libs/`)
- PPTX and bundle helpers: `internal/pkg/pptx/pptx.go`, `internal/pkg/zipbundle/zipbundle.go`
- Public API types: `pkg/admin/http/v1/types.go`, `pkg/artefacts/http/v1/types.go`, `pkg/identity/http/v1/types.go`

## Entrypoints and wiring
- `cmd/capsilo/root.go` registers `serve` (all-in-one dev), `serve-backend`, `serve-frontend`, `migrate` (`--frontend-role` optional), and `rotate-master-key`.
- `serve-backend` connects with admin DSN, runs migrations, wires identity, docdb, artefacts, MCP and admin, and starts background workers.
- `serve-frontend` requires `postgres.frontend_dsn`, verifies least privilege (`VerifyFrontendRoleLeastPrivilege`), wires render-only modules for identity/artefacts/docdb and the renderer, and optionally proxies `/api/`, `/auth/`, `/oauth/`, `/.well-known/` to `server.backend_proxy_url`.
- `serve` wires every module and renderer in one process for local development; `/mcp` remains on the backend path only in split deployments.

## Non-obvious gotchas
- `config.Load` refuses app and artefact hosts on the same registrable domain; `renderhost.Parse` is the single source of truth for artefact/CDN host matching.
- `httpserver.redact_test.go` and logging redaction protect capability tokens (`/api/v1/uploads/{token}`, preview fragments) from logs; preserve redaction when adding routes.
- Frontend role provisioning grants exact column/table privileges; update `internal/pkg/postgres/frontend_role.go` and migrations together when renderer reads schema.
- All migrations are per-context `goose` version tables (`goose_db_version_identity`, `docdb`, `artefacts`, `admin`); `migrate` is idempotent and mandatory on every upgrade.
- `internal/pkg/cdnlibs` is built by `tools/cdnlibs`; do not hand-edit vendored library bundles.
