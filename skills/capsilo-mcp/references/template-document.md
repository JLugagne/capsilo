# Template: Rich Technical Document / RFC / Report

Plain HTML/CSS/JS on the `oa-ui` kit (`references/oa-ui.md`) with built-in **Mermaid**
(`/_runtime/libs/mermaid.min.js`) and **KaTeX** (`/_runtime/libs/katex.min.css` +
`katex.min.js`): diagrams, equations, callouts, a table of contents and an A4 PDF download.
It follows the viewer's light/dark theme live.

## Design checklist
- Long-form text in `oa-prose` inside a ~780px column; tables with `oa-table`, statuses with
  `oa-badge`, asides with `oa-callout`.
- Table of contents built from the `h2` ids: sticky on desktop with the current section
  highlighted, a collapsible `<details>` on phones.
- Mermaid drawn from JS with `theme: 'base'` and `themeVariables` read with `token()`,
  redrawn in `onTheme()`. Keep text at 14px or more and give each diagram an **Enlarge**
  button (an `oa-dialog` with zoom) and an `aria-label` describing it.
- Equations: `katex.render(tex, el, { displayMode: true, throwOnError: false })`.
- PDF: the button calls `window.__artefact.export('pdf')` (the sandbox ignores `window.print()`);
  `oa-no-print` elements (TOC, buttons) are blanked in the export and hidden by `@media print`.
  Anonymous public-link visitors get `SIGN_IN_REQUIRED`: show a hint, never an error dialog.
- Stable `id`s on headings and sections so comments and TOC links stay anchored.
- No inline `<script>` and no `onclick=""`: the artefact CSP blocks them. Use `app.js`.

## Starter structure (`index.html`, `style.css`, `app.js`)

```html
<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width,initial-scale=1" />
  <title>RFC: Architecture</title>
  <link rel="stylesheet" href="/_runtime/libs/oa-ui@1/oa-ui.css" />
  <link rel="stylesheet" href="/_runtime/libs/katex.min.css" />
  <link rel="stylesheet" href="/style.css" />
  <script src="/_runtime/libs/mermaid.min.js"></script>
  <script src="/_runtime/libs/katex.min.js"></script>
</head>
<body>
  <div class="layout">
    <aside class="toc oa-no-print">
      <details id="toc" open><summary>Contents</summary><nav id="toc-nav"></nav></details>
      <button type="button" id="print" class="oa-btn--sm oa-btn--block">Download PDF</button>
    </aside>
    <article class="doc">
      <header class="oa-header">
        <div class="oa-header__titles"><span class="oa-eyebrow">RFC</span><h1>Document title</h1></div>
        <span class="oa-badge oa-badge--warn">Draft</span>
      </header>
      <div class="oa-prose">
        <h2 id="architecture">1. Architecture</h2>
        <figure class="diagram">
          <button type="button" class="oa-btn--sm oa-no-print" data-zoom>Enlarge</button>
          <div class="mermaid" role="img" aria-label="Client calls the API, which reads PostgreSQL"></div>
          <pre class="source" hidden>
flowchart LR
  Client[Web client] --> API[Go backend] --> PG[(PostgreSQL)]
          </pre>
        </figure>
        <h2 id="sizing">2. Sizing</h2>
        <div class="math" data-tex="L_{p99} = L_{\text{cpu}} + \frac{N}{R} \le 100\,\text{ms}"></div>
      </div>
    </article>
  </div>
  <script type="module" src="/app.js"></script>
</body>
</html>
```

```js
import { onTheme, token } from 'oa-ui';

async function drawDiagrams() {
  await document.fonts.ready;
  mermaid.initialize({ startOnLoad: false, theme: 'base', securityLevel: 'strict',
    themeVariables: { fontFamily: token('font'), primaryColor: token('surface'),
      primaryTextColor: token('fg'), primaryBorderColor: token('border-strong'),
      lineColor: token('muted'), textColor: token('fg') } });
  for (const [i, fig] of document.querySelectorAll('.diagram').entries()) {
    const { svg } = await mermaid.render('d' + i + '-' + Date.now(), fig.querySelector('.source').textContent);
    fig.querySelector('.mermaid').innerHTML = svg;
  }
}
onTheme(drawDiagrams);
document.querySelectorAll('.math[data-tex]').forEach((el) =>
  katex.render(el.dataset.tex, el, { displayMode: true, throwOnError: false }));
const printBtn = document.getElementById('print');
printBtn.addEventListener('click', async () => {
  const label = printBtn.textContent;
  printBtn.disabled = true;
  printBtn.textContent = 'Exporting…';
  try {
    await window.__artefact.export('pdf');
    printBtn.textContent = label;
  } catch (err) {
    printBtn.textContent = err?.code === 'SIGN_IN_REQUIRED' ? 'Sign in to export' : 'Export failed';
    setTimeout(() => { printBtn.textContent = label; }, 4000);
  } finally {
    printBtn.disabled = false;
  }
});
```
