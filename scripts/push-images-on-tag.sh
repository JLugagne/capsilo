#!/usr/bin/env bash
# Build and push the release container image for a git tag, without GitHub Actions.
#
# This is the local replacement for the publish-ghcr job in
# .github/workflows/ci-and-release.yml when CI minutes are unavailable. It mirrors
# that job: ONE image (backend, frontend and migrate all run the same binary),
# linux/amd64 by default, VERSION set to the tag name, and the semver,
# major.minor and sha- tags produced by docker/metadata-action on a v* tag push.
#
# .dockerignore excludes .git, so the version cannot be derived inside the image
# build: it is passed with --build-arg VERSION=<tag>. buildinfo.Version() strips
# the leading "v" at runtime, so the binary reports e.g. 0.21.0.
#
# Usage:
#   scripts/push-images-on-tag.sh [OPTIONS] [TAG]
#
# If TAG is omitted, the tag pointing exactly at HEAD is used. The tag must
# already exist; this script never creates, moves or deletes tags.
#
# Authentication: run "docker login ghcr.io" once with a PAT that has the
# write:packages scope (the pull-only token described in docs/deployment-k3s.md
# is not enough). Alternatively set CAPSILO_REGISTRY_USER and CAPSILO_REGISTRY_TOKEN.
#
# Environment overrides:
#   CAPSILO_IMAGE          Full image reference (default ghcr.io/jlugagne/capsilo)
#   CAPSILO_PLATFORMS      Comma-separated platforms (default linux/amd64)
#   CAPSILO_DOCKERFILE     Dockerfile path (default Dockerfile)
#   CAPSILO_BUILD_CONTEXT  Build context (default .)
#   CAPSILO_REGISTRY_USER  Username for an optional non-interactive docker login
#   CAPSILO_REGISTRY_TOKEN Token for that login; never printed or logged
#
# Options:
#   -n, --dry-run       Print every command without building or pushing.
#   -y, --yes           Skip the confirmation prompt.
#       --latest        Also publish the "latest" tag. CI does not do this on tag
#                       pushes, but deploy/k3s/*.yaml pin ":latest", so pass this
#                       flag when a release should roll out to the cluster.
#       --skip-verify   Skip the local verification battery.
#       --allow-dirty   Allow uncommitted tracked changes. For local testing
#                       only: never use it for a real release.
#       --with-e2e      Also run the full Playwright suite (implies verification).
#       --security      Also run the CI vulnerability gates (govulncheck, npm
#                       audit, Trivy). Requires those tools and network access.
#       --push-tag      Push the git tag to origin after the images are published.
#       --platforms L   Override CAPSILO_PLATFORMS. A comma-separated list uses
#                       buildx --push and cannot be combined with --security.
#                       Local buildx has no arm64 emulation; CI is amd64 only.
#       --image REF     Override CAPSILO_IMAGE.
#       --no-cache      Pass --no-cache to docker build.
#       --install-hook  Install a local pre-push hook that runs this script when
#                       v* tags are pushed, then exit without publishing.
#                       Git has no post-tag hook; this is the automatic trigger.
#   -h, --help          Show this help.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$REPO_ROOT"

IMAGE="${CAPSILO_IMAGE:-ghcr.io/jlugagne/capsilo}"
PLATFORMS="${CAPSILO_PLATFORMS:-linux/amd64}"
DOCKERFILE="${CAPSILO_DOCKERFILE:-Dockerfile}"
BUILD_CONTEXT="${CAPSILO_BUILD_CONTEXT:-.}"

DRY_RUN=0
YES=0
WITH_LATEST=0
VERIFY=1
WITH_E2E=0
SECURITY=0
PUSH_TAG=0
NO_CACHE=0
INSTALL_HOOK=0
ALLOW_DIRTY=0
TAG_ARG=""

die() { printf 'error: %s\n' "$*" >&2; exit 1; }
info() { printf '==> %s\n' "$*"; }
warn() { printf 'warning: %s\n' "$*" >&2; }

# Print the command instead of running it in dry-run mode. Quoting is preserved
# by using "$@" for execution and %q for display.
run() {
  if (( DRY_RUN )); then
    printf '[dry-run] '
    printf '%q ' "$@"
    printf '\n'
    return 0
  fi
  "$@"
}

usage() {
  awk 'NR == 1 { next } /^#/ { sub(/^# ?/, ""); print; next } { exit }' "$0"
}

while (( $# > 0 )); do
  case "$1" in
    -n|--dry-run)     DRY_RUN=1 ;;
    -y|--yes)         YES=1 ;;
    --latest)         WITH_LATEST=1 ;;
    --skip-verify)    VERIFY=0 ;;
    --allow-dirty)    ALLOW_DIRTY=1 ;;
    --with-e2e)       VERIFY=1; WITH_E2E=1 ;;
    --security)       VERIFY=1; SECURITY=1 ;;
    --push-tag)       PUSH_TAG=1 ;;
    --platforms)      [[ $# -ge 2 ]] || die "--platforms needs a value"; PLATFORMS="$2"; shift ;;
    --image)          [[ $# -ge 2 ]] || die "--image needs a value"; IMAGE="$2"; shift ;;
    --no-cache)       NO_CACHE=1 ;;
    --install-hook)   INSTALL_HOOK=1 ;;
    -h|--help)        usage; exit 0 ;;
    --)               shift; break ;;
    -*)               die "unknown option: $1" ;;
    *)                [[ -z "$TAG_ARG" ]] || die "only one TAG may be given"; TAG_ARG="$1" ;;
  esac
  shift
done
[[ -z "${1:-}" ]] || { [[ -z "$TAG_ARG" ]] || die "only one TAG may be given"; TAG_ARG="$1"; }

# ---- Optional git hook ------------------------------------------------------
# Git has no post-tag hook. The only automatic trigger for a locally created
# tag is pre-push, when the tag ref is about to be sent to the remote. The
# reference-transaction hook would fire on tag creation but also on every
# other ref update, so pre-push is the safer choice.
if (( INSTALL_HOOK )); then
  HOOK_DIR="$(git rev-parse --git-path hooks)"
  HOOK="$HOOK_DIR/pre-push"
  [[ -e "$HOOK" ]] && die "a pre-push hook already exists at $HOOK; merge it manually"
  mkdir -p "$HOOK_DIR"
  # The lines below are the literal hook source, so shell expansion must NOT
  # happen here. SC2016 is expected for every single-quoted line.
  # shellcheck disable=SC2016
  printf '%s\n' \
    '#!/usr/bin/env bash' \
    '# Installed by scripts/push-images-on-tag.sh --install-hook.' \
    '# Builds and publishes release images when v* tags are pushed.' \
    'set -euo pipefail' \
    'root=$(git rev-parse --show-toplevel)' \
    'script="$root/scripts/push-images-on-tag.sh"' \
    '[[ -x "$script" ]] || exit 0' \
    'tags=()' \
    'while read -r _ _ remote_ref _; do' \
    '  case "$remote_ref" in' \
    '    refs/tags/v*) tags+=("${remote_ref#refs/tags/}") ;;' \
    '  esac' \
    'done' \
    '(( ${#tags[@]} > 0 )) || exit 0' \
    'for tag in "${tags[@]}"; do' \
    '  printf "pre-push: publishing images for tag %s\n" "$tag"' \
    '  "$script" --yes --with-e2e --security "$tag"' \
    'done' \
    > "$HOOK"
  chmod +x "$HOOK"
  info "installed $HOOK"
  info "Tag pushes now build and publish images. Delete the hook to disable it."
  exit 0
fi

# ---- Preflight --------------------------------------------------------------
command -v docker >/dev/null 2>&1 || die "docker is not installed"
command -v git >/dev/null 2>&1 || die "git is not installed"

if [[ -z "$TAG_ARG" ]]; then
  TAG="$(git describe --tags --exact-match HEAD 2>/dev/null)" || \
    die "HEAD has no exact tag; pass one explicitly, e.g. scripts/push-images-on-tag.sh v0.21.0"
else
  TAG="$TAG_ARG"
fi

git rev-parse -q --verify "refs/tags/$TAG" >/dev/null || die "tag $TAG does not exist locally"
[[ "$TAG" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || \
  die "tag must look like vMAJOR.MINOR.PATCH (optionally -prerelease), got: $TAG"

TAG_COMMIT="$(git rev-parse "$TAG^{commit}")"
HEAD_COMMIT="$(git rev-parse HEAD)"
[[ "$TAG_COMMIT" == "$HEAD_COMMIT" ]] || \
  die "HEAD ($HEAD_COMMIT) is not the tag commit ($TAG_COMMIT); checkout $TAG first"

if (( ALLOW_DIRTY )); then
  warn "--allow-dirty: building from a tree with uncommitted tracked changes"
else
  # Generated build output must not block a release. web/dist is tracked on
  # purpose for //go:embed all:dist, and web/tsconfig.tsbuildinfo is a
  # TypeScript incremental cache; both are rewritten by `npm --prefix web
  # run build`. Uncommitted *source* changes still fail the gate.
  CLEAN_PATHSPECS=(-- . ':(exclude)web/tsconfig.tsbuildinfo' ':(exclude)web/dist')
  git diff --quiet "${CLEAN_PATHSPECS[@]}" || \
    die "tracked source files have uncommitted changes; commit or stash them first"
  git diff --cached --quiet "${CLEAN_PATHSPECS[@]}" || \
    die "the index has staged source changes; commit them first"
fi

VERSION="${TAG#v}"
MAJOR_MINOR="$(printf '%s' "${VERSION%%-*}" | cut -d. -f1,2)"
SHORT_SHA="$(git rev-parse --short=7 HEAD)"
REGISTRY="${IMAGE%%/*}"

TAGS=(
  "$IMAGE:$VERSION"
  "$IMAGE:$MAJOR_MINOR"
  "$IMAGE:sha-$SHORT_SHA"
)
if (( WITH_LATEST )); then TAGS+=("$IMAGE:latest"); fi

if [[ "$PLATFORMS" == *,* ]]; then
  (( SECURITY )) && die "--security scans a locally built image; use a single platform"
  BUILDX=1
else
  BUILDX=0
fi

info "Image:     $IMAGE"
info "Tag:       $TAG (version $VERSION, commit $SHORT_SHA)"
info "Platforms: $PLATFORMS"
info "Publishing:"
for t in "${TAGS[@]}"; do printf '           %s\n' "$t"; done
if (( VERIFY )); then
  info "Verification: local CI battery$(if (( WITH_E2E )); then printf ' + Playwright'; fi)$(if (( SECURITY )); then printf ' + vulnerability gates'; fi)"
else
  warn "verification is SKIPPED; omit --skip-verify for a release gate"
fi
if (( ! WITH_LATEST )); then
  warn "not publishing :latest; deploy/k3s/*.yaml pin it. Pass --latest for a rollout."
fi

# ---- Verification (mirrors the CI verify job) ------------------------------
if (( VERIFY )); then
  command -v go >/dev/null 2>&1 || die "go is not installed"
  command -v npm >/dev/null 2>&1 || die "npm is not installed"
  info "Running go vet and Go unit tests"
  run go vet ./...
  run go test -race -short -count=1 ./...
  info "Running linters"
  run golangci-lint run ./...
  run go-arch-lint check
  info "Building the SPA"
  run npm --prefix web run build

  if (( WITH_E2E )); then
    info "Running templates-preview suite"
    run npx --prefix tests/templates-preview tsc -p tests/templates-preview
    run npm --prefix tests/templates-preview test
    info "Running the full Playwright suite (requires the e2e Docker stack)"
    run npx --prefix tests/e2e-playwright tsc -p tests/e2e-playwright --noEmit
    run npm --prefix tests/e2e-playwright test
  fi

  if (( SECURITY )); then
    command -v govulncheck >/dev/null 2>&1 || die "govulncheck is not installed"
    command -v trivy >/dev/null 2>&1 || die "trivy is not installed"
    info "Running vulnerability gates"
    run govulncheck ./...
    run npm --prefix web audit --omit=dev --audit-level=high
    run npm --prefix web audit --audit-level=high
    run npm --prefix tools/cdnlibs audit --audit-level=high
    run npm --prefix tests/e2e-playwright audit --audit-level=high
    run npm --prefix tests/templates-preview audit --audit-level=high
  fi
fi

# ---- Optional login ---------------------------------------------------------
if [[ -n "${CAPSILO_REGISTRY_TOKEN:-}" ]]; then
  [[ -n "${CAPSILO_REGISTRY_USER:-}" ]] || die "CAPSILO_REGISTRY_USER is required when CAPSILO_REGISTRY_TOKEN is set"
  if (( DRY_RUN )); then
    info "[dry-run] would log in to $REGISTRY as $CAPSILO_REGISTRY_USER"
  else
    info "Logging in to $REGISTRY"
    printf '%s' "$CAPSILO_REGISTRY_TOKEN" | docker login "$REGISTRY" \
      --username "$CAPSILO_REGISTRY_USER" --password-stdin >/dev/null
  fi
else
  info "Assuming an existing docker login for $REGISTRY (docker login $REGISTRY if the push fails)"
fi

# ---- Confirmation -----------------------------------------------------------
if (( ! YES && ! DRY_RUN )); then
  printf 'Publish %d image tags? [y/N] ' "${#TAGS[@]}"
  read -r reply || reply=""
  [[ "$reply" == "y" || "$reply" == "Y" ]] || die "aborted"
fi

# ---- Build ------------------------------------------------------------------
# Single platform: build locally so the image can be scanned and inspected
# before anything is published. Multiple platforms: buildx must push directly.
if (( BUILDX )); then
  if (( ! DRY_RUN )); then
    docker buildx inspect --bootstrap >/dev/null 2>&1 || \
      warn "no buildx builder selected; multi-platform builds need one"
  fi
  BUILD_CMD=(docker buildx build --push --platform "$PLATFORMS")
else
  BUILD_CMD=(docker build --platform "$PLATFORMS")
fi
BUILD_CMD+=(--build-arg "VERSION=$TAG" --file "$DOCKERFILE")
for t in "${TAGS[@]}"; do BUILD_CMD+=(-t "$t"); done
BUILD_CMD+=(--label "org.opencontainers.image.title=capsilo")
BUILD_CMD+=(--label "org.opencontainers.image.source=https://github.com/JLugagne/capsilo")
BUILD_CMD+=(--label "org.opencontainers.image.version=$VERSION")
BUILD_CMD+=(--label "org.opencontainers.image.revision=$HEAD_COMMIT")
BUILD_CMD+=(--label "org.opencontainers.image.licenses=MIT")
if (( NO_CACHE )); then BUILD_CMD+=(--no-cache); fi
BUILD_CMD+=("$BUILD_CONTEXT")

info "Building the release image"
run "${BUILD_CMD[@]}"

# ---- Scan (single-platform only, before anything is published) -------------
if (( SECURITY && ! BUILDX )); then
  info "Scanning ${TAGS[0]} with Trivy"
  run trivy image --severity HIGH,CRITICAL --ignore-unfixed --exit-code 1 "${TAGS[0]}"
fi

# ---- Push -------------------------------------------------------------------
if (( ! BUILDX )); then
  for t in "${TAGS[@]}"; do
    info "Pushing $t"
    run docker push "$t"
  done
fi

# ---- Optional git tag push --------------------------------------------------
if (( PUSH_TAG )); then
  info "Pushing the git tag $TAG to origin"
  run git push origin "$TAG"
fi

info "Done. Published ${#TAGS[@]} tags for $TAG."
if (( DRY_RUN )); then info "Dry run: nothing was built, scanned or pushed."; fi
