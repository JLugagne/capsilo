import { h, svg, onTheme, palette, user, canEdit, act, confirm, plural } from 'oa-ui';

const W = 176;
const H = 40;
const GX = 56;
const GY = 14;
const MAX_TEXT = 80;

const SAMPLE = [
  ['root', null, 'Aurora launch'],
  ['sample-1', 'root', 'Product'],
  ['sample-2', 'sample-1', 'Beta feedback'],
  ['sample-3', 'sample-1', 'Pricing tiers'],
  ['sample-4', 'sample-1', 'Onboarding flow'],
  ['sample-5', 'root', 'Marketing'],
  ['sample-6', 'sample-5', 'Launch site'],
  ['sample-7', 'sample-5', 'Announcement email'],
  ['sample-8', 'sample-5', 'Webinar series'],
  ['sample-9', 'root', 'Support'],
  ['sample-10', 'sample-9', 'Help centre articles'],
  ['sample-11', 'sample-9', 'Escalation playbook'],
  ['sample-12', 'root', 'Partners'],
  ['sample-13', 'sample-12', 'Integration list'],
  ['sample-14', 'sample-12', 'Press briefing'],
].map(([id, parent, text], i) => ({ id, parent, text, order: i }));

const ICONS = {
  child: 'M6 4v9a3 3 0 0 0 3 3h4 M18 13v6 M15 16h6',
  sibling: 'M5 5v14 M5 12h8 M18 9v6 M15 12h6',
  rename: 'M4 20h4L19 9a2.1 2.1 0 0 0-3-3L5 17z M14 7l3 3',
  del: 'M5 7h14 M10 11v6 M14 11v6 M7 7l1 13h8l1-13 M9 7V4h6v3',
  zoomIn: 'M11 18a7 7 0 1 1 0-14 7 7 0 0 1 0 14z M20 20l-4-4 M11 8v6 M8 11h6',
  zoomOut: 'M11 18a7 7 0 1 1 0-14 7 7 0 0 1 0 14z M20 20l-4-4 M8 11h6',
  fit: 'M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8z M12 2v3 M12 19v3 M2 12h3 M19 12h3',
  full: 'M4 9V4h5 M15 4h5v5 M20 15v5h-5 M9 20H4v-5',
};

const me = await user();
let provider = null;
try {
  provider = await window.__artefact.yjs('map');
} catch (_) {}

const stage = document.getElementById('stage');
const canvas = document.getElementById('canvas');
const svgEl = document.getElementById('svg');
const statusEl = document.getElementById('status');
const labelEl = document.getElementById('label');
const sampleNote = document.getElementById('sample-note');
const sampleBadge = document.getElementById('sample-badge');

if (!provider) {
  statusEl.textContent = 'Live editing is unavailable: open this artefact from its page.';
  throw new Error('yjs unavailable');
}

const doc = provider.doc;
const nodes = doc.getMap('nodes');
const editable = canEdit(me) && !provider.readOnly;
provider.onError((err) => { statusEl.textContent = String((err && err.message) || err); });

let selected = null;
let orgMode = false;
let view = { x: 0, y: 0, k: 1 };
let autoFit = true;
let lastTap = { id: null, t: 0 };
let lastPos = {};

function icon(name) {
  return svg('svg', { viewBox: '0 0 24 24', 'aria-hidden': 'true' }, svg('path', { d: ICONS[name] }));
}

function snapshot() {
  const all = [];
  nodes.forEach((v, id) => {
    if (v && typeof v === 'object') all.push({ id, parent: v.parent || null, text: String(v.text || ''), order: Number(v.order) || 0 });
  });
  if (!all.length) return SAMPLE.map((n) => ({ ...n }));
  const ids = new Set(all.map((n) => n.id));
  all.forEach((n) => { if (n.id !== 'root' && (!n.parent || !ids.has(n.parent))) n.parent = ids.has('root') ? 'root' : null; });
  return all;
}

function isSample() {
  return nodes.size === 0;
}

function childrenOf(id, all) {
  return all.filter((n) => n.parent === id).sort((a, b) => (a.order - b.order) || (a.id < b.id ? -1 : 1));
}

function layout(all) {
  const pos = {};
  const seen = new Set();
  let cursor = 0;
  function walk(id, depth) {
    seen.add(id);
    const kids = childrenOf(id, all).filter((c) => !seen.has(c.id));
    const along = depth * ((orgMode ? H : W) + GX);
    let across;
    if (!kids.length) {
      across = cursor;
      cursor += (orgMode ? W : H) + GY;
    } else {
      const ys = kids.map((c) => walk(c.id, depth + 1));
      across = (ys[0] + ys[ys.length - 1]) / 2;
    }
    pos[id] = orgMode ? { x: across, y: along } : { x: along, y: across };
    return across;
  }
  if (all.some((n) => n.id === 'root')) walk('root', 0);
  return pos;
}

function edgePath(a, b) {
  if (orgMode) {
    const x1 = a.x + W / 2; const y1 = a.y + H; const x2 = b.x + W / 2; const y2 = b.y; const m = (y1 + y2) / 2;
    return `M${x1},${y1} C${x1},${m} ${x2},${m} ${x2},${y2}`;
  }
  const x1 = a.x + W; const y1 = a.y + H / 2; const x2 = b.x; const y2 = b.y + H / 2; const m = (x1 + x2) / 2;
  return `M${x1},${y1} C${m},${y1} ${m},${y2} ${x2},${y2}`;
}

function applyView() {
  if (svgEl.firstChild) svgEl.firstChild.setAttribute('transform', `translate(${view.x},${view.y}) scale(${view.k})`);
}

function fit() {
  const pts = Object.values(lastPos);
  const r = svgEl.getBoundingClientRect();
  if (!pts.length || !r.width) return;
  const minX = Math.min(...pts.map((p) => p.x));
  const maxX = Math.max(...pts.map((p) => p.x)) + W;
  const minY = Math.min(...pts.map((p) => p.y));
  const maxY = Math.max(...pts.map((p) => p.y)) + H;
  const k = Math.max(0.2, Math.min(1.2, r.width / (maxX - minX + 48), r.height / (maxY - minY + 48)));
  view = { k, x: (r.width - (maxX - minX) * k) / 2 - minX * k, y: (r.height - (maxY - minY) * k) / 2 - minY * k };
  applyView();
}

function reveal(id) {
  const p = lastPos[id];
  const r = svgEl.getBoundingClientRect();
  if (!p || !r.width) return;
  const x = p.x * view.k + view.x;
  const y = p.y * view.k + view.y;
  if (x < 8 || y < 8 || x + W * view.k > r.width - 8 || y + H * view.k > r.height - 8) {
    view.x = r.width / 2 - (p.x + W / 2) * view.k;
    view.y = r.height / 2 - (p.y + H / 2) * view.k;
    applyView();
  }
}

function branchColours(all) {
  const colours = palette();
  const byId = new Map(all.map((n) => [n.id, n]));
  const out = {};
  childrenOf('root', all).forEach((t, i) => { out[t.id] = colours[i % colours.length]; });
  const colourOf = (id, guard = 0) => {
    if (out[id] || guard > 64) return out[id];
    const n = byId.get(id);
    const c = n && n.parent ? colourOf(n.parent, guard + 1) : null;
    if (c) out[id] = c;
    return c;
  };
  all.forEach((n) => colourOf(n.id));
  return out;
}

function depthOf(all) {
  const byId = new Map(all.map((n) => [n.id, n]));
  const out = {};
  all.forEach((n) => {
    let d = 0;
    let cur = n;
    while (cur && cur.parent && d < 64) { d++; cur = byId.get(cur.parent); }
    out[n.id] = d;
  });
  return out;
}

function render() {
  const all = snapshot();
  const pos = layout(all);
  lastPos = pos;
  if (selected && !pos[selected]) selected = null;
  const colours = branchColours(all);
  const depth = depthOf(all);
  const ink = palette()[0];
  const g = svg('g');
  all.forEach((n) => {
    if (n.parent && pos[n.id] && pos[n.parent]) g.append(svg('path', { class: 'edge', d: edgePath(pos[n.parent], pos[n.id]), style: { '--c': colours[n.id] || ink } }));
  });
  all.forEach((n) => {
    const p = pos[n.id];
    if (!p) return;
    const cls = ['node', n.id === 'root' && 'root', depth[n.id] === 1 && 'depth-1', n.id === selected && 'sel'];
    const label = n.text.length > 24 ? n.text.slice(0, 23) + '…' : n.text;
    g.append(svg('g', { class: cls, transform: `translate(${p.x},${p.y})`, 'data-id': n.id, style: { '--c': colours[n.id] || ink } },
      svg('title', {}, n.text),
      svg('rect', { width: W, height: H }),
      svg('text', { x: W / 2, y: H / 2 }, label)));
  });
  svgEl.replaceChildren(g);
  if (autoFit) fit(); else applyView();
  svgEl.dataset.count = String(all.length);
  const sample = isSample();
  sampleBadge.hidden = !sample;
  sampleNote.hidden = !(sample && editable);
  statusEl.textContent = plural(all.length, 'idea');
  syncControls();
}

function syncControls() {
  const has = editable && !!selected;
  const isRoot = selected === 'root';
  const setDisabled = (id, v) => { const b = document.getElementById(id); if (b) b.disabled = v; };
  labelEl.disabled = !has;
  setDisabled('add-child', !has);
  setDisabled('add-sibling', !has || isRoot);
  setDisabled('rename', !has);
  setDisabled('del', !has || isRoot);
  if (document.activeElement !== labelEl) {
    const cur = selected && snapshot().find((n) => n.id === selected);
    labelEl.value = cur ? cur.text : '';
  }
}

function materialize() {
  if (!isSample()) return;
  doc.transact(() => SAMPLE.forEach((n) => nodes.set(n.id, { parent: n.parent, text: n.text, order: n.order })));
}

function newId() {
  return 'n' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6);
}

function select(id) {
  selected = id;
  render();
  if (id) reveal(id);
}

function addNode(parent) {
  if (!editable || !parent) return;
  materialize();
  const order = childrenOf(parent, snapshot()).reduce((m, c) => Math.max(m, c.order), 0) + 1;
  const id = newId();
  selected = id;
  nodes.set(id, { parent, text: 'New idea', order });
  reveal(id);
  labelEl.focus();
  labelEl.select();
}

function addSibling() {
  const cur = selected && snapshot().find((n) => n.id === selected);
  if (cur && cur.parent) addNode(cur.parent);
}

function startRename() {
  if (!editable || !selected) return;
  labelEl.focus();
  labelEl.select();
}

async function remove() {
  if (!editable || !selected || selected === 'root') return;
  const all = snapshot();
  const target = all.find((n) => n.id === selected);
  if (!target) return;
  const dead = new Set([selected]);
  let grew = true;
  while (grew) {
    grew = false;
    all.forEach((n) => { if (n.parent && dead.has(n.parent) && !dead.has(n.id)) { dead.add(n.id); grew = true; } });
  }
  const subs = dead.size - 1;
  const ok = await confirm({
    title: 'Delete this idea?',
    message: subs ? `"${target.text}" and its ${plural(subs, 'sub-idea')} will be removed.` : `"${target.text}" will be removed.`,
    confirmLabel: 'Delete',
    danger: true,
  });
  if (!ok) return;
  materialize();
  const r = await act(async () => { doc.transact(() => dead.forEach((d) => nodes.delete(d))); }, { success: 'Idea deleted' });
  if (r.ok) { selected = null; render(); }
}

function move(key) {
  const all = snapshot();
  const cur = all.find((n) => n.id === (selected || 'root'));
  if (!cur) return;
  const kids = childrenOf(cur.id, all);
  const sibs = cur.parent ? childrenOf(cur.parent, all) : [];
  const i = sibs.findIndex((n) => n.id === cur.id);
  const keys = orgMode
    ? { child: 'ArrowDown', parent: 'ArrowUp', before: 'ArrowLeft', after: 'ArrowRight' }
    : { child: 'ArrowRight', parent: 'ArrowLeft', before: 'ArrowUp', after: 'ArrowDown' };
  let next = null;
  if (key === keys.child && kids.length) next = kids[Math.floor((kids.length - 1) / 2)];
  else if (key === keys.parent && cur.parent) next = all.find((n) => n.id === cur.parent);
  else if (key === keys.before && i > 0) next = sibs[i - 1];
  else if (key === keys.after && i >= 0 && i < sibs.length - 1) next = sibs[i + 1];
  if (next) select(next.id);
}

function zoom(f, cx, cy) {
  const r = svgEl.getBoundingClientRect();
  const px = cx == null ? r.width / 2 : cx;
  const py = cy == null ? r.height / 2 : cy;
  const k = Math.max(0.15, Math.min(4, view.k * f));
  view.x = px - ((px - view.x) / view.k) * k;
  view.y = py - ((py - view.y) / view.k) * k;
  view.k = k;
  autoFit = false;
  applyView();
}

function toggleFullscreen() {
  const on = stage.classList.toggle('max');
  document.getElementById('fullscreen').setAttribute('aria-pressed', String(on));
  if (on && stage.requestFullscreen) stage.requestFullscreen().catch(() => {});
  else if (!on && document.fullscreenElement) document.exitFullscreen().catch(() => {});
  autoFit = true;
  requestAnimationFrame(render);
}

function btn(id, label, ic, onclick, extra = {}) {
  return h('button', { id, type: 'button', title: label, 'aria-label': label, onclick, ...extra }, icon(ic));
}

const toolbar = document.getElementById('toolbar');
if (editable) {
  toolbar.append(
    btn('add-child', 'Add child (Tab)', 'child', () => addNode(selected)),
    btn('add-sibling', 'Add sibling (Enter)', 'sibling', addSibling),
    btn('rename', 'Rename (F2)', 'rename', startRename),
    btn('del', 'Delete (Del)', 'del', remove),
    h('span', { class: 'oa-sep' }),
  );
}
toolbar.append(
  btn('zoom-out', 'Zoom out', 'zoomOut', () => zoom(0.8)),
  btn('zoom-in', 'Zoom in', 'zoomIn', () => zoom(1.25)),
  btn('fit', 'Fit to screen', 'fit', () => { autoFit = true; fit(); }),
  h('span', { class: 'oa-sep' }),
  h('button', { id: 'layout', type: 'button', title: 'Switch layout', onclick: () => {
    orgMode = !orgMode;
    document.getElementById('layout').textContent = orgMode ? 'Mind map' : 'Org chart';
    autoFit = true;
    render();
  } }, 'Org chart'),
  btn('fullscreen', 'Fullscreen', 'full', toggleFullscreen, { 'aria-pressed': 'false' }),
);

document.getElementById('keep').addEventListener('click', async () => {
  const r = await act(async () => materialize(), { success: 'Sample kept: it is now your map' });
  if (r.ok) render();
});

labelEl.addEventListener('input', () => {
  if (!editable || !selected) return;
  const text = labelEl.value.slice(0, MAX_TEXT);
  materialize();
  const cur = nodes.get(selected);
  if (cur) nodes.set(selected, { ...cur, text });
});
labelEl.addEventListener('keydown', (e) => {
  if (e.key === 'Enter' || e.key === 'Escape') { e.preventDefault(); labelEl.blur(); canvas.focus(); }
});

canvas.addEventListener('keydown', (e) => {
  if (e.target !== canvas || e.metaKey || e.ctrlKey || e.altKey) return;
  if (e.key.startsWith('Arrow')) { e.preventDefault(); move(e.key); return; }
  if (e.key === 'Escape') { selected = null; render(); return; }
  if (!editable || !selected) return;
  if (e.key === 'Tab' && !e.shiftKey) { e.preventDefault(); addNode(selected); }
  else if (e.key === 'Enter') { e.preventDefault(); addSibling(); }
  else if (e.key === 'F2') { e.preventDefault(); startRename(); }
  else if (e.key === 'Delete' || e.key === 'Backspace') { e.preventDefault(); remove(); }
});

svgEl.addEventListener('wheel', (e) => {
  e.preventDefault();
  const r = svgEl.getBoundingClientRect();
  zoom(e.deltaY < 0 ? 1.1 : 0.9, e.clientX - r.left, e.clientY - r.top);
}, { passive: false });

const pointers = new Map();
let gesture = null;

function dist() {
  const pts = [...pointers.values()];
  return pts.length > 1 ? Math.hypot(pts[0].x - pts[1].x, pts[0].y - pts[1].y) : 0;
}

svgEl.addEventListener('pointerdown', (e) => {
  canvas.focus({ preventScroll: true });
  svgEl.setPointerCapture(e.pointerId);
  pointers.set(e.pointerId, { x: e.clientX, y: e.clientY });
  const hit = e.target.closest && e.target.closest('.node');
  gesture = pointers.size > 1
    ? { pinch: true, d: dist(), k: view.k }
    : { sx: e.clientX, sy: e.clientY, vx: view.x, vy: view.y, moved: false, id: hit ? hit.getAttribute('data-id') : null };
});
svgEl.addEventListener('pointermove', (e) => {
  if (!pointers.has(e.pointerId) || !gesture) return;
  pointers.set(e.pointerId, { x: e.clientX, y: e.clientY });
  if (gesture.pinch) {
    if (pointers.size > 1 && gesture.d) {
      const r = svgEl.getBoundingClientRect();
      const pts = [...pointers.values()];
      zoom(((dist() / gesture.d) * gesture.k) / view.k, (pts[0].x + pts[1].x) / 2 - r.left, (pts[0].y + pts[1].y) / 2 - r.top);
    }
    return;
  }
  const dx = e.clientX - gesture.sx;
  const dy = e.clientY - gesture.sy;
  if (!gesture.moved && Math.hypot(dx, dy) < 6) return;
  gesture.moved = true;
  autoFit = false;
  svgEl.classList.add('panning');
  view.x = gesture.vx + dx;
  view.y = gesture.vy + dy;
  applyView();
});
function endPointer(e) {
  pointers.delete(e.pointerId);
  svgEl.classList.remove('panning');
  const g = gesture;
  if (!pointers.size) gesture = null;
  if (!g || g.pinch || g.moved || e.type === 'pointercancel') return;
  if (g.id) {
    const now = Date.now();
    const double = lastTap.id === g.id && now - lastTap.t < 380;
    lastTap = { id: g.id, t: now };
    select(g.id);
    if (double) startRename();
  } else {
    lastTap = { id: null, t: 0 };
    select(null);
  }
}
svgEl.addEventListener('pointerup', endPointer);
svgEl.addEventListener('pointercancel', endPointer);

document.addEventListener('fullscreenchange', () => {
  if (!document.fullscreenElement && stage.classList.contains('max')) {
    stage.classList.remove('max');
    document.getElementById('fullscreen').setAttribute('aria-pressed', 'false');
    autoFit = true;
    render();
  }
});
new ResizeObserver(() => { if (autoFit) fit(); }).observe(svgEl);

nodes.observe(() => render());
onTheme(() => render());
