# Third-Party Notices

Capsilo is licensed under the **GNU Affero General Public License v3.0 or later (`AGPL-3.0-or-later`)** — see [LICENSE](LICENSE).

Capsilo bundles and depends on third-party open-source software and fonts. All components below are distributed under AGPL-3.0-compatible licenses; full license texts for embedded CDN libraries live alongside each library under `internal/pkg/cdnlibs/libs/`.

---

## 1. Go Dependencies

See [go.mod](go.mod) for the full dependency list. Key direct and indirect modules carrying Apache-2.0 `NOTICE` or BSD `PATENTS` files include:

- **`github.com/coreos/go-oidc/v3`** — Apache-2.0 (`NOTICE` retained in upstream module)
- **`go.yaml.in/yaml/v3`** — Apache-2.0 / MIT (`NOTICE` retained in upstream module)
- **`golang.org/x/{crypto,net,oauth2,sync,sys,text}`** — BSD-3-Clause (with Go `PATENTS` grant)
- **`github.com/aymanbagabas/go-udiff`** — BSD-3-Clause and MIT (`LICENSE-BSD`, `LICENSE-MIT`)
- **`github.com/crewjam/saml`**, **`github.com/gorilla/websocket`**, **`github.com/beevik/etree`** — BSD-2-Clause
- **`github.com/jackc/pgx/v5`**, **`github.com/evanw/esbuild`**, **`github.com/knadh/koanf/v2`**, **`github.com/pressly/goose/v3`** — MIT
- **`github.com/google/uuid`**, **`github.com/gorilla/mux`**, **`github.com/go-jose/go-jose/v4`**, **`github.com/spf13/cobra`** — BSD-3-Clause / Apache-2.0

---

## 2. Web SPA Dependencies & Fonts (`web/`)

See [web/package.json](web/package.json) for runtime dependencies (React, CodeMirror 6, Prettier, fflate — MIT; Lucide React — ISC).

- **Geist & Geist Mono Fonts** (`@fontsource-variable/geist`, `@fontsource-variable/geist-mono`, bundled in `web/dist/assets/` and `internal/renderer/inbound/http/libs/oa-ui@1/fonts/`):
  - Copyright © Vercel Inc. — **SIL Open Font License 1.1 (OFL-1.1)**. See [GEIST-OFL.txt](internal/renderer/inbound/http/libs/oa-ui@1/fonts/GEIST-OFL.txt).

---

## 3. Embedded Renderer Runtime Libraries (`internal/renderer/inbound/http/libs/`)

- **Chart.js** (`chart.umd.min.js`) — MIT License
- **KaTeX** (`katex.min.js`, `katex.min.css`) — MIT License; **KaTeX Fonts** (`fonts/KaTeX_*.woff2`) — **SIL Open Font License 1.1 (OFL-1.1)**
- **Mermaid** (`mermaid.min.js`) — MIT License
- **Rough.js** (`rough.min.js`) — MIT License
- **Yjs** (`yjs.min.js`) — MIT License

---

## 4. Embedded CDN Runtime Libraries (`internal/pkg/cdnlibs/libs/`)

Each versioned directory under `internal/pkg/cdnlibs/libs/` includes its upstream `LICENSE.txt` (and any `NOTICE.txt` / `THIRD_PARTY_LICENSES.txt`):

- **Apache Arrow** (`apache-arrow@17.0.0`) — Apache-2.0 (see `LICENSE.txt` and `NOTICE.txt`)
- **D3** (`d3`), **Observable Plot** (`plot`), **Lucide** (`lucide`) — ISC / BSD-3-Clause
- **DOMPurify** (`dompurify`) — dual `(MPL-2.0 OR Apache-2.0)` (distributed under Apache-2.0)
- **Excalidraw** (`excalidraw@0.18.1`) — MIT License; see `excalidraw@0.18.1/THIRD_PARTY_NOTICES.md` and `FONT_LICENSES.md` for bundled fonts (7 × SIL OFL 1.1, ComicShanns MIT, Liberation GPL-2.0 with font-embedding exception)
- **PDF.js** (`pdfjs-dist`) — Apache-2.0; standard fonts include Foxit (BSD-3-Clause) and Liberation Sans (**GPL-2.0 with font-embedding exceptions**, Red Hat — see `LICENSE_LIBERATION`)
- **PptxGenJS** (`pptxgenjs`) — MIT License; bundles **JSZip** dual `(MIT OR GPL-3.0-or-later)` (see `THIRD_PARTY_LICENSES.txt`)
- **Preact**, **Marked**, **PapaParse**, **Three.js**, **sql.js** (SQLite is Public Domain), **Shiki**, **html2canvas-pro**, **jsPDF** — MIT License
- **HTM** (`htm`) — Apache-2.0
- **Leaflet** (`leaflet`) — BSD-2-Clause

---

## 5. Optional Docker Image Runtime Libraries (`Dockerfile` Stage 3)

Pre-built container images ship optional heavy libraries under `/usr/share/capsilo/libs`:

- **DuckDB-WASM** (`@duckdb/duckdb-wasm`) — MIT License
- **Pyodide** — Mozilla Public License 2.0 (**MPL-2.0**, no Exhibit B)
- **CPython** (inside Pyodide) — Python Software Foundation License 2.0 (PSF-2.0)
- **NumPy** & **pandas** — BSD-3-Clause
- **Matplotlib** — Matplotlib License (PSF-based permissive); includes **Pillow** (MIT-CMU), **OpenBLAS** (BSD-3-Clause), **fontTools** (MIT), and **FreeType** (dual FreeType License / GPL-2.0+). Portions of the container image's Python plotting runtime are copyright © The FreeType Project (`www.freetype.org`). All rights reserved.
