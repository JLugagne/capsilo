import { onTheme, token } from 'oa-ui';

const diagrams = Array.from(document.querySelectorAll('.diagram')).map((fig) => ({
  target: fig.querySelector('.mermaid'),
  source: fig.querySelector('.source').textContent.trim(),
}));
const tocEl = document.getElementById('toc');
const nav = document.getElementById('toc-nav');
const wide = window.matchMedia('(min-width: 861px)');
let renderSeq = 0;

async function drawDiagrams() {
  const mermaid = window.mermaid;
  if (!mermaid) return;
  await document.fonts.ready;
  const seq = ++renderSeq;
  mermaid.initialize({
    startOnLoad: false,
    theme: 'base',
    securityLevel: 'strict',
    sequence: { useMaxWidth: false, actorMargin: 10, width: 120, messageMargin: 36, messageFontSize: 16, actorFontSize: 16, noteFontSize: 18, boxMargin: 8 },
    flowchart: { useMaxWidth: false },
    themeVariables: {
      fontFamily: token('font'),
      fontSize: '20px',
      background: token('surface-2'),
      primaryColor: token('surface'),
      primaryTextColor: token('fg'),
      primaryBorderColor: token('border-strong'),
      secondaryColor: token('accent-soft'),
      tertiaryColor: token('surface'),
      lineColor: token('muted'),
      textColor: token('fg'),
      actorBkg: token('surface'),
      actorBorder: token('border-strong'),
      actorTextColor: token('fg'),
      actorLineColor: token('border-strong'),
      signalColor: token('fg-2'),
      signalTextColor: token('fg'),
      sequenceNumberColor: token('primary-fg'),
      noteBkgColor: token('accent-soft'),
      noteTextColor: token('fg'),
      noteBorderColor: token('accent-border'),
    },
  });
  for (const [i, d] of diagrams.entries()) {
    try {
      const { svg } = await mermaid.render('doc-diagram-' + seq + '-' + i, d.source);
      if (seq === renderSeq) d.target.innerHTML = svg;
    } catch (e) {
      d.target.textContent = 'The diagram could not be drawn.';
    }
  }
}

function drawMath() {
  if (!window.katex) return;
  document.querySelectorAll('.math[data-tex]').forEach((el) => {
    window.katex.render(el.getAttribute('data-tex'), el, { displayMode: true, throwOnError: false });
  });
}

function buildToc() {
  const heads = Array.from(document.querySelectorAll('.doc h2'));
  const links = heads.map((h) => {
    const a = document.createElement('a');
    a.href = '#' + h.id;
    a.textContent = h.textContent;
    nav.appendChild(a);
    return a;
  });
  const spy = new IntersectionObserver((entries) => {
    for (const en of entries) {
      if (!en.isIntersecting) continue;
      links.forEach((a) => a.removeAttribute('aria-current'));
      links[heads.indexOf(en.target)].setAttribute('aria-current', 'true');
    }
  }, { rootMargin: '0px 0px -70% 0px' });
  heads.forEach((h) => spy.observe(h));
  nav.addEventListener('click', () => { if (!wide.matches) tocEl.open = false; });
}

const zoom = document.getElementById('zoom');
const zoomBody = document.getElementById('zoom-body');
let zoomLevel = 1;
let zoomBase = 0;

function applyZoom() {
  const svgEl = zoomBody.querySelector('svg');
  if (svgEl) svgEl.style.width = Math.round(zoomBase * zoomLevel) + 'px';
}

function fitZoom() {
  zoomLevel = Math.max(0.3, (zoomBody.clientWidth - 32) / zoomBase);
  applyZoom();
}

function openZoom(fig) {
  const svgEl = fig.querySelector('.mermaid svg');
  if (!svgEl) return;
  const copy = svgEl.cloneNode(true);
  const vb = svgEl.viewBox.baseVal;
  zoomBase = vb && vb.width ? vb.width : svgEl.getBoundingClientRect().width;
  copy.style.maxWidth = 'none';
  copy.style.height = 'auto';
  zoomBody.replaceChildren(copy);
  zoom.showModal();
  fitZoom();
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

document.querySelectorAll('[data-zoom]').forEach((btn) => { btn.onclick = () => openZoom(btn.closest('.diagram')); });
document.getElementById('zoom-in').onclick = () => setZoom(1.25);
document.getElementById('zoom-out').onclick = () => setZoom(0.8);
document.getElementById('zoom-fit').onclick = fitZoom;
document.getElementById('zoom-close').onclick = () => zoom.close();
exportButton(document.getElementById('print'), 'pdf');

tocEl.open = wide.matches;
wide.addEventListener('change', () => { tocEl.open = wide.matches; });
tocEl.querySelector('summary').addEventListener('click', (e) => { if (wide.matches) e.preventDefault(); });
buildToc();
drawMath();
onTheme(drawDiagrams);
