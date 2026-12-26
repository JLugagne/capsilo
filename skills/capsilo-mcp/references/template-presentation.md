# Template: Interactive 16:9 Presentation Deck

Build presentations as plain HTML/CSS/JS decks: slide transitions, progressive reveals
(`data-step`), live **Mermaid** diagrams, presenter notes (`N`), fullscreen (`F`) and
one-page-per-slide PDF and PowerPoint export (`window.__artefact.export`). The deck uses the `oa-ui` kit
(`references/oa-ui.md`), so it is light in the light theme, dark in the dark theme, and
follows the viewer's theme live.

## Design checklist
- Keyboard: `ArrowRight` / `Space` / `PageDown` (next step or slide), `ArrowLeft` / `PageUp`
  (previous step or slide), `N` (notes), `F` (fullscreen). Add swipe on touch screens.
- Put `data-step="1"`, `data-step="2"` on cards so ideas build one at a time. Going back
  un-reveals the last step; entering a slide backwards shows all its steps.
- Colours come from `--oa-*` tokens only (no hex), so both themes work without extra code.
- Mermaid is drawn from JS with `theme: 'base'` and `themeVariables` read with `token()`, and
  redrawn in `onTheme()`. Keep labels at 16–18px and offer an **Enlarge** button that opens
  the diagram in an `oa-dialog` with zoom controls.
- On phones, slides scroll and keep bottom padding for the HUD so the last card is never
  hidden; switch `flowchart LR` to `TB`.
- Every slide is a `<section class="slide">` with its notes in `data-notes`: the platform export
  captures one PDF page or PowerPoint slide per `section.slide` (each shown active, every
  `[data-step]` revealed) and turns `data-notes` into speaker notes. The PDF button calls
  `window.__artefact.export('pdf')`; the viewer's Export menu also offers PowerPoint.
- `@media print`: `break-after: page` on each slide, `break-after: auto` on the last one.
- No inline `<script>` and no `onclick=""`: the artefact CSP blocks them. Wire buttons in
  `deck.js`.

## Starter structure (`index.html`, `style.css`, `deck.js`)

```html
<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width,initial-scale=1" />
  <title>Product keynote</title>
  <link rel="stylesheet" href="/_runtime/libs/oa-ui@1/oa-ui.css" />
  <link rel="stylesheet" href="/style.css" />
  <script src="/_runtime/libs/mermaid.min.js"></script>
</head>
<body>
  <div class="deck" id="deck">
    <section class="slide hero active" data-notes="Intro in 30 seconds.">
      <span class="oa-eyebrow">KEYNOTE · 2026</span>
      <h1>Impactful title</h1>
      <p class="lead">One clear sentence.</p>
    </section>
    <section class="slide" data-notes="Reveal the pillars with Space.">
      <span class="oa-eyebrow">01 · PILLARS</span>
      <h2>Three major advances</h2>
      <div class="grid-3">
        <div class="card" data-step="1"><h3>Pillar 1</h3><p>Concise explanation.</p></div>
        <div class="card" data-step="2"><h3>Pillar 2</h3><p>Concise explanation.</p></div>
      </div>
    </section>
    <section class="slide" data-notes="Walk through the flow.">
      <h2>Data flow</h2>
      <div class="diagram-box">
        <button type="button" class="oa-btn--sm oa-no-print" data-zoom>Enlarge</button>
        <div class="mermaid" id="diagram" role="img" aria-label="Source to pipeline to dashboard"></div>
        <pre id="diagram-source" hidden>
flowchart LR
  A[Source] --> B[Pipeline] --> C[Dashboard]
        </pre>
      </div>
    </section>
  </div>
  <aside id="notes" class="notes" hidden></aside>
  <footer class="hud oa-no-print">
    <div class="progress"><div id="bar"></div></div>
    <span id="counter">1 / 3</span>
    <button id="prev" aria-label="Previous">←</button>
    <button id="next" aria-label="Next">→</button>
    <button id="toggle-notes" aria-pressed="false">Notes (N)</button>
    <button id="print">PDF</button>
  </footer>
  <script type="module" src="/deck.js"></script>
</body>
</html>
```

Theme-aware Mermaid in `deck.js`:

```js
import { onTheme, token } from 'oa-ui';

const source = document.getElementById('diagram-source').textContent.trim();
let seq = 0;
async function drawDiagram() {
  const id = ++seq;
  await document.fonts.ready;
  mermaid.initialize({
    startOnLoad: false, theme: 'base', securityLevel: 'strict',
    themeVariables: {
      fontFamily: token('font'), fontSize: '18px',
      primaryColor: token('surface-2'), primaryTextColor: token('fg'),
      primaryBorderColor: token('border-strong'), lineColor: token('muted'),
      textColor: token('fg'), edgeLabelBackground: token('surface'),
    },
  });
  const { svg } = await mermaid.render('diagram-' + id, source);
  if (id === seq) document.getElementById('diagram').innerHTML = svg;
}
onTheme(drawDiagram);
const printBtn = document.getElementById('print');
printBtn.addEventListener('click', async () => {
  const label = printBtn.textContent;
  printBtn.disabled = true;
  printBtn.textContent = '…';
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

`advance()`: if the current slide has `[data-step]:not(.revealed)`, reveal the next one;
otherwise go to the next slide. Update `#bar` width, `#counter` and the notes text.
