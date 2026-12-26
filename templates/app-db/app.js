import { act, canWrite, confirm, debounce, deferWhileEditing, formatNumber, h, onTheme, palette, relativeTime, token, user } from 'oa-ui';

const COLLECTION = 'metrics';
const $ = (id) => document.getElementById(id);
const me = await user();
const writable = canWrite(me);
let docs = [];
let chart = null;
let editing = null;

$('who').textContent = 'Numbers your team keeps up to date. Changes appear live for everyone.';

async function load() {
  try {
    docs = (await window.artefactDB.query(COLLECTION, { sort: [{ field: 'updated_at', dir: 'asc' }], limit: 100 })).items || [];
  } catch (_) {
    docs = [];
  }
  renderStats();
  renderChart();
  renderList();
}

function renderStats() {
  const values = docs.map((d) => Number(d.data.value) || 0);
  const top = docs.reduce((best, d) => (!best || d.data.value > best.data.value ? d : best), null);
  $('stat-count').textContent = String(docs.length);
  $('stat-avg').textContent = docs.length ? formatNumber(values.reduce((a, b) => a + b, 0) / docs.length) : '-';
  $('stat-max').textContent = top ? formatNumber(Number(top.data.value) || 0) : '-';
}

function renderChart() {
  $('chart-card').hidden = !docs.length;
  if (!docs.length || !window.Chart) return;
  const labels = docs.map((d) => d.data.label);
  const values = docs.map((d) => Number(d.data.value) || 0);
  if (!chart) {
    chart = new window.Chart($('chart'), {
      type: 'bar',
      data: { labels, datasets: [{ label: 'Value', data: values, borderRadius: 6 }] },
      options: { maintainAspectRatio: false, plugins: { legend: { display: false } } },
    });
    applyTheme();
    return;
  }
  chart.data.labels = labels;
  chart.data.datasets[0].data = values;
  chart.update();
}

function applyTheme() {
  if (!chart) return;
  const { x, y } = chart.options.scales;
  chart.data.datasets[0].backgroundColor = palette()[0];
  x.ticks.color = y.ticks.color = token('muted');
  x.grid.color = y.grid.color = token('border');
  chart.update();
}
onTheme(applyTheme);

function openDialog(doc) {
  editing = doc || null;
  $('dialog-title').textContent = doc ? 'Edit metric' : 'New metric';
  $('save-btn').textContent = doc ? 'Save' : 'Add';
  $('label-in').value = doc ? doc.data.label : '';
  $('val-in').value = doc ? doc.data.value : 0;
  $('entry-dialog').showModal();
  $('label-in').focus();
}

async function remove(doc) {
  const ok = await confirm({ title: 'Delete "' + doc.data.label + '"?', message: 'This cannot be undone.', confirmLabel: 'Delete', danger: true });
  if (ok) await act(() => window.artefactDB.delete(COLLECTION, doc.id), { success: 'Metric deleted' });
}

function row(doc) {
  const actions = writable
    ? h('td', { class: 'actions' },
        h('button', { class: 'oa-btn--ghost oa-btn--sm', type: 'button', onclick: () => openDialog(doc) }, 'Edit'),
        h('button', { class: 'oa-btn--danger oa-btn--sm', type: 'button', 'aria-label': 'Delete ' + doc.data.label, onclick: () => remove(doc) }, 'Delete'))
    : null;
  return h('tr', null,
    h('td', { class: 'name' }, doc.data.label),
    h('td', { class: 'num oa-num' }, formatNumber(Number(doc.data.value) || 0, { compact: false })),
    h('td', { class: 'oa-muted oa-small' }, relativeTime(doc.updated_at)),
    actions);
}

const renderList = deferWhileEditing(() => {
  const q = $('search').value.trim().toLowerCase();
  const shown = docs.filter((d) => String(d.data.label).toLowerCase().includes(q));
  if (!shown.length) {
    const empty = docs.length
      ? h('div', { class: 'oa-empty' }, h('h3', null, 'No match'), h('p', null, 'No metric matches "' + q + '".'))
      : h('div', { class: 'oa-empty' }, h('h3', null, 'No metrics yet'), h('p', null, writable ? 'Add the first one to start the chart.' : 'Nothing has been added yet.'));
    $('list').replaceChildren(empty);
    return;
  }
  const head = h('tr', null, h('th', null, 'Metric'), h('th', { class: 'num' }, 'Value'), h('th', null, 'Updated'), writable ? h('th', null) : null);
  $('list').replaceChildren(h('div', { class: 'oa-card oa-card--flush' },
    h('div', { class: 'oa-table-wrap' }, h('table', { class: 'oa-table' }, h('thead', null, head), h('tbody', null, ...shown.map(row))))));
}, $('list'));

$('search').addEventListener('input', renderList);
$('new-btn').addEventListener('click', () => openDialog(null));
$('cancel-btn').addEventListener('click', () => $('entry-dialog').close());

$('entry-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  const label = $('label-in').value.trim().slice(0, 80);
  const value = Number($('val-in').value);
  if (!label || !Number.isFinite(value)) return;
  const r = await act(
    () => window.artefactDB.put(COLLECTION, editing ? editing.id : 'm-' + Date.now(), { label, value }, editing ? editing.version : undefined),
    { success: editing ? 'Metric updated' : 'Metric added', error: 'Your change could not be saved.', onConflict: load },
  );
  if (r.ok) $('entry-dialog').close();
});

window.artefactDB.subscribe(COLLECTION, debounce(load, 150));
await load();
