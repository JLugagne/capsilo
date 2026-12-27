import { onTheme, token } from 'oa-ui';
import DOMPurify from 'dompurify';

const slides = Array.from(document.querySelectorAll('.slide'));
const bar = document.getElementById('bar');
const counter = document.getElementById('counter');
const notesEl = document.getElementById('notes');
const notesBtn = document.getElementById('toggle-notes');
const diagram = document.getElementById('diagram');
const source = document.getElementById('diagram-source').textContent.trim();
const narrow = window.matchMedia('(max-width: 640px)');
let idx = 0;
let renderSeq = 0;

function render() {
  slides.forEach((s, i) => s.classList.toggle('active', i === idx));
  bar.style.width = (((idx + 1) / slides.length) * 100) + '%';
  counter.textContent = (idx + 1) + ' / ' + slides.length;
  notesEl.textContent = 'Notes: ' + (slides[idx].dataset.notes || 'No notes on this slide.');
  slides[idx].scrollTop = 0;
}

function steps(slide) {
  return Array.from(slide.querySelectorAll('[data-step]'));
}

function advance() {
  const hidden = slides[idx].querySelector('[data-step]:not(.revealed)');
  if (hidden) {
    hidden.classList.add('revealed');
    hidden.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
    return;
  }
  if (idx < slides.length - 1) {
    idx++;
    steps(slides[idx]).forEach((s) => s.classList.remove('revealed'));
    render();
  }
}

function prev() {
  const shown = slides[idx].querySelectorAll('[data-step].revealed');
  if (shown.length) { shown[shown.length - 1].classList.remove('revealed'); return; }
  if (idx > 0) {
    idx--;
    steps(slides[idx]).forEach((s) => s.classList.add('revealed'));
    render();
  }
}

function toggleNotes() {
  notesEl.hidden = !notesEl.hidden;
  notesBtn.setAttribute('aria-pressed', String(!notesEl.hidden));
}

function toggleFullscreen() {
  if (!document.fullscreenElement) document.documentElement.requestFullscreen?.();
  else document.exitFullscreen?.();
}

function parseMermaidSvg(svg) {
  // Sanitize the generated markup before parsing it; Mermaid HTML labels live in
  // <foreignObject>, an HTML integration point, so keep that element and sanitize its children.
  const safeSvg = DOMPurify.sanitize(svg, {
    ADD_TAGS: ['foreignObject'],
    HTML_INTEGRATION_POINTS: { foreignobject: true },
    FORBID_TAGS: ['script', 'iframe', 'object', 'embed'],
  });
  const doc = new DOMParser().parseFromString(safeSvg, 'image/svg+xml');
  const svgEl = doc.documentElement;
  if (
    !svgEl ||
    svgEl.localName !== 'svg' ||
    svgEl.namespaceURI !== 'http://www.w3.org/2000/svg' ||
    doc.querySelector('parsererror')
  ) {
    throw new Error('Invalid Mermaid SVG output');
  }
  svgEl.querySelectorAll('script, iframe, object, embed').forEach((el) => el.remove());
  for (const el of [svgEl, ...svgEl.querySelectorAll('*')]) {
    for (const attr of Array.from(el.attributes)) {
      const name = attr.name.toLowerCase();
      if (name.startsWith('on')) {
        el.removeAttribute(attr.name);
      } else if ((name === 'href' || name === 'xlink:href') && /^\s*(javascript|vbscript):/i.test(attr.value)) {
        el.removeAttribute(attr.name);
      }
    }
  }
  return document.importNode(svgEl, true);
}

async function drawDiagram() {
  const mermaid = window.mermaid;
  if (!mermaid) return;
  const seq = ++renderSeq;
  await document.fonts.ready;
  const text = narrow.matches ? source.replace(/^flowchart LR/, 'flowchart TB') : source;
  mermaid.initialize({
    startOnLoad: false,
    theme: 'base',
    securityLevel: 'strict',
    flowchart: { useMaxWidth: false, htmlLabels: true, padding: 14, nodeSpacing: 40, rankSpacing: 56 },
    themeVariables: {
      fontFamily: token('font'),
      fontSize: '18px',
      background: token('surface'),
      primaryColor: token('surface-2'),
      primaryTextColor: token('fg'),
      primaryBorderColor: token('border-strong'),
      secondaryColor: token('accent-soft'),
      tertiaryColor: token('surface'),
      lineColor: token('muted'),
      textColor: token('fg'),
      edgeLabelBackground: token('surface'),
    },
  });
  try {
    const { svg } = await mermaid.render('deck-diagram-' + seq, text);
    if (seq === renderSeq) diagram.replaceChildren(parseMermaidSvg(svg));
  } catch (e) {
    diagram.textContent = 'The diagram could not be drawn.';
  }
}

const zoom = document.getElementById('zoom');
const zoomBody = document.getElementById('zoom-body');
let zoomLevel = 1;
let zoomBase = 0;

function applyZoom() {
  const svgEl = zoomBody.querySelector('svg');
  if (svgEl) svgEl.style.width = Math.round(zoomBase * zoomLevel) + 'px';
}

function openZoom() {
  const svgEl = diagram.querySelector('svg');
  if (!svgEl) return;
  const copy = svgEl.cloneNode(true);
  const vb = svgEl.viewBox.baseVal;
  zoomBase = vb && vb.width ? vb.width : svgEl.getBoundingClientRect().width;
  copy.style.maxWidth = 'none';
  copy.style.height = 'auto';
  zoomBody.replaceChildren(copy);
  zoom.showModal();
  zoomLevel = Math.max(0.5, (zoomBody.clientWidth - 32) / zoomBase);
  applyZoom();
}

// Exports go through the platform (the sandbox blocks window.print()): signed-in readers get
// a PDF download; anonymous visitors and pages outside the viewer get a hint instead.
function exportButton(btn, format) {
  const label = btn.textContent;
  btn.onclick = async () => {
    const sdk = window.__artefact;
    if (!sdk || typeof sdk.export !== 'function') {
      btn.textContent = 'Use Export in the toolbar';
      return;
    }
    btn.disabled = true;
    btn.textContent = 'Exporting…';
    try {
      await sdk.export(format);
      btn.textContent = label;
    } catch (err) {
      btn.textContent = err && err.code === 'SIGN_IN_REQUIRED' ? 'Sign in to export' : 'Export failed';
      setTimeout(() => { btn.textContent = label; }, 4000);
    } finally {
      btn.disabled = false;
    }
  };
}

function setZoom(factor) {
  zoomLevel = Math.max(0.3, Math.min(5, zoomLevel * factor));
  applyZoom();
}

document.getElementById('next').onclick = advance;
document.getElementById('prev').onclick = prev;
notesBtn.onclick = toggleNotes;
exportButton(document.getElementById('print-pdf'), 'pdf');
document.querySelector('[data-zoom]').onclick = openZoom;
document.getElementById('zoom-in').onclick = () => setZoom(1.25);
document.getElementById('zoom-out').onclick = () => setZoom(0.8);
document.getElementById('zoom-fit').onclick = () => { zoomLevel = Math.max(0.3, (zoomBody.clientWidth - 32) / zoomBase); applyZoom(); };
document.getElementById('zoom-close').onclick = () => zoom.close();

window.addEventListener('keydown', (e) => {
  if (zoom.open || e.metaKey || e.ctrlKey || e.altKey) return;
  const tag = e.target && e.target.tagName;
  if (tag === 'INPUT' || tag === 'TEXTAREA' || (e.key === ' ' && tag === 'BUTTON')) return;
  if (e.key === 'ArrowRight' || e.key === ' ' || e.key === 'PageDown') { e.preventDefault(); advance(); }
  else if (e.key === 'ArrowLeft' || e.key === 'PageUp') { e.preventDefault(); prev(); }
  else if (e.key.toLowerCase() === 'n') toggleNotes();
  else if (e.key.toLowerCase() === 'f') toggleFullscreen();
});

let touchX = null;
let touchY = null;
window.addEventListener('touchstart', (e) => { touchX = e.touches[0].clientX; touchY = e.touches[0].clientY; }, { passive: true });
window.addEventListener('touchend', (e) => {
  if (touchX === null) return;
  const dx = e.changedTouches[0].clientX - touchX;
  const dy = e.changedTouches[0].clientY - touchY;
  touchX = null;
  if (Math.abs(dx) < 60 || Math.abs(dx) < Math.abs(dy) * 1.5) return;
  if (dx < 0) advance(); else prev();
}, { passive: true });

narrow.addEventListener('change', drawDiagram);
onTheme(drawDiagram);
render();
