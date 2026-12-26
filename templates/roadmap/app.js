import { h, svg, act, errorMessage, confirm, debounce, user, canEdit, onTheme, token, formatDate, plural } from 'oa-ui';

const DAY = 86400000;
const ROW = 34;
const LEFT = 150;
const TOP = 46;
const STATUS = {
  done: { label: 'Done', badge: 'oa-badge--ok', color: 'ok' },
  active: { label: 'In progress', badge: 'oa-badge--accent', color: 'accent' },
  planned: { label: 'Planned', badge: '', color: 'faint' },
  overdue: { label: 'Overdue', badge: 'oa-badge--danger', color: 'danger' },
};

const view = document.getElementById('view');
const newBtn = document.getElementById('new-item');
let me = { authenticated: false, role: 'read' };
let real = [];
let items = [];
let sample = false;
let scale = 1;
let mode = null;
const phone = window.matchMedia('(max-width: 640px)');

const str = (v, max) => String(v == null ? '' : v).slice(0, max || 2000);
const newId = () => 'r-' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6);
const parseDay = (s) => {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(String(s || ''));
  return m ? Date.UTC(+m[1], +m[2] - 1, +m[3]) : NaN;
};
const fmt = (t) => new Date(t).toISOString().slice(0, 10);
const todayUTC = () => parseDay(fmt(Date.now()));
const day = (t) => formatDate(t, { timeZone: 'UTC' });
const range = (a, b) => {
  const same = new Date(a).getUTCFullYear() === new Date(b).getUTCFullYear();
  return formatDate(a, { timeZone: 'UTC', year: same ? undefined : 'numeric' }) + ' – ' + formatDate(b, { timeZone: 'UTC' });
};
const pctOf = (d) => Math.max(0, Math.min(100, Number(d.data.progress) || 0));

function sampleItems() {
  const t = todayUTC();
  const rows = [
    ['Billing service migration', 'Platform', -50, 10, 85],
    ['Public API v2', 'Platform', 5, 75, 20],
    ['Audit logging', 'Platform', 60, 120, 0],
    ['Design tokens rollout', 'Design', -70, -15, 100],
    ['Onboarding redesign', 'Design', -20, 40, 55],
    ['Accessibility audit', 'Design', 45, 100, 0],
    ['Referral programme', 'Growth', -10, 50, 35],
    ['Pricing experiments', 'Growth', 40, 110, 0],
  ];
  return rows.map(([title, lane, s, e, progress], i) => ({
    id: 'sample-' + (i + 1),
    sample: true,
    data: { title, lane, start: fmt(t + s * DAY), end: fmt(t + e * DAY), progress },
  }));
}

function statusOf(d) {
  const p = pctOf(d);
  const t = todayUTC();
  if (p >= 100) return 'done';
  if (parseDay(d.data.end) < t) return 'overdue';
  if (p > 0 || parseDay(d.data.start) <= t) return 'active';
  return 'planned';
}

async function load() {
  let docs = [];
  try {
    const res = await window.artefactDB.query('items', { limit: 200 });
    docs = (res.items || []).filter((d) => d.data && typeof d.data === 'object');
  } catch (_) { docs = []; }
  real = docs.filter((d) => !isNaN(parseDay(d.data.start)) && !isNaN(parseDay(d.data.end)));
  sample = docs.length === 0;
  items = (sample ? sampleItems() : real).sort((a, b) => parseDay(a.data.start) - parseDay(b.data.start));
  render();
}

function laneRows(xOf, labelRight) {
  const lanes = [];
  const byLane = new Map();
  items.forEach((d) => {
    const lane = str(d.data.lane, 40) || 'General';
    if (!byLane.has(lane)) { byLane.set(lane, []); lanes.push(lane); }
    const rows = byLane.get(lane);
    const x = xOf(parseDay(d.data.start));
    let row = rows.find((r) => r.right < x);
    if (!row) { row = { right: -Infinity, items: [] }; rows.push(row); }
    row.items.push(d);
    row.right = Math.max(row.right, labelRight(d) + 12);
  });
  return lanes.map((lane) => ({ lane, rows: byLane.get(lane) }));
}

function barLabel(d) {
  const s = statusOf(d);
  const tail = s === 'active' ? pctOf(d) + '%' : STATUS[s].label;
  return str(d.data.title, 60) + ' · ' + tail;
}

function monthStart(t) { const d = new Date(t); return Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), 1); }
function nextMonth(t) { const d = new Date(t); return Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + 1, 1); }

function chart() {
  const edit = canEdit(me) && !sample;
  const t0 = todayUTC();
  const min = monthStart(Math.min(t0 - 14 * DAY, ...items.map((d) => parseDay(d.data.start))) - 7 * DAY);
  const max = nextMonth(Math.max(t0 + 30 * DAY, ...items.map((d) => parseDay(d.data.end))) + 14 * DAY);
  const avail = Math.max(320, view.clientWidth - LEFT - 190);
  const auto = Math.max(2, Math.min(14, avail / ((max - min) / DAY)));
  const pxPerDay = Math.max(0.8, Math.min(40, auto * scale));
  const xOf = (t) => LEFT + ((t - min) / DAY) * pxPerDay;
  const barWidth = (d) => Math.max(6, ((parseDay(d.data.end) - parseDay(d.data.start)) / DAY + 1) * pxPerDay);
  const labelRight = (d) => xOf(parseDay(d.data.start)) + barWidth(d) + 6 + barLabel(d).length * 7.2;
  const groups = laneRows(xOf, labelRight);
  const rowCount = groups.reduce((n, g) => n + g.rows.length, 0);
  const labelEnd = items.reduce((m, d) => Math.max(m, labelRight(d)), 0);
  const width = Math.ceil(Math.max(xOf(max) + 4, labelEnd + 16, view.clientWidth - 2));
  const height = TOP + Math.max(1, rowCount) * ROW + 6;
  const c = { border: token('border'), strong: token('border-strong'), fg: token('fg'), muted: token('muted'), band: token('surface-2'), surface: token('surface'), accent: token('accent'), accentFg: token('accent-fg') };
  const root = svg('svg', { id: 'gantt', width, height, viewBox: '0 0 ' + width + ' ' + height, role: 'img', 'aria-label': 'Roadmap timeline' });
  root.append(svg('rect', { x: 0, y: 0, width, height: TOP, fill: c.band }));

  let r = 0;
  groups.forEach((g, gi) => {
    const top = TOP + r * ROW;
    const h2 = g.rows.length * ROW;
    if (gi % 2 === 1) root.append(svg('rect', { x: 0, y: top, width, height: h2, fill: c.band, opacity: 0.5 }));
    r += g.rows.length;
  });

  for (let t = min; t < max; t = nextMonth(t)) {
    const x = xOf(t);
    const w = xOf(nextMonth(t)) - x;
    const d = new Date(t);
    const isQ = d.getUTCMonth() % 3 === 0;
    root.append(svg('line', { x1: x, x2: x, y1: isQ ? 0 : 22, y2: height, stroke: isQ ? c.strong : c.border }));
    if (isQ) root.append(svg('text', { x: x + 6, y: 15, fill: c.fg, 'font-size': 12, 'font-weight': 600 }, 'Q' + (d.getUTCMonth() / 3 + 1) + ' ' + d.getUTCFullYear()));
    const tx = xOf(Date.now());
    if (w >= 26 && !(tx > x - 24 && tx < x + 54)) root.append(svg('text', { x: x + 6, y: 38, fill: c.muted, 'font-size': 11 }, d.toLocaleString(undefined, { month: 'short', timeZone: 'UTC' })));
  }
  root.append(svg('line', { x1: 0, x2: width, y1: TOP, y2: TOP, stroke: c.strong }));

  r = 0;
  groups.forEach((g, gi) => {
    const top = TOP + r * ROW;
    if (gi > 0) root.append(svg('line', { x1: 0, x2: width, y1: top, y2: top, stroke: c.strong }));
    root.append(svg('text', { x: 12, y: top + 21, fill: c.fg, 'font-size': 12, 'font-weight': 600 }, g.lane.length > 18 ? g.lane.slice(0, 17) + '…' : g.lane));
    g.rows.forEach((row) => {
      const y = TOP + r * ROW;
      row.items.forEach((d) => {
        const s = statusOf(d);
        const color = token(STATUS[s].color);
        const x1 = xOf(parseDay(d.data.start));
        const w = barWidth(d);
        const pct = pctOf(d);
        const g2 = svg('g', { class: 'bar' + (edit ? ' editable' : '') });
        g2.append(svg('title', {}, str(d.data.title, 120) + ' - ' + STATUS[s].label + ' (' + day(parseDay(d.data.start)) + ' to ' + day(parseDay(d.data.end)) + ', ' + pct + '%)'),
          svg('rect', { class: 'hit', x: x1, y: y + 6, width: w, height: 22, rx: 5, fill: color, opacity: 0.28 }),
          svg('rect', { x: x1, y: y + 6, width: (w * pct) / 100, height: 22, rx: 5, fill: color }),
          svg('text', { x: x1 + w + 6, y: y + 21, fill: c.fg, 'font-size': 12 }, barLabel(d)));
        if (edit) {
          g2.setAttribute('role', 'button');
          g2.setAttribute('tabindex', '0');
          g2.setAttribute('aria-label', 'Edit ' + str(d.data.title, 120));
          g2.addEventListener('click', () => openForm(d));
          g2.addEventListener('keydown', (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); openForm(d); } });
        }
        root.append(g2);
      });
      r++;
    });
  });

  const todayX = xOf(Date.now());
  if (todayX > LEFT && todayX < width - 46) {
    root.append(svg('line', { x1: todayX, x2: todayX, y1: 22, y2: height, stroke: c.accent, 'stroke-width': 1.5, 'stroke-dasharray': '4 3' }),
      svg('rect', { x: todayX - 22, y: 24, width: 44, height: 16, rx: 8, fill: c.accent }),
      svg('text', { x: todayX, y: 36, fill: c.accentFg, 'font-size': 10, 'font-weight': 700, 'text-anchor': 'middle' }, 'Today'));
  }
  return root;
}

function legend() {
  return h('div', { class: 'rm-legend', role: 'list' }, Object.values(STATUS).map((s) =>
    h('span', { role: 'listitem' }, h('i', { style: { background: 'var(--oa-' + s.color + ')' } }), s.label)));
}

function agenda() {
  const edit = canEdit(me) && !sample;
  const groups = new Map();
  items.forEach((d) => {
    const lane = str(d.data.lane, 40) || 'General';
    if (!groups.has(lane)) groups.set(lane, []);
    groups.get(lane).push(d);
  });
  const out = [];
  groups.forEach((list, lane) => {
    out.push(h('div', { class: 'lane-head' }, lane));
    list.forEach((d) => {
      const s = statusOf(d);
      out.push(h('div', { class: 'ev' },
        h('span', { class: 'title' }, str(d.data.title, 120)),
        h('div', { class: 'meta' },
          h('span', { class: ['oa-badge', STATUS[s].badge] }, STATUS[s].label),
          h('span', { class: 'oa-num oa-truncate' }, range(parseDay(d.data.start), parseDay(d.data.end))),
          h('span', { class: 'oa-spacer' }),
          edit ? h('button', { type: 'button', class: 'oa-btn--sm', 'aria-label': 'Edit ' + str(d.data.title, 120), onclick: () => openForm(d) }, 'Edit') : null),
        h('div', { class: 'prow' },
          h('div', { class: ['oa-progress', s === 'done' ? 'oa-progress--ok' : ''], style: '--oa-value:' + pctOf(d), role: 'img', 'aria-label': pctOf(d) + '% complete' }, h('span')),
          h('span', { class: 'oa-small oa-muted oa-num' }, pctOf(d) + '%'))));
    });
  });
  return h('div', { class: 'oa-card oa-card--flush', id: 'agenda' }, out);
}

function openForm(item) {
  const existing = item && !item.sample ? item : null;
  const dt = existing ? existing.data : {};
  const lanes = [...new Set(real.map((d) => str(d.data.lane, 40)).filter(Boolean))];
  const title = h('input', { id: 'f-title', maxlength: '120', required: true, value: str(dt.title, 120) });
  const lane = h('input', { id: 'f-lane', maxlength: '40', list: 'f-lanes', value: str(dt.lane, 40), placeholder: 'e.g. Platform' });
  const start = h('input', { id: 'f-start', type: 'date', required: true, value: dt.start || fmt(Date.now()) });
  const end = h('input', { id: 'f-end', type: 'date', required: true, value: dt.end || fmt(Date.now() + 30 * DAY) });
  const progress = h('input', { id: 'f-progress', type: 'number', min: '0', max: '100', value: String(Number(dt.progress) || 0) });
  const err = h('p', { class: 'oa-error', role: 'alert', hidden: true });
  const field = (label, input, id, hint) => h('div', { class: 'oa-field' }, h('label', { for: id }, label), input, hint ? h('span', { class: 'oa-hint' }, hint) : null);
  const dlg = h('dialog', { class: 'oa-dialog rm-dialog', 'aria-label': existing ? 'Edit item' : 'New item' });
  const submit = h('button', { type: 'submit', class: 'oa-btn--primary' }, existing ? 'Save' : 'Add item');
  const form = h('form', { class: 'rm-form', novalidate: true, onsubmit: async (e) => {
    e.preventDefault();
    if (!title.value.trim()) { err.textContent = 'Give the item a title.'; err.hidden = false; title.focus(); return; }
    if (isNaN(parseDay(start.value)) || isNaN(parseDay(end.value))) { err.textContent = 'Pick a start and an end date.'; err.hidden = false; return; }
    if (parseDay(end.value) < parseDay(start.value)) { err.textContent = 'The end date cannot be before the start date.'; err.hidden = false; end.focus(); return; }
    err.hidden = true;
    const data = { title: title.value.trim(), lane: lane.value.trim(), start: start.value, end: end.value, progress: Math.max(0, Math.min(100, Math.round(Number(progress.value) || 0))) };
    const r = await act(() => window.artefactDB.put('items', existing ? existing.id : newId(), existing ? Object.assign({}, existing.data, data) : data, existing ? existing.version : undefined),
      { success: existing ? 'Item saved' : 'Item added', onConflict: load });
    if (!r.ok) { err.textContent = errorMessage(r.error); err.hidden = false; return; }
    dlg.close();
    await load();
  } },
  h('h2', {}, existing ? 'Edit item' : 'New item'),
  field('Title', title, 'f-title'),
  h('div', { class: 'two' }, field('Lane', lane, 'f-lane', 'A team or theme'), field('Progress (%)', progress, 'f-progress')),
  h('div', { class: 'two' }, field('Start', start, 'f-start'), field('End', end, 'f-end')),
  h('datalist', { id: 'f-lanes' }, lanes.map((l) => h('option', { value: l }))),
  err,
  h('div', { class: 'oa-row oa-row--between' },
    existing ? h('button', { type: 'button', class: 'oa-btn--danger', onclick: async () => {
      const ok = await confirm({ title: 'Delete this item?', message: str(existing.data.title, 120) + ' will be removed from the roadmap.', confirmLabel: 'Delete', danger: true });
      if (!ok) return;
      const r = await act(() => window.artefactDB.delete('items', existing.id), { success: 'Item deleted', onConflict: load });
      if (!r.ok) return;
      dlg.close();
      await load();
    } }, 'Delete') : h('span'),
    h('span', { class: 'oa-row' }, h('button', { type: 'button', onclick: () => dlg.close() }, 'Cancel'), submit)));
  dlg.append(form);
  dlg.addEventListener('close', () => dlg.remove());
  dlg.addEventListener('click', (e) => { if (e.target === dlg) dlg.close(); });
  document.body.append(dlg);
  dlg.showModal();
  title.focus();
}

async function keepSample() {
  const r = await act(async () => {
    for (const d of sampleItems()) await window.artefactDB.put('items', d.id, d.data);
  }, { success: 'Sample saved, you can now edit it', onConflict: load });
  if (r.ok) await load();
}

function summary() {
  const lanes = new Set(items.map((d) => str(d.data.lane, 40) || 'General')).size;
  const counts = { done: 0, active: 0, overdue: 0 };
  items.forEach((d) => { const s = statusOf(d); if (counts[s] != null) counts[s]++; });
  const parts = [plural(items.length, 'item') + ' across ' + plural(lanes, 'lane')];
  if (counts.active) parts.push(counts.active + ' in progress');
  if (counts.done) parts.push(counts.done + ' done');
  if (counts.overdue) parts.push(counts.overdue + ' overdue');
  document.getElementById('summary').textContent = items.length ? parts.join(' · ') : 'Nothing planned yet';
}

function render() {
  summary();
  const edit = canEdit(me);
  newBtn.hidden = !edit;
  const current = mode || (phone.matches ? 'list' : 'timeline');
  const zoom = (f) => () => { scale = Math.max(0.3, Math.min(6, scale * f)); render(); };
  const frame = h('div', { id: 'frame', class: 'oa-card', tabindex: '-1' }, chart());
  const tab = (id, label) => h('button', { type: 'button', role: 'tab', 'aria-selected': String(current === id), onclick: () => { mode = id; render(); } }, label);
  const bar = h('div', { class: 'oa-row oa-row--between rm-toolbar' },
    h('div', { class: 'oa-tabs', role: 'tablist', 'aria-label': 'View' }, tab('timeline', 'Timeline'), tab('list', 'List')),
    h('div', { class: 'oa-row' },
      sample ? h('span', { class: 'oa-badge oa-badge--accent' }, 'Sample') : null,
      current === 'timeline' ? [
        h('button', { id: 'zoom-out', type: 'button', class: 'oa-btn--icon', 'aria-label': 'Zoom out', onclick: zoom(0.7) }, '−'),
        h('button', { id: 'zoom-in', type: 'button', class: 'oa-btn--icon', 'aria-label': 'Zoom in', onclick: zoom(1.4) }, '+'),
        h('button', { id: 'fullscreen', type: 'button', class: 'only-wide', onclick: () => { if (document.fullscreenElement) document.exitFullscreen(); else if (frame.requestFullscreen) frame.requestFullscreen().catch(() => {}); } }, 'Fullscreen'),
      ] : null));
  const callout = sample && edit ? h('div', { class: 'oa-callout', id: 'sample-callout' },
    h('div', { class: 'oa-stack oa-stack--sm' }, h('strong', {}, 'This is a sample roadmap'),
      h('span', { class: 'oa-muted' }, 'Add your first item to replace it, or keep the sample and edit it.')),
    h('span', { class: 'oa-spacer' }),
    h('button', { type: 'button', id: 'keep-sample', onclick: keepSample }, 'Keep this sample')) : null;
  const empty = !items.length ? h('div', { class: 'oa-empty' }, h('h3', {}, 'No items yet'), h('p', {}, 'Nothing has been planned on this roadmap.')) : null;
  view.replaceChildren(...[callout, bar, empty || (current === 'timeline' ? frame : agenda()), current === 'timeline' && !empty ? legend() : null].filter(Boolean));
}

me = await user();
newBtn.addEventListener('click', () => openForm(null));
await load();
onTheme(() => render());
phone.addEventListener('change', () => { if (!mode) render(); });
let lastW = view.clientWidth;
window.addEventListener('resize', debounce(() => { if (Math.abs(view.clientWidth - lastW) > 40) { lastW = view.clientWidth; render(); } }, 150));
window.artefactDB.subscribe('items', debounce(load, 200));
