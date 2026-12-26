# Changelog

All notable changes to Capsilo are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- **Dependabot cooldown & auto-merge** (`.github/dependabot.yml`, `.github/workflows/dependabot-auto-merge.yml`): 3-day cooldown (`cooldown.default-days: 3`) on routine version updates across Go modules, web/e2e/templates-preview/cdnlibs npm workspaces, GitHub Actions, and Docker, with immediate (0-day) CVE/security updates, Conventional Commit messages, and automatic squash auto-merge once required CI checks pass (holding non-security major bumps and `tools/cdnlibs` for manual review).
- **Auto-tag workflow** (`.github/workflows/auto-tag.yml`): after a green `CI & Publish GHCR` run on `main`, derives the next semantic version from conventional commits since the last `v*` tag, pushes the tag, creates a GitHub Release with generated notes, and dispatches the release pipeline for it.

### Changed
- Dependency refresh: Go toolchain `1.27.5`, `pgx/v5` `5.14.1`, SPA dependencies (including `@fontsource-variable/geist` 6, Vite 8.4.6, Lucide React 1.96), and embedded CDN libraries — notably **Apache Arrow 17.0.0 → 21.2.0**, plus DOMPurify 3.5.2, html2canvas-pro 2.7.0, Lucide 1.96.0, marked 18.4.4, Shiki 4.8.2 and Three.js 0.188.0. Embedded CDN bundles, `Dockerfile` `ARROW_VERSION`, docs and third-party notices were regenerated/updated accordingly.
- PostgreSQL runtime and test containers bumped from `18-alpine` to `19-alpine` across Compose, k3s, docs and integration tests.
- CI actions updated to `golangci-lint-action` v10.0.0 (linter v2.16.0) and `setup-qemu-action` v4.4.0.

### Security
- `tools/cdnlibs` npm overrides pin patched transitive packages (`nanoid`, `lodash-es`, `image-size`, `katex`) so `npm audit` reports zero vulnerabilities.

### Fixed
- Aligned the Go API containment test with the renderer's fail-closed tab-token rule: a token bound to another artefact is rejected with `401` even on public artefacts, while anonymous access without a token still works.

## [1.0.0] - 2026-12-26

Initial release of **Capsilo** under **GNU AGPL-3.0** (formerly developed as Open-Artefacts), establishing the v1.0 SemVer compatibility contract (`docs/operations.md`).

### Added
- **Capsilo rebrand**: renamed repository, container image (`ghcr.io/jlugagne/capsilo`), CLI binary (`capsilo`), environment variable prefix (`CAPSILO_*`), PostgreSQL roles/database (`capsilo`, `capsilo_renderer`, `capsilo_admin`, `capsilo_data_quota:<id>`), cookies (`capsilo_session`, `__Secure-capsilo_unlock`, `capsilo_oidc_flow`, `capsilo_saml_flow`), preview fragment (`#capsilo-preview=`), Prometheus metrics (`capsilo_*`), extra libs path (`/usr/share/capsilo/libs`), and companion MCP skill (`capsilo-mcp`).
- **Multi-IdP OIDC compatibility & Pocket ID guide**: public PKCE client support (`AuthStyleInParams`), nested dot-path `groups_claim` lookup (e.g. Keycloak `realm_access.roles`), literal flat claim precedence (e.g. Zitadel `urn:zitadel:iam:org:project:roles`), map/object/string group parsing, display-name fallbacks, and strict `email_verified: false` rejection across `id_token` and `/userinfo`, documented in `docs/sso-providers.md` (Pocket ID, Keycloak, Authentik, Zitadel, Authelia, Entra ID, Okta, Dex).
- **Multi-arch Docker images (`linux/amd64`, `linux/arm64`)**: cross-compilation in `Dockerfile` and QEMU/Buildx publishing in `.github/workflows/ci-and-release.yml`, with real DuckDB-WASM/Pyodide licenses and `KaTeX-OFL.txt` bundled.
- **Zero-dependency Prometheus `/metrics` endpoint**: internal-only listener configured via `CAPSILO_SERVER__METRICS_ADDR` exposing HTTP request metrics (route-template labels only, SSE/WS-safe) and `pgxpool` connection stats.
- **Atomic master key rotation CLI (`capsilo rotate-master-key`)**: re-encrypts all `docdb_schemas.encrypted_password` rows under a new `CAPSILO_SECURITY__MASTER_KEY` inside a single PostgreSQL transaction (supporting legacy pre-HKDF and `v2:` ciphertexts).
- **Cross-browser Playwright E2E support**: loopback HTTPS CONNECT proxy for Firefox and WebKit (`./scripts/run-playwright-docker.sh --cross-browser`).
- **Production Docker Compose deployment example**: `deploy/docker-compose.prod.example.yml` with internal-only PostgreSQL 18, `migrate`, `backend`, least-privilege `frontend`, and Caddy (`deploy/caddy/Caddyfile.example`) configured for DNS-01 wildcard TLS, cookie stripping on artefact/CDN hosts, and access-log suppression on `/t/` and `/api/v1/uploads/`, plus `docs/production-docker-compose.md`.
- **Operations guide (`docs/operations.md`)**: v1.0 SemVer compatibility contract, PostgreSQL backup & restore (`roles.sql` + `pg_dump -Fc` + `CAPSILO_SECURITY__MASTER_KEY`), `v0.29.x` → `v1.0.0` upgrade checklist, `rotate-master-key` runbook, and `/metrics` observability guide.
- **Core platform (carried forward into `v1.0.0`)**: cross-site per-artefact origin sandbox with immutable Playwright security invariants, 6-bounded-context Go 1.27 backend (`identity`, `docdb`, `artefacts`, `renderer`, `mcp`, `admin`), embedded React/CodeMirror 6 studio, 25 built-in offline templates, isolated PostgreSQL 18 DocumentDB, visitor file uploads, full-text search, threaded comments & change requests, real-time Yjs co-editing & presence, vanity slugs, password-protected public links, template gallery & upgrades, examples folder, aggregates-only admin console, and 65 MCP tools (`/mcp`).

### Fixed
- **Cross-browser downloads in Firefox & WebKit**: client-side PDF/PPTX exports, `window.artefactFiles.download`, and `motion.js` WebM exports now transfer bytes over the authenticated `MessageChannel` to the Host Shell (strictly validated for size, magic header / safe MIME allowlist, sanitized filename, and rate limit) so downloads work in Chromium, Firefox, and WebKit without relaxing the parent SPA's `frame-src` CSP.
- **Docker Playwright runner**: restart `gateway` after `--build` in `scripts/run-playwright-docker.sh` so Nginx refreshes upstream container IPs.

### Changed
- Documentation accuracy updates: `docs/architecture-security.md` updated to the 6-bounded-context architecture (`internal/admin`), 65 MCP tools, and CI `security-invariants` gate on PRs, `main`, and `v*` tags; `docs/mcp-and-artefacts.md` updated to 65 MCP tools; `README.md` refreshed for v1.0.0 with architecture diagram and badges.

## [0.30.0] - 2026-12-26

### Added
- AGPL-3.0 open-source release preparation: `LICENSE`, `CONTRIBUTING.md`, `SECURITY.md`, `THIRD_PARTY_NOTICES.md`, `.gitleaks.toml`, GitHub issue/PR templates, and `deploy/k3s/secrets.example.yaml`.
- Docker-based Playwright runner (`scripts/run-playwright-docker.sh`).
- Blocking `security-invariants` CI job running `00-security-invariants.spec.ts` on pull requests, `main`, and `v*` tags.
- Database migration `00008_auth_expiry_indexes.sql` for authentication expiry cleanup performance.
- Apache Arrow `NOTICE.txt` bundled with embedded CDN libraries.

### Security
- Deep security audit hardening across `identity`, `artefacts`, `docdb`, `renderer`, `mcp`, `admin`, and `web`.
- Fixed `search_path` hardening on `artefacts_visitor_files_bytes` (`00031_visitor_files_bytes_search_path.sql`).
- Tightened `VerifyFrontendRoleLeastPrivilege` startup checks and `deploy/k3s/networkpolicy.yaml` / deployment security contexts.
- Hardened Nginx configs (`deploy/nginx/docker-compose.conf`, `deploy/nginx/docker-compose.e2e.conf`) and `web/embed.go` headers.
- Enforced `validateMasterKey` refusal of the example key when `auth.dev_login_enabled` is `false`.

## [0.29.0] - 2026-12-19

### Changed
- Refreshed dependency lockfiles and upgraded Alpine base image (`3.24` → `3.25`), Go modules, web SPA dependencies, `cdnlibs`, Playwright E2E dependencies, and `templates-preview` dependencies.
- Rebuilt embedded CDN library assets, SPA bundle, and updated docs (`runtime-libraries.md`, `architecture-security.md`, `mcp-and-artefacts.md`, `roadmap.md`).

## [0.28.0] - 2026-12-19

### Added
- Live artefact list updates pushed to the dashboard over SSE via PostgreSQL `LISTEN/NOTIFY` (`artefact` changes, folders, shares, slugs, public passwords, examples).
- Code and security review template enhancements: multi-excerpt findings, anchored threads, and nested replies.

## [0.27.1] - 2026-12-19

### Added
- Code excerpts and interactive sample persistence in the code and security review template (auto-saves on first editor interaction so comments, votes, and deletes persist).
- Dashboard now opens artefacts in an isolated tab by default.

## [0.27.0] - 2026-12-19

### Added
- Built-in code and security review template (`templates/review/`), bringing the built-in template catalogue to 25 starters.

[Unreleased]: https://github.com/JLugagne/capsilo/compare/v1.0.0...HEAD
[1.0.0]: https://github.com/JLugagne/capsilo/releases/tag/v1.0.0
[0.30.0]: https://github.com/JLugagne/capsilo/compare/v0.29.0...v0.30.0
[0.29.0]: https://github.com/JLugagne/capsilo/compare/v0.28.0...v0.29.0
[0.28.0]: https://github.com/JLugagne/capsilo/compare/v0.27.1...v0.28.0
[0.27.1]: https://github.com/JLugagne/capsilo/compare/v0.27.0...v0.27.1
[0.27.0]: https://github.com/JLugagne/capsilo/compare/v0.26.0...v0.27.0
