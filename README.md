<p>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/logo.svg" />
    <img alt="Capsilo logo" src="docs/assets/logo.svg" width="56" height="56" />
  </picture>
</p>

# Capsilo

[![Release](https://img.shields.io/github/v/release/JLugagne/capsilo)](https://github.com/JLugagne/capsilo/releases/latest)
[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](go.mod)
[![Docker Multi-Arch](https://img.shields.io/badge/Docker-amd64%20%7C%20arm64-2496ED?logo=docker&logoColor=white)](https://github.com/JLugagne/capsilo/pkgs/container/capsilo)
[![CI](https://github.com/JLugagne/capsilo/actions/workflows/ci-and-release.yml/badge.svg)](https://github.com/JLugagne/capsilo/actions/workflows/ci-and-release.yml)

**Own your AI-generated artefacts — no vendor lock-in, free to use your favorite coding agent.**

Stop locking dashboards, RFCs, slide decks, whiteboards, and prototypes inside a single AI provider's chat UI. **Capsilo** gives any **MCP-compatible coding agent** (Claude Code, Cursor, Codex, Windsurf, or your own) a self-hosted place to publish, version, and share interactive web artefacts with your team — on your infrastructure, under your SSO, with strict cross-site sandboxing.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/demo-dark.gif" />
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/demo.gif" />
    <img src="docs/assets/demo.gif" alt="Capsilo demo — dashboard, sandboxed viewer, sharing, built-in studio, and DocumentDB-backed kanban" width="100%" />
  </picture>
</p>

## How it fits your workflow

1. **Use any coding agent you love** — connect Claude Code, Cursor, or any MCP client to `/mcp` and switch models or tools anytime without losing your artefacts.
2. **Keep full control & share one link** — everything lives in your PostgreSQL database behind your SSO (or password-protected links), with live DocumentDB storage, pinned comments, and change requests.
3. **Iterate freely** — edit directly in the built-in web studio, or let *any* connected agent read comments/change requests and ship the next version.

## Why Capsilo?

- **Zero vendor lock-in (MCP-first)** — authenticated `/mcp` server (**65 tools**) + bundled `capsilo-mcp` skill; create an artefact with one agent, iterate on it with another, or edit it yourself.
- **True cross-site origin sandboxing** — every artefact runs on its own `<uuid>.<artefact domain>` origin on a separate registrable domain from the app, proven by immutable Playwright E2E security tests.
- **No build step required** — publish HTML/JS/CSS or `.tsx`/`.jsx`/`.ts` (bundled in-memory with esbuild, no Node runtime) and edit live in the embedded React/CodeMirror studio.
- **Isolated PostgreSQL 18 DocumentDB & visitor files** — per-artefact schema/role isolation, collection access policies, sniffed file uploads, and shared size quotas.
- **Ready for real teams & homelabs** — OIDC (Pocket ID, Keycloak, Authentik, Zitadel, Authelia, Entra ID, Okta, Dex) & SAML 2.0, anti-IDOR sharing, password-protected links, and cross-browser PDF/PPTX export.
- **Single self-hosted binary** — Go 1.27 + embedded React SPA + PostgreSQL 18, multi-arch (`amd64` / `arm64`), licensed under **GNU AGPL-3.0**.

## 25 Offline Starter Templates

Every template runs offline with zero external URLs, no `eval`, and no HTML injection — see [docs/features.md](docs/features.md#templates-libraries--exports) for the full list:

- **Docs & Presentations**: `document`, `presentation`, `motion`, `scrolly`, `postmortem`, `adr`, `tutorial`, `quiz`, `review`, `blank`
- **Whiteboards & Diagrams**: `whiteboard` (Yjs), `mindmap` (Yjs), `roadmap` (Gantt)
- **Team Collaboration**: `kanban`, `poll`, `retro`, `availability`, `okr`, `status`
- **Data & Dev Tools**: `app-db`, `csv` (DuckDB-WASM), `sheet`, `calculator`, `openapi`, `notebook`

## Quick Start

```bash
git clone https://github.com/JLugagne/capsilo.git
cd capsilo
docker compose up -d --build
```

Open `http://app.localhost:8080/` (dashboard), `http://localhost:8080/mcp` (MCP endpoint), or add `CAPSILO_AUTH__OIDC__ENABLED=true docker compose --profile oidc up -d --build` for local Dex SSO.  
Artefacts render on `http://<uuid>.usercontent.localhost:8080/` (`*.localhost` resolves to loopback automatically).

Deploying for real? Use [Production Docker Compose](docs/production-docker-compose.md) (Caddy DNS-01 wildcard TLS / Traefik) or [Kubernetes / k3s](docs/deployment-k3s.md).

## Architecture at a Glance

```mermaid
flowchart LR
    Browser["Browser / AI Agent (MCP)"] --> Edge["Reverse Proxy (Caddy / Traefik / Nginx)"]

    subgraph App["App origin — app.example.com"]
        SPA["SPA Dashboard, Viewer & Studio"]
        API["Control Plane API, SSO/SAML & /mcp"]
        Shell["Host-Shell Bridge (/_r/*)"]
    end

    subgraph Sandbox["Artefact site — *.u.example-usercontent.net"]
        Frame["Sandboxed iframe (uuid.u.example-usercontent.net)"]
        CDN["Static Library CDN (cdn.u.example-usercontent.net/libs/)"]
    end

    Edge -->|"/api, /auth, /oauth, /mcp"| Backend["backend pod (serve-backend)"]
    Edge -->|"SPA, /_r/*, *.artefact, cdn.*"| Frontend["frontend pod (serve-frontend, least-privilege PG)"]
    Backend --> PG[("PostgreSQL 18 (public + art_* schemas)")]
    Frontend --> PG
    SPA --- Frame
    Frame ---|"private MessageChannel"| Shell
    Frame -.->|"GET/HEAD /libs/*"| CDN
```

- **Cross-site isolation**: no app cookies, no parent DOM, and no `/api/v1/*` access from inside any artefact.
- **Least-privilege split**: `serve-frontend` connects as `capsilo_renderer` (zero access to sessions, PATs, OAuth tokens, shares, or DDL), while `serve-backend` owns the control plane and `/mcp`.
- **Single database**: PostgreSQL 18 stores app state, deduplicated blobs, visitor files, and isolated `art_<id>` DocumentDB schemas.

## Documentation

| Guide | What's inside |
|---|---|
| [Features Reference](docs/features.md) | Complete breakdown of studio, sandbox, DocumentDB, exports, templates, MCP, and admin |
| [Architecture & Security](docs/architecture-security.md) | `go-ddd` layout, origin isolation, pod split, anti-IDOR, PG quotas, CSP |
| [SSO Providers](docs/sso-providers.md) | OIDC setup (Pocket ID, Keycloak, Authentik, Zitadel, Authelia, Entra ID, Okta, Dex) & SAML 2.0 |
| [Authentik SSO](docs/authentik-sso.md) | Detailed Authentik OIDC & SAML 2.0 setup and troubleshooting |
| [Production Docker Compose](docs/production-docker-compose.md) | Single-host production stack with Caddy wildcard TLS and Traefik alternative |
| [Kubernetes / k3s Deployment](docs/deployment-k3s.md) | GHCR images, wildcard certs, Traefik IngressRoutes, scaling |
| [Operations Guide](docs/operations.md) | v1.0 SemVer contract, backup/restore, upgrades, `rotate-master-key`, `/metrics`, local releases |
| [MCP, Browser SDK & Skill](docs/mcp-and-artefacts.md) | Claude Code / Cursor setup, 65 MCP tools, `window.artefactDB` / `artefactFiles` / `__artefact` |
| [Roadmap](docs/roadmap.md) | Implemented, deferred, and explicitly out-of-scope items |
| [Changelog](CHANGELOG.md) | Release history and upgrade notes |

## Development & Testing

```bash
make build-web                                      # Build embedded React SPA
make test-short                                     # Unit tests (-race, no Docker)
make lint                                           # go vet + golangci-lint + go-arch-lint
./scripts/run-playwright-docker.sh                  # Full Chromium E2E suite over HTTPS
./scripts/run-playwright-docker.sh --cross-browser  # Firefox + WebKit security & core suite
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for architecture boundaries, full test commands, and PR guidelines.

## Project Status, Security & License

- **Active personal project** maintained on best-effort time with a security-first, explicit scope — see [docs/roadmap.md](docs/roadmap.md).
- **Security**: report vulnerabilities privately via [SECURITY.md](SECURITY.md) (never in public issues).
- **Contributing**: open an issue before large features; read [CONTRIBUTING.md](CONTRIBUTING.md) first.
- **License**: **GNU AGPL-3.0-or-later** — see [LICENSE](LICENSE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
