import { h, user, canEdit, act, confirm, formatDate, plural, deferWhileEditing, debounce } from 'oa-ui';

const SEV = ['sev1', 'sev2', 'sev3', 'sev4'];
const SEV_LABEL = { sev1: 'SEV 1 · Critical', sev2: 'SEV 2 · Major', sev3: 'SEV 3 · Moderate', sev4: 'SEV 4 · Minor' };
const SEV_BADGE = { sev1: 'oa-badge--danger', sev2: 'oa-badge--danger', sev3: 'oa-badge--warn', sev4: 'oa-badge--accent' };
const FIELDS = [['impact', 'Impact'], ['root_cause', 'Root cause'], ['lessons', 'Lessons learned']];
const inDays = (n) => new Date(Date.now() + n * 86400000).toISOString().slice(0, 10);
const SAMPLE = {
  meta: {
    headline: 'Checkout was slow for 47 minutes after a cache configuration change',
    severity: 'sev2',
    impact: 'About 18% of checkout attempts timed out or took more than ten seconds between 14:05 and 14:52. No data was lost and no payment was charged twice.',
    root_cause: 'A configuration rollout shortened the product cache lifetime from one hour to one minute. The database absorbed the extra reads until midday traffic pushed it past its connection limit. Our rollout checklist did not require a load check for cache settings.',
    lessons: 'Cache settings can affect capacity as much as code does. We were fast to react because the dashboards showed connection saturation, but our alert fired after customers were already affected.',
  },
  timeline: [
    { at: '2026-09-14T13:58', text: 'A configuration change shortening the product cache lifetime is rolled out to production.' },
    { at: '2026-09-14T14:05', text: 'Checkout latency starts to climb as database connections saturate.' },
    { at: '2026-09-14T14:12', text: 'The latency alert fires and the on-call engineer starts investigating.' },
    { at: '2026-09-14T14:31', text: 'The cache setting is identified as the trigger.' },
    { at: '2026-09-14T14:44', text: 'The previous cache lifetime is restored.' },
    { at: '2026-09-14T14:52', text: 'Latency is back to normal and the incident is closed.' },
  ],
  actions: [
    { text: 'Add a load check to the rollout checklist for cache and connection settings', owner: 'Priya Nair', due: inDays(-3), done: true },
    { text: 'Alert on database connection saturation before latency degrades', owner: 'Tomas Berg', due: inDays(7), done: false },
    { text: 'Roll out configuration changes to a small share of traffic first', owner: 'Mei Lin', due: inDays(21), done: false },
  ],
};

const me = await user();
const editor = canEdit(me);
const view = document.getElementById('view');
let meta = null;
let timeline = [];
let actions = [];
let sampleMode = false;

const str = (v, max) => String(v == null ? '' : v).slice(0, max || 2000);
const oneOf = (v, list, fallback) => (list.includes(v) ? v : fallback);
const newId = (p) => p + '-' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6);
const live = () => editor && !sampleMode;
const today = () => new Date().toISOString().slice(0, 10);

async function fetchAll(collection) {
  try {
    const res = await window.artefactDB.query(collection, { limit: 200 });
    return (res.items || []).filter((d) => d.data && typeof d.data === 'object');
  } catch (_) { return []; }
}

async function load() {
  const real = (await fetchAll('pm_meta')).find((d) => d.id === 'summary') || null;
  let t = await fetchAll('pm_timeline');
  let a = await fetchAll('pm_actions');
  sampleMode = !real && !t.length && !a.length;
  if (sampleMode) {
    meta = { id: 'summary', version: 0, data: SAMPLE.meta };
    t = SAMPLE.timeline.map((d, i) => ({ id: 'sample-' + (i + 1), version: 0, data: d }));
    a = SAMPLE.actions.map((d, i) => ({ id: 'sample-' + (i + 1), version: 0, data: d }));
  } else meta = real;
  timeline = t.sort((x, y) => str(x.data.at, 40).localeCompare(str(y.data.at, 40)));
  actions = a.sort((x, y) => (x.data.created || 0) - (y.data.created || 0) || x.id.localeCompare(y.id));
  request();
}

const write = (fn, opts) => act(fn, Object.assign({ onConflict: load }, opts)).then(async (r) => { await load(); return r; });

async function keepSample() {
  const r = await act(async () => {
    await window.artefactDB.put('pm_meta', 'summary', SAMPLE.meta);
    for (const [i, d] of SAMPLE.timeline.entries()) await window.artefactDB.put('pm_timeline', 'sample-' + (i + 1), d);
    for (const [i, d] of SAMPLE.actions.entries()) await window.artefactDB.put('pm_actions', 'sample-' + (i + 1), Object.assign({ created: i + 1 }, d));
  }, { success: 'Sample postmortem saved', onConflict: load });
  if (r.ok) await load();
}

function formDialog({ title, submitLabel, fields, onSubmit }) {
  const form = h('form', { id: 'pm-form' }, fields);
  const cancel = h('button', { type: 'button' }, 'Cancel');
  const dlg = h('dialog', { class: 'oa-dialog pm-dialog', 'aria-label': title },
    h('div', { class: 'oa-dialog__body' }, h('h2', null, title), form,
      h('div', { class: 'oa-dialog__actions' }, cancel, h('button', { type: 'submit', class: 'oa-btn--primary', form: 'pm-form' }, submitLabel))));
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
  form.querySelector('input, textarea, select').focus();
}

function field(id, label, control) {
  control.id = id;
  return h('div', { class: 'oa-field' }, h('label', { for: id }, label), control);
}

function sevBadge(sev) {
  return h('span', { class: ['oa-badge sev', SEV_BADGE[sev], sev === 'sev1' && 'sev-1'] }, h('span', { class: 'oa-dot', 'aria-hidden': 'true' }), SEV_LABEL[sev]);
}

function summaryCard() {
  const d = meta ? meta.data : {};
  const sev = oneOf(d.severity, SEV, 'sev3');
  if (!live()) {
    return h('div', { class: 'oa-card pm-card' },
      h('div', { class: 'pm-head' }, h('h3', null, str(d.headline, 200) || 'No summary yet'), meta ? sevBadge(sev) : null),
      h('div', { class: 'pm-facts' }, FIELDS.map(([k, l]) => h('div', { class: 'pm-fact' }, h('h4', null, l), h('p', null, str(d[k], 4000) || 'Not written yet.')))));
  }
  const headline = h('input', { id: 'pm-headline', value: str(d.headline, 200), maxlength: '200' });
  const sevSel = h('select', { id: 'pm-sev' }, SEV.map((s) => h('option', { value: s, selected: s === sev }, SEV_LABEL[s])));
  const areas = FIELDS.map(([k, l]) => h('textarea', { id: 'pm-' + k, rows: '4', maxlength: '4000', 'data-k': k }, str(d[k], 4000)));
  const form = h('form', { class: 'oa-card pm-form' },
    h('div', { class: 'row2' },
      h('div', { class: 'oa-field' }, h('label', { for: 'pm-sev' }, 'Severity'), sevSel),
      h('div', { class: 'oa-field' }, h('label', { for: 'pm-headline' }, 'Headline'), headline)),
    FIELDS.map(([k, l], i) => h('div', { class: 'oa-field' }, h('label', { for: 'pm-' + k }, l), areas[i])),
    h('div', { class: 'oa-row oa-row--end' }, h('button', { type: 'submit', class: 'oa-btn--primary' }, 'Save summary')));
  form.addEventListener('submit', (e) => {
    e.preventDefault();
    const data = { headline: headline.value.trim(), severity: sevSel.value };
    areas.forEach((a) => { data[a.getAttribute('data-k')] = a.value; });
    write(() => window.artefactDB.put('pm_meta', 'summary', data, meta && meta.version ? meta.version : undefined), { success: 'Summary saved' });
  });
  return form;
}

function offset(at) {
  const first = timeline.length ? new Date(timeline[0].data.at).getTime() : NaN;
  const mins = Math.round((new Date(at).getTime() - first) / 60000);
  if (Number.isNaN(mins) || mins <= 0) return 'Start';
  return mins < 60 ? '+' + mins + ' min' : '+' + Math.floor(mins / 60) + ' h ' + (mins % 60) + ' min';
}

function addEvent() {
  const at = h('input', { type: 'datetime-local', required: true });
  const text = h('textarea', { rows: '3', maxlength: '500', required: true });
  formDialog({ title: 'Add a timeline event', submitLabel: 'Add event', fields: [field('pm-ev-at', 'Event time', at), field('pm-ev-text', 'What happened', text)],
    onSubmit: () => write(() => window.artefactDB.put('pm_timeline', newId('t'), { at: at.value, text: text.value.trim() }), { success: 'Event added' }) });
}

function timelineSection() {
  const items = timeline.map((t) => h('li', { class: 'ev' },
    h('span', { class: 'ev__at' }, formatDate(t.data.at, { time: true }), h('span', null, offset(t.data.at))),
    h('span', { class: 'ev__text' }, str(t.data.text, 500)),
    live() ? h('button', { type: 'button', class: 'oa-btn--ghost oa-btn--sm oa-btn--danger', 'aria-label': 'Remove event', onclick: async () => {
      if (await confirm({ title: 'Remove this event?', message: str(t.data.text, 120), confirmLabel: 'Remove', danger: true })) write(() => window.artefactDB.delete('pm_timeline', t.id), { success: 'Event removed' });
    } }, 'Remove') : null));
  return h('section', { class: 'pm-sec' },
    h('div', { class: 'pm-sec__head' }, h('h2', null, 'Timeline'), editor ? h('button', { type: 'button', class: 'oa-btn--sm', onclick: addEvent }, 'Add event') : null),
    items.length
      ? h('div', { class: 'oa-card' }, h('ol', { class: 'timeline' }, items))
      : h('div', { class: 'oa-empty' }, h('h3', null, 'No events yet'), h('p', null, editor ? 'Add what happened, in order, with times.' : 'The timeline has not been written yet.')));
}

function addAction() {
  const text = h('textarea', { rows: '2', maxlength: '500', required: true });
  const owner = h('input', { maxlength: '60' });
  const due = h('input', { type: 'date' });
  formDialog({ title: 'Add an action item', submitLabel: 'Add action', fields: [field('pm-a-text', 'Action', text), field('pm-a-owner', 'Owner', owner), field('pm-a-due', 'Due date', due)],
    onSubmit: () => write(() => window.artefactDB.put('pm_actions', newId('a'), { text: text.value.trim(), owner: owner.value.trim(), due: due.value, done: false, created: Date.now() }), { success: 'Action item added' }) });
}

function actionRow(a) {
  const box = h('input', { type: 'checkbox', 'aria-label': 'Done: ' + str(a.data.text, 80), checked: !!a.data.done, disabled: !live() });
  box.addEventListener('change', () => write(() => window.artefactDB.put('pm_actions', a.id, Object.assign({}, a.data, { done: box.checked }), a.version)));
  const owner = str(a.data.owner, 60);
  const due = str(a.data.due, 20);
  const overdue = due && !a.data.done && due < today();
  return h('div', { class: ['act', a.data.done && 'done'] }, box,
    h('div', null,
      h('div', { class: 'act__text' }, str(a.data.text, 500)),
      h('div', { class: 'act__meta oa-small' },
        h('span', { class: 'oa-pill' }, owner || 'Unassigned'),
        due ? h('span', { class: 'oa-muted' }, 'Due ' + formatDate(due + 'T00:00')) : null,
        overdue ? h('span', { class: 'oa-badge oa-badge--danger' }, 'Overdue') : null,
        a.data.done ? h('span', { class: 'oa-badge oa-badge--ok' }, 'Done') : null)),
    live() ? h('button', { type: 'button', class: 'oa-btn--ghost oa-btn--sm oa-btn--danger', 'aria-label': 'Remove action item', onclick: async () => {
      if (await confirm({ title: 'Remove this action item?', message: str(a.data.text, 120), confirmLabel: 'Remove', danger: true })) write(() => window.artefactDB.delete('pm_actions', a.id), { success: 'Action item removed' });
    } }, 'Remove') : null);
}

function actionsSection() {
  const done = actions.filter((a) => a.data.done).length;
  const pct = actions.length ? Math.round((done / actions.length) * 100) : 0;
  return h('section', { class: 'pm-sec' },
    h('div', { class: 'pm-sec__head' }, h('h2', null, 'Action items'), editor ? h('button', { type: 'button', class: 'oa-btn--sm', onclick: addAction }, 'Add action') : null),
    actions.length ? [
      h('div', { class: 'act-progress oa-small oa-muted' },
        h('div', { class: 'oa-progress oa-progress--ok', style: { '--oa-value': pct }, 'aria-hidden': 'true' }, h('span')),
        h('span', null, done + ' of ' + plural(actions.length, 'action') + ' done')),
      h('div', { class: 'oa-card oa-card--flush oa-list' }, actions.map(actionRow))]
      : h('div', { class: 'oa-empty' }, h('h3', null, 'No action items yet'), h('p', null, editor ? 'Add the follow-ups that will prevent this from happening again.' : 'Follow-ups have not been listed yet.')));
}

function render() {
  const nodes = [];
  if (sampleMode) {
    nodes.push(h('div', { class: 'oa-callout' },
      h('span', { class: 'oa-badge oa-badge--accent' }, 'Sample'),
      h('div', { class: 'oa-stack oa-stack--sm' },
        h('p', null, 'This is a fictional, blameless postmortem that shows the format. Write your summary, add an event or an action item and it disappears.'),
        editor ? h('div', { class: 'oa-row' },
          h('button', { type: 'button', onclick: keepSample }, 'Keep this sample'),
          h('button', { type: 'button', class: 'oa-btn--primary', onclick: startBlank }, 'Start from scratch')) : null)));
  }
  nodes.push(h('section', { class: 'pm-sec' }, h('div', { class: 'pm-sec__head' }, h('h2', null, 'Summary')), summaryCard()), timelineSection(), actionsSection());
  view.replaceChildren(...nodes);
  document.getElementById('who').textContent = actions.length || timeline.length
    ? plural(timeline.length, 'event') + ' · ' + done() + ' of ' + plural(actions.length, 'action') + ' done'
    : 'Incident review';
}

const done = () => actions.filter((a) => a.data.done).length;

async function startBlank() {
  const r = await act(() => window.artefactDB.put('pm_meta', 'summary', { headline: '', severity: 'sev3', impact: '', root_cause: '', lessons: '' }), { onConflict: load });
  if (r.ok) await load();
}

const request = deferWhileEditing(render, view);
const reload = debounce(load, 200);
for (const c of ['pm_meta', 'pm_timeline', 'pm_actions']) window.artefactDB.subscribe(c, reload);
load();
