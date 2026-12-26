#!/usr/bin/env bash
# Run the Playwright test suites inside the official Playwright Docker image
# (no local Chromium or OS browser dependencies required).
#
# Usage:
#   ./scripts/run-playwright-docker.sh                     # Start e2e stack & run full e2e-playwright suite
#   ./scripts/run-playwright-docker.sh --security-only     # Run only 00-security-invariants.spec.ts
#   ./scripts/run-playwright-docker.sh --cross-browser     # Run critical specs on Firefox & WebKit
#   ./scripts/run-playwright-docker.sh --templates         # Run tests/templates-preview (no compose stack)
#   ./scripts/run-playwright-docker.sh --all               # Run templates-preview + full e2e-playwright
#   ./scripts/run-playwright-docker.sh --no-up -- specs/06-presigned-uploads.spec.ts
set -euo pipefail

REPO_ROOT="$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$REPO_ROOT"

MODE="e2e" # e2e | security | cross | templates | all
DO_UP=1
DO_BUILD=1
DO_DOWN=0
EXTRA_ARGS=()

usage() {
  cat <<'EOF'
Run Capsilo Playwright suites inside Docker.

Usage:
  scripts/run-playwright-docker.sh [options] [-- <extra playwright args>]

Options:
  --security-only   Run only specs/00-security-invariants.spec.ts
  --cross-browser   Run critical specs on Firefox and WebKit (via loopback CONNECT proxy)
  --templates       Run tests/templates-preview (does not start docker compose)
  --all             Run tests/templates-preview and the full e2e-playwright suite
  --no-up           Assume the e2e docker compose stack is already running
  --no-build        Start docker compose without --build
  --down            Run 'docker compose down' (preserves pgdata volume) on exit
  -h, --help        Show this help message

Environment:
  PLAYWRIGHT_IMAGE  Override Docker image (default: mcr.microsoft.com/playwright:v<lockfile-ver>-noble)
  E2E_APP_URL       Override app URL (default: https://app.example.com:8443)
  E2E_GATEWAY_PORT  Override gateway port (default: 8443)
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --security-only) MODE="security"; shift ;;
    --cross-browser) MODE="cross"; shift ;;
    --templates)     MODE="templates"; shift ;;
    --all)           MODE="all"; shift ;;
    --no-up)         DO_UP=0; shift ;;
    --no-build)      DO_BUILD=0; shift ;;
    --down)          DO_DOWN=1; shift ;;
    -h|--help)       usage; exit 0 ;;
    --)              shift; EXTRA_ARGS+=("$@"); break ;;
    *)               EXTRA_ARGS+=("$1"); shift ;;
  esac
done

command -v docker >/dev/null 2>&1 || { echo "error: docker is required" >&2; exit 1; }

resolve_playwright_version() {
  local suite_dir="$1"
  local ver=""
  if [[ -f "$suite_dir/package-lock.json" ]]; then
    ver="$(awk '
      /"node_modules\/@playwright\/test"[[:space:]]*:/ { in_pkg=1; next }
      in_pkg && /"version"[[:space:]]*:/ {
        gsub(/^[^:]*:[[:space:]]*"|".*$/, "")
        print
        exit
      }
      in_pkg && /\}/ { in_pkg=0 }
    ' "$suite_dir/package-lock.json")"
  fi
  if [[ -z "$ver" && -f "$suite_dir/package.json" ]]; then
    ver="$(sed -nE 's/.*"@playwright\/test"[[:space:]]*:[[:space:]]*"[^0-9]*([0-9]+\.[0-9]+\.[0-9]+)".*/\1/p' "$suite_dir/package.json" | head -n1)"
  fi
  if [[ -z "$ver" ]]; then
    echo "error: could not detect @playwright/test version in $suite_dir" >&2
    exit 1
  fi
  printf '%s' "$ver"
}

image_for_suite() {
  local suite_dir="$1"
  if [[ -n "${PLAYWRIGHT_IMAGE:-}" ]]; then
    printf '%s' "$PLAYWRIGHT_IMAGE"
    return
  fi
  local ver
  ver="$(resolve_playwright_version "$suite_dir")"
  printf 'mcr.microsoft.com/playwright:v%s-noble' "$ver"
}

COMPOSE_CMD=(docker compose -f docker-compose.yml -f docker-compose.e2e.yml)
STARTED_STACK=0

cleanup() {
  if [[ "$DO_DOWN" -eq 1 && "$STARTED_STACK" -eq 1 ]]; then
    echo "==> Stopping e2e Docker Compose stack (preserving volumes)..."
    "${COMPOSE_CMD[@]}" down || true
  fi
}
trap cleanup EXIT

start_e2e_stack() {
  bash tests/e2e-playwright/scripts/gen-e2e-certs.sh

  if [[ "$DO_UP" -eq 1 ]]; then
    echo "==> Starting HTTPS e2e Docker Compose stack..."
    if [[ "$DO_BUILD" -eq 1 ]]; then
      "${COMPOSE_CMD[@]}" up -d --build
      # Refresh Nginx upstream DNS after rebuilding backend/frontend containers.
      "${COMPOSE_CMD[@]}" restart gateway
    else
      "${COMPOSE_CMD[@]}" up -d
    fi
    STARTED_STACK=1
  fi

  local port="${E2E_GATEWAY_PORT:-8443}"
  echo "==> Waiting for backend (:8081) and gateway (app.example.com:${port}) /readyz..."
  local ready=0
  for _ in $(seq 1 45); do
    if curl -sf http://127.0.0.1:8081/readyz >/dev/null \
      && curl -fsk --resolve "app.example.com:${port}:127.0.0.1" "https://app.example.com:${port}/readyz" >/dev/null; then
      ready=1
      break
    fi
    sleep 2
  done
  if [[ "$ready" -ne 1 ]]; then
    echo "error: e2e stack failed to become ready in time" >&2
    "${COMPOSE_CMD[@]}" logs --tail=100 >&2 || true
    exit 1
  fi
  echo "==> Stack ready."
}

run_templates_preview() {
  local img
  img="$(image_for_suite "$REPO_ROOT/tests/templates-preview")"
  echo "==> Running tests/templates-preview in $img..."
  docker run --rm \
    --ipc=host \
    -u "$(id -u):$(id -g)" \
    -e HOME=/tmp \
    -e npm_config_cache=/tmp/.npm \
    -v "$REPO_ROOT:/repo" \
    -w /repo/tests/templates-preview \
    "$img" \
    bash -c 'set -euo pipefail; [ -d node_modules/@playwright/test ] || npm ci; npx playwright test "$@"' -- "$@"
}

run_e2e_playwright() {
  local img
  img="$(image_for_suite "$REPO_ROOT/tests/e2e-playwright")"
  local app_url="${E2E_APP_URL:-https://app.example.com:8443}"
  local gw_port="${E2E_GATEWAY_PORT:-8443}"

  test -f tests/e2e-playwright/specs/00-security-invariants.spec.ts
  if grep -Eq '\.(skip|fixme)\s*\(' tests/e2e-playwright/specs/00-security-invariants.spec.ts; then
    echo "error: immutable 00-security-invariants.spec.ts must not contain .skip or .fixme" >&2
    exit 1
  fi

  echo "==> Running tests/e2e-playwright in $img..."
  local docker_env=(
    -e HOME=/tmp
    -e npm_config_cache=/tmp/.npm
    -e E2E_APP_URL="$app_url"
    -e E2E_GATEWAY_PORT="$gw_port"
  )
  if [[ -n "${E2E_BROWSERS:-}" ]]; then
    docker_env+=(-e E2E_BROWSERS="$E2E_BROWSERS")
  fi
  if [[ -n "${E2E_LOOPBACK_PROXY_PORT:-}" ]]; then
    docker_env+=(-e E2E_LOOPBACK_PROXY_PORT="$E2E_LOOPBACK_PROXY_PORT")
  fi
  docker run --rm \
    --network host \
    --ipc=host \
    -u "$(id -u):$(id -g)" \
    "${docker_env[@]}" \
    -v "$REPO_ROOT/tests/e2e-playwright:/work" \
    -w /work \
    "$img" \
    bash -c 'set -euo pipefail; [ -d node_modules/@playwright/test ] || npm ci; npx playwright test --config playwright.config.ts "$@"' -- "$@"
}

case "$MODE" in
  templates)
    run_templates_preview "${EXTRA_ARGS[@]}"
    ;;
  security)
    start_e2e_stack
    run_e2e_playwright specs/00-security-invariants.spec.ts "${EXTRA_ARGS[@]}"
    ;;
  cross)
    start_e2e_stack
    E2E_BROWSERS="${E2E_BROWSERS:-firefox,webkit}" run_e2e_playwright \
      specs/00-security-invariants.spec.ts \
      specs/01-auth-and-navigation.spec.ts \
      specs/16-public-password.spec.ts \
      specs/38-export.spec.ts \
      specs/39-public-password-remember.spec.ts \
      "${EXTRA_ARGS[@]}"
    ;;
  e2e)
    start_e2e_stack
    run_e2e_playwright "${EXTRA_ARGS[@]}"
    ;;
  all)
    run_templates_preview
    start_e2e_stack
    run_e2e_playwright "${EXTRA_ARGS[@]}"
    ;;
esac
