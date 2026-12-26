// Builds the static runtime libraries served from cdn.<artefact_host>/libs/.
//
// Every library lands in <out>/<name>@<version>/ (versioned, immutable paths) with its
// licence. Libraries that import each other are rewritten to relative CDN paths, so the
// browser never needs an import map and nothing is fetched from a third party.
// The output and manifest.json are committed and embedded in the Go binary.
//
// Usage: npm ci && npm run build
import * as esbuild from 'esbuild';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const out = path.resolve(here, '../../internal/pkg/cdnlibs/libs');
const nm = path.join(here, 'node_modules');

const pkg = (name) => JSON.parse(fs.readFileSync(path.join(nm, name, 'package.json'), 'utf8'));
const ver = (name) => pkg(name).version;
const dirOf = (lib, version) => `${lib}@${version}`;

const V = {
  preact: ver('preact'),
  htm: ver('htm'),
  d3: ver('d3'),
  plot: ver('@observablehq/plot'),
  marked: ver('marked'),
  dompurify: ver('dompurify'),
  papaparse: ver('papaparse'),
  lucide: ver('lucide'),
  three: ver('three'),
  leaflet: ver('leaflet'),
  pdfjs: ver('pdfjs-dist'),
  sqljs: ver('sql.js'),
  shiki: ver('shiki'),
  arrow: ver('apache-arrow'),
  excalidraw: ver('@excalidraw/excalidraw'),
  h2c: ver('html2canvas-pro'),
  jspdf: ver('jspdf'),
  pptx: ver('pptxgenjs'),
  oaui: JSON.parse(fs.readFileSync(path.join(here, 'oa-ui/package.json'), 'utf8')).version,
};

const D = {
  preact: dirOf('preact', V.preact),
  htm: dirOf('htm', V.htm),
  d3: dirOf('d3', V.d3),
  plot: dirOf('plot', V.plot),
  marked: dirOf('marked', V.marked),
  dompurify: dirOf('dompurify', V.dompurify),
  papaparse: dirOf('papaparse', V.papaparse),
  lucide: dirOf('lucide', V.lucide),
  three: dirOf('three', V.three),
  leaflet: dirOf('leaflet', V.leaflet),
  pdfjs: dirOf('pdfjs', V.pdfjs),
  sqljs: dirOf('sql.js', V.sqljs),
  shiki: dirOf('shiki', V.shiki),
  arrow: dirOf('apache-arrow', V.arrow),
  excalidraw: dirOf('excalidraw', V.excalidraw),
  h2c: dirOf('html2canvas-pro', V.h2c),
  jspdf: dirOf('jspdf', V.jspdf),
  pptx: dirOf('pptxgenjs', V.pptx),
  oaui: dirOf('oa-ui', V.oaui),
};

// Bare specifiers shared between libraries, mapped to their CDN path below /libs/.
const shared = {
  preact: `${D.preact}/preact.mjs`,
  'preact/hooks': `${D.preact}/hooks.mjs`,
  'preact/compat': `${D.preact}/compat.mjs`,
  'preact/jsx-runtime': `${D.preact}/jsx-runtime.mjs`,
  d3: `${D.d3}/d3.mjs`,
  three: `${D.three}/three.module.js`,
};

function externals(fromDir) {
  return {
    name: 'cdn-externals',
    setup(build) {
      build.onResolve({ filter: /^(preact|preact\/hooks|preact\/compat|preact\/jsx-runtime|d3|three)$/ }, (args) => {
        if (args.kind === 'entry-point') return undefined;
        const target = shared[args.path];
        let rel = path.posix.relative(fromDir, target);
        if (!rel.startsWith('.')) rel = './' + rel;
        return { path: rel, external: true };
      });
    },
  };
}

async function bundle(entry, outRel, opts = {}) {
  const fromDir = path.posix.dirname(outRel);
  await esbuild.build({
    entryPoints: [entry],
    outfile: path.join(out, outRel),
    bundle: true,
    format: 'esm',
    minify: true,
    target: 'es2022',
    platform: 'browser',
    legalComments: 'none',
    logLevel: 'warning',
    absWorkingDir: here,
    plugins: opts.selfContained ? [] : [externals(fromDir)],
    ...(opts.esbuild || {}),
  });
}

function copy(src, destRel) {
  const dest = path.join(out, destRel);
  fs.mkdirSync(path.dirname(dest), { recursive: true });
  fs.copyFileSync(src, dest);
}

function copyDir(src, destRel, filter = () => true, dirFilter = () => true) {
  for (const e of fs.readdirSync(src, { withFileTypes: true })) {
    const s = path.join(src, e.name);
    if (e.isDirectory()) {
      if (dirFilter(e.name)) copyDir(s, path.posix.join(destRel, e.name), filter, dirFilter);
    } else if (filter(e.name)) copy(s, path.posix.join(destRel, e.name));
  }
}

function eachFile(dir, ext, cb) {
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, e.name);
    if (e.isDirectory()) eachFile(p, ext, cb);
    else if (p.endsWith(ext)) cb(p);
  }
}

function licence(name, dir) {
  const base = path.join(nm, name);
  const file = fs.readdirSync(base).find((f) => /^licen[cs]e(\.(md|txt))?$/i.test(f));
  if (!file) throw new Error(`no licence file in ${name}`);
  copy(path.join(base, file), `${dir}/LICENSE.txt`);
}

const entry = (spec) => spec;

fs.rmSync(out, { recursive: true, force: true });
fs.mkdirSync(out, { recursive: true });

await bundle(entry('preact'), `${D.preact}/preact.mjs`, { selfContained: true });
await bundle(entry('preact/hooks'), `${D.preact}/hooks.mjs`);
await bundle(entry('preact/compat'), `${D.preact}/compat.mjs`);
await bundle(entry('preact/jsx-runtime'), `${D.preact}/jsx-runtime.mjs`);
await bundle(entry('preact/compat/client'), `${D.preact}/client.mjs`);
licence('preact', D.preact);

await bundle(entry('htm'), `${D.htm}/htm.mjs`, { selfContained: true });
await bundle(entry('htm/preact'), `${D.htm}/preact.mjs`);
licence('htm', D.htm);

await bundle(entry('d3'), `${D.d3}/d3.mjs`, { selfContained: true });
licence('d3', D.d3);

await bundle(entry('@observablehq/plot'), `${D.plot}/plot.mjs`);
licence('@observablehq/plot', D.plot);

await bundle(entry('marked'), `${D.marked}/marked.mjs`, { selfContained: true });
licence('marked', D.marked);

await bundle(entry('dompurify'), `${D.dompurify}/purify.mjs`, { selfContained: true });
licence('dompurify', D.dompurify);

const emptyNodeBuiltins = {
  name: 'empty-node-builtins',
  setup(build) {
    build.onResolve({ filter: /^stream$/ }, () => ({ path: 'stream', namespace: 'empty' }));
    build.onLoad({ filter: /.*/, namespace: 'empty' }, () => ({ contents: 'export default {}', loader: 'js' }));
  },
};
await bundle(entry('papaparse'), `${D.papaparse}/papaparse.mjs`, { selfContained: true, esbuild: { plugins: [emptyNodeBuiltins] } });
licence('papaparse', D.papaparse);

await bundle(entry('lucide'), `${D.lucide}/lucide.mjs`, { selfContained: true });
licence('lucide', D.lucide);

await bundle(entry('three'), `${D.three}/three.module.js`, { selfContained: true });
await bundle(path.join(nm, 'three/examples/jsm/controls/OrbitControls.js'), `${D.three}/addons/OrbitControls.js`);
await bundle(path.join(nm, 'three/examples/jsm/loaders/GLTFLoader.js'), `${D.three}/addons/GLTFLoader.js`);
licence('three', D.three);

copy(path.join(nm, 'leaflet/dist/leaflet.js'), `${D.leaflet}/leaflet.js`);
copy(path.join(nm, 'leaflet/dist/leaflet-src.esm.js'), `${D.leaflet}/leaflet.esm.js`);
copy(path.join(nm, 'leaflet/dist/leaflet.css'), `${D.leaflet}/leaflet.css`);
copyDir(path.join(nm, 'leaflet/dist/images'), `${D.leaflet}/images`);
licence('leaflet', D.leaflet);

copy(path.join(nm, 'pdfjs-dist/build/pdf.min.mjs'), `${D.pdfjs}/pdf.min.mjs`);
copy(path.join(nm, 'pdfjs-dist/build/pdf.worker.min.mjs'), `${D.pdfjs}/pdf.worker.min.mjs`);
copyDir(path.join(nm, 'pdfjs-dist/standard_fonts'), `${D.pdfjs}/standard_fonts`, (n) => !n.startsWith('.'));
licence('pdfjs-dist', D.pdfjs);

copy(path.join(nm, 'sql.js/dist/sql-wasm.js'), `${D.sqljs}/sql-wasm.js`);
copy(path.join(nm, 'sql.js/dist/sql-wasm.wasm'), `${D.sqljs}/sql-wasm.wasm`);
licence('sql.js', D.sqljs);

await esbuild.build({
  entryPoints: { shiki: entry('shiki') },
  outdir: path.join(out, D.shiki),
  entryNames: '[name]',
  chunkNames: 'chunks/[name]-[hash]',
  outExtension: { '.js': '.mjs' },
  bundle: true,
  splitting: true,
  format: 'esm',
  minify: true,
  target: 'es2022',
  platform: 'browser',
  legalComments: 'none',
  logLevel: 'warning',
  absWorkingDir: here,
});
licence('shiki', D.shiki);

await bundle(path.join(nm, 'apache-arrow/Arrow.dom.mjs'), `${D.arrow}/arrow.mjs`, { selfContained: true });
licence('apache-arrow', D.arrow);
copy(path.join(nm, 'apache-arrow/NOTICE.txt'), `${D.arrow}/NOTICE.txt`);

// ---- Excalidraw: the real editor behind the `whiteboard` starter -----------
// esbuild emits one self-contained ESM entry plus lazily imported chunks
// (locales, Mermaid, font subsetting). React 19 is bundled IN, so no bare
// specifier survives: the platform's `react` -> Preact compat import-map
// aliases stay untouched for the TSX build and every other template.
await esbuild.build({
  entryPoints: [path.join(here, 'excalidraw-entry.mjs')],
  outdir: path.join(out, D.excalidraw),
  entryNames: 'index',
  chunkNames: 'chunks/[name]-[hash]',
  outExtension: { '.js': '.mjs' },
  bundle: true,
  splitting: true,
  format: 'esm',
  minify: true,
  target: 'es2022',
  platform: 'browser',
  legalComments: 'none',
  logLevel: 'warning',
  absWorkingDir: here,
  define: { __EXCALIDRAW_VERSION__: JSON.stringify(V.excalidraw) },
});

const exDir = path.join(out, D.excalidraw);
const exDist = path.join(nm, '@excalidraw/excalidraw/dist/prod');
copy(path.join(exDist, 'index.css'), `${D.excalidraw}/index.css`);
// Ship every font family, including the 209-file / 13 MB Xiaolai CJK subset,
// so Chinese/Japanese/Korean text renders out of the box on any deployment
// (plain binary as well as Docker). Excalidraw loads the shards lazily, so the
// extra bytes only cost binary size, not startup time.
copyDir(path.join(exDist, 'fonts'), `${D.excalidraw}/fonts`);

// The npm tarball ships no licence file and esbuild strips legal comments, so
// the attribution package is committed as source and copied here.
const attribution = path.join(here, 'excalidraw-licences');
for (const f of ['LICENSE.txt', 'THIRD_PARTY_NOTICES.md', 'FONT_LICENSES.md']) {
  const src = path.join(attribution, f);
  if (!fs.existsSync(src)) throw new Error(`missing Excalidraw attribution file: ${src}`);
  copy(src, `${D.excalidraw}/${f}`);
}

// Upstream appends https://esm.sh/... as a fallback for EVERY @font-face src.
// The artefact CSP forbids third-party fetches (connect-src / font-src are
// locked), so point that fallback at the same local asset path. This is the
// ONLY source modification made to the vendored MIT distribution.
// The upstream value is a template literal with NESTED backticks
// (`https://esm.sh/${pkg?`${name}@${version}`:"..."}/dist/prod/`), so a regex
// cannot find its end. Locate the argument by the call's `);var` terminator and
// replace the whole literal instead.
const FALLBACK_START = '`https://esm.sh/';
const LOCAL_FALLBACK = '(window.EXCALIDRAW_ASSET_PATH||window.location.href)';
let patched = 0;
eachFile(exDir, '.mjs', (p) => {
  const src = fs.readFileSync(p, 'utf8');
  const key = src.indexOf('"ASSETS_FALLBACK_URL"');
  if (key < 0) return;
  const argStart = src.indexOf(FALLBACK_START, key);
  const callEnd = src.indexOf(');var ', argStart);
  if (argStart < 0 || callEnd < 0 || src[callEnd - 1] !== '`') {
    throw new Error(`could not locate the ASSETS_FALLBACK_URL argument in ${p}`);
  }
  // Keep everything from the call's closing `)` onward: `);var ...`.
  const next = src.slice(0, argStart) + LOCAL_FALLBACK + src.slice(callEnd);
  fs.writeFileSync(p, next);
  // A broken replacement must never be committed as a "library".
  try {
    esbuild.transformSync(next, { loader: 'js' });
  } catch (err) {
    throw new Error(`patched Excalidraw chunk is not valid JavaScript (${p}): ${err.message}`);
  }
  patched++;
});
if (patched === 0) throw new Error('Excalidraw build produced no ASSETS_FALLBACK_URL to neutralise');
eachFile(exDir, '.mjs', (p) => {
  if (fs.readFileSync(p, 'utf8').includes(FALLBACK_START)) {
    throw new Error(`third-party font fallback survived in ${p}`);
  }
});

// Chrome logs a Permissions-Policy console error for the deprecated `unload`
// event, which the e2e suite treats as a failure. Excalidraw registers exactly
// one such handler; `pagehide` is the supported replacement and is not subject
// to that policy. Guard on the exact count so a future upstream change fails
// the build instead of silently patching something else.
let unloadPatches = 0;
eachFile(exDir, '.mjs', (p) => {
  const src = fs.readFileSync(p, 'utf8');
  const count = (src.match(/"unload"/g) || []).length;
  if (!count) return;
  if (count !== 1) throw new Error(`expected one "unload" handler, found ${count} in ${p}`);
  const next = src.replace(/"unload"/g, '"pagehide"');
  fs.writeFileSync(p, next);
  try {
    esbuild.transformSync(next, { loader: 'js' });
  } catch (err) {
    throw new Error(`patched Excalidraw chunk is not valid JavaScript (${p}): ${err.message}`);
  }
  unloadPatches++;
});
if (unloadPatches !== 1) throw new Error(`expected to patch one unload handler, patched ${unloadPatches}`);

// ---- Export engines (PDF/PPTX), loaded by runtime.js only when an export runs ----
// Each is one self-contained ESM file. jsPDF's optional HTML/SVG helpers (canvg,
// dompurify, html2canvas) are never used by the platform and are replaced by an empty
// module; pptxgenjs' Node-only imports are dropped through its "browser" field. Every
// bundled third-party package ships its licence in THIRD_PARTY_LICENSES.txt.
const emptyOptional = (names) => ({
  name: 'empty-optional',
  setup(build) {
    const filter = new RegExp(`^(${names.join('|')})$`);
    build.onResolve({ filter }, (args) => ({ path: args.path, namespace: 'empty-optional' }));
    build.onLoad({ filter: /.*/, namespace: 'empty-optional' }, () => ({ contents: 'export default null', loader: 'js' }));
  },
});

function bundledPackages(metafile) {
  const names = new Set();
  for (const input of Object.keys(metafile.inputs)) {
    const m = input.match(/node_modules\/((?:@[^/]+\/)?[^/]+)\//g);
    if (!m) continue;
    const last = m[m.length - 1].replace(/^node_modules\//, '').replace(/\/$/, '');
    names.add(last);
  }
  return [...names].sort();
}

function packageDir(name, fromInputs) {
  for (const input of fromInputs) {
    const i = input.lastIndexOf(`node_modules/${name}/`);
    if (i >= 0) return path.join(here, input.slice(0, i + `node_modules/${name}`.length));
  }
  return path.join(nm, name);
}

function thirdPartyLicences(metafile, dir) {
  const inputs = Object.keys(metafile.inputs);
  const parts = [];
  for (const name of bundledPackages(metafile)) {
    const base = packageDir(name, inputs);
    const meta = JSON.parse(fs.readFileSync(path.join(base, 'package.json'), 'utf8'));
    const file = fs.readdirSync(base).find((f) => /^licen[cs]e(\.(md|txt|markdown))?$/i.test(f));
    if (!file) throw new Error(`no licence file in bundled package ${name}`);
    const text = fs.readFileSync(path.join(base, file), 'utf8').trim();
    parts.push(`${name}@${meta.version} (${meta.license || 'see below'})\n${'-'.repeat(72)}\n${text}\n`);
  }
  fs.writeFileSync(path.join(out, dir, 'THIRD_PARTY_LICENSES.txt'), parts.join('\n\n'));
}

async function exportEngine(entryFile, outRel, plugins = []) {
  const res = await esbuild.build({
    entryPoints: [entryFile],
    outfile: path.join(out, outRel),
    bundle: true,
    format: 'esm',
    minify: true,
    target: 'es2022',
    platform: 'browser',
    legalComments: 'none',
    logLevel: 'warning',
    absWorkingDir: here,
    metafile: true,
    plugins,
  });
  thirdPartyLicences(res.metafile, path.posix.dirname(outRel));
}

await exportEngine(path.join(nm, 'html2canvas-pro/dist/html2canvas-pro.esm.js'), `${D.h2c}/html2canvas-pro.mjs`);
licence('html2canvas-pro', D.h2c);

await exportEngine(path.join(nm, 'jspdf/dist/jspdf.es.min.js'), `${D.jspdf}/jspdf.mjs`, [emptyOptional(['canvg', 'dompurify', 'html2canvas'])]);
licence('jspdf', D.jspdf);

await exportEngine(path.join(nm, 'pptxgenjs/dist/pptxgen.es.js'), `${D.pptx}/pptxgen.mjs`);
licence('pptxgenjs', D.pptx);

// oa-ui is first-party: its source lives in ./oa-ui and is shipped as is. Its stylesheet
// is served same-origin from /_runtime/libs/oa-ui@<major>/ so it can load before first paint.
copy(path.join(here, 'oa-ui/oa-ui.mjs'), `${D.oaui}/oa-ui.mjs`);
copy(path.join(here, 'oa-ui/LICENSE.txt'), `${D.oaui}/LICENSE.txt`);

// manifest.json drives the import map injected in artefact documents and the docs.
// "imports" maps bare specifiers to paths below /libs/.
const libs = [
  { name: 'preact', version: V.preact, license: pkg('preact').license, dir: D.preact,
    imports: {
      preact: shared.preact, 'preact/hooks': shared['preact/hooks'], 'preact/compat': shared['preact/compat'],
      'preact/jsx-runtime': shared['preact/jsx-runtime'], react: shared['preact/compat'], 'react-dom': shared['preact/compat'],
      'react-dom/client': `${D.preact}/client.mjs`, 'react/jsx-runtime': shared['preact/jsx-runtime'],
    } },
  { name: 'htm', version: V.htm, license: pkg('htm').license, dir: D.htm,
    imports: { htm: `${D.htm}/htm.mjs`, 'htm/preact': `${D.htm}/preact.mjs` } },
  { name: 'd3', version: V.d3, license: pkg('d3').license, dir: D.d3, imports: { d3: shared.d3 } },
  { name: 'plot', version: V.plot, license: pkg('@observablehq/plot').license, dir: D.plot,
    imports: { '@observablehq/plot': `${D.plot}/plot.mjs` } },
  { name: 'marked', version: V.marked, license: pkg('marked').license, dir: D.marked, imports: { marked: `${D.marked}/marked.mjs` } },
  { name: 'dompurify', version: V.dompurify, license: pkg('dompurify').license, dir: D.dompurify,
    imports: { dompurify: `${D.dompurify}/purify.mjs` } },
  { name: 'papaparse', version: V.papaparse, license: pkg('papaparse').license, dir: D.papaparse,
    imports: { papaparse: `${D.papaparse}/papaparse.mjs` } },
  { name: 'lucide', version: V.lucide, license: pkg('lucide').license, dir: D.lucide, imports: { lucide: `${D.lucide}/lucide.mjs` } },
  { name: 'three', version: V.three, license: pkg('three').license, dir: D.three,
    imports: { three: shared.three, 'three/addons/OrbitControls.js': `${D.three}/addons/OrbitControls.js`,
      'three/addons/GLTFLoader.js': `${D.three}/addons/GLTFLoader.js` } },
  { name: 'leaflet', version: V.leaflet, license: pkg('leaflet').license, dir: D.leaflet, imports: { leaflet: `${D.leaflet}/leaflet.esm.js` } },
  { name: 'pdfjs', version: V.pdfjs, license: pkg('pdfjs-dist').license, dir: D.pdfjs, imports: { 'pdfjs-dist': `${D.pdfjs}/pdf.min.mjs` } },
  { name: 'sql.js', version: V.sqljs, license: pkg('sql.js').license, dir: D.sqljs, imports: {} },
  { name: 'shiki', version: V.shiki, license: pkg('shiki').license, dir: D.shiki, imports: { shiki: `${D.shiki}/shiki.mjs` } },
  { name: 'apache-arrow', version: V.arrow, license: pkg('apache-arrow').license, dir: D.arrow,
    imports: { 'apache-arrow': `${D.arrow}/arrow.mjs` } },
  // Self-contained: no bare specifier is exported, so the import map is unchanged.
  { name: 'excalidraw', version: V.excalidraw, license: 'MIT', dir: D.excalidraw, imports: {} },
  { name: 'html2canvas-pro', version: V.h2c, license: pkg('html2canvas-pro').license, dir: D.h2c,
    imports: { 'html2canvas-pro': `${D.h2c}/html2canvas-pro.mjs` } },
  { name: 'jspdf', version: V.jspdf, license: pkg('jspdf').license, dir: D.jspdf, imports: { jspdf: `${D.jspdf}/jspdf.mjs` } },
  { name: 'pptxgenjs', version: V.pptx, license: pkg('pptxgenjs').license, dir: D.pptx,
    imports: { pptxgenjs: `${D.pptx}/pptxgen.mjs` } },
  { name: 'oa-ui', version: V.oaui, license: 'first-party', dir: D.oaui, imports: { 'oa-ui': `${D.oaui}/oa-ui.mjs` } },
];
for (const l of libs) {
  for (const p of Object.values(l.imports)) {
    if (!fs.existsSync(path.join(out, p))) throw new Error(`manifest points to a missing file: ${p}`);
  }
}
fs.writeFileSync(path.join(out, 'manifest.json'), JSON.stringify({ libs }, null, 2) + '\n');
console.log(`built ${libs.length} libraries into ${path.relative(process.cwd(), out)}`);
