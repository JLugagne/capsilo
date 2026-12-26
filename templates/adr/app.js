import { h, user, canEdit, act, confirm, formatDate, plural, deferWhileEditing, debounce } from 'oa-ui';

const STATUS = ['proposed', 'accepted', 'deprecated', 'superseded'];
const LABEL = { proposed: 'Proposed', accepted: 'Accepted', deprecated: 'Deprecated', superseded: 'Superseded' };
const TONE = { proposed: 'oa-badge--accent', accepted: 'oa-badge--ok', deprecated: 'oa-badge--warn', superseded: 'oa-badge--outline' };
const SECTIONS = [['context', 'Context'], ['decision', 'Decision'], ['consequences', 'Consequences']];
const MAX_ATTEMPTS = 8;
const SAMPLE = [
  { number: 1, status: 'accepted', date: '2026-03-12', title: 'Use PostgreSQL as the primary datastore',
    context: 'The Beacon API needs transactions, relational integrity and ad-hoc reporting. The team already runs PostgreSQL for the billing service and knows how to operate and back it up.',
    decision: 'We store all service data in PostgreSQL 16, one schema per service, managed by the platform team.',
    consequences: 'Schema changes go through reviewed migrations. We give up the schema-less flexibility of a document store and need a read replica once reporting traffic grows.' },
  { number: 2, status: 'accepted', date: '2026-05-04', title: 'Ship the CLI and the API from one repository',
    context: 'The CLI and the API change together: every new endpoint needs a command. Two repositories made releases drift and doubled review effort.',
    decision: 'The CLI, the API and their shared types live in one monorepo and are released together under one version number.',
    consequences: 'A single pull request can change both sides. CI runs longer, so we cache builds per package.' },
  { number: 3, status: 'proposed', date: '2026-09-21', title: 'Move background jobs to a managed queue',
    context: 'Jobs currently run in a database table polled every few seconds. Deploys sometimes pause the poller and delay emails by minutes.',
    decision: 'Replace the polling table with a managed message queue and run workers as independent services.',
    consequences: 'Delivery becomes near real time and workers scale on their own. We add a vendor dependency and must handle duplicate deliveries in every job.' },
];

const view = document.getElementById('view');
const me = await user();
const editor = canEdit(me);
let decisions = [];
let sampleMode = false;
let filter = 'all';
let query = '';
let selectedId = null;
let reading = false;
let editing = false;

const str = (v, max) => String(v == null ? '' : v).slice(0, max || 2000);
const status = (d) => (STATUS.includes(d.data.status) ? d.data.status : 'proposed');
const num = (n) => 'ADR-' + String(Number(n) || 0).padStart(3, '0');
const docId = (n) => 'adr-' + String(n).padStart(3, '0');

async function fetchDecisions() {
  try {
    const res = await window.artefactDB.query('decisions', { limit: 200 });
    return (res.items || []).filter((d) => d.data && typeof d.data === 'object');
  } catch (_) { return []; }
}

async function load() {
  const real = (await fetchDecisions()).sort((a, b) => (Number(b.data.number) || 0) - (Number(a.data.number) || 0));
  sampleMode = real.length === 0;
  decisions = sampleMode ? SAMPLE.map((s) => ({ id: docId(s.number), version: 0, data: s })).reverse() : real;
  request();
}

async function exists(id) {
  try {
    await window.artefactDB.get('decisions', id);
    return true;
  } catch (err) {
    if (err && err.status === 404) return false;
    throw err;
  }
}

/**
 * Creates a decision under the next free number. Ids are derived from the
 * number so two editors never share a slot silently: a taken id, or a write
 * that is overwritten before it is read back, moves on to the next number.
 */
async function createDecision(fields) {
  const nonce = Math.random().toString(36).slice(2) + Date.now().toString(36);
  let n = (await fetchDecisions()).reduce((m, d) => Math.max(m, Number(d.data.number) || 0), 0) + 1;
  for (let attempt = 0; attempt < MAX_ATTEMPTS; attempt++, n++) {
    const id = docId(n);
    if (await exists(id)) continue;
    const data = Object.assign({}, fields, { number: n, nonce, date: new Date().toISOString().slice(0, 10) });
    try {
      await window.artefactDB.put('decisions', id, data);
    } catch (err) {
      if (err && err.status === 409) continue;
      throw err;
    }
    const back = await window.artefactDB.get('decisions', id).catch(() => null);
    if (back && back.data && back.data.nonce === nonce) return { id, number: n };
  }
  throw Object.assign(new Error('could not allocate a decision number'), { status: 409, code: 'CONFLICT' });
}

function chip(d) {
  const st = status(d);
  return h('span', { class: 'oa-badge ' + TONE[st] }, h('span', { class: 'oa-dot', 'aria-hidden': 'true' }), LABEL[st]);
}

function matches(d) {
  if (filter !== 'all' && status(d) !== filter) return false;
  const q = query.trim().toLowerCase();
  return !q || ['title', 'context', 'decision', 'consequences'].some((k) => str(d.data[k], 4000).toLowerCase().includes(q)) || num(d.data.number).toLowerCase().includes(q);
}

const search = h('input', { id: 'search', type: 'search', 'aria-label': 'Search decisions', placeholder: 'Search decisions' });
search.addEventListener('input', () => { query = search.value; editing = false; renderBody(); });
const tabs = h('div', { class: 'oa-tabs', role: 'tablist', 'aria-label': 'Filter by status' });
const body = h('div', { class: 'oa-stack' });
view.append(h('div', { class: 'adr-bar' }, h('div', { class: 'adr-search' }, search), tabs), body);

function renderTabs() {
  const count = (s) => decisions.filter((d) => s === 'all' || status(d) === s).length;
  tabs.replaceChildren(...['all'].concat(STATUS).map((s) => h('button', {
    type: 'button', role: 'tab', 'aria-selected': String(filter === s),
    onclick: () => { filter = s; editing = false; renderTabs(); renderBody(); },
  }, (s === 'all' ? 'All' : LABEL[s]) + ' ' + count(s))));
}

function listItem(d) {
  return h('button', {
    type: 'button', class: 'adr-item', 'aria-current': String(d.id === selectedId),
    onclick: () => { selectedId = d.id; reading = true; editing = false; renderBody(); },
  },
  h('span', { class: 'adr-item__top' }, h('span', { class: 'adr-num' }, num(d.data.number)), chip(d)),
  h('span', { class: 'adr-item__title' }, str(d.data.title, 200)),
  d.data.date ? h('span', { class: 'oa-muted oa-xs' }, formatDate(str(d.data.date, 20))) : null);
}

function section(key, label, d) {
  const text = str(d.data[key], 4000);
  return h('section', { class: 'adr-sec' + (key === 'decision' ? ' adr-sec--decision' : '') },
    h('h3', null, label),
    text ? h('div', { class: 'oa-prewrap' }, text) : h('span', { class: 'oa-muted' }, 'Not documented yet.'));
}

function reader(d) {
  const st = status(d);
  const nodes = [
    h('button', { type: 'button', class: 'adr-back oa-btn--sm', onclick: () => { reading = false; renderBody(); } }, '← All decisions'),
    h('div', { class: 'oa-stack oa-stack--sm' },
      h('div', { class: 'adr-meta' }, chip(d), d.data.date ? h('span', { class: 'oa-muted oa-small' }, 'Recorded ' + formatDate(str(d.data.date, 20))) : null),
      h('h2', null, h('span', { class: 'adr-num adr-num--lg' }, num(d.data.number)), ' ', str(d.data.title, 200))),
    SECTIONS.map(([k, l]) => section(k, l, d)),
  ];
  if (editor && !sampleMode) {
    const sel = h('select', { id: 'adr-status', onchange: () => update(d, { status: sel.value }, 'Status updated') },
      STATUS.map((s) => h('option', { value: s, selected: s === st }, LABEL[s])));
    nodes.push(h('div', { class: 'oa-row adr-tools oa-edit-only' },
      h('div', { class: 'oa-field adr-status' }, h('label', { for: 'adr-status' }, 'Status'), sel),
      h('span', { class: 'oa-spacer' }),
      h('button', { type: 'button', onclick: () => { editing = true; renderBody(); } }, 'Edit'),
      h('button', { type: 'button', class: 'oa-btn--danger', onclick: () => remove(d) }, 'Delete')));
  }
  return h('article', { class: 'oa-card adr-pane adr' }, nodes);
}

function editForm(d) {
  const title = h('input', { id: 'ef-title', maxlength: '200', required: true, value: str(d.data.title, 200) });
  const sel = h('select', { id: 'ef-status' }, STATUS.map((s) => h('option', { value: s, selected: s === status(d) }, LABEL[s])));
  const areas = SECTIONS.map(([k, l]) => {
    const ta = h('textarea', { id: 'ef-' + k, rows: k === 'decision' ? '4' : '5', maxlength: '4000' });
    ta.value = str(d.data[k], 4000);
    return { k, ta, field: h('div', { class: 'oa-field' }, h('label', { for: 'ef-' + k }, l), ta) };
  });
  return h('form', { class: 'oa-card adr-pane adr-form adr', onsubmit: async (e) => {
    e.preventDefault();
    if (!title.value.trim()) return;
    const patch = { title: title.value.trim(), status: sel.value };
    areas.forEach((a) => { patch[a.k] = a.ta.value; });
    if (await update(d, patch, 'Decision saved')) { editing = false; renderBody(); }
  } },
  h('h2', null, 'Edit ' + num(d.data.number)),
  h('div', { class: 'oa-field' }, h('label', { for: 'ef-title' }, 'Decision title'), title),
  h('div', { class: 'oa-field' }, h('label', { for: 'ef-status' }, 'Status'), sel),
  areas.map((a) => a.field),
  h('div', { class: 'oa-row oa-row--end' },
    h('button', { type: 'button', onclick: () => { editing = false; renderBody(); } }, 'Cancel'),
    h('button', { type: 'submit', class: 'oa-btn--primary' }, 'Save changes')));
}

async function update(d, patch, success) {
  const r = await act(() => window.artefactDB.put('decisions', d.id, Object.assign({}, d.data, patch), d.version), { success, onConflict: load });
  if (r.ok) await load();
  return r.ok;
}

async function remove(d) {
  if (!await confirm({ title: 'Delete ' + num(d.data.number) + '?', message: '"' + str(d.data.title, 80) + '" will be removed for everyone. Its number is not reused unless it was the latest.', confirmLabel: 'Delete decision', danger: true })) return;
  const r = await act(() => window.artefactDB.delete('decisions', d.id), { success: 'Decision deleted' });
  if (r.ok) { selectedId = null; reading = false; await load(); }
}

async function keepSample() {
  const r = await act(async () => {
    for (const s of SAMPLE) await window.artefactDB.put('decisions', docId(s.number), s);
  }, { success: 'Sample decisions saved, you can now edit them', onConflict: load });
  if (r.ok) await load();
}

function openNew() {
  const title = h('input', { id: 'nf-title', maxlength: '200', required: true, 'aria-label': 'Decision title' });
  const sel = h('select', { id: 'nf-status' }, STATUS.map((s) => h('option', { value: s }, LABEL[s])));
  const areas = SECTIONS.map(([k, l]) => ({ k, ta: h('textarea', { id: 'nf-' + k, rows: k === 'decision' ? '3' : '4', maxlength: '4000' }), l }));
  const dlg = h('dialog', { class: 'oa-dialog adr-dialog', 'aria-label': 'New decision' });
  const form = h('form', { class: 'oa-dialog__body adr-form', onsubmit: async (e) => {
    e.preventDefault();
    if (!title.value.trim()) return;
    const fields = { title: title.value.trim(), status: sel.value };
    areas.forEach((a) => { fields[a.k] = a.ta.value; });
    const r = await act(() => createDecision(fields), { success: 'Decision recorded' });
    if (!r.ok) return;
    dlg.close();
    selectedId = r.value.id;
    reading = true;
    editing = false;
    filter = 'all';
    query = '';
    search.value = '';
    await load();
  } },
  h('h2', null, 'New decision'),
  h('div', { class: 'oa-field' }, h('label', { for: 'nf-title' }, 'Decision title'), title),
  h('div', { class: 'oa-field' }, h('label', { for: 'nf-status' }, 'Status'), sel),
  areas.map((a) => h('div', { class: 'oa-field' }, h('label', { for: 'nf-' + a.k }, a.l), a.ta)),
  h('div', { class: 'oa-dialog__actions' },
    h('button', { type: 'button', onclick: () => dlg.close() }, 'Cancel'),
    h('button', { type: 'submit', class: 'oa-btn--primary' }, 'Record decision')));
  dlg.append(form);
  dlg.addEventListener('close', () => dlg.remove());
  document.body.append(dlg);
  dlg.showModal();
  title.focus();
}

function renderHead() {
  document.getElementById('count').textContent = sampleMode ? 'Example decisions to show how the log reads' : plural(decisions.length, 'decision') + ' recorded';
  document.getElementById('head-actions').replaceChildren(...[
    sampleMode ? h('span', { class: 'oa-badge oa-badge--accent' }, 'Sample') : null,
    h('span', { class: 'oa-pill oa-read-only' }, 'Read only'),
    editor ? h('button', { type: 'button', class: 'oa-btn--primary oa-edit-only', onclick: openNew }, 'New decision') : null,
  ].filter(Boolean));
}

function renderBody() {
  const shown = decisions.filter(matches);
  if (!shown.some((d) => d.id === selectedId)) selectedId = shown.length ? shown[0].id : null;
  const current = shown.find((d) => d.id === selectedId);
  const nodes = [];
  if (sampleMode && editor) {
    nodes.push(h('div', { class: 'oa-callout oa-edit-only' },
      h('div', { class: 'oa-stack oa-stack--sm' },
        h('strong', null, 'These are sample decisions'),
        h('span', null, 'Everyone sees them until you record your own. Keep them to edit them, or add a decision to start fresh; your first one is ADR-001.'),
        h('div', { class: 'oa-row' },
          h('button', { type: 'button', class: 'oa-btn--primary', onclick: keepSample }, 'Keep this sample'),
          h('button', { type: 'button', onclick: openNew }, 'Record my first decision')))));
  }
  if (!shown.length) {
    nodes.push(h('div', { class: 'oa-empty' }, h('h3', null, 'No decision matches'), h('p', null, 'Try another status or clear the search.'),
      h('button', { type: 'button', onclick: () => { filter = 'all'; query = ''; search.value = ''; renderTabs(); renderBody(); } }, 'Clear filters')));
  } else {
    nodes.push(h('div', { class: 'adr-layout' + (reading ? ' is-reading' : '') },
      h('nav', { class: 'oa-card oa-card--flush adr-list', 'aria-label': 'Decisions' }, shown.map(listItem)),
      editing && editor && !sampleMode ? editForm(current) : reader(current)));
  }
  body.replaceChildren(...nodes);
}

function render() {
  renderHead();
  renderTabs();
  renderBody();
}

const request = deferWhileEditing(render, view);
await load();
window.artefactDB.subscribe('decisions', debounce(() => load(), 150));
