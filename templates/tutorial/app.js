import { h, svg, user, canEdit, act, confirm, toast, deferWhileEditing, debounce } from 'oa-ui';

const KEY = 'oa-tutorial-progress';
const SAMPLE = [
  { title: 'Install the Beacon CLI', text: 'Beacon is a command line tool that deploys small services to your team cluster. Install it with your package manager, then check that the binary is on your path.', code: 'npm install --global @beacon/cli\nbeacon --version' },
  { title: 'Sign in to your workspace', text: 'The CLI talks to your workspace through a short-lived token. The login command opens your browser, asks you to approve the request and stores the token in your system keychain.', code: 'beacon login --workspace acme-labs' },
  { title: 'Create your first project', text: 'A project is a folder with a beacon.toml file that describes the service: its name, runtime and the port it listens on. The init command generates a starter file.', code: 'mkdir hello-service && cd hello-service\nbeacon init --runtime node --port 8080' },
  { title: 'Deploy it', text: 'Deploying builds your code, uploads the image and starts it on the cluster. The first deployment takes about a minute; the next ones reuse the cached layers.', code: 'beacon deploy --env staging' },
  { title: 'Read the logs', text: 'Once the service is running you can follow its logs live. Press Ctrl+C to stop following; the service keeps running.', code: 'beacon logs hello-service --env staging --follow' },
  { title: 'Roll back when something breaks', text: 'Every deployment is kept for thirty days. If a release misbehaves, list the recent ones and promote the previous version in a single command.', code: 'beacon releases hello-service\nbeacon rollback hello-service --to previous' },
];

const view = document.getElementById('view');
const me = await user();
const editor = canEdit(me);
let steps = [];
let sampleMode = false;
let idx = 0;
let done = {};
try { done = JSON.parse(localStorage.getItem(KEY) || '{}') || {}; } catch (_) { done = {}; }

const saveDone = () => { try { localStorage.setItem(KEY, JSON.stringify(done)); } catch (_) { /* storage unavailable */ } };
const str = (v, max) => String(v == null ? '' : v).slice(0, max || 2000);
const newId = () => 's-' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6);
const check = () => svg('svg', { viewBox: '0 0 16 16', fill: 'none', stroke: 'currentColor', 'stroke-width': '2.4', 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' }, svg('path', { d: 'M3 8.5l3.2 3.2L13 4.8' }));

async function fetchSteps() {
  try {
    const res = await window.artefactDB.query('steps', { limit: 200 });
    return (res.items || []).filter((d) => d.data && typeof d.data === 'object');
  } catch (_) { return []; }
}

async function load() {
  const real = (await fetchSteps()).sort((a, b) => (a.data.order || 0) - (b.data.order || 0));
  sampleMode = real.length === 0;
  steps = sampleMode ? SAMPLE.map((s, i) => ({ id: 'sample-' + (i + 1), version: 0, data: Object.assign({ order: i + 1 }, s) })) : real;
  request();
}

function focusKey() {
  const a = document.activeElement;
  return a && a.dataset && a.dataset.fk && view.contains(a) ? a.dataset.fk : null;
}

async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch (_) {
    const ta = h('textarea', { 'aria-hidden': 'true', style: { position: 'fixed', opacity: '0', top: '0' } });
    ta.value = text;
    document.body.append(ta);
    ta.select();
    let ok = false;
    try { ok = document.execCommand('copy'); } catch (_e) { ok = false; }
    ta.remove();
    return ok;
  }
}

function codeBlock(code) {
  const pre = h('pre', { tabindex: '0' }, h('code', null, code));
  const label = h('span', null, 'Copy');
  const btn = h('button', { type: 'button', class: 'oa-btn--sm', 'aria-label': 'Copy code to clipboard' }, label);
  const status = h('span', { class: 'oa-sr-only', role: 'status' });
  let timer = null;
  btn.addEventListener('click', async () => {
    const ok = await copyText(code);
    label.textContent = ok ? 'Copied' : 'Press Ctrl+C';
    status.textContent = ok ? 'Code copied to the clipboard' : 'Copy is unavailable, select the code instead';
    if (!ok) {
      const r = document.createRange();
      r.selectNodeContents(pre);
      const s = window.getSelection();
      s.removeAllRanges();
      s.addRange(r);
    }
    clearTimeout(timer);
    timer = setTimeout(() => { label.textContent = 'Copy'; status.textContent = ''; }, 2000);
  });
  return h('div', { class: 'tut-code' }, h('div', { class: 'tut-code__bar' }, h('span', null, 'Terminal'), btn, status), pre);
}

function toc() {
  return h('nav', { class: 'oa-card tut-toc', 'aria-label': 'Steps' }, steps.map((s, i) => {
    const isDone = !!done[s.id];
    return h('button', { type: 'button', 'data-fk': 'toc-' + i, 'aria-current': i === idx ? 'step' : null, onclick: () => { idx = i; render(); } },
      h('span', { class: 'tut-num' + (isDone ? ' is-done' : '') }, isDone ? check() : String(i + 1)),
      h('span', null, str(s.data.title, 80)),
      isDone ? h('span', { class: 'oa-sr-only' }, '(done)') : null);
  }));
}

function picker() {
  const sel = h('select', { id: 'tut-picker', onchange: () => { idx = Number(sel.value); render(); } },
    steps.map((s, i) => h('option', { value: String(i), selected: i === idx }, (done[s.id] ? '✓ ' : '') + (i + 1) + '. ' + str(s.data.title, 80))));
  return h('div', { class: 'oa-field tut-picker' }, h('label', { for: 'tut-picker' }, 'Jump to step'), sel);
}

function paragraphs(text) {
  return str(text, 3000).split(/\n{2,}/).filter((p) => p.trim()).map((p) => h('p', null, p));
}

function stepCard(s) {
  const isDone = !!done[s.id];
  const tick = h('button', {
    type: 'button', id: 'step-done', 'data-fk': 'done', 'aria-pressed': String(isDone),
    class: isDone ? 'oa-btn--accent' : '',
    onclick: () => { done[s.id] = !isDone; saveDone(); render(); },
  }, isDone ? check() : null, isDone ? 'Completed' : 'Mark as done');
  const code = str(s.data.code, 4000);
  return h('article', { class: 'oa-card tut-step step' },
    h('div', { class: 'oa-stack oa-stack--sm' },
      h('span', { class: 'oa-eyebrow' }, 'Step ' + (idx + 1) + ' of ' + steps.length),
      h('h2', null, str(s.data.title, 160))),
    h('div', { class: 'oa-prose' }, paragraphs(s.data.text)),
    code ? codeBlock(code) : null,
    h('div', { class: 'oa-row' }, tick, h('span', { class: 'oa-muted oa-small' }, 'Saved on this device')));
}

function editorTools(s) {
  if (sampleMode) return null;
  const move = async (dir) => {
    const other = steps[idx + dir];
    if (!other) return;
    const r1 = await act(() => window.artefactDB.put('steps', s.id, Object.assign({}, s.data, { order: other.data.order }), s.version), { onConflict: load });
    if (!r1.ok) return;
    await act(() => window.artefactDB.put('steps', other.id, Object.assign({}, other.data, { order: s.data.order }), other.version), { onConflict: load });
    idx += dir;
    await load();
  };
  const remove = async () => {
    if (!await confirm({ title: 'Delete this step?', message: '"' + str(s.data.title, 80) + '" will be removed for everyone.', confirmLabel: 'Delete step', danger: true })) return;
    const r = await act(() => window.artefactDB.delete('steps', s.id), { success: 'Step deleted' });
    if (r.ok) { idx = Math.max(0, idx - 1); await load(); }
  };
  return h('div', { class: 'oa-row tut-tools oa-edit-only', role: 'group', 'aria-label': 'Edit this step' },
    h('button', { type: 'button', class: 'oa-btn--sm', onclick: () => openForm(s) }, 'Edit'),
    h('button', { type: 'button', class: 'oa-btn--sm', disabled: idx === 0, onclick: () => move(-1) }, 'Move up'),
    h('button', { type: 'button', class: 'oa-btn--sm', disabled: idx >= steps.length - 1, onclick: () => move(1) }, 'Move down'),
    h('span', { class: 'oa-spacer' }),
    h('button', { type: 'button', class: 'oa-btn--sm oa-btn--danger', onclick: remove }, 'Delete'));
}

function openForm(existing) {
  const title = h('input', { id: 'tf-title', name: 'title', maxlength: '160', required: true, value: existing ? str(existing.data.title, 160) : '' });
  const text = h('textarea', { id: 'tf-text', name: 'text', rows: '5', maxlength: '3000' });
  text.value = existing ? str(existing.data.text, 3000) : '';
  const code = h('textarea', { id: 'tf-code', name: 'code', rows: '4', maxlength: '4000', spellcheck: 'false' });
  code.value = existing ? str(existing.data.code, 4000) : '';
  const dlg = h('dialog', { class: 'oa-dialog tut-dialog', 'aria-label': existing ? 'Edit step' : 'Add a step' });
  const form = h('form', { class: 'oa-dialog__body tut-form', onsubmit: async (e) => {
    e.preventDefault();
    if (!title.value.trim()) return;
    const base = existing ? existing.data : { order: steps.reduce((m, s) => Math.max(m, Number(s.data.order) || 0), 0) + 1 };
    const data = Object.assign({}, base, { title: title.value.trim(), text: text.value, code: code.value });
    const id = existing ? existing.id : newId();
    const r = await act(() => window.artefactDB.put('steps', id, data, existing ? existing.version : undefined), { success: existing ? 'Step saved' : 'Step added', onConflict: load });
    if (!r.ok) return;
    dlg.close();
    if (!existing) idx = Number.MAX_SAFE_INTEGER;
    await load();
    if (!existing) { idx = Math.max(0, steps.findIndex((s) => s.id === id)); render(); }
  } },
  h('h2', null, existing ? 'Edit step' : 'Add a step'),
  h('div', { class: 'oa-field' }, h('label', { for: 'tf-title' }, 'Step title'), title),
  h('div', { class: 'oa-field' }, h('label', { for: 'tf-text' }, 'Explanation'), text, h('span', { class: 'oa-hint' }, 'Leave a blank line between paragraphs.')),
  h('div', { class: 'oa-field' }, h('label', { for: 'tf-code' }, 'Code or command (optional)'), code),
  h('div', { class: 'oa-dialog__actions' },
    h('button', { type: 'button', onclick: () => dlg.close() }, 'Cancel'),
    h('button', { type: 'submit', class: 'oa-btn--primary' }, existing ? 'Save step' : 'Add step')));
  dlg.append(form);
  dlg.addEventListener('close', () => dlg.remove());
  document.body.append(dlg);
  dlg.showModal();
  title.focus();
}

async function keepSample() {
  const r = await act(async () => {
    for (let i = 0; i < SAMPLE.length; i++) await window.artefactDB.put('steps', 'sample-' + (i + 1), Object.assign({ order: i + 1 }, SAMPLE[i]));
  }, { success: 'Sample steps saved, you can now edit them', onConflict: load });
  if (r.ok) await load();
}

function renderHeader(finished) {
  document.getElementById('progress-text').textContent = steps.length
    ? finished + ' of ' + steps.length + (steps.length === 1 ? ' step' : ' steps') + ' completed'
    : 'No steps yet';
  document.getElementById('head-actions').replaceChildren(...[
    sampleMode ? h('span', { class: 'oa-badge oa-badge--accent' }, 'Sample') : null,
    h('span', { class: 'oa-pill oa-read-only' }, 'Read only'),
    editor && !sampleMode ? h('button', { type: 'button', class: 'oa-btn--primary oa-edit-only', onclick: () => openForm(null) }, 'Add step') : null,
  ].filter(Boolean));
}

function render() {
  const fk = focusKey();
  idx = Math.max(0, Math.min(idx, steps.length - 1));
  const finished = steps.filter((s) => done[s.id]).length;
  const pct = steps.length ? Math.round((finished / steps.length) * 100) : 0;
  renderHeader(finished);
  const nodes = [];
  if (sampleMode && editor) {
    nodes.push(h('div', { class: 'oa-callout oa-edit-only' },
      h('div', { class: 'oa-stack oa-stack--sm' },
        h('strong', null, 'This is a sample tutorial'),
        h('span', null, 'Everyone sees it until you add your own steps. Keep it to edit it, or add a step to start from scratch.'),
        h('div', { class: 'oa-row' },
          h('button', { type: 'button', class: 'oa-btn--primary', onclick: keepSample }, 'Keep this sample'),
          h('button', { type: 'button', onclick: () => openForm(null) }, 'Add my first step')))));
  }
  const fill = h('span', { id: 'tu-fill' });
  nodes.push(h('div', { class: 'oa-progress oa-progress--ok', style: { '--oa-value': String(pct) }, role: 'progressbar', 'aria-label': 'Progress', 'aria-valuemin': '0', 'aria-valuemax': '100', 'aria-valuenow': String(pct) }, fill));
  const s = steps[idx];
  nodes.push(h('div', { class: 'tut' },
    toc(),
    h('div', { class: 'oa-stack' },
      picker(),
      stepCard(s),
      h('div', { class: 'tut-nav' },
        h('button', { type: 'button', 'data-fk': 'prev', disabled: idx === 0, onclick: () => { idx--; render(); } }, '← Previous'),
        h('button', { type: 'button', 'data-fk': 'next', class: 'oa-btn--primary', disabled: idx >= steps.length - 1, onclick: () => { idx++; render(); } }, 'Next →')),
      editor ? editorTools(s) : null)));
  view.replaceChildren(...nodes.filter(Boolean));
  if (fk) {
    const el = view.querySelector('[data-fk="' + fk + '"]');
    if (el && !el.disabled) el.focus();
  }
}

const request = deferWhileEditing(render, view);
await load();
window.artefactDB.subscribe('steps', debounce(() => load().then(() => request()), 150));
