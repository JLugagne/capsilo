// Preview server for the starter templates: no Docker stack, no Go backend.
//
// Each template is served on its own origin, http://<template>.localhost:<port>/, the way
// the renderer serves each artefact on its own origin, so root-relative asset paths need no
// rewriting. Like domain.InjectRuntimeScript it injects the CDN import map and a runtime
// stand-in (stub.js). /_runtime/libs/ and /cdn/libs/ come from the same embedded
// directories the Go binary serves. Fixtures (tests/templates-preview/fixtures/<name>/)
// are served the same way, for pages that exercise the oa-ui kit directly.
//
// Usage: node harness/server.mjs [port]
import http from 'node:http';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const repo = path.resolve(here, '../../..');
const PORT = Number(process.argv[2] || process.env.PORT || 4599);
const TEMPLATES = path.join(repo, 'templates');
const FIXTURES = path.resolve(here, '../fixtures');
const CDN = path.join(repo, 'internal/pkg/cdnlibs/libs');
const RUNTIME_LIBS = path.join(repo, 'internal/renderer/inbound/http/libs');
const STUB = fs.readFileSync(path.join(here, 'stub.js'), 'utf8');

const TYPES = {
  '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.mjs': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8', '.json': 'application/json', '.svg': 'image/svg+xml', '.png': 'image/png',
  '.wasm': 'application/wasm', '.woff2': 'font/woff2', '.woff': 'font/woff', '.ttf': 'font/ttf', '.txt': 'text/plain; charset=utf-8',
};

function importMap() {
  const manifest = JSON.parse(fs.readFileSync(path.join(CDN, 'manifest.json'), 'utf8'));
  const imports = {};
  for (const lib of manifest.libs) {
    for (const [spec, p] of Object.entries(lib.imports || {})) imports[spec] = '/cdn/libs/' + p;
  }
  return JSON.stringify({ imports });
}
const IMPORT_MAP = importMap();

function rootFor(name) {
  for (const base of [TEMPLATES, FIXTURES]) {
    const dir = path.join(base, name);
    if (/^[a-z0-9-]+$/.test(name) && fs.existsSync(path.join(dir, 'manifest.json'))) return dir;
  }
  return null;
}

function titleFor(dir, name) {
  try {
    const m = JSON.parse(fs.readFileSync(path.join(dir, 'manifest.json'), 'utf8'));
    return String(m.placeholder || m.label || name).replace(/^e\.g\.\s*/i, '');
  } catch (_) {
    return name;
  }
}

const escapeHTML = (s) => s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

function inject(html) {
  const block = (/type\s*=\s*["']?importmap/i.test(html) ? '' : `<script type="importmap">${IMPORT_MAP}</script>`)
    + `<script>${STUB}</script>`;
  return /<head[^>]*>/i.test(html) ? html.replace(/<head[^>]*>/i, (m) => m + block) : block + html;
}

function send(res, code, body, type) {
  res.writeHead(code, { 'content-type': type || 'text/plain; charset=utf-8', 'cache-control': 'no-store' });
  res.end(body);
}

function inside(root, rel) {
  const full = path.normalize(path.join(root, rel));
  return full === root || full.startsWith(root + path.sep) ? full : null;
}

http.createServer((req, res) => {
  const host = String(req.headers.host || '').split(':')[0];
  const name = host.endsWith('.localhost') ? host.slice(0, -'.localhost'.length) : '';
  let p = decodeURIComponent(new URL(req.url, 'http://x').pathname);

  if (!name) {
    const list = fs.readdirSync(TEMPLATES).filter((d) => rootFor(d));
    return send(res, 200, list.map((d) => `<a href="http://${d}.localhost:${PORT}/">${d}</a>`).join('<br>'), TYPES['.html']);
  }
  const dir = rootFor(name);
  if (!dir) return send(res, 404, 'unknown template ' + name);

  let root = dir;
  let raw = true;
  if (p.startsWith('/cdn/libs/')) { root = CDN; p = p.slice('/cdn/libs'.length); }
  else if (p.startsWith('/_runtime/libs/')) { root = RUNTIME_LIBS; p = p.slice('/_runtime/libs'.length); }
  else raw = false;
  if (!raw && (p === '/' || p === '')) {
    let entry = 'index.html';
    try { entry = JSON.parse(fs.readFileSync(path.join(dir, 'manifest.json'), 'utf8')).entry_file || entry; } catch (_) {}
    p = '/' + entry;
  }
  const file = inside(root, p);
  if (!file || !fs.existsSync(file) || fs.statSync(file).isDirectory()) return send(res, 404, 'not found: ' + p);

  const ext = path.extname(file);
  let body = fs.readFileSync(file);
  if (!raw && ['.html', '.js', '.mjs', '.css', '.json'].includes(ext)) {
    const title = titleFor(dir, name);
    let text = body.toString('utf8').split('{{title_json}}').join(JSON.stringify(title)).split('{{title}}').join(escapeHTML(title));
    if (ext === '.html') text = inject(text);
    body = Buffer.from(text, 'utf8');
  }
  send(res, 200, body, TYPES[ext] || 'application/octet-stream');
}).listen(PORT, '127.0.0.1', () => console.log(`templates preview on http://<template>.localhost:${PORT}/`));
