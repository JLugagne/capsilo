import { h, user, canWrite, act, confirm, plural, initials, deferWhileEditing, debounce } from 'oa-ui';

const STATUS = { ok: 'On track', risk: 'At risk', off: 'Off track' };
const BAR = { ok: 'oa-progress--ok', risk: 'oa-progress--warn', off: 'oa-progress--danger' };
const BADGE = { ok: 'oa-badge--ok', risk: 'oa-badge--warn', off: 'oa-badge--danger' };
const SAMPLE = [
  { title: 'Make onboarding effortless', status: 'ok', owner: 'Priya Nair', krs: [
    { title: 'Activation rate within 7 days (%)', start: 42, target: 60, current: 51 },
    { title: 'Median minutes to the first project', start: 18, target: 6, current: 9 },
    { title: 'Onboarding satisfaction score', start: 30, target: 50, current: 41 } ] },
  { title: 'Raise platform reliability', status: 'risk', owner: 'Tomas Berg', krs: [
    { title: 'Monthly uptime (%)', start: 99.5, target: 99.95, current: 99.8 },
    { title: 'Incidents per month', start: 8, target: 2, current: 6 } ] },
  { title: 'Grow the self-serve business', status: 'off', owner: 'Mei Lin', krs: [
    { title: 'New paying accounts per month', start: 120, target: 250, current: 135 },
    { title: 'Trial-to-paid conversion (%)', start: 4, target: 8, current: 4.5 } ] },
];

const me = await user();
const writer = canWrite(me);
const listEl = document.getElementById('list');
const summaryEl = document.getElementById('summary');
const noticeEl = document.getElementById('notice');
let objs = [];
let sampleMode = false;
let openKr = null;

const str = (v, max) => String(v == null ? '' : v).slice(0, max || 200);
const num = (v) => (Number.isFinite(Number(v)) ? Number(v) : 0);
const statusOf = (o) => (STATUS[o.data.status] ? o.data.status : 'ok');

function krPct(kr) {
  const span = num(kr.target) - num(kr.start);
  if (!span) return num(kr.current) >= num(kr.target) ? 100 : 0;
  return Math.max(0, Math.min(100, ((num(kr.current) - num(kr.start)) / span) * 100));
}
function objPct(o) {
  const krs = o.data.krs || [];
  return krs.length ? krs.reduce((a, k) => a + krPct(k), 0) / krs.length : 0;
}

async function load() {
  let real = [];
  try {
    const res = await window.artefactDB.query('objectives', { sort: [{ field: 'created_at', dir: 'asc' }], limit: 200 });
    real = (res.items || []).filter((d) => d.data && d.data.title);
  } catch (_) { real = []; }
  sampleMode = real.length === 0;
  objs = sampleMode ? SAMPLE.map((s, i) => ({ id: 'sample-' + (i + 1), version: 0, data: s })) : real;
  request();
}

const write = (fn, opts) => act(fn, Object.assign({ onConflict: load }, opts)).then((r) => { if (r.ok) return load().then(() => r); return r; });
const update = (o, patch, opts) => write(() => window.artefactDB.put('objectives', o.id, Object.assign({}, o.data, patch), o.version), opts);

async function keepSample() {
  const r = await act(async () => {
    for (const [i, s] of SAMPLE.entries()) await window.artefactDB.put('objectives', 'sample-' + (i + 1), s);
  }, { success: 'Sample objectives saved', onConflict: load });
  if (r.ok) await load();
}

function krEl(o, kr, idx, status) {
  const pct = krPct(kr);
  const live = writer && !sampleMode;
  const input = h('input', { type: 'number', step: 'any', value: String(num(kr.current)), disabled: !live, 'aria-label': 'Current value of ' + str(kr.title) });
  input.addEventListener('change', () => {
    const krs = o.data.krs.map((k, i) => (i === idx ? Object.assign({}, k, { current: num(input.value) }) : k));
    update(o, { krs });
  });
  const del = live ? h('button', { type: 'button', class: 'oa-btn--ghost oa-btn--sm', onclick: async () => {
    if (await confirm({ title: 'Remove this key result?', message: str(kr.title), confirmLabel: 'Remove', danger: true })) {
      update(o, { krs: o.data.krs.filter((_, i) => i !== idx) }, { success: 'Key result removed' });
    }
  } }, 'Remove') : null;
  return h('div', { class: 'kr' },
    h('div', { class: 'kr__top' }, h('span', { class: 'kr__title' }, str(kr.title)), h('span', { class: 'kr__range oa-num' }, num(kr.start) + ' → ' + num(kr.target))),
    h('div', { class: 'kr__line' },
      h('div', { class: ['oa-progress', pct >= 100 ? 'oa-progress--ok' : BAR[status]], style: { '--oa-value': Math.round(pct) }, role: 'progressbar', 'aria-valuenow': Math.round(pct), 'aria-valuemin': 0, 'aria-valuemax': 100 }, h('span')),
      live ? input : h('span', { class: 'oa-muted oa-small oa-num' }, 'Now ' + num(kr.current)), h('span', { class: 'pct' }, Math.round(pct) + '%'), del));
}

function newKrForm(o) {
  const t = h('input', { id: 'kr-t-' + o.id, maxlength: '200', required: true });
  const s = h('input', { id: 'kr-s-' + o.id, type: 'number', step: 'any', value: '0' });
  const g = h('input', { id: 'kr-g-' + o.id, type: 'number', step: 'any', value: '100' });
  const form = h('form', { class: 'okr-newkr' },
    h('div', { class: 'oa-field' }, h('label', { for: t.id }, 'Key result'), t),
    h('div', { class: 'oa-field' }, h('label', { for: s.id }, 'Start'), s),
    h('div', { class: 'oa-field' }, h('label', { for: g.id }, 'Target'), g),
    h('div', { class: 'okr-newkr__actions' },
      h('button', { type: 'button', onclick: () => { openKr = null; request(); } }, 'Cancel'),
      h('button', { type: 'submit', class: 'oa-btn--primary' }, 'Save key result')));
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    const title = t.value.trim();
    if (!title) return;
    const start = num(s.value);
    const krs = (o.data.krs || []).concat([{ title, start, target: num(g.value), current: start }]);
    openKr = null;
    await update(o, { krs }, { success: 'Key result added' });
  });
  return form;
}

function objEl(o) {
  const pct = objPct(o);
  const status = statusOf(o);
  const live = writer && !sampleMode;
  const statusEl = live
    ? (() => {
      const sel = h('select', { 'aria-label': 'Status' }, Object.keys(STATUS).map((s) => h('option', { value: s, selected: s === status }, STATUS[s])));
      sel.addEventListener('change', () => update(o, { status: sel.value }));
      return sel;
    })()
    : h('span', { class: 'oa-badge ' + BADGE[status] }, h('span', { class: 'oa-dot', 'aria-hidden': 'true' }), STATUS[status]);
  const owner = str(o.data.owner, 80);
  const krs = o.data.krs || [];
  const actions = live ? h('div', { class: 'okr-actions' },
    h('button', { type: 'button', class: 'oa-btn--sm', onclick: () => { openKr = o.id; request(); } }, 'Add key result'),
    h('span', { class: 'oa-spacer' }),
    h('button', { type: 'button', class: 'oa-btn--ghost oa-btn--sm oa-btn--danger', onclick: async () => {
      if (await confirm({ title: 'Delete this objective?', message: '"' + str(o.data.title) + '" and its key results will be removed.', confirmLabel: 'Delete', danger: true })) {
        write(() => window.artefactDB.delete('objectives', o.id), { success: 'Objective deleted' });
      }
    } }, 'Delete objective')) : null;
  return h('article', { class: 'oa-card okr-obj' },
    h('div', { class: 'okr-obj__head' }, h('h2', null, str(o.data.title)), statusEl),
    owner ? h('div', { class: 'okr-owner' }, h('span', { class: 'oa-avatar', 'aria-hidden': 'true' }, initials(owner)), owner) : null,
    h('div', { class: 'okr-total' },
      h('div', { class: ['oa-progress', BAR[status]], style: { '--oa-value': Math.round(pct) }, role: 'progressbar', 'aria-label': 'Objective progress', 'aria-valuenow': Math.round(pct), 'aria-valuemin': 0, 'aria-valuemax': 100 }, h('span')),
      h('strong', { class: 'oa-num' }, Math.round(pct) + '%')),
    krs.length ? h('div', { class: 'okr-krs' }, krs.map((k, i) => krEl(o, k, i, status))) : h('p', { class: 'oa-muted oa-small' }, 'No key results yet.'),
    live && openKr === o.id ? newKrForm(o) : null,
    actions);
}

function render() {
  const overall = objs.length ? objs.reduce((x, o) => x + objPct(o), 0) / objs.length : 0;
  const count = (s) => objs.filter((o) => statusOf(o) === s).length;
  summaryEl.replaceChildren(
    h('div', { class: 'oa-stat' }, h('span', { class: 'oa-stat__label' }, 'Overall progress'), h('span', { class: 'oa-stat__value' }, Math.round(overall) + '%')),
    h('div', { class: 'okr-summary__bar' },
      h('div', { class: 'oa-progress', style: { '--oa-value': Math.round(overall) }, 'aria-hidden': 'true' }, h('span')),
      h('div', { class: 'okr-counts' },
        h('span', { class: 'oa-muted oa-small' }, plural(objs.length, 'objective')),
        Object.keys(STATUS).map((s) => h('span', { class: 'oa-badge ' + BADGE[s] }, h('span', { class: 'oa-dot', 'aria-hidden': 'true' }), count(s) + ' ' + STATUS[s])))));
  noticeEl.replaceChildren(...(sampleMode ? [h('div', { class: 'oa-callout' },
    h('span', { class: 'oa-badge oa-badge--accent' }, 'Sample'),
    h('div', { class: 'oa-stack oa-stack--sm' },
      h('p', null, 'These example objectives show how the tracker works. Add your first objective above and they disappear.'),
      writer ? h('div', null, h('button', { type: 'button', onclick: keepSample }, 'Keep this sample')) : null))] : []));
  listEl.replaceChildren(...objs.map(objEl));
}

const request = deferWhileEditing(render, listEl);

document.getElementById('new-obj').addEventListener('submit', async (e) => {
  e.preventDefault();
  const input = document.getElementById('obj-title');
  const title = input.value.trim();
  if (!title) return;
  const data = { title, status: 'ok', krs: [] };
  if (me.authenticated && me.display_name) data.owner = str(me.display_name, 80);
  const r = await act(() => window.artefactDB.put('objectives', 'o-' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6), data), { onConflict: load });
  if (r.ok) input.value = '';
  await load();
});

document.getElementById('who').textContent = writer ? 'Track objectives and measurable key results.' : 'Objectives and key results, updated live.';
window.artefactDB.subscribe('objectives', debounce(load, 150));
load();
