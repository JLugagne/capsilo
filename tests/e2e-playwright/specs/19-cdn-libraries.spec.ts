import { test, expect } from '@playwright/test';
import { ALICE, APP_URL, CleanupTracker, createArtefactAPI, loginContext, watchPageErrors } from '../helpers/api';
import { E2E_CDN_ORIGIN, artefactOrigin } from '../helpers/domains';

const FRAME = 'iframe[data-testid="sandboxed-artefact-frame"]';

// The artefact uses the platform libraries from cdn.<artefact domain> through the injected
// import map and __artefact.lib(), compiles WebAssembly, and still cannot eval JavaScript,
// reach the app, or use the library host as a write channel.
const LIBS_ARTEFACT = `<!doctype html>
<html><head><meta charset="utf-8"></head>
<body>
<div id="app">RUNNING</div>
<pre id="report">RUNNING</pre>
<script type="module">
import { h, render } from 'preact';
import { useState } from 'preact/hooks';
import htm from 'htm';
import { marked } from 'marked';
import DOMPurify from 'dompurify';
import * as d3 from 'd3';
const html = htm.bind(h);
const report = {};
function App() { const [n] = useState(3); return html\`<p id="preact">preact \${n}</p>\`; }
render(html\`<\${App} />\`, document.getElementById('app'));
report.cdn = window.__artefact.cdn;
report.markdown = DOMPurify.sanitize(marked.parse('**bold** <img src=x onerror=alert(1)>'));
report.d3 = String(d3.sum([1, 2, 3]));
try {
  const s = document.createElement('script');
  s.src = window.__artefact.lib('sql.js@1.17.0/sql-wasm.js');
  await new Promise((ok, ko) => { s.onload = ok; s.onerror = ko; document.head.appendChild(s); });
  const SQL = await window.initSqlJs({ locateFile: (f) => window.__artefact.lib('sql.js@1.17.0/' + f) });
  const db = new SQL.Database();
  report.wasm = String(db.exec('SELECT 40 + 2 AS v')[0].values[0][0]);
} catch (e) { report.wasm = 'ERR:' + e; }
try { report.eval = String(eval('1 + 1')); } catch (e) { report.eval = 'BLOCKED:' + e.name; }
try { report.fn = String(new Function('return 2')()); } catch (e) { report.fn = 'BLOCKED:' + e.name; }
try {
  const r = await fetch(window.__artefact.cdn.replace(/\\/libs\\/$/, '') + '/api/v1/me', { credentials: 'omit' });
  report.cdnApi = 'STATUS:' + r.status;
} catch (e) { report.cdnApi = 'BLOCKED:' + e.name; }
try {
  const r = await fetch(window.__artefact.lib('preact@11.3.0/preact.mjs'), { method: 'POST', body: 'x' });
  await r.text();
  report.cdnWrite = 'STATUS:' + r.status;
} catch (e) { report.cdnWrite = 'BLOCKED:' + e.name; }
try { window.__artefact.lib('../../api/v1/me'); report.libEscape = 'ALLOWED'; } catch (e) { report.libEscape = 'BLOCKED'; }
try {
  const r = await fetch(window.__artefact.lib('pyodide@314.0.8/pyodide.mjs'), { method: 'HEAD' });
  report.pyodide = r.status === 200 ? 'AVAILABLE' : 'NOT_AVAILABLE:' + r.status;
} catch (e) { report.pyodide = 'ERR:' + e; }
document.getElementById('report').textContent = JSON.stringify(report);
</script>
</body></html>`;

test.describe('19 — Runtime libraries from the shared CDN host', () => {
  const tracker = new CleanupTracker();

  test.afterEach(async ({ context }) => {
    await tracker.cleanup(context);
  });

  test('an artefact imports CDN libraries and compiles WebAssembly, but eval stays blocked and the CDN is read-only', async ({ page, context }) => {
    const getErrors = watchPageErrors(page);
    const dialogs: string[] = [];
    page.on('dialog', async (d) => {
      dialogs.push(d.message());
      await d.dismiss();
    });
    await loginContext(context, ALICE);
    const art = await createArtefactAPI(context, tracker, {
      kind: 'code',
      title: 'CDN libraries',
      files: [{ path: 'index.html', mime_type: 'text/html', content: LIBS_ARTEFACT }],
    });

    await page.goto(`${APP_URL}/a/${art.id}`, { waitUntil: 'networkidle' });
    const frame = page.frameLocator(FRAME);
    await expect(frame.locator('#preact')).toHaveText('preact 3', { timeout: 20_000 });
    await expect(frame.locator('#report')).not.toHaveText('RUNNING', { timeout: 30_000 });
    const report = JSON.parse((await frame.locator('#report').textContent()) || '{}');

    expect(report.cdn).toBe(`${E2E_CDN_ORIGIN}/libs/`);
    expect(report.d3).toBe('6');
    expect(report.markdown).toContain('<strong>bold</strong>');
    expect(report.markdown).not.toContain('onerror');
    expect(report.wasm).toBe('42');
    expect(report.eval).toMatch(/^BLOCKED:/);
    expect(report.fn).toMatch(/^BLOCKED:/);
    expect(report.cdnApi).toBe('STATUS:404');
    expect(report.cdnWrite).toMatch(/^(STATUS:405|BLOCKED:)/);
    expect(report.libEscape).toBe('BLOCKED');
    expect(report.pyodide).toMatch(/^(AVAILABLE|NOT_AVAILABLE:404)$/);

    // The host page itself never loads anything from the library host.
    const hostScripts = await page.evaluate(() => Array.from(document.scripts).map((s) => s.src));
    for (const src of hostScripts) expect(src.startsWith(E2E_CDN_ORIGIN)).toBeFalsy();
    expect(new URL(page.url()).origin).toBe(new URL(APP_URL).origin);
    expect(artefactOrigin(art.id)).not.toBe(E2E_CDN_ORIGIN);
    expect(dialogs).toEqual([]);
    // The probes above log expected CSP / 404 console errors; uncaught page errors must not happen.
    expect(getErrors().filter((e) => e.startsWith('pageerror'))).toEqual([]);
  });
});
