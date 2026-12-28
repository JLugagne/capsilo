# Contributing to Capsilo

Thank you for your interest in contributing to Capsilo!

## Scope & Before You Start

Capsilo is maintained on personal time with an intentional, security-first scope. Before investing significant effort in a new feature or architectural change:

1. Check [docs/roadmap.md](docs/roadmap.md) to see what is done, deferred, or explicitly **dropped** (for example, in-artefact AI, declared egress connectors, and allow-listed embedding).
2. Open a [feature request issue](.github/ISSUE_TEMPLATE/feature_request.yml) first so we can agree on scope, security impact, and design before you open a large pull request.

Small bug fixes, documentation improvements, and targeted test additions are welcome as pull requests directly.

For security vulnerabilities, **do not open a public issue or PR** — follow [SECURITY.md](SECURITY.md).

## Architecture Overview

Capsilo is written in Go **1.27** with an embedded **React** SPA and **PostgreSQL 19**. The backend follows hexagonal DDD (`go-ddd`) with strictly enforced bounded-context boundaries defined in `.go-arch-lint.yml`:

```
identity    docdb
    \        /
    artefacts
     /      \
renderer    mcp
```

- `internal/pkg` — shared technical kernel (config, crypto, PostgreSQL pool, migrations, HTTP helpers, `renderhost`)
- `internal/identity` — SSO (OIDC & SAML 2.0), sessions, OAuth 2.1 + PKCE, PATs, render tickets
- `internal/docdb` — per-artefact isolated PostgreSQL schemas/roles and quota trigger enforcement
- `internal/artefacts` — folders, artefacts, versions, blobs, shares, anti-IDOR RBAC, templates, visitor files, events
- `internal/renderer` — isolated per-artefact origins, `cdn.<artefact_host>` static library host, `/_r/*` Host Shell APIs, WebSocket hub
- `internal/mcp` — Streamable HTTP MCP server (`/mcp`, 65 tools)
- `internal/admin` — aggregates-only admin console endpoints (no content access)
- `web/` — embedded React + TypeScript + CodeMirror 6 SPA (built into `web/dist` via `//go:embed`)
- `templates/` — 25 embedded built-in starter templates

Run `go-arch-lint check` (also included in `make lint`) whenever you add or move imports across layers or bounded contexts.

## Security Guardrails (Read First)

Before modifying any auth, rendering, CSP, cookie, upload, export, MCP, database role, or SPA frame code, read **[docs/project/guardrails.md](docs/project/guardrails.md)** and **[docs/architecture-security.md](docs/architecture-security.md)**.

Non-negotiable rule:

- **`tests/e2e-playwright/specs/00-security-invariants.spec.ts` is IMMUTABLE.** Never delete it, remove assertions, add `.skip`/`.fixme`, or relax expected status codes or regexes. If a change breaks it, the code change is wrong — fix the code, not the test.
- Changes affecting security boundaries listed in `docs/project/guardrails.md` require explicit written confirmation from the maintainer.
- CI runs `00-security-invariants.spec.ts` as a blocking gate on every PR, `main` push, and `v*` tag.

## Local Development

### Prerequisites

- Go **1.27** (`go.mod`)
- Node.js & npm (for `web/`, `tests/templates-preview/`, and `tests/e2e-playwright/`)
- Docker & Docker Compose (for PostgreSQL 19 testcontainers and E2E stacks)
- `golangci-lint`, `go-arch-lint`, and `goimports` (for linting and formatting)

### Running Locally

Enable the local pre-push documentation freshness hook once per clone:

```bash
git config core.hooksPath .githooks
```

The hook runs `bolis check --format md` and blocks pushes when `docs/project/` is stale; when bolis is not installed it installs the pinned v0.1.2 release package from https://github.com/JLugagne/bolis (the same package CI uses). See `docs/project/INDEX.md` for how to update and stamp the sheets.

Start the local Compose stack (app on `http://app.localhost:8080`, artefacts on `http://<uuid>.usercontent.localhost:8080`, MCP on `http://localhost:8080/mcp`):

```bash
docker compose up -d --build
```

To test OIDC locally with Dex:

```bash
CAPSILO_AUTH__OIDC__ENABLED=true docker compose --profile oidc up -d --build
```

## Verification Commands

Run the checks relevant to your change before opening a pull request:

```bash
# 1. Build the embedded React SPA (required if web/ changed)
make build-web

# 2. Format Go code
make fmt

# 3. Static analysis & architecture boundary check (go vet + golangci-lint + go-arch-lint)
make lint

# 4. Unit tests (-race, no Docker required)
make test-short

# 5. Full Go test suite (unit + PostgreSQL 19 integration tests via testcontainers)
make test

# 6. Template preview suite (renders built-in starters against a stubbed runtime, no Docker)
npm --prefix tests/templates-preview ci && npm --prefix tests/templates-preview test

# 7. Playwright E2E suite over HTTPS (mirrors the production two-host topology)
bash tests/e2e-playwright/scripts/gen-e2e-certs.sh
docker compose -f docker-compose.yml -f docker-compose.e2e.yml up -d --build
E2E_APP_URL=https://app.example.com:8443 E2E_GATEWAY_PORT=8443 \
  npm --prefix tests/e2e-playwright test
```

> **Note:** Never run `docker compose down -v` on a local development stack if you want to preserve its PostgreSQL data volume. After rebuilding `backend` or `frontend`, run `docker compose restart gateway` so Nginx refreshes container DNS.

## Pull Request Guidelines

- Keep PRs focused and reasonably small; avoid unrelated refactors.
- Include unit or integration tests for behavioral changes (following the repo's test conventions and sibling `*test` contract packages).
- Do not touch `tests/e2e-playwright/specs/00-security-invariants.spec.ts`.
- Ensure all CI checks pass and complete the checklist in `.github/PULL_REQUEST_TEMPLATE.md`.
- If you add or change an MCP tool or browser SDK feature, check whether `docs/mcp-and-artefacts.md` and `skills/capsilo-mcp/` need updating.

## Licensing

By contributing to Capsilo, you agree that your contributions will be licensed under the **GNU Affero General Public License v3.0 (GNU AGPL-3.0)**, as set forth in [LICENSE](LICENSE).
