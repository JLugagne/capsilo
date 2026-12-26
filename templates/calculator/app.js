import { h, svg, onTheme, palette, confirm, plural } from 'oa-ui';

const $ = (id) => document.getElementById(id);
const FIELDS = [
  { group: 'pricing', key: 'seats', label: 'Seats', unit: 'seats', min: 1, max: 2000, step: 1, def: 50 },
  { group: 'pricing', key: 'discount', label: 'Discount', unit: '%', min: 0, max: 60, step: 1, def: 10 },
  { group: 'pricing', key: 'setup', label: 'One-time setup fee', unit: '$', min: 0, max: 100000, step: 500, def: 5000 },
  { group: 'pricing', key: 'annual', label: 'Annual prepay discount', unit: '%', min: 0, max: 30, step: 1, def: 5 },
  { group: 'roi', key: 'hours', label: 'Hours saved per seat per week', unit: 'h', min: 0, max: 20, step: 0.5, def: 2 },
  { group: 'roi', key: 'rate', label: 'Loaded hourly cost', unit: '$', min: 0, max: 300, step: 5, def: 60 },
  { group: 'roi', key: 'adoption', label: 'Adoption', unit: '%', min: 0, max: 100, step: 5, def: 70 },
  { group: 'roi', key: 'replaced', label: 'Tooling replaced per month', unit: '$', min: 0, max: 50000, step: 100, def: 800 },
  { group: 'roi', key: 'months', label: 'Horizon', unit: 'months', min: 6, max: 60, step: 1, def: 24 },
];
const DEFAULT_TIERS = [{ from: 1, price: 30 }, { from: 25, price: 26 }, { from: 100, price: 22 }, { from: 500, price: 18 }];
const CURRENCIES = { USD: '$', EUR: '€', GBP: '£' };
const STORE = 'roi-calculator';
const MAX_TIERS = 8;
let state = load();
let view = { k: 1, x: 0, y: 0 };
let geometry = { W: 800, H: 340 };
let current = null;
let expanded = false;
let plot = null;
let drag = null;

function defaults() {
  const v = { currency: 'USD', tiers: DEFAULT_TIERS.map((t) => Object.assign({}, t)) };
  for (const f of FIELDS) v[f.key] = f.def;
  return v;
}

function load() {
  const d = defaults();
  try {
    const saved = JSON.parse(localStorage.getItem(STORE) || 'null');
    if (saved && typeof saved === 'object') {
      for (const f of FIELDS) if (typeof saved[f.key] === 'number' && Number.isFinite(saved[f.key])) d[f.key] = Math.min(f.max, Math.max(f.min, saved[f.key]));
      if (typeof saved.currency === 'string' && CURRENCIES[saved.currency]) d.currency = saved.currency;
      if (Array.isArray(saved.tiers) && saved.tiers.length) {
        d.tiers = saved.tiers.slice(0, MAX_TIERS).map((t) => ({ from: Math.max(1, Number(t.from) || 1), price: Math.max(0, Number(t.price) || 0) }));
      }
    }
  } catch (_) {}
  return d;
}

function persist() {
  try { localStorage.setItem(STORE, JSON.stringify(state)); } catch (_) {}
}

const symbol = () => CURRENCIES[state.currency];
const money = (n) => new Intl.NumberFormat('en-US', { style: 'currency', currency: state.currency, maximumFractionDigits: 0 }).format(Math.round(n));
const compact = (n) => new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 }).format(n);
const unitOf = (f) => (f.unit === '$' ? symbol() : f.unit);

function compute() {
  const tiers = state.tiers.slice().sort((a, b) => a.from - b.from);
  let unit = tiers.length ? tiers[0].price : 0;
  let tier = tiers.length ? tiers[0] : null;
  for (const t of tiers) if (state.seats >= t.from) { unit = t.price; tier = t; }
  const monthly = state.seats * unit * (1 - state.discount / 100) * (1 - state.annual / 100);
  const benefitMonthly = state.seats * (state.adoption / 100) * state.hours * 52 / 12 * state.rate + state.replaced;
  const curve = [];
  let cum = -state.setup;
  let payback = null;
  curve.push({ m: 0, cost: state.setup, benefit: 0, net: cum });
  for (let m = 1; m <= state.months; m++) {
    cum += benefitMonthly - monthly;
    curve.push({ m, cost: state.setup + monthly * m, benefit: benefitMonthly * m, net: cum });
    if (payback == null && cum >= 0) payback = m;
  }
  const totalCost = state.setup + monthly * state.months;
  const totalBenefit = benefitMonthly * state.months;
  return { unit, tier, monthly, benefitMonthly, curve, payback, totalCost, totalBenefit, net: totalBenefit - totalCost, roi: totalCost > 0 ? ((totalBenefit - totalCost) / totalCost) * 100 : 0 };
}

function stat(label, value, { tone, note, hero } = {}) {
  return h('div', { class: ['oa-stat', 'kpi', hero && 'kpi--hero', tone && 'kpi--' + tone] },
    h('span', { class: 'oa-stat__label' }, label),
    h('span', { class: 'oa-stat__value' }, value),
    note ? h('span', { class: 'oa-stat__delta' }, note) : null);
}

function renderStats(r) {
  const good = r.net >= 0;
  $('hero').replaceChildren(
    stat('Net benefit', money(r.net), { hero: true, tone: good ? 'ok' : 'bad', note: (good ? 'Gain' : 'Loss') + ' over ' + plural(state.months, 'month') }),
    stat('Payback', r.payback == null ? 'Beyond ' + plural(state.months, 'month') : plural(r.payback, 'month'), { hero: true, tone: r.payback == null ? 'bad' : 'ok', note: r.payback == null ? 'Not recovered within the horizon' : 'Until cumulative net turns positive' }),
  );
  $('kpis').replaceChildren(
    stat('Price per seat / month', money(r.unit)),
    stat('Monthly cost', money(r.monthly)),
    stat('Monthly benefit', money(r.benefitMonthly)),
    stat('Total cost (' + plural(state.months, 'month') + ')', money(r.totalCost)),
    stat('ROI', Math.round(r.roi).toLocaleString('en-US') + '%', { tone: r.roi >= 0 ? 'ok' : 'bad' }),
  );
  $('tier-count').textContent = String(state.tiers.length);
  document.querySelectorAll('#tiers tr').forEach((tr, i) => {
    tr.classList.toggle('applied', r.tier === state.tiers[i]);
  });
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

function renderLegend(colors) {
  const items = [['Cumulative cost', colors[0], 'dash'], ['Cumulative benefit', colors[1], 'solid'], ['Net', colors[2], 'bold']];
  $('legend').replaceChildren(...items.map(([name, color, kind]) => h('li', {},
    svg('svg', { width: 22, height: 10, 'aria-hidden': 'true' }, svg('line', { x1: 0, x2: 22, y1: 5, y2: 5, stroke: color, 'stroke-width': kind === 'bold' ? 3.5 : 2, 'stroke-dasharray': kind === 'dash' ? '5 3' : null })),
    name)));
}

function drawChart(curve) {
  const stage = $('stage');
  const W = Math.max(280, Math.round(stage.clientWidth || 800));
  const narrow = W < 520;
  const H = expanded || document.fullscreenElement ? Math.max(280, Math.round(stage.clientHeight - 8)) : narrow ? 300 : 360;
  geometry = { W, H };
  const L = narrow ? 46 : 58;
  const R = 56;
  const T = 14;
  const B = 44;
  const colors = palette();
  const cCost = colors[3];
  const cBenefit = colors[2];
  const cNet = colors[0];
  const all = curve.flatMap((p) => [p.cost, p.benefit, p.net]);
  const max = Math.max(1, ...all);
  const min = Math.min(0, ...all);
  const span = max - min || 1;
  const xOf = (m) => L + ((W - L - R) * m) / Math.max(1, curve.length - 1);
  const yOf = (v) => T + (H - T - B) * (1 - (v - min) / span);
  const g = svg('g', { class: 'plot' });
  for (let i = 0; i <= 4; i++) {
    const v = min + (span * i) / 4;
    g.append(svg('line', { class: 'axis', x1: L, x2: W - R, y1: yOf(v), y2: yOf(v) }), svg('text', { class: 'lbl', x: L - 6, y: yOf(v) + 4, 'text-anchor': 'end' }, compact(v)));
  }
  const every = Math.max(1, Math.ceil(curve.length / Math.max(3, Math.floor((W - L - R) / 56))));
  for (let m = 0; m < curve.length; m += every) g.append(svg('text', { class: 'lbl', x: xOf(m), y: H - B + 18, 'text-anchor': 'middle' }, String(m)));
  g.append(svg('text', { class: 'lbl title', x: (L + W - R) / 2, y: H - 6, 'text-anchor': 'middle' }, 'Months'));
  g.append(svg('line', { class: 'zero', x1: L, x2: W - R, y1: yOf(0), y2: yOf(0) }));
  const line = (cls, key, color, extra) => svg('polyline', Object.assign({ class: cls, fill: 'none', stroke: color, points: curve.map((p) => xOf(p.m) + ',' + yOf(p[key])).join(' ') }, extra));
  g.append(line('cost', 'cost', cCost, { 'stroke-width': 2, 'stroke-dasharray': '6 4' }), line('benefit', 'benefit', cBenefit, { 'stroke-width': 2 }), line('net', 'net', cNet, { 'stroke-width': 3.5 }));
  const last = curve[curve.length - 1];
  const tag = (text, key, color) => svg('text', { class: 'tag', x: xOf(last.m) + 6, y: yOf(last[key]) + 4, fill: color }, text);
  g.append(tag('Cost', 'cost', cCost), tag('Benefit', 'benefit', cBenefit), tag('Net', 'net', cNet));
  const guide = svg('line', { class: 'guide', y1: T, y2: H - B, visibility: 'hidden' });
  g.append(guide);
  const chart = $('chart');
  chart.setAttribute('viewBox', '0 0 ' + W + ' ' + H);
  chart.setAttribute('height', String(H));
  chart.replaceChildren(g);
  renderLegend([cCost, cBenefit, cNet]);
  plot = { xOf, guide };
  applyView();
}

function render() {
  current = compute();
  renderStats(current);
  drawChart(current.curve);
}

function buildInputs() {
  for (const group of ['pricing', 'roi']) {
    $('inputs-' + group).replaceChildren(...FIELDS.filter((f) => f.group === group).map((f) => {
      const id = 'f-' + f.key;
      const unit = h('span', { class: 'unit' }, unitOf(f));
      unit.dataset.unit = f.unit;
      const num = h('input', { id, type: 'number', min: f.min, max: f.max, step: f.step, value: state[f.key], inputmode: 'decimal' });
      const rng = h('input', { type: 'range', min: f.min, max: f.max, step: f.step, value: state[f.key], 'aria-label': f.label + ' slider' });
      const set = (v) => {
        const n = Number(v);
        if (!Number.isFinite(n) || String(v).trim() === '') return;
        state[f.key] = Math.min(f.max, Math.max(f.min, n));
        persist();
        render();
      };
      num.addEventListener('input', () => { rng.value = num.value; set(num.value); });
      rng.addEventListener('input', () => { num.value = rng.value; set(rng.value); });
      return h('div', { class: 'oa-field slider' },
        h('label', { for: id }, f.label),
        h('div', { class: 'valrow' }, num, unit, rng));
    }));
  }
}

function buildTiers() {
  const sorted = state.tiers;
  $('tiers').replaceChildren(...sorted.map((t, i) => {
    const from = h('input', { type: 'number', min: 1, step: 1, value: t.from, 'aria-label': 'Tier ' + (i + 1) + ' from seats' });
    const price = h('input', { type: 'number', min: 0, step: 0.5, value: t.price, 'aria-label': 'Tier ' + (i + 1) + ' price per seat per month' });
    from.addEventListener('input', () => { state.tiers[i].from = Math.max(1, Number(from.value) || 1); persist(); render(); });
    price.addEventListener('input', () => { state.tiers[i].price = Math.max(0, Number(price.value) || 0); persist(); render(); });
    const remove = h('button', {
      type: 'button',
      class: 'oa-btn--ghost oa-btn--sm',
      'aria-label': 'Remove tier ' + (i + 1),
      disabled: state.tiers.length <= 1,
      onclick: () => { state.tiers.splice(i, 1); persist(); buildTiers(); render(); },
    }, 'Remove');
    return h('tr', {}, h('td', {}, from), h('td', {}, price), h('td', {}, remove));
  }));
  $('add-tier').disabled = state.tiers.length >= MAX_TIERS;
}

function syncUnits() {
  document.querySelectorAll('.unit[data-unit="$"]').forEach((u) => { u.textContent = symbol(); });
  $('currency').value = state.currency;
}

function tipFor(e) {
  if (!current || !plot || drag) return;
  const chart = $('chart');
  const rect = chart.getBoundingClientRect();
  if (!rect.width) return;
  const sx = ((e.clientX - rect.left) * geometry.W) / rect.width;
  const px = (sx - view.x) / view.k;
  const n = current.curve.length;
  const L = plot.xOf(0);
  const span = plot.xOf(n - 1) - L;
  const m = Math.max(0, Math.min(n - 1, Math.round(((px - L) / (span || 1)) * (n - 1))));
  const p = current.curve[m];
  const x = plot.xOf(m);
  plot.guide.setAttribute('x1', x);
  plot.guide.setAttribute('x2', x);
  plot.guide.setAttribute('visibility', 'visible');
  const tip = $('tip');
  tip.replaceChildren(
    h('strong', {}, m === 0 ? 'Start' : 'Month ' + m),
    h('span', {}, 'Cost ' + money(p.cost)),
    h('span', {}, 'Benefit ' + money(p.benefit)),
    h('span', {}, 'Net ' + money(p.net)),
  );
  tip.hidden = false;
  const screenX = (x * view.k + view.x) * (rect.width / geometry.W);
  const stageW = $('stage').clientWidth;
  const left = Math.min(Math.max(8, screenX + 12), Math.max(8, stageW - tip.offsetWidth - 8));
  tip.style.left = left + 'px';
}

function hideTip() {
  $('tip').hidden = true;
  if (plot) plot.guide.setAttribute('visibility', 'hidden');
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

function setExpanded(on) {
  expanded = on;
  $('chartcard').classList.toggle('expanded', on);
  syncFull();
  render();
}

function syncFull() {
  const on = expanded || !!document.fullscreenElement;
  $('zfull').setAttribute('aria-pressed', String(on));
  $('zfull').textContent = on ? 'Exit fullscreen' : 'Fullscreen';
}

$('currency').addEventListener('change', () => {
  state.currency = $('currency').value;
  persist();
  syncUnits();
  render();
});
$('reset').addEventListener('click', async () => {
  const ok = await confirm({ title: 'Reset all assumptions?', message: 'Every input goes back to its default value.', confirmLabel: 'Reset', danger: true });
  if (!ok) return;
  state = defaults();
  persist();
  buildInputs();
  buildTiers();
  syncUnits();
  render();
});
$('add-tier').addEventListener('click', () => {
  if (state.tiers.length >= MAX_TIERS) return;
  const top = state.tiers.reduce((m, t) => Math.max(m, t.from), 0);
  const price = state.tiers.length ? state.tiers[state.tiers.length - 1].price : 0;
  state.tiers.push({ from: top + 100, price });
  persist();
  buildTiers();
  render();
});
$('zin').addEventListener('click', () => zoomTo(view.k * 1.25));
$('zout').addEventListener('click', () => zoomTo(view.k / 1.25));
$('zreset').addEventListener('click', () => { view = { k: 1, x: 0, y: 0 }; applyView(); });
$('zfull').addEventListener('click', toggleFull);
document.addEventListener('fullscreenchange', () => { syncFull(); render(); });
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
stageEl.addEventListener('pointermove', (e) => {
  if (drag) { view.x = e.clientX - drag.x; view.y = e.clientY - drag.y; applyView(); hideTip(); } else tipFor(e);
});
stageEl.addEventListener('pointerup', () => { drag = null; });
stageEl.addEventListener('pointerleave', () => { if (!drag) hideTip(); });

let lastW = 0;
new ResizeObserver(() => {
  const w = stageEl.clientWidth;
  if (w && w !== lastW) { lastW = w; if (current) render(); }
}).observe(stageEl);

buildInputs();
buildTiers();
syncUnits();
onTheme(() => render());
