import { h, act, confirm, debounce, user, canEdit, errorMessage, plural } from 'oa-ui';

const $ = (id) => document.getElementById(id);
const SAMPLE = [
  { title: 'New sign-ups arrive', text: 'Out of every 100 people who start a trial, 82 get as far as creating an account. Keep scrolling: the figure follows the story.', value: 82 },
  { title: 'They confirm their email', text: 'Confirmation is the first drop-off. A shorter form and a one-click magic link keep most people moving.', value: 64 },
  { title: 'They create a first project', text: 'The ones who build something in their first session are far more likely to come back the next week.', value: 41 },
  { title: 'They invite a teammate', text: 'Teams are stickier than individuals. Roughly one in four trials ends with an invitation sent.', value: 23 },
];

let me = { authenticated: false, role: 'read' };
let steps = [];
let sample = false;
let active = 0;
let observer = null;

const str = (v, max) => String(v == null ? '' : v).slice(0, max || 2000);
const newId = () => 's-' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6);
const clamp = (v) => Math.max(0, Math.min(100, Math.round(Number(v) || 0)));

async function load() {
  let docs = [];
  try {
    const res = await window.artefactDB.query('steps', { limit: 200 });
    docs = (res.items || []).filter((d) => d.data && typeof d.data === 'object');
  } catch (_) { docs = []; }
  sample = docs.length === 0;
  steps = sample
    ? SAMPLE.map((d, i) => ({ id: 'sample-' + (i + 1), data: Object.assign({ order: i + 1 }, d), sample: true }))
    : docs.sort((a, b) => (a.data.order || 0) - (b.data.order || 0));
  render();
}

function figure() {
  const s = steps[Math.min(active, steps.length - 1)];
  if (!s) return;
  const v = clamp(s.data.value);
  $('value').textContent = v + '%';
  $('caption').textContent = str(s.data.title, 120);
  $('disc').style.setProperty('--v', String(v));
  $('disc').setAttribute('aria-label', str(s.data.title, 120) + ': ' + v + '%');
  $('fill').style.width = v + '%';
  $('position').textContent = 'Step ' + (Math.min(active, steps.length - 1) + 1) + ' of ' + steps.length;
}

async function move(i, dir) {
  const a = steps[i];
  const b = steps[i + dir];
  if (!a || !b) return;
  const oa = Number(a.data.order) || 0;
  const ob = Number(b.data.order) || 0;
  const r = await act(async () => {
    await window.artefactDB.put('steps', a.id, Object.assign({}, a.data, { order: ob === oa ? ob + dir : ob }), a.version);
    await window.artefactDB.put('steps', b.id, Object.assign({}, b.data, { order: oa }), b.version);
  }, { onConflict: load });
  if (r.ok) await load();
}

function stepEl(s, i) {
  const box = h('article', { class: 'step' + (i === active ? ' on' : ''), 'data-i': String(i) },
    h('span', { class: 'num' }, 'Step ' + (i + 1)),
    h('h2', {}, str(s.data.title, 120)),
    h('p', { class: 'txt' }, str(s.data.text, 1500)));
  if (canEdit(me) && !s.sample) {
    box.append(h('div', { class: 'oa-row tools oa-edit-only' },
      h('button', { type: 'button', class: 'oa-btn--sm', 'aria-label': 'Edit step ' + (i + 1), onclick: () => openForm(s) }, 'Edit'),
      h('button', { type: 'button', class: 'oa-btn--sm oa-btn--ghost', 'aria-label': 'Move step ' + (i + 1) + ' up', disabled: i === 0, onclick: () => move(i, -1) }, 'Move up'),
      h('button', { type: 'button', class: 'oa-btn--sm oa-btn--ghost', 'aria-label': 'Move step ' + (i + 1) + ' down', disabled: i === steps.length - 1, onclick: () => move(i, 1) }, 'Move down')));
  }
  return box;
}

function openForm(step) {
  const existing = step && !step.sample ? step : null;
  const dt = existing ? existing.data : {};
  const title = h('input', { id: 'f-title', maxlength: '120', required: true, value: str(dt.title, 120) });
  const text = h('textarea', { id: 'f-text', rows: '5', maxlength: '1500' }, str(dt.text, 1500));
  const value = h('input', { id: 'f-value', type: 'number', min: '0', max: '100', value: String(existing ? clamp(dt.value) : 50) });
  const err = h('p', { class: 'oa-error', role: 'alert', hidden: true });
  const field = (label, input, id, hint) => h('div', { class: 'oa-field' }, h('label', { for: id }, label), input, hint ? h('span', { class: 'oa-hint' }, hint) : null);
  const dlg = h('dialog', { class: 'oa-dialog sd-dialog', 'aria-label': existing ? 'Edit step' : 'New step' });
  dlg.append(h('form', { class: 'sd-form', novalidate: true, onsubmit: async (e) => {
    e.preventDefault();
    if (!title.value.trim()) { err.textContent = 'Give the step a title.'; err.hidden = false; title.focus(); return; }
    err.hidden = true;
    const data = { title: title.value.trim(), text: text.value, value: clamp(value.value), order: existing ? Number(dt.order) || Date.now() : Date.now() };
    const r = await act(() => window.artefactDB.put('steps', existing ? existing.id : newId(), existing ? Object.assign({}, dt, data) : data, existing ? existing.version : undefined),
      { success: existing ? 'Step saved' : 'Step added', onConflict: load });
    if (!r.ok) { err.textContent = errorMessage(r.error); err.hidden = false; return; }
    dlg.close();
    await load();
  } },
  h('h2', {}, existing ? 'Edit step' : 'New step'),
  field('Step title', title, 'f-title'),
  field('Narrative', text, 'f-text'),
  field('Figure value (%)', value, 'f-value', 'What the figure shows while this step is on screen'),
  err,
  h('div', { class: 'oa-row oa-row--between' },
    existing ? h('button', { type: 'button', class: 'oa-btn--danger', onclick: async () => {
      const ok = await confirm({ title: 'Delete this step?', message: '"' + str(dt.title, 80) + '" will be removed from the story.', confirmLabel: 'Delete', danger: true });
      if (!ok) return;
      const r = await act(() => window.artefactDB.delete('steps', existing.id), { success: 'Step deleted', onConflict: load });
      if (!r.ok) return;
      dlg.close();
      await load();
    } }, 'Delete') : h('span'),
    h('span', { class: 'oa-row' }, h('button', { type: 'button', onclick: () => dlg.close() }, 'Cancel'), h('button', { type: 'submit', class: 'oa-btn--primary' }, existing ? 'Save' : 'Add step')))));
  dlg.addEventListener('close', () => dlg.remove());
  dlg.addEventListener('click', (e) => { if (e.target === dlg) dlg.close(); });
  document.body.append(dlg);
  dlg.showModal();
  title.focus();
}

async function keepSample() {
  const r = await act(async () => {
    for (const d of steps) await window.artefactDB.put('steps', d.id, d.data);
  }, { success: 'Sample saved, you can now edit it', onConflict: load });
  if (r.ok) await load();
}

function render() {
  const edit = canEdit(me);
  $('new-step').hidden = !edit;
  $('sample-badge').hidden = !sample;
  $('summary').textContent = plural(steps.length, 'step') + ' · scroll to follow the story';
  $('callout').replaceChildren(...(sample && edit ? [h('div', { class: 'oa-callout', id: 'sample-callout' },
    h('div', { class: 'oa-stack oa-stack--sm' }, h('strong', {}, 'This is a sample story'),
      h('span', { class: 'oa-muted' }, 'Add your first step to replace it, or keep the sample and edit it.')),
    h('span', { class: 'oa-spacer' }),
    h('button', { type: 'button', id: 'keep-sample', onclick: keepSample }, 'Keep this sample'))] : []));
  if (observer) observer.disconnect();
  active = Math.min(active, Math.max(0, steps.length - 1));
  $('story').replaceChildren(...steps.map(stepEl));
  observer = new IntersectionObserver((entries) => {
    entries.forEach((en) => {
      if (!en.isIntersecting) return;
      active = Number(en.target.getAttribute('data-i')) || 0;
      document.querySelectorAll('.step').forEach((el) => el.classList.toggle('on', el === en.target));
      figure();
    });
  }, { rootMargin: '-40% 0px -40% 0px' });
  document.querySelectorAll('.step').forEach((el) => observer.observe(el));
  figure();
}

me = await user();
$('new-step').addEventListener('click', () => openForm(null));
await load();
window.artefactDB.subscribe('steps', debounce(load, 200));
