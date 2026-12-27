---
watches:
  - "**"
ignore:
  - "**/cdnlibs/**"
  - "**/node_modules/**"
  - "**/dist/**"
  - "**/.git/**"
  - "**/*_test.go"
  - "**/*test/**"
  - "tests/**"
  - "**/migrations/**"
  - ".agents/**"
  - ".claude/**"
hash_mode: paths
code_hash: sha256:d704ea5d9b1e7ced792d531bac78c1feef2bddd13cbf680070260b2bd83b2104
---
# Project index

Capsilo is a self-hosted platform for interactive web artefacts, served as a single Go 1.27 binary with an embedded React SPA and PostgreSQL 19. Each artefact runs on its own isolated origin (`<uuid>.<artefact_host>`), and signing-in agents interact through an MCP server at `/mcp`. Normative security invariants live in `docs/project/guardrails.md`; user-facing guides live in `docs/`.

## Where to look

| Working on | Read |
|---|---|
| Shared technical kernel, config, CLI wiring, migrations, render host parsing | `docs/project/kernel.md` |
| Authentication, sessions, PATs, OAuth 2.1, SSO/SAML, render tickets | `docs/project/identity.md` |
| Per-artefact PostgreSQL DocumentDB schemas, roles, quotas, query engine | `docs/project/docdb.md` |
| Folders, artefacts, versions, shares, comments, templates, visitor files, exports | `docs/project/artefacts.md` |
| Isolated artefact origins, CSP, Host Shell APIs, WebSocket/CRDT, CDN host | `docs/project/renderer.md` |
| Streamable HTTP MCP server, tools, embedded companion skill | `docs/project/mcp.md` |
| Aggregate-only admin API, template catalogue, policy, quotas | `docs/project/admin.md` |
| React SPA, embedded templates, companion skill assets, public contracts | `docs/project/frontend.md` |
| Build, tests, lint, CI, Docker Compose, k3s, config, release scripts | `docs/project/workflows.md` |
| Immutable security invariants, sandbox rules, product guardrails | `docs/project/guardrails.md` |
| Go hexagonal/DDD conventions, templates, testing strategy | `docs/project/go-ddd/SKILL.md`, `docs/project/go-ddd/references/testing.md` |
| Maintaining and stamping these topology sheets with bolis | `docs/project/bolis/SKILL.md` |

## Main entrypoints

- CLI: `main.go` → `cmd/capsilo/root.go` (`serve`, `serve-backend`, `serve-frontend`, `migrate`, `rotate-master-key`)
- Composition roots: `internal/identity/init.go`, `internal/docdb/init.go`, `internal/artefacts/init.go`, `internal/renderer/init.go`, `internal/mcp/init.go`, `internal/admin/init.go`
- Embedded SPA: `web/embed.go`, routes `web/src/App.tsx`; config `internal/pkg/config/config.go`, sample `configs/config.example.yaml`; boundaries `.go-arch-lint.yml`

## Commands

- `make build-web` — build `web/dist` (required after `web/` changes)
- `make test-short` / `make test` — race unit tests / full tests with PostgreSQL testcontainers
- `make lint` — `go vet`, `golangci-lint`, `go-arch-lint`
- `npm --prefix tests/e2e-playwright test` — Playwright E2E (security invariants are immutable)
- `bash scripts/run-playwright-docker.sh` — E2E in official Playwright Docker image
- `bolis check --format md` — keep these topology docs fresh after structural changes
