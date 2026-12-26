import { h, svg, onTheme, palette, toast, plural } from 'oa-ui';

const SAMPLE = 'month,region,units,revenue\nJan,North,120,2400\nJan,South,90,1800\nFeb,North,150,3000\nFeb,South,110,2200\nMar,North,170,3400\nMar,South,95,1900\nApr,North,210,4200\nApr,South,130,2600\nMay,North,190,3800\nMay,South,160,3200\n';
const PAGE = 200;
const MAX_CATEGORIES = 40;
const $ = (id) => document.getElementById(id);
const lib = (p) => window.__artefact.lib(p);
const fmt = (n) => n.toLocaleString('en-US');
let cols = [];
let rows = [];
let sortCol = -1;
let sortDir = 1;
let shown = PAGE;
let view = { k: 1, x: 0, y: 0 };
let geometry = { W: 800, H: 380 };
let chartInput = null;
let expanded = false;
let drag = null;
let duck = null;

function parseFallback(text) {
  const out = [];
  let row = [];
  let cur = '';
  let q = false;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (q) {
      if (c === '"' && text[i + 1] === '"') { cur += '"'; i++; } else if (c === '"') q = false; else cur += c;
    } else if (c === '"') q = true;
    else if (c === ',' || c === '\t') { row.push(cur); cur = ''; }
    else if (c === '\n' || c === '\r') {
      if (c === '\r' && text[i + 1] === '\n') i++;
      row.push(cur); out.push(row); row = []; cur = '';
    } else cur += c;
  }
  if (cur !== '' || row.length) { row.push(cur); out.push(row); }
  return out.filter((r) => r.length > 1 || r[0] !== '');
}

async function parseCSV(text) {
  try {
    const mod = await import(lib('papaparse@5.7.2/papaparse.mjs'));
    const Papa = mod.default || mod;
    return Papa.parse(text.trim(), { skipEmptyLines: true }).data;
  } catch (_) {
    return parseFallback(text.trim());
  }
}

const num = (v) => {
  if (typeof v === 'number') return v;
  const n = Number(String(v).replace(/[,\s]/g, ''));
  return String(v).trim() === '' || Number.isNaN(n) ? NaN : n;
};
const isNumeric = (i) => rows.length > 0 && rows.slice(0, 200).every((r) => r[i] === '' || r[i] == null || !Number.isNaN(num(r[i])));

function showError(message) {
  const box = $('error');
  box.hidden = !message;
  box.textContent = message || '';
}

function dataTable(head, body, { sortable, numeric, limit }) {
  const thead = h('tr', {}, head.map((c, i) => {
    const th = h('th', { scope: 'col', class: numeric[i] ? 'num' : null });
    if (sortable) {
      th.setAttribute('aria-sort', sortCol === i ? (sortDir === 1 ? 'ascending' : 'descending') : 'none');
      th.append(h('button', { type: 'button', class: 'sortbtn', onclick: () => { sortDir = sortCol === i ? -sortDir : 1; sortCol = i; shown = PAGE; renderPreview(); } }, String(c)));
    } else th.append(String(c));
    return th;
  }));
  const trs = body.slice(0, limit).map((r) => h('tr', {}, head.map((_, i) => {
    const text = r[i] == null ? '' : String(r[i]);
    return h('td', { class: numeric[i] ? 'num' : null, title: text.length > 40 ? text : null }, text);
  })));
  return h('div', { class: 'oa-table-wrap' }, h('table', { class: 'oa-table data' }, h('thead', {}, thead), h('tbody', {}, trs)));
}

function renderPreview() {
  const body = rows.slice();
  if (sortCol >= 0) {
    const numeric = isNumeric(sortCol);
    body.sort((a, b) => (numeric ? num(a[sortCol]) - num(b[sortCol]) : String(a[sortCol]).localeCompare(String(b[sortCol]))) * sortDir);
  }
  const numeric = cols.map((_, i) => isNumeric(i));
  $('table').replaceChildren(dataTable(cols, body, { sortable: true, numeric, limit: shown }));
  const count = Math.min(shown, body.length);
  $('shown').textContent = count < body.length ? 'Showing ' + fmt(count) + ' of ' + fmt(body.length) + ' rows' : plural(body.length, 'row');
  $('more').hidden = count >= body.length;
  $('more').textContent = 'Show ' + fmt(Math.min(PAGE, body.length - count)) + ' more rows';
}

function aggregate(xi, yi, agg) {
  const map = new Map();
  for (const r of rows) {
    const key = String(r[xi]);
    const v = yi < 0 ? 1 : num(r[yi]);
    if (!map.has(key)) map.set(key, []);
    if (!Number.isNaN(v)) map.get(key).push(v);
  }
  const fn = { sum: (a) => a.reduce((x, y) => x + y, 0), avg: (a) => (a.length ? a.reduce((x, y) => x + y, 0) / a.length : 0), count: (a) => a.length, min: (a) => Math.min(...a), max: (a) => Math.max(...a) }[agg];
  return Array.from(map, ([label, vals]) => ({ label, value: vals.length ? fn(vals) : 0 }));
}

function applyView() {
  const g = $('chart').querySelector('g.plot');
  if (g) g.setAttribute('transform', 'translate(' + view.x + ' ' + view.y + ') scale(' + view.k + ')');
  $('stage').classList.toggle('zoomed', view.k > 1.001);
}

function zoomTo(k) {
  const next = Math.min(8, Math.max(0.3, k));
  const cx = geometry.W / 2;
  const cy = geometry.H / 2;
  view.x = cx - ((cx - view.x) * next) / view.k;
  view.y = cy - ((cy - view.y) * next) / view.k;
  view.k = next;
  applyView();
}

function drawChart(all, type, yLabel) {
  chartInput = { all, type, yLabel };
  const total = all.length;
  const data = all.slice(0, MAX_CATEGORIES);
  const note = $('chart-note');
  note.hidden = total <= MAX_CATEGORIES;
  note.textContent = total > MAX_CATEGORIES ? 'Showing the first ' + MAX_CATEGORIES + ' of ' + fmt(total) + ' categories. Pick a column with fewer distinct values for the full picture.' : '';
  const stage = $('stage');
  const W = Math.max(280, Math.round(stage.clientWidth || 800));
  const full = expanded || !!document.fullscreenElement;
  const H = full ? Math.max(300, Math.round(stage.clientHeight - 8)) : W < 520 ? 320 : 380;
  geometry = { W, H };
  const L = W < 520 ? 44 : 56;
  const B = 76;
  const T = 14;
  const R = 14;
  const fill = palette()[0];
  const g = svg('g', { class: 'plot' });
  const max = Math.max(1e-9, ...data.map((d) => d.value), 0);
  const min = Math.min(0, ...data.map((d) => d.value));
  const span = max - min || 1;
  const yOf = (v) => T + (H - T - B) * (1 - (v - min) / span);
  const step = (W - L - R) / Math.max(1, data.length);
  const compact = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 2 });
  for (let i = 0; i <= 4; i++) {
    const v = min + (span * i) / 4;
    g.append(svg('line', { class: 'axis', x1: L, x2: W - R, y1: yOf(v), y2: yOf(v) }), svg('text', { class: 'lbl', x: L - 6, y: yOf(v) + 4, 'text-anchor': 'end' }, compact.format(v)));
  }
  g.append(svg('line', { class: 'zero', x1: L, x2: W - R, y1: yOf(0), y2: yOf(0) }));
  const everyLabel = Math.max(1, Math.ceil(data.length / Math.max(2, Math.floor((W - L - R) / 22))));
  const pts = [];
  data.forEach((d, i) => {
    const x = L + step * i + step / 2;
    const tip = svg('title', {}, d.label + ': ' + fmt(Math.round(d.value * 100) / 100));
    if (type === 'bar') {
      const top = yOf(Math.max(d.value, 0));
      const bottom = yOf(Math.min(d.value, 0));
      g.append(svg('rect', { class: 'bar', fill, x: x - step * 0.35, y: top, width: step * 0.7, height: Math.max(1, bottom - top), rx: 2 }, tip));
    } else {
      pts.push(x + ',' + yOf(d.value));
      g.append(svg('circle', { class: 'dot', fill, cx: x, cy: yOf(d.value), r: 4 }, tip));
    }
    if (i % everyLabel === 0) {
      const y = H - B + 14;
      const horizontal = data.length <= 6 && step > 60;
      const t = svg('text', Object.assign({ class: 'lbl', x, y }, horizontal ? { 'text-anchor': 'middle' } : { 'text-anchor': 'end', transform: 'rotate(-40 ' + x + ' ' + y + ')' }), d.label.length > 16 ? d.label.slice(0, 15) + '…' : d.label);
      g.append(t);
    }
  });
  if (type === 'line' && pts.length) g.prepend(svg('polyline', { class: 'line', fill: 'none', stroke: fill, 'stroke-width': 2.5, points: pts.join(' ') }));
  g.append(svg('text', { class: 'lbl title', x: L, y: H - 4 }, yLabel));
  const chart = $('chart');
  chart.setAttribute('viewBox', '0 0 ' + W + ' ' + H);
  chart.setAttribute('height', String(H));
  chart.replaceChildren(g);
  applyView();
}

function redrawChart() {
  if (!cols.length) return;
  const xi = cols.indexOf($('cx').value);
  const yi = $('cy').value === '(rows)' ? -1 : cols.indexOf($('cy').value);
  const agg = yi < 0 ? 'count' : $('cagg').value || 'sum';
  const label = yi < 0 ? 'Number of rows by ' + cols[xi] : { sum: 'Sum', avg: 'Average', count: 'Count', min: 'Minimum', max: 'Maximum' }[agg] + ' of ' + cols[yi] + ' by ' + cols[xi];
  drawChart(aggregate(xi, yi, agg), $('ctype').value, label);
}

async function loadDuck(text) {
  if (!duck) return;
  try {
    await duck.db.registerFileText('data.csv', text);
    await duck.conn.query('DROP TABLE IF EXISTS data');
    await duck.conn.query("CREATE TABLE data AS SELECT * FROM read_csv_auto('data.csv')");
  } catch (err) {
    $('sql-msg').textContent = 'DuckDB could not load the data: ' + (err && err.message ? err.message : err);
  }
}

async function setData(text) {
  const parsed = await parseCSV(text);
  if (parsed.length < 2) {
    showError('This data needs a header row and at least one data row.');
    return;
  }
  showError('');
  cols = parsed[0].map((c, i) => String(c || 'col' + (i + 1)));
  rows = parsed.slice(1).map((r) => cols.map((_, i) => (r[i] == null ? '' : r[i])));
  sortCol = -1;
  sortDir = 1;
  shown = PAGE;
  view = { k: 1, x: 0, y: 0 };
  const numeric = cols.filter((_, i) => isNumeric(i));
  $('status').textContent = plural(rows.length, 'row') + ' · ' + plural(cols.length, 'column') + ' · ' + numeric.length + ' numeric';
  $('cx').replaceChildren(...cols.map((c) => h('option', {}, c)));
  $('cy').replaceChildren(...['(rows)'].concat(numeric).map((c) => h('option', {}, c)));
  if (numeric.length) $('cy').value = numeric[0];
  renderPreview();
  redrawChart();
  await loadDuck(text);
}

async function readFile(f) {
  if (!f) return;
  await setData(await f.text());
  toast('Loaded ' + f.name, { tone: 'ok' });
}

async function initDuck() {
  const base = 'duckdb-wasm@1.32.0/';
  try {
    const probe = await fetch(lib(base + 'duckdb-browser.mjs'), { method: 'HEAD' });
    if (!probe.ok) throw new Error('missing');
  } catch (_) {
    $('duck').textContent = 'SQL is not available on this instance (charts and preview still work).';
    return;
  }
  try {
    const mod = await import(lib(base + 'duckdb-browser.mjs'));
    const bundle = await mod.selectBundle({
      mvp: { mainModule: lib(base + 'duckdb-mvp.wasm'), mainWorker: lib(base + 'duckdb-browser-mvp.worker.js') },
      eh: { mainModule: lib(base + 'duckdb-eh.wasm'), mainWorker: lib(base + 'duckdb-browser-eh.worker.js') },
    });
    const shim = URL.createObjectURL(new Blob(['importScripts(' + JSON.stringify(bundle.mainWorker) + ');'], { type: 'text/javascript' }));
    const db = new mod.AsyncDuckDB(new mod.VoidLogger(), new Worker(shim));
    await db.instantiate(bundle.mainModule, bundle.pthreadWorker);
    URL.revokeObjectURL(shim);
    duck = { db, conn: await db.connect() };
    $('sql-card').hidden = false;
    $('duck').hidden = true;
    $('run').disabled = false;
    $('chart-sql').disabled = false;
    await loadDuck(rows.length ? [cols.join(',')].concat(rows.map((r) => r.map((c) => '"' + String(c).replace(/"/g, '""') + '"').join(','))).join('\n') : SAMPLE);
  } catch (err) {
    duck = null;
    $('duck').textContent = 'SQL is not available: DuckDB failed to start (' + (err && err.message ? err.message : err) + ').';
  }
}

let lastSQL = null;
async function runSQL() {
  if (!duck) return;
  $('sql-msg').textContent = 'Running…';
  try {
    const res = await duck.conn.query($('sql').value);
    const names = res.schema.fields.map((f) => f.name);
    const data = res.toArray().map((r) => names.map((n) => {
      const v = r[n];
      return typeof v === 'bigint' ? Number(v) : v;
    }));
    lastSQL = { names, data };
    const numeric = names.map((_, i) => data.length > 0 && data.every((r) => typeof r[i] === 'number'));
    $('sql-table').replaceChildren(dataTable(names, data, { sortable: false, numeric, limit: 200 }));
    $('sql-msg').textContent = data.length > 200 ? 'Showing 200 of ' + fmt(data.length) + ' rows' : plural(data.length, 'row');
  } catch (err) {
    $('sql-msg').textContent = 'Error: ' + (err && err.message ? err.message : err);
  }
}

async function toggleFull() {
  const card = $('chartcard');
  if (document.fullscreenElement) { await document.exitFullscreen(); return; }
  if (expanded) { setExpanded(false); return; }
  try {
    await card.requestFullscreen();
  } catch (_) {
    setExpanded(true);
  }
}

function syncFull() {
  const on = expanded || !!document.fullscreenElement;
  $('zfull').setAttribute('aria-pressed', String(on));
  $('zfull').textContent = on ? 'Exit fullscreen' : 'Fullscreen';
}

function setExpanded(on) {
  expanded = on;
  $('chartcard').classList.toggle('expanded', on);
  syncFull();
  redraw();
}

function redraw() {
  if (chartInput) drawChart(chartInput.all, chartInput.type, chartInput.yLabel);
}

$('file').addEventListener('change', (e) => readFile(e.target.files && e.target.files[0]));
$('choose').addEventListener('click', () => $('file').click());
$('sample').addEventListener('click', () => setData(SAMPLE));
$('paste-toggle').addEventListener('click', () => {
  const open = $('paste-box').hidden;
  $('paste-box').hidden = !open;
  $('paste-toggle').setAttribute('aria-expanded', String(open));
  if (open) $('paste').focus();
});
$('paste-go').addEventListener('click', () => setData($('paste').value));
$('more').addEventListener('click', () => { shown += PAGE; renderPreview(); });
const drop = $('drop');
for (const ev of ['dragenter', 'dragover']) drop.addEventListener(ev, (e) => { e.preventDefault(); drop.classList.add('over'); });
for (const ev of ['dragleave', 'drop']) drop.addEventListener(ev, (e) => { e.preventDefault(); drop.classList.remove('over'); });
drop.addEventListener('drop', (e) => readFile(e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files[0]));
for (const id of ['cx', 'cy', 'cagg', 'ctype']) $(id).addEventListener('change', redrawChart);
$('run').addEventListener('click', runSQL);
$('chart-sql').addEventListener('click', () => {
  if (!lastSQL || lastSQL.names.length < 2) return;
  drawChart(lastSQL.data.map((r) => ({ label: String(r[0]), value: Number(r[1]) || 0 })), $('ctype').value, lastSQL.names[1] + ' by ' + lastSQL.names[0]);
});
$('zin').addEventListener('click', () => zoomTo(view.k * 1.25));
$('zout').addEventListener('click', () => zoomTo(view.k / 1.25));
$('zreset').addEventListener('click', () => { view = { k: 1, x: 0, y: 0 }; applyView(); });
$('zfull').addEventListener('click', toggleFull);
document.addEventListener('fullscreenchange', () => { syncFull(); redraw(); });
document.addEventListener('keydown', (e) => { if (e.key === 'Escape' && expanded) setExpanded(false); });
const stageEl = $('stage');
stageEl.addEventListener('wheel', (e) => {
  if (!e.ctrlKey && !e.metaKey) return;
  e.preventDefault();
  zoomTo(view.k * (e.deltaY < 0 ? 1.1 : 0.9));
}, { passive: false });
stageEl.addEventListener('pointerdown', (e) => {
  if (view.k <= 1.001) return;
  drag = { x: e.clientX - view.x, y: e.clientY - view.y };
  stageEl.setPointerCapture(e.pointerId);
});
stageEl.addEventListener('pointermove', (e) => { if (drag) { view.x = e.clientX - drag.x; view.y = e.clientY - drag.y; applyView(); } });
stageEl.addEventListener('pointerup', () => { drag = null; });

let lastW = 0;
new ResizeObserver(() => {
  const w = stageEl.clientWidth;
  if (w && w !== lastW) { lastW = w; redraw(); }
}).observe(stageEl);
onTheme(() => redraw());

await setData(SAMPLE);
initDuck();
