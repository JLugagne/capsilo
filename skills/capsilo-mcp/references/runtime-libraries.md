# Runtime libraries on the shared library host

Every instance serves a set of pinned, self-hosted libraries from one shared origin:
`https://cdn.<artefact domain>/libs/<name>@<version>/<file>` (for example
`https://cdn.u.example-usercontent.com/libs/preact@11.3.0/preact.mjs`).

- The host serves only these static files (GET/HEAD, immutable versioned paths, `Access-Control-Allow-Origin: *`). It never serves artefact files, never sets cookies and exposes no API.
- The artefact CSP allows this origin in `script-src`, `style-src`, `img-src`, `font-src` and `connect-src`. Every other third-party origin stays blocked.
- `'wasm-unsafe-eval'` is allowed, so WebAssembly libraries work. `eval()` and `new Function()` stay blocked: pick APIs that do not need them (see the d3 note below).
- Never hard-code the host: it differs per instance. Use one of these instead:
  - **Bare imports in module scripts**: the renderer injects an import map into every HTML document that has no import map of its own, so `import { h, render } from 'preact'` just works. If you write your own `<script type="importmap">`, the platform map is not injected; use `__artefact.lib()` then.
  - **`window.__artefact.lib('<name>@<version>/<file>')`** returns the absolute URL of a library file (for classic `<script>` tags created from JS, `locateFile`, workers, WASM). `window.__artefact.cdn` is the base URL (`https://cdn.<artefact domain>/libs/`).
- The older `/_runtime/libs/` files (Mermaid, Chart.js, KaTeX, Rough.js, OAMotion, Yjs) keep working as before. The `oa-ui` stylesheet also lives there (`/_runtime/libs/oa-ui@1/oa-ui.css`) so it loads before first paint.

## Embedded libraries (always available)

| Library | Bare import (import map) | File below `/libs/` | Licence |
|---|---|---|---|
| Preact 11.3.0 (+ hooks, compat, jsx-runtime) | `preact`, `preact/hooks`, `preact/compat`, `preact/jsx-runtime`; `react`, `react-dom`, `react-dom/client`, `react/jsx-runtime` alias compat | `preact@11.3.0/preact.mjs`, `hooks.mjs`, `compat.mjs`, `client.mjs`, `jsx-runtime.mjs` | MIT |
| htm 3.1.1 | `htm`, `htm/preact` | `htm@3.1.1/htm.mjs`, `htm@3.1.1/preact.mjs` | Apache-2.0 |
| D3 7.9.2 | `d3` | `d3@7.9.2/d3.mjs` | ISC |
| Observable Plot 0.6.19 | `@observablehq/plot` | `plot@0.6.19/plot.mjs` (uses the D3 above) | ISC |
| marked 18.4.2 | `marked` | `marked@18.4.2/marked.mjs` | MIT |
| DOMPurify 3.5.1 | `dompurify` | `dompurify@3.5.1/purify.mjs` | MPL-2.0 or Apache-2.0 |
| PapaParse 5.7.2 | `papaparse` | `papaparse@5.7.2/papaparse.mjs` | MIT |
| Lucide 1.94.0 | `lucide` | `lucide@1.94.0/lucide.mjs` | ISC |
| Three.js 0.187.0 | `three`, `three/addons/OrbitControls.js`, `three/addons/GLTFLoader.js` | `three@0.187.0/three.module.js`, `three@0.187.0/addons/*.js` | MIT |
| Leaflet 1.9.4 | `leaflet` | `leaflet@1.9.4/leaflet.esm.js`, `leaflet.js` (global `L`), `leaflet.css`, `images/` | BSD-2-Clause |
| PDF.js 6.5.438 | `pdfjs-dist` | `pdfjs@6.5.438/pdf.min.mjs`, `pdf.worker.min.mjs`, `standard_fonts/` | Apache-2.0 |
| sql.js 1.17.0 (SQLite in WASM) | none (classic script) | `sql.js@1.17.0/sql-wasm.js`, `sql-wasm.wasm` | MIT |
| Shiki 4.6.1 (all languages and themes, loaded lazily) | `shiki` | `shiki@4.6.1/shiki.mjs` | MIT |
| Apache Arrow 17.0.0 | `apache-arrow` | `apache-arrow@17.0.0/arrow.mjs` | Apache-2.0 |
| html2canvas-pro 2.6.8 (page capture; used by `__artefact.export`) | `html2canvas-pro` | `html2canvas-pro@2.6.8/html2canvas-pro.mjs` | MIT |
| jsPDF 4.2.1 (PDF writer; used by `__artefact.export`; optional canvg, DOMPurify and html2canvas imports removed, so `pdf.html()` and SVG import are not available) | `jspdf` | `jspdf@4.2.1/jspdf.mjs` | MIT |
| pptxgenjs 4.0.1 (PowerPoint writer; used by `__artefact.export`) | `pptxgenjs` | `pptxgenjs@4.0.1/pptxgen.mjs` | MIT (bundles JSZip, MIT) |
| oa-ui 1.0.1 (platform UI helpers: theme hook, role gating, confirm dialog, toasts; pairs with `/_runtime/libs/oa-ui@1/oa-ui.css`, see `references/oa-ui.md`) | `oa-ui` | `oa-ui@1.0.1/oa-ui.mjs` | first-party |
| Excalidraw 0.18.1 + React 19.3.1 (self-contained ESM; powers the `whiteboard` starter) | none — load with `await import(__artefact.lib('excalidraw@0.18.1/index.mjs'))` | `excalidraw@0.18.1/index.mjs`, `index.css`, `chunks/`, `fonts/`, `LICENSE.txt`, `THIRD_PARTY_NOTICES.md`, `FONT_LICENSES.md` | MIT (see bundled notices) |

## Libraries from the Docker image (may be "not available")

The official Docker image also ships these heavy libraries (`/usr/share/capsilo/libs`, enabled by `CAPSILO_RUNTIME__EXTRA_LIBS_DIR`). A binary run without that directory answers `404` for them: check availability first and show a "not available on this instance" message.

| Library | Files below `/libs/` | Licence |
|---|---|---|
| DuckDB-WASM 1.32.0 | `duckdb-wasm@1.32.0/duckdb-browser.mjs`, `duckdb-mvp.wasm`, `duckdb-eh.wasm`, `duckdb-browser-mvp.worker.js`, `duckdb-browser-eh.worker.js` | MIT |
| Pyodide 314.0.8 (Python 3.14) + NumPy, pandas, matplotlib and their dependencies | `pyodide@314.0.8/pyodide.mjs` (+ `pyodide.asm.wasm`, `python_stdlib.zip`, wheels) | MPL-2.0 (packages: their own licences) |

Only the packages above are present (no `micropip`, no network): `loadPackage` of anything else fails.

```js
const available = (await fetch(__artefact.lib('pyodide@314.0.8/pyodide.mjs'), { method: 'HEAD' })).ok;
```

## TSX / JSX / TypeScript (built on publish)

Publishing a `.tsx`, `.jsx` or `.ts` file (not `.d.ts`) builds it on the server into the same path with a `.js` extension (`app.tsx` → `app.js`, ESM, inline source map). Reference the output, keep editing the source:

```html
<div id="root"></div>
<script type="module" src="app.js"></script>
```

```tsx
// app.tsx
import { useState } from 'preact/hooks';   // or: import { useState } from 'react';
import { render } from 'react-dom';
import { Counter } from './components/Counter';

function App() {
  const [n, setN] = useState<number>(0);
  return <Counter value={n} onInc={() => setN(n + 1)} />;
}
render(<App />, document.getElementById('root')!);
```

- JSX compiles to Preact's automatic runtime; `react`, `react-dom`, `react-dom/client` and `react/jsx-runtime` are Preact compat.
- Import local files with relative paths (`./components/Counter`); bare imports are limited to the libraries in the tables above (rewritten to their CDN URLs). npm packages, URLs, `node:` modules, absolute paths, CSS/HTML imports and `import()` with a computed path fail the publish with `BUILD_FAILED` and a `file:line:col` message: fix the source and publish again.
- The output (`generated_from` in the file list) is read-only and rebuilt on every publish; a hand-written file at the output path gives `BUILD_OUTPUT_CONFLICT`. Never edit or re-send a modified output: change the `.tsx` source.

## Snippets

Preact + htm (no build step):

```html
<div id="app"></div>
<script type="module">
  import { h, render } from 'preact';
  import { useState } from 'preact/hooks';
  import htm from 'htm';
  const html = htm.bind(h);
  function Counter() {
    const [n, setN] = useState(0);
    return html`<button onClick=${() => setN(n + 1)}>Clicked ${n} times</button>`;
  }
  render(html`<${Counter} />`, document.getElementById('app'));
</script>
```

D3 and Observable Plot (charts need zoom or fullscreen controls):

```js
import * as d3 from 'd3';
import * as Plot from '@observablehq/plot';
const rows = d3.csvParseRows(text, ([date, value]) => ({ date: new Date(date), value: +value }));
document.querySelector('#chart').append(Plot.lineY(rows, { x: 'date', y: 'value' }).plot());
```

`d3.csvParse`/`d3.tsvParse` without a row function build a parser with `new Function`, which the CSP blocks: use `d3.csvParseRows` (with a row function) or PapaParse.

Markdown, always sanitised before insertion:

```js
import { marked } from 'marked';
import DOMPurify from 'dompurify';
el.innerHTML = DOMPurify.sanitize(marked.parse(markdown));
```

CSV with PapaParse:

```js
import Papa from 'papaparse';
const { data } = Papa.parse(text, { header: true, dynamicTyping: true, skipEmptyLines: true });
```

Lucide icons:

```js
import { createIcons, icons } from 'lucide';
createIcons({ icons }); // replaces <i data-lucide="check"></i>
```

Three.js:

```js
import * as THREE from 'three';
import { OrbitControls } from 'three/addons/OrbitControls.js';
```

Leaflet (there is no tile proxy: online tile servers are blocked by the CSP, so bundle your own tiles or images in the artefact and use `L.imageOverlay` / a relative `L.tileLayer('tiles/{z}/{x}/{y}.png')`):

```html
<link rel="stylesheet" id="leaflet-css">
<script type="module">
  import * as L from 'leaflet';
  document.getElementById('leaflet-css').href = __artefact.lib('leaflet@1.9.4/leaflet.css');
  const map = L.map('map', { crs: L.CRS.Simple, minZoom: -2 });
  L.imageOverlay('floorplan.png', [[0, 0], [1000, 1500]]).addTo(map);
  map.fitBounds([[0, 0], [1000, 1500]]);
</script>
```

PDF.js (the worker is cross-origin, PDF.js wraps it in a `blob:` worker automatically):

```js
import * as pdfjs from 'pdfjs-dist';
pdfjs.GlobalWorkerOptions.workerSrc = __artefact.lib('pdfjs@6.5.438/pdf.worker.min.mjs');
const pdf = await pdfjs.getDocument({ url: 'report.pdf', standardFontDataUrl: __artefact.lib('pdfjs@6.5.438/standard_fonts/') }).promise;
```

sql.js (SQLite in memory):

```js
await new Promise((ok, ko) => {
  const s = Object.assign(document.createElement('script'), { src: __artefact.lib('sql.js@1.17.0/sql-wasm.js'), onload: ok, onerror: ko });
  document.head.append(s);
});
const SQL = await initSqlJs({ locateFile: (f) => __artefact.lib('sql.js@1.17.0/' + f) });
const db = new SQL.Database();
db.exec('CREATE TABLE t(x); INSERT INTO t VALUES (42);');
```

Shiki (returns HTML built from your code, escaped by Shiki):

```js
import { codeToHtml } from 'shiki';
el.innerHTML = await codeToHtml(source, { lang: 'go', theme: 'github-dark' });
```

DuckDB-WASM (when available; the worker runs from a `blob:` wrapper):

```js
const base = __artefact.lib('duckdb-wasm@1.32.0/');
const duckdb = await import(base + 'duckdb-browser.mjs');
const bundle = await duckdb.selectBundle({
  mvp: { mainModule: base + 'duckdb-mvp.wasm', mainWorker: base + 'duckdb-browser-mvp.worker.js' },
  eh: { mainModule: base + 'duckdb-eh.wasm', mainWorker: base + 'duckdb-browser-eh.worker.js' },
});
const worker = new Worker(URL.createObjectURL(new Blob([`importScripts(${JSON.stringify(bundle.mainWorker)});`], { type: 'text/javascript' })));
const db = new duckdb.AsyncDuckDB(new duckdb.ConsoleLogger(), worker);
await db.instantiate(bundle.mainModule);
const conn = await db.connect();
await db.registerFileText('data.csv', csvText);
const table = await conn.query(`SELECT * FROM read_csv_auto('data.csv') LIMIT 10`);
```

Pyodide (when available):

```js
const { loadPyodide } = await import(__artefact.lib('pyodide@314.0.8/pyodide.mjs'));
const py = await loadPyodide({ indexURL: __artefact.lib('pyodide@314.0.8/') });
await py.loadPackage(['numpy', 'pandas', 'matplotlib']);
const png = await py.runPythonAsync(`
import io, base64, matplotlib
matplotlib.use('Agg')
import matplotlib.pyplot as plt
plt.plot([1, 3, 2]); buf = io.BytesIO(); plt.savefig(buf, format='png')
base64.b64encode(buf.getvalue()).decode()
`);
img.src = 'data:image/png;base64,' + png;
```
