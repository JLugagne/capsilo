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
  - "deploy/nginx/e2e-certs/**"
  - "web/tsconfig.tsbuildinfo"
  - "*.local.yaml"
  - ".env"
  - "opencode.json"
  - "sbxenv.yaml"
  - ".sbx-gh-auth.json"
  - "bin/**"
hash_mode: paths
code_hash: sha256:e26c328b990e248e4da4050537e41b478da58ec6f4c40da35e6912d324bcf661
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

## Using this folder (no bolis skill required)

1. Read this index, then only the 1–2 sheets matching your task; they list key files, public contracts, wiring and gotchas.
2. Check normative rules in `docs/project/guardrails.md`, architecture in `docs/architecture-security.md`, Go conventions in `docs/project/go-ddd/SKILL.md`.
3. After changing topology, public contracts or cited paths, run `bolis check --format md` (pre-push hook does it too). Review stale sheets with `bolis diff docs/project/<sheet>.md`, update them, then `bolis stamp docs/project/<sheet>.md`. No bolis binary? The hook installs the pinned v0.1.2 release package from https://github.com/JLugagne/bolis automatically (the same package CI uses), or set `BOLIS_BIN` to an existing binary.

## Entrypoints and commands

- CLI: `main.go` → `cmd/capsilo/root.go` (`serve`, `serve-backend`, `serve-frontend`, `migrate`, `rotate-master-key`); composition roots `internal/*/init.go`; SPA `web/embed.go`; config `internal/pkg/config/config.go`, `configs/config.example.yaml`
- `make build-web` (after `web/` changes), `make test-short` / `make test`, `make lint`
- E2E: `npm --prefix tests/e2e-playwright test` or `bash scripts/run-playwright-docker.sh`
