import { h, act, confirm, debounce, deferWhileEditing, user, canWrite, canEdit, plural, toast, formatNumber } from 'oa-ui';

const DEFAULT_CONFIG = {
  questions: [
    { id: 'q1', type: 'single', label: 'Which day works best for the team offsite?', options: ['Monday', 'Wednesday', 'Friday'] },
    { id: 'q2', type: 'rating', label: 'How excited are you about it?', options: [] },
    { id: 'q3', type: 'multi', label: 'Which activities should we plan?', options: ['Workshop', 'Hike', 'Board games', 'Cooking class'] },
    { id: 'q4', type: 'text', label: 'Anything else we should know?', options: [] },
  ],
};
const TYPES = { single: 'Single choice', multi: 'Multiple choice', rating: 'Rating 1 to 5', text: 'Free text' };
const view = document.getElementById('view');
const tabs = { form: document.getElementById('tab-form'), results: document.getElementById('tab-results'), edit: document.getElementById('tab-edit') };
let config = DEFAULT_CONFIG;
let configDoc = null;
let responses = [];
let mode = 'form';
let draft = null;
let answers = null;
let flash = '';

const me = await user();
const write = canWrite(me);
const edit = canEdit(me);
tabs.edit.hidden = !edit;
document.getElementById('who').textContent = write ? 'Answer the questions, then submit. You can change your answers later.' : 'You are viewing this poll.';

const str = (v, max) => String(v == null ? '' : v).slice(0, max || 2000);

function respondentId() {
  if (me.authenticated && me.id) return 'r-' + String(me.id).replace(/[^a-zA-Z0-9_.:-]/g, '').slice(0, 100);
  let k = null;
  try { k = localStorage.getItem('poll-rid'); } catch (_) {}
  if (!k) {
    k = 'r-anon-' + Math.random().toString(36).slice(2, 12);
    try { localStorage.setItem('poll-rid', k); } catch (_) {}
  }
  return k;
}

async function load() {
  try {
    configDoc = await window.artefactDB.get('config', 'poll');
    if (configDoc && configDoc.data && Array.isArray(configDoc.data.questions)) config = configDoc.data;
  } catch (_) { configDoc = null; }
  try {
    const res = await window.artefactDB.query('responses', { limit: 200 });
    responses = (res.items || []).filter((d) => d.data && d.data.answers);
  } catch (_) {
    responses = [];
  }
}

const mineDoc = () => responses.find((r) => r.id === respondentId());

function choiceInput(q, opt, multi, cur) {
  const input = h('input', { type: multi ? 'checkbox' : 'radio', name: 'q-' + q.id, disabled: write ? null : true });
  input.checked = cur.has(opt);
  input.addEventListener('change', () => {
    if (multi) { if (input.checked) cur.add(opt); else cur.delete(opt); answers[q.id] = [...cur]; }
    else answers[q.id] = opt;
  });
  return h('label', { class: 'choice' }, input, h('span', {}, str(opt, 200)));
}

function questionBody(q) {
  if (q.type === 'single' || q.type === 'multi') {
    const multi = q.type === 'multi';
    const cur = new Set([].concat(answers[q.id] == null ? [] : answers[q.id]));
    return h('div', { class: 'choices' }, (q.options || []).map((opt) => choiceInput(q, opt, multi, cur)));
  }
  if (q.type === 'rating') {
    const group = h('div', { class: 'rating', role: 'radiogroup', 'aria-label': str(q.label, 200) });
    for (let n = 1; n <= 5; n++) {
      const input = h('input', { type: 'radio', name: 'q-' + q.id, class: 'oa-sr-only', disabled: write ? null : true });
      input.checked = answers[q.id] === n;
      input.addEventListener('change', () => { answers[q.id] = n; });
      group.append(h('label', { class: 'rate' }, input, String(n)));
    }
    return h('div', { class: 'oa-stack oa-stack--sm' }, group, h('div', { class: 'rate-ends' }, h('span', {}, '1 is low'), h('span', {}, '5 is high')));
  }
  const ta = h('textarea', { rows: '3', maxlength: '2000', 'aria-label': str(q.label, 200), disabled: write ? null : true });
  ta.value = str(answers[q.id], 2000);
  ta.addEventListener('input', () => { answers[q.id] = ta.value; });
  return ta;
}

function formView() {
  const existing = mineDoc();
  if (!answers) answers = Object.assign({}, existing ? existing.data.answers : {});
  const blocks = config.questions.map((q) => h('div', { class: 'oa-card q' }, h('h3', {}, str(q.label, 200)), questionBody(q)));
  const out = [];
  if (flash) out.push(h('div', { class: 'oa-callout oa-callout--ok', role: 'status' }, flash));
  else if (existing && write) out.push(h('div', { class: 'oa-callout' }, 'You already answered. Change your answers below and update them.'));
  out.push(...blocks);
  if (write) {
    const submit = h('button', { type: 'button', class: 'oa-btn--primary oa-btn--lg' }, existing ? 'Update my answers' : 'Submit');
    submit.addEventListener('click', async () => {
      const filled = Object.values(answers).some((v) => v != null && v !== '' && !(Array.isArray(v) && !v.length));
      if (!filled) return void toast('Answer at least one question before submitting.');
      submit.disabled = true;
      const r = await act(() => window.artefactDB.put('responses', respondentId(), { answers, at: Date.now() }, existing ? existing.version : undefined),
        { error: 'Your answers could not be saved. Please try again.', onConflict: async () => { await load(); render(); } });
      if (!r.ok) { submit.disabled = false; return; }
      flash = 'Thanks, your answers are saved.';
      answers = null;
      await load();
      render();
    });
    out.push(h('div', { class: 'submit-bar' }, submit));
  }
  return h('div', { class: 'oa-stack' }, out);
}

function resRow(label, count, total) {
  const pct = total ? Math.round((count / total) * 100) : 0;
  return h('div', { class: 'res-row' },
    h('div', { class: 'top' }, h('span', {}, label), h('span', { class: 'oa-num oa-muted' }, count + ' · ' + pct + '%')),
    h('div', { class: 'oa-progress', style: '--oa-value:' + pct, role: 'img', 'aria-label': label + ': ' + pct + '%' }, h('span')));
}

function resultsView() {
  const total = responses.length;
  if (!total) {
    return h('div', { class: 'oa-empty' }, h('h3', {}, 'No responses yet'),
      h('p', {}, write ? 'Results appear here as soon as someone answers. Be the first.' : 'Results appear here as soon as someone answers.'),
      write ? h('button', { type: 'button', class: 'oa-btn--primary', onclick: () => setMode('form') }, 'Answer the poll') : null);
  }
  const blocks = config.questions.map((q) => {
    const vals = responses.map((r) => r.data.answers[q.id]).filter((v) => v != null && v !== '' && !(Array.isArray(v) && !v.length));
    const body = h('div', { class: 'oa-card q' }, h('div', { class: 'oa-row oa-row--between' }, h('h3', {}, str(q.label, 200)), h('span', { class: 'oa-muted oa-small' }, plural(vals.length, 'answer'))));
    if (q.type === 'single' || q.type === 'multi') {
      (q.options || []).forEach((opt) => body.append(resRow(str(opt, 200), vals.filter((v) => [].concat(v).includes(opt)).length, vals.length)));
    } else if (q.type === 'rating') {
      const nums = vals.map(Number).filter((n) => n >= 1 && n <= 5);
      const avg = nums.length ? formatNumber(nums.reduce((a, b) => a + b, 0) / nums.length, { digits: 1, compact: false }) : 'n/a';
      body.append(h('div', { class: 'oa-stat' }, h('span', { class: 'oa-stat__label' }, 'Average rating'), h('span', { class: 'oa-stat__value' }, avg + ' / 5')));
      for (let n = 1; n <= 5; n++) body.append(resRow(String(n), nums.filter((x) => x === n).length, nums.length));
    } else {
      body.append(h('ul', { class: 'texts' }, vals.map((v) => h('li', {}, String(v)))));
    }
    return body;
  });
  return h('div', { class: 'oa-stack' },
    h('div', { class: 'oa-row oa-row--between' }, h('strong', { class: 'oa-num' }, plural(total, 'response')), h('button', { type: 'button', onclick: exportCsv }, 'Export CSV')),
    blocks);
}

function exportCsv() {
  const esc = (v) => {
    let s = Array.isArray(v) ? v.join('; ') : String(v == null ? '' : v);
    if (/^[=+\-@\t\r]/.test(s)) s = "'" + s;
    return '"' + s.replace(/"/g, '""') + '"';
  };
  const lines = [config.questions.map((q) => esc(q.label)).join(',')];
  responses.forEach((r) => lines.push(config.questions.map((q) => esc(r.data.answers[q.id])).join(',')));
  const url = URL.createObjectURL(new Blob([lines.join('\n')], { type: 'text/csv' }));
  const a = h('a', { href: url, download: 'results.csv' });
  document.body.append(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function editView() {
  if (!draft) draft = JSON.parse(JSON.stringify(config));
  const list = h('div', { class: 'oa-stack' });
  draft.questions.forEach((q, i) => {
    const label = h('input', { id: 'bq-label-' + i, value: q.label, maxlength: '200' });
    label.addEventListener('input', () => { q.label = label.value; });
    const type = h('select', { id: 'bq-type-' + i }, Object.keys(TYPES).map((t) => h('option', { value: t, selected: t === q.type ? true : null }, TYPES[t])));
    type.addEventListener('change', () => { q.type = type.value; render(); });
    const choice = q.type === 'single' || q.type === 'multi';
    const opts = h('textarea', { id: 'bq-opts-' + i, rows: '5', maxlength: '2000' });
    opts.value = (q.options || []).join('\n');
    opts.addEventListener('input', () => { q.options = opts.value.split('\n').map((s) => s.trim()).filter(Boolean).slice(0, 30); });
    const del = h('button', { type: 'button', class: 'oa-btn--danger oa-btn--sm' }, 'Remove');
    del.addEventListener('click', async () => {
      const answered = responses.filter((r) => r.data.answers[q.id] != null).length;
      if (answered && !(await confirm({ title: 'Remove this question?', message: plural(answered, 'response') + ' already answered it. Their answers stay saved but are no longer shown.', confirmLabel: 'Remove', danger: true }))) return;
      draft.questions.splice(i, 1);
      render();
    });
    list.append(h('div', { class: 'oa-card bq' },
      h('div', { class: 'oa-field' }, h('label', { for: 'bq-label-' + i }, 'Question ' + (i + 1)), label),
      h('div', { class: 'oa-field' }, h('label', { for: 'bq-type-' + i }, 'Answer type'), type),
      choice ? h('div', { class: 'oa-field' }, h('label', { for: 'bq-opts-' + i }, 'Options'), opts, h('span', { class: 'oa-hint' }, 'One option per line.')) : null,
      h('div', { class: 'oa-row oa-row--end' }, del)));
  });
  const add = h('button', { type: 'button' }, 'Add question');
  add.addEventListener('click', () => { draft.questions.push({ id: 'q' + Date.now().toString(36), type: 'single', label: '', options: [] }); render(); });
  const save = h('button', { type: 'button', class: 'oa-btn--primary' }, 'Save questions');
  save.addEventListener('click', async () => {
    const qs = draft.questions.filter((q) => q.label.trim()).slice(0, 40);
    const r = await act(() => window.artefactDB.put('config', 'poll', { questions: qs }, configDoc ? configDoc.version : undefined), { success: 'Questions saved', onConflict: async () => { await load(); render(); } });
    if (!r.ok) return;
    draft = null;
    answers = null;
    mode = 'form';
    await load();
    render();
  });
  return h('div', { class: 'oa-stack' },
    configDoc ? null : h('div', { class: 'oa-callout' }, 'These are the default questions. Edit them and save to make the poll your own.'),
    list,
    h('div', { class: 'oa-row' }, add, h('span', { class: 'oa-spacer' }), save),
    h('p', { class: 'oa-hint' }, 'Changing questions keeps existing responses (matched by question).'));
}

const draw = deferWhileEditing(() => {
  Object.keys(tabs).forEach((k) => tabs[k].setAttribute('aria-selected', String(k === mode)));
  const body = mode === 'results' ? resultsView() : mode === 'edit' && edit ? editView() : formView();
  view.replaceChildren(body);
}, view);

function render() { draw(); }

function setMode(k) {
  mode = k;
  if (k !== 'edit') draft = null;
  if (k !== 'form') flash = '';
  render();
}

Object.keys(tabs).forEach((k) => tabs[k].addEventListener('click', () => setMode(k)));
const refresh = debounce(async () => { await load(); if (mode === 'results') render(); }, 150);
window.artefactDB.subscribe('responses', refresh);
window.artefactDB.subscribe('config', refresh);
await load();
render();
