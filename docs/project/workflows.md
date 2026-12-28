---
watches:
  - "Makefile"
  - "Dockerfile"
  - "docker-compose.yml"
  - "docker-compose.e2e.yml"
  - "configs/**"
  - "deploy/**"
  - "scripts/**"
  - ".github/workflows/**"
  - ".github/PULL_REQUEST_TEMPLATE.md"
  - ".githooks/**"
  - ".golangci.yml"
  - ".go-arch-lint.yml"
  - ".gitleaks.toml"
  - ".dockerignore"
  - "go.mod"
  - "go.sum"
ignore:
  - "deploy/nginx/e2e-certs/**"
  - "**/*_test.go"
  - "**/migrations/**"
  - "**/cdnlibs/**"
  - "**/node_modules/**"
  - "**/dist/**"
hash_mode: raw
code_hash: sha256:056e24db08135244406b0d6b8c4250c3701876a8d54a39399347805ed000c3ce
---
# Build, CI and deployment workflows

## Role
Documents the developer and deployment surfaces: Make targets, Docker image, Compose stacks, Kubernetes/k3s manifests, configuration samples, release scripts, and GitHub Actions CI.

## Key files
- Build/lint/test targets: `Makefile`
- Container build: `Dockerfile`, `.dockerignore`
- Local stacks: `docker-compose.yml`, `docker-compose.e2e.yml`
- Production examples: `deploy/docker-compose.prod.example.yml`, `deploy/caddy/Caddyfile.example`, `deploy/nginx/docker-compose.conf`, `deploy/nginx/docker-compose.e2e.conf`, `deploy/dex/config.yaml`
- k3s: `deploy/k3s/kustomization.yaml`, `backend-deployment.yaml`, `frontend-deployment.yaml`, `ingress-traefik.yaml`, `migrate-job.yaml`, `networkpolicy.yaml`, `postgres.yaml`, `configmap-secret.yaml`
- Config sample: `configs/config.example.yaml` (env vars use `CAPSILO_*`)
- Release scripts: `scripts/push-images-on-tag.sh`, `scripts/run-playwright-docker.sh`
- CI workflows: `.github/workflows/ci-and-release.yml`, `.github/workflows/codeql.yml`, `.github/workflows/auto-tag.yml`, `.github/workflows/dependabot-auto-merge.yml`
- Local docs freshness hook: `.githooks/pre-push` (enable with `git config core.hooksPath .githooks`)
- Architecture lint config: `.go-arch-lint.yml`; linter config: `.golangci.yml`; secret scan config: `.gitleaks.toml`

## Common commands
- SPA build: `make build-web` (`npm --prefix web run build`)
- Go checks: `go vet ./...`, `golangci-lint run ./...`, `go-arch-lint check`
- Tests: `make test-short` (race, no Docker), `make test` (testcontainers PostgreSQL), `npm --prefix tests/e2e-playwright test`
- E2E via Docker: `bash scripts/run-playwright-docker.sh [--security-only|--cross-browser]`
- Local release: `make release-images TAG=vX.Y.Z [ARGS="--dry-run --latest"]`

## CI and runtime wiring
- `ci-and-release.yml`: `verify` (bolis documentation freshness check, SPA build, Playwright typecheck, vet/unit, golangci-lint, go-arch-lint), `vulncheck` (govulncheck, npm audit, Trivy image scan), `templates-preview`, PostgreSQL integration/e2e-api, and Playwright E2E (manual dispatch, including immutable security invariants), then image publishing on tags. The bolis step installs the pinned v0.1.2 GitHub release package with the project's installer script, which verifies it against the release `SHA256SUMS`, and fails the PR on stale `docs/project/` sheets.
- `.githooks/pre-push` runs the same `bolis check --format md` before every push; it uses `bolis` on `PATH` (or `BOLIS_BIN`) and otherwise installs the pinned v0.1.2 release package into `$XDG_CACHE_HOME/capsilo` with the same installer. Enable it once per clone with `git config core.hooksPath .githooks`.
- Compose topology: `postgres` → `migrate` (provisions `capsilo_renderer`) → `backend` (`/api`, `/auth`, `/oauth`, `/mcp`, admin) and `frontend` (SPA, `/_r/*`, artefact hosts, CDN) plus `gateway` (Nginx) and optional Dex OIDC profile.
- Production/k3s keeps the same pod split and requires two domains (`app_host` and a separate registrable `artefact_host`), wildcard DNS/TLS for artefacts, and `CAPSILO_SECURITY__MASTER_KEY` kept outside the database backup.
- `CAPSILO_POSTGRES__FRONTEND_DSN` is mandatory for `serve-frontend`; migrations must run before rolling pods on upgrade (`docs/operations.md`).
- Public repos block `pull_request_target` by default; `.github/workflows/dependabot-auto-merge.yml` needs an active repository Actions policy allowing that event for its workflow path.

## Non-obvious gotchas
- Never run `docker compose down -v` on a developer's local stack; it deletes the PostgreSQL volume. After rebuilding `backend`/`frontend`, restart `gateway` to refresh container DNS.
- `.go-arch-lint.yml` enforces acyclic context boundaries; add imports only through allowed ports/bridges.
- `tests/e2e-playwright/specs/00-security-invariants.spec.ts` and the security invariants in `docs/project/guardrails.md` are immutable; CI runs them as a blocking gate.
- `tools/cdnlibs` builds vendored library bundles copied into `internal/pkg/cdnlibs`; they are ignored from doc hashes but must stay in sync for template exports/import maps.
- Generated nginx e2e certificates and generated `web/dist` are local/test artifacts, not source contracts.
