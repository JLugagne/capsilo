# Stage 1: Build React SPA dashboard
FROM --platform=$BUILDPLATFORM node:26-alpine AS web-builder
WORKDIR /src/web
COPY web/package.json web/package-lock.json* ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# Stage 2: Build Go binary with embedded SPA
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS go-builder
WORKDIR /src
ARG VERSION=0.0.0-dev
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web-builder /src/web/dist ./web/dist
RUN case "${VERSION}" in \
      ''|*[!0-9A-Za-z._+-]*) echo "invalid VERSION arg: ${VERSION}" >&2; exit 1 ;; \
    esac && \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w -X github.com/JLugagne/capsilo/internal/pkg/buildinfo.version=${VERSION}" -o /out/capsilo .

# Stage 3: heavy runtime libraries served from cdn.<artefact_host>/libs/ when
# CAPSILO_RUNTIME__EXTRA_LIBS_DIR is set. Never committed to the repository: every download is
# pinned to an official release and checked against a sha256 below; Pyodide packages are
# checked against the sha256 listed in the (verified) pyodide-lock.json. No micropip.
FROM --platform=$BUILDPLATFORM alpine:3.25 AS libs
RUN apk add --no-cache curl jq tar bzip2
ARG DUCKDB_WASM_VERSION=1.32.0
ARG DUCKDB_WASM_SHA256=13c29d80888b795cb493b281685d3d3e1738db2fad50d419e2884c6585789722
# Must match the apache-arrow version embedded in the binary (tools/cdnlibs/package.json).
ARG ARROW_VERSION=17.0.0
ARG PYODIDE_VERSION=314.0.8
ARG PYODIDE_CORE_SHA256=ff3e5f9d9bc8e98ff30b99515535fc24d375994f47a978c61975d653e162ca37
ARG PYODIDE_PACKAGES="numpy pandas matplotlib"
WORKDIR /build
RUN set -eux; \
    out="/out/libs/duckdb-wasm@${DUCKDB_WASM_VERSION}"; mkdir -p "$out"; \
    curl -fsSLo duckdb.tgz "https://registry.npmjs.org/@duckdb/duckdb-wasm/-/duckdb-wasm-${DUCKDB_WASM_VERSION}.tgz"; \
    echo "${DUCKDB_WASM_SHA256}  duckdb.tgz" | sha256sum -c -; \
    tar -xzf duckdb.tgz; \
    for f in duckdb-browser-mvp.worker.js duckdb-browser-eh.worker.js; do \
      sed 's#//\# sourceMappingURL=.*$##' "package/dist/$f" > "$out/$f"; \
    done; \
    cp package/dist/duckdb-mvp.wasm package/dist/duckdb-eh.wasm "$out/"; \
    sed -e "s#from\"apache-arrow\"#from\"../apache-arrow@${ARROW_VERSION}/arrow.mjs\"#g" -e 's#//\# sourceMappingURL=.*$##' \
      package/dist/duckdb-browser.mjs > "$out/duckdb-browser.mjs"; \
    if grep -q 'from"apache-arrow"' "$out/duckdb-browser.mjs"; then echo "apache-arrow import not rewritten"; exit 1; fi; \
    found=""; \
    for f in package/LICENSE*; do \
      if [ -f "$f" ]; then \
        if [ -z "$found" ]; then cp "$f" "$out/LICENSE.txt"; else printf '\n\n' >> "$out/LICENSE.txt"; cat "$f" >> "$out/LICENSE.txt"; fi; \
        found=1; \
      fi; \
    done; \
    if [ -z "$found" ]; then \
      printf 'DuckDB-WASM %s, MIT licence: https://github.com/duckdb/duckdb-wasm/blob/main/LICENSE.txt\n' "${DUCKDB_WASM_VERSION}" > "$out/LICENSE.txt"; \
    fi
RUN set -eux; \
    out="/out/libs/pyodide@${PYODIDE_VERSION}"; mkdir -p "$out"; \
    curl -fsSLo core.tar.bz2 "https://github.com/pyodide/pyodide/releases/download/${PYODIDE_VERSION}/pyodide-core-${PYODIDE_VERSION}.tar.bz2"; \
    echo "${PYODIDE_CORE_SHA256}  core.tar.bz2" | sha256sum -c -; \
    tar -xjf core.tar.bz2; \
    for f in pyodide.mjs pyodide.js pyodide.asm.mjs pyodide.asm.wasm python_stdlib.zip pyodide-lock.json; do cp "pyodide/$f" "$out/"; done; \
    jq -r --arg roots "${PYODIDE_PACKAGES}" \
      '.packages as $p | def deps($n): [$n] + ([$p[$n].depends[]?] | map(deps(.)) | add // []); [($roots | split(" ")[] | select(. != "")) | deps(.)] | flatten | unique | .[] | "\($p[.].file_name) \($p[.].sha256)"' \
      pyodide/pyodide-lock.json > packages.txt; \
    test -s packages.txt; \
    while read -r file sum; do \
      case "$file" in */*|.*|"") echo "unexpected package file name: $file"; exit 1;; esac; \
      curl -fsSLo "$out/$file" "https://cdn.jsdelivr.net/pyodide/v${PYODIDE_VERSION}/full/$file"; \
      echo "$sum  $out/$file" | sha256sum -c -; \
    done < packages.txt; \
    if [ -f pyodide/LICENSE ]; then \
      cp pyodide/LICENSE "$out/LICENSE.txt"; \
      printf '\n---\n' >> "$out/LICENSE.txt"; \
    else \
      printf 'Pyodide %s, MPL-2.0 licence: https://github.com/pyodide/pyodide/blob/main/LICENSE\n' "${PYODIDE_VERSION}" > "$out/LICENSE.txt"; \
    fi; \
    printf 'Pyodide %s (MPL-2.0)\nBundled packages: %s (and transitive dependencies), each redistributed under its own upstream licence.\nMatplotlib bundles FreeType under the FreeType License (FTL): https://freetype.org/license.html\n' "${PYODIDE_VERSION}" "${PYODIDE_PACKAGES}" >> "$out/LICENSE.txt"; \
    find /out/libs -type f -exec chmod 0444 {} +; find /out/libs -type d -exec chmod 0555 {} +

# Stage 4: Minimal non-root runtime image
FROM alpine:3.25
# Pull security fixes published after the base image was built.
RUN apk upgrade --no-cache && apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 appuser
USER 10001
WORKDIR /app
COPY --from=go-builder /out/capsilo /usr/local/bin/capsilo
# Read-only heavy libraries (DuckDB-WASM, Pyodide) served from cdn.<artefact_host>/libs/.
COPY --from=libs /out/libs /usr/share/capsilo/libs
ENV CAPSILO_RUNTIME__EXTRA_LIBS_DIR=/usr/share/capsilo/libs
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/capsilo"]
CMD ["serve"]
