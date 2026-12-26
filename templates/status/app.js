import { h, user, canEdit, act, confirm, formatDate, relativeTime, plural, deferWhileEditing, debounce } from 'oa-ui';

const LEVELS = ['operational', 'degraded', 'outage'];
const LEVEL_LABEL = { operational: 'Operational', degraded: 'Degraded performance', outage: 'Major outage' };
const LEVEL_BADGE = { operational: 'oa-badge--ok', degraded: 'oa-badge--warn', outage: 'oa-badge--danger' };
const PHASES = ['investigating', 'identified', 'monitoring', 'resolved'];
const PHASE_LABEL = { investigating: 'Investigating', identified: 'Identified', monitoring: 'Monitoring', resolved: 'Resolved' };
const KINDS = ['feature', 'improvement', 'fix'];
const KIND_LABEL = { feature: 'New', improvement: 'Improved', fix: 'Fixed' };
const KIND_BADGE = { feature: 'oa-badge--accent', improvement: 'oa-badge--ok', fix: 'oa-badge--outline' };
const HOUR = 3600000;
const DAY = 24 * HOUR;

function sample() {
  const now = Date.now();
  return {
    components: [
      { name: 'Dashboard', status: 'operational', order: 1 },
      { name: 'Public API', status: 'operational', order: 2 },
      { name: 'Webhooks', status: 'degraded', order: 3 },
      { name: 'Authentication', status: 'operational', order: 4 },
      { name: 'Email notifications', status: 'operational', order: 5 },
    ],
    incidents: [
      { title: 'Delayed webhook deliveries', phase: 'monitoring', created_at: now - 3 * HOUR, updates: [
        { phase: 'investigating', text: 'Some webhook deliveries are arriving several minutes late. We are looking into it.', ts: now - 3 * HOUR },
        { phase: 'identified', text: 'A backlog in our delivery queue is causing the delay. We are adding capacity.', ts: now - 2 * HOUR },
        { phase: 'monitoring', text: 'Capacity is added and the backlog is shrinking. We are watching delivery times.', ts: now - HOUR },
      ] },
      { title: 'Sign-in errors for some users', phase: 'resolved', created_at: now - 6 * DAY, updates: [
        { phase: 'investigating', text: 'A small share of sign-in attempts fail with an error page.', ts: now - 6 * DAY },
        { phase: 'resolved', text: 'A faulty configuration change was rolled back. Sign-in is working normally.', ts: now - 6 * DAY + HOUR },
      ] },
    ],
    changelog: [
      { version: '2.8.0', kind: 'feature', title: 'Saved dashboard views', body: 'Save any combination of filters as a named view and share it with your team.', ts: now - 2 * DAY },
      { version: '2.7.2', kind: 'improvement', title: 'Faster exports', body: 'CSV exports of large projects now finish in a fraction of the previous time.', ts: now - 9 * DAY },
      { version: '2.7.1', kind: 'fix', title: 'Time zone shown correctly in reminders', body: 'Reminder emails now use the time zone from your profile.', ts: now - 16 * DAY },
    ],
  };
}

const me = await user();
const editor = canEdit(me);
const view = document.getElementById('view');
const tools = document.getElementById('tools');
const tabStatus = document.getElementById('tab-status');
const tabLog = document.getElementById('tab-log');
let components = [];
let incidents = [];
let entries = [];
let sampleMode = false;
let tab = 'status';

const str = (v, max) => String(v == null ? '' : v).slice(0, max || 2000);
const oneOf = (v, list, fallback) => (list.includes(v) ? v : fallback);
const newId = (p) => p + '-' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6);
const stamp = (ts) => (ts ? formatDate(ts, { time: true }) : '');

async function fetchAll(collection) {
  try {
    const res = await window.artefactDB.query(collection, { limit: 200 });
    return (res.items || []).filter((d) => d.data && typeof d.data === 'object');
  } catch (_) { return []; }
}

async function load() {
  const [c, i, e] = await Promise.all([fetchAll('components'), fetchAll('incidents'), fetchAll('changelog')]);
  sampleMode = !c.length && !i.length && !e.length;
  if (sampleMode) {
    const s = sample();
    const wrap = (prefix) => (data, n) => ({ id: prefix + '-' + (n + 1), version: 0, data });
    c.push(...s.components.map(wrap('sample')));
    i.push(...s.incidents.map(wrap('sample')));
    e.push(...s.changelog.map(wrap('sample')));
  }
  components = c.sort((a, b) => (a.data.order || 0) - (b.data.order || 0));
  incidents = i.sort((a, b) => (b.data.created_at || 0) - (a.data.created_at || 0));
  entries = e.sort((a, b) => (b.data.ts || 0) - (a.data.ts || 0));
  request();
}

const live = () => editor && !sampleMode;
const write = (fn, opts) => act(fn, Object.assign({ onConflict: load }, opts)).then(async (r) => { await load(); return r; });
const put = (col, id, data, version, opts) => write(() => window.artefactDB.put(col, id, data, version), opts);

async function keepSample() {
  const s = sample();
  const r = await act(async () => {
    for (const [n, d] of s.components.entries()) await window.artefactDB.put('components', 'sample-' + (n + 1), d);
    for (const [n, d] of s.incidents.entries()) await window.artefactDB.put('incidents', 'sample-' + (n + 1), d);
    for (const [n, d] of s.changelog.entries()) await window.artefactDB.put('changelog', 'sample-' + (n + 1), d);
  }, { success: 'Sample content saved', onConflict: load });
  if (r.ok) await load();
}

function formDialog({ title, submitLabel, fields, onSubmit }) {
  const form = h('form', { method: 'dialog' }, fields);
  const cancel = h('button', { type: 'button' }, 'Cancel');
  const dlg = h('dialog', { class: 'oa-dialog st-dialog', 'aria-label': title },
    h('div', { class: 'oa-dialog__body' }, h('h2', null, title), form,
      h('div', { class: 'oa-dialog__actions' }, cancel, h('button', { type: 'submit', class: 'oa-btn--primary', form: 'st-form' }, submitLabel))));
  form.id = 'st-form';
  cancel.addEventListener('click', () => dlg.close());
  dlg.addEventListener('click', (e) => { if (e.target === dlg) dlg.close(); });
  dlg.addEventListener('close', () => dlg.remove());
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    if (!form.reportValidity()) return;
    const r = await onSubmit();
    if (r && r.ok) dlg.close();
  });
  document.body.append(dlg);
  dlg.showModal();
  const first = form.querySelector('input, textarea, select');
  if (first) first.focus();
}

function field(id, label, control) {
  control.id = id;
  return h('div', { class: 'oa-field' }, h('label', { for: id }, label), control);
}
const options = (list, labels, value) => list.map((v) => h('option', { value: v, selected: v === value }, labels[v]));

function addComponent() {
  const name = h('input', { maxlength: '80', required: true });
  formDialog({ title: 'Add a component', submitLabel: 'Add component', fields: [field('f-comp', 'Component name', name)],
    onSubmit: () => write(() => window.artefactDB.put('components', newId('c'), { name: name.value.trim(), status: 'operational', order: Date.now() }), { success: 'Component added' }) });
}

function reportIncident() {
  const title = h('input', { maxlength: '120', required: true });
  const text = h('textarea', { rows: '3', maxlength: '500' });
  formDialog({ title: 'Report an incident', submitLabel: 'Open incident', fields: [field('f-inc-title', 'Incident title', title), field('f-inc-text', 'First update', text)],
    onSubmit: () => {
      const now = Date.now();
      return write(() => window.artefactDB.put('incidents', newId('i'), { title: title.value.trim(), phase: 'investigating', created_at: now, updates: [{ phase: 'investigating', text: text.value.trim() || 'We are investigating.', ts: now }] }), { success: 'Incident opened' });
    } });
}

function postUpdate(i) {
  const phase = oneOf(i.data.phase, PHASES, 'investigating');
  const sel = h('select', null, options(PHASES, PHASE_LABEL, phase));
  const text = h('textarea', { rows: '3', maxlength: '500', required: true });
  formDialog({ title: 'Post an update', submitLabel: 'Post update', fields: [field('f-upd-phase', 'New phase', sel), field('f-upd-text', 'Message', text)],
    onSubmit: () => {
      const updates = (Array.isArray(i.data.updates) ? i.data.updates : []).concat([{ phase: sel.value, text: text.value.trim(), ts: Date.now() }]).slice(-50);
      return put('incidents', i.id, Object.assign({}, i.data, { phase: sel.value, updates }), i.version, { success: 'Update posted' });
    } });
}

function newEntry() {
  const version = h('input', { maxlength: '40' });
  const kind = h('select', null, options(KINDS, KIND_LABEL, 'feature'));
  const title = h('input', { maxlength: '120', required: true });
  const body = h('textarea', { rows: '4', maxlength: '4000' });
  formDialog({ title: 'New changelog entry', submitLabel: 'Publish entry', fields: [field('f-e-version', 'Version', version), field('f-e-kind', 'Kind', kind), field('f-e-title', 'Entry title', title), field('f-e-body', 'Details', body)],
    onSubmit: () => write(() => window.artefactDB.put('changelog', newId('e'), { version: version.value.trim(), title: title.value.trim(), body: body.value.trim(), kind: kind.value, ts: Date.now() }), { success: 'Entry published' }) });
}

async function remove(col, d, title, noun) {
  if (await confirm({ title, message: str(d.data.name || d.data.title, 120), confirmLabel: 'Delete', danger: true })) {
    write(() => window.artefactDB.delete(col, d.id), { success: noun + ' deleted' });
  }
}

function overall() {
  const open = incidents.some((i) => oneOf(i.data.phase, PHASES, 'investigating') !== 'resolved');
  const levels = components.map((c) => oneOf(c.data.status, LEVELS, 'operational'));
  if (levels.includes('outage')) return { cls: 'outage', icon: '✕', text: 'Major outage', sub: 'Some services are unavailable.' };
  if (levels.includes('degraded') || open) return { cls: 'degraded', icon: '!', text: 'Some systems are degraded', sub: 'We are working on it.' };
  if (!components.length) return { cls: 'empty', icon: '–', text: 'No components published yet', sub: 'Services will appear here once they are added.' };
  return { cls: 'operational', icon: '✓', text: 'All systems operational', sub: 'Everything is working as expected.' };
}

function banner() {
  const o = overall();
  return h('div', { class: 'banner ' + o.cls, role: 'status' },
    h('span', { class: 'banner__icon', 'aria-hidden': 'true' }, o.icon),
    h('span', null, o.text, h('span', { class: 'banner__sub' }, o.sub)));
}

function componentRow(c) {
  const st = oneOf(c.data.status, LEVELS, 'operational');
  const name = str(c.data.name, 80);
  const ctl = [h('span', { class: 'oa-badge ' + LEVEL_BADGE[st] }, h('span', { class: 'oa-dot', 'aria-hidden': 'true' }), LEVEL_LABEL[st])];
  if (live()) {
    const sel = h('select', { class: 'lv-' + st, 'aria-label': 'Status of ' + name }, options(LEVELS, LEVEL_LABEL, st));
    sel.addEventListener('change', () => put('components', c.id, Object.assign({}, c.data, { status: sel.value }), c.version));
    ctl.push(sel, h('button', { type: 'button', class: 'oa-btn--ghost oa-btn--sm oa-btn--danger', 'aria-label': 'Remove ' + name, onclick: () => remove('components', c, 'Remove this component?', 'Component') }, 'Remove'));
  }
  return h('div', { class: 'comp' }, h('span', { class: 'comp__name' }, name), h('span', { class: 'comp__ctl' }, ctl));
}

function incidentEl(i) {
  const phase = oneOf(i.data.phase, PHASES, 'investigating');
  const resolved = phase === 'resolved';
  const updates = (Array.isArray(i.data.updates) ? i.data.updates.slice(-50) : []).slice().reverse();
  return h('article', { class: 'oa-card inc' },
    h('div', { class: 'inc__head' },
      h('h3', null, str(i.data.title, 120)),
      h('span', { class: 'oa-badge ' + (resolved ? 'oa-badge--ok' : 'oa-badge--warn') }, h('span', { class: 'oa-dot', 'aria-hidden': 'true' }), PHASE_LABEL[phase]),
      h('span', { class: 'oa-muted oa-small', title: stamp(i.data.created_at) }, relativeTime(i.data.created_at))),
    h('ol', { class: 'tl' }, updates.map((u) => {
      const p = oneOf(u.phase, PHASES, 'investigating');
      return h('li', { class: p === 'resolved' ? 'is-resolved' : null },
        h('span', null, h('span', { class: 'tl__phase' }, PHASE_LABEL[p]), h('span', { class: 'oa-muted oa-small' }, ' · ' + stamp(u.ts))),
        h('span', { class: 'tl__text' }, str(u.text, 500)));
    })),
    live() ? h('div', { class: 'oa-row' },
      h('button', { type: 'button', class: 'oa-btn--sm', onclick: () => postUpdate(i) }, 'Post update'),
      h('span', { class: 'oa-spacer' }),
      h('button', { type: 'button', class: 'oa-btn--ghost oa-btn--sm oa-btn--danger', onclick: () => remove('incidents', i, 'Delete this incident?', 'Incident') }, 'Delete')) : null);
}

function sampleNotice() {
  if (!sampleMode) return null;
  return h('div', { class: 'oa-callout' },
    h('span', { class: 'oa-badge oa-badge--accent' }, 'Sample'),
    h('div', { class: 'oa-stack oa-stack--sm' },
      h('p', null, 'This is example content for a fictional product. Add your first component, incident or release note and it disappears.'),
      editor ? h('div', null, h('button', { type: 'button', onclick: keepSample }, 'Keep this sample')) : null));
}

function statusView() {
  const open = incidents.filter((i) => oneOf(i.data.phase, PHASES, 'investigating') !== 'resolved');
  const past = incidents.filter((i) => !open.includes(i));
  return [
    sampleNotice(),
    banner(),
    h('section', { class: 'st-section' }, h('h2', null, 'Components'),
      components.length
        ? h('div', { class: 'oa-card oa-card--flush oa-list' }, components.map(componentRow))
        : h('div', { class: 'oa-empty' }, h('h3', null, 'No components yet'), h('p', null, editor ? 'Add the services your users depend on.' : 'Services will be listed here.'))),
    h('section', { class: 'st-section' }, h('h2', null, 'Incidents'),
      incidents.length ? [open.map(incidentEl), past.length ? h('h2', { class: 'oa-muted oa-small' }, 'Past incidents') : null, past.map(incidentEl)]
        : h('div', { class: 'oa-empty' }, h('h3', null, 'No incidents reported'), h('p', null, 'Everything has been running smoothly.'))),
  ];
}

function entryEl(en) {
  const kind = oneOf(en.data.kind, KINDS, 'feature');
  return h('article', { class: 'oa-card entry' },
    h('div', { class: 'entry__meta' },
      h('span', { class: 'oa-badge ' + KIND_BADGE[kind] }, KIND_LABEL[kind]),
      en.data.version ? h('span', { class: 'oa-pill oa-mono' }, str(en.data.version, 40)) : null,
      h('span', { class: 'oa-muted oa-small' }, formatDate(en.data.ts))),
    h('h3', null, str(en.data.title, 120)),
    en.data.body ? h('p', { class: 'oa-prewrap oa-muted' }, str(en.data.body, 4000)) : null,
    live() ? h('div', null, h('button', { type: 'button', class: 'oa-btn--ghost oa-btn--sm oa-btn--danger', onclick: () => remove('changelog', en, 'Delete this entry?', 'Entry') }, 'Delete')) : null);
}

function changelogView() {
  return [sampleNotice(), entries.length ? entries.map(entryEl)
    : h('div', { class: 'oa-empty' }, h('h3', null, 'No release notes yet'), h('p', null, editor ? 'Publish the first entry to tell users what changed.' : 'Release notes will be published here.'))];
}

function renderTools() {
  const btn = (label, fn, primary) => h('button', { type: 'button', class: primary ? 'oa-btn--primary oa-btn--sm' : 'oa-btn--sm', onclick: fn }, label);
  tools.replaceChildren(h('span', { class: 'st-tools__label' }, 'Editor tools'),
    ...(tab === 'status' ? [btn('Report incident', reportIncident, true), btn('Add component', addComponent)] : [btn('New entry', newEntry, true)]));
}

function render() {
  const nodes = tab === 'status' ? statusView() : changelogView();
  view.replaceChildren(...nodes.flat(Infinity).filter(Boolean));
  tabStatus.setAttribute('aria-selected', String(tab === 'status'));
  tabLog.setAttribute('aria-selected', String(tab === 'log'));
  renderTools();
  const open = incidents.filter((i) => oneOf(i.data.phase, PHASES, 'investigating') !== 'resolved').length;
  document.getElementById('who').textContent = tab === 'status'
    ? (open ? plural(open, 'active incident') : 'No active incidents')
    : plural(entries.length, 'release note');
}

const request = deferWhileEditing(render, view);
tabStatus.addEventListener('click', () => { tab = 'status'; render(); });
tabLog.addEventListener('click', () => { tab = 'log'; render(); });
const reload = debounce(load, 150);
for (const col of ['components', 'incidents', 'changelog']) window.artefactDB.subscribe(col, reload);
load();
