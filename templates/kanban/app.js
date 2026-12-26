import { h, act, confirm, debounce, deferWhileEditing, user, canWrite, displayName, plural } from 'oa-ui';

const COLUMNS = [
  { id: 'todo', title: 'To do', hint: 'Nothing waiting. Add the first card below.' },
  { id: 'doing', title: 'Doing', hint: 'Drag a card here or move it with the arrows.' },
  { id: 'done', title: 'Done', hint: 'Finished cards land here.' },
];
const boardEl = document.getElementById('board');
const summaryEl = document.getElementById('summary');
let cards = [];
let dragId = null;

const me = await user();
const write = canWrite(me);
const authorName = () => {
  try { return (window.__artefact.presence.self() || {}).name || displayName(me) || ''; } catch (_) { return displayName(me) || ''; }
};
const newId = () => 'c-' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6);

async function load() {
  try {
    const res = await window.artefactDB.query('cards', { sort: [{ field: 'created_at', dir: 'asc' }], limit: 200 });
    cards = (res.items || []).filter((d) => d.data && COLUMNS.some((c) => c.id === d.data.col));
  } catch (_) {
    cards = [];
  }
  render();
}

async function save(card, patch, opts) {
  const r = await act(() => window.artefactDB.put('cards', card.id, Object.assign({}, card.data, patch), card.version), Object.assign({ onConflict: load }, opts));
  if (r.ok) await load();
  return r;
}

function move(card, dir) {
  const i = COLUMNS.findIndex((c) => c.id === card.data.col) + dir;
  if (i < 0 || i >= COLUMNS.length) return;
  return save(card, { col: COLUMNS[i].id, ts: Date.now() });
}

async function remove(card) {
  const ok = await confirm({ title: 'Delete this card?', message: 'It will be removed for everyone.', confirmLabel: 'Delete', danger: true });
  if (!ok) return false;
  const r = await act(() => window.artefactDB.delete('cards', card.id), { success: 'Card deleted', onConflict: load });
  if (r.ok) await load();
  return r.ok;
}

function openEdit(card) {
  const input = h('input', { id: 'k-title', maxlength: '300', value: String(card.data.title || '') });
  const err = h('p', { class: 'oa-error', role: 'alert', hidden: true });
  const dlg = h('dialog', { class: 'oa-dialog k-dialog', 'aria-label': 'Edit card' });
  const form = h('form', { class: 'k-form', novalidate: true, onsubmit: async (e) => {
    e.preventDefault();
    const title = input.value.trim();
    if (!title) { err.textContent = 'A card needs a title.'; err.hidden = false; input.focus(); return; }
    const r = await save(card, { title }, { success: 'Card saved' });
    if (r.ok) dlg.close();
  } },
  h('h2', {}, 'Edit card'),
  h('div', { class: 'oa-field' }, h('label', { for: 'k-title' }, 'Title'), input),
  err,
  h('div', { class: 'oa-row oa-row--between' },
    h('button', { type: 'button', class: 'oa-btn--danger', onclick: async () => { if (await remove(card)) dlg.close(); } }, 'Delete'),
    h('span', { class: 'oa-row' }, h('button', { type: 'button', onclick: () => dlg.close() }, 'Cancel'), h('button', { type: 'submit', class: 'oa-btn--primary' }, 'Save'))));
  dlg.append(form);
  dlg.addEventListener('close', () => dlg.remove());
  dlg.addEventListener('click', (e) => { if (e.target === dlg) dlg.close(); });
  document.body.append(dlg);
  dlg.showModal();
  input.select();
}

function cardEl(card, idx, col) {
  const title = String(card.data.title || '');
  const acts = write
    ? h('div', { class: 'acts' },
        h('button', { type: 'button', class: 'oa-btn--icon oa-btn--ghost oa-btn--sm', title: 'Move left', 'aria-label': 'Move left', disabled: idx === 0, onclick: () => move(card, -1) }, '←'),
        h('button', { type: 'button', class: 'oa-btn--icon oa-btn--ghost oa-btn--sm', title: 'Move right', 'aria-label': 'Move right', disabled: idx === COLUMNS.length - 1, onclick: () => move(card, 1) }, '→'),
        h('button', { type: 'button', class: 'oa-btn--ghost oa-btn--sm', 'aria-label': 'Edit card', onclick: () => openEdit(card) }, 'Edit'))
    : null;
  const el = h('article', { class: 'card', draggable: write ? 'true' : null, 'data-id': card.id },
    h('p', {}, title),
    h('div', { class: 'meta' }, card.data.by ? h('span', { class: 'by oa-truncate' }, String(card.data.by)) : null, acts));
  el.addEventListener('dragstart', (e) => {
    dragId = card.id;
    el.classList.add('dragging');
    e.dataTransfer.setData('text/plain', card.id);
    e.dataTransfer.effectAllowed = 'move';
  });
  el.addEventListener('dragend', () => { dragId = null; el.classList.remove('dragging'); });
  return el;
}

function composer(col) {
  const input = h('input', { maxlength: '300', placeholder: 'Add a card…', 'aria-label': 'New card in ' + col.title });
  const form = h('form', { class: 'add', onsubmit: async (e) => {
    e.preventDefault();
    const title = input.value.trim();
    if (!title) return;
    const r = await act(() => window.artefactDB.put('cards', newId(), { title, col: col.id, by: authorName(), ts: Date.now() }));
    if (!r.ok) return;
    input.value = '';
    await load();
  } }, input, h('button', { type: 'submit', class: 'oa-btn--primary', 'aria-label': 'Add card to ' + col.title }, 'Add'));
  return form;
}

function colEl(col, idx) {
  const mine = cards.filter((c) => c.data.col === col.id).sort((a, b) => (a.data.ts || 0) - (b.data.ts || 0));
  const el = h('div', { class: 'col', 'data-col': col.id, role: 'group', 'aria-label': col.title },
    h('div', { class: 'col-head' }, h('span', { class: 'oa-dot' }), h('h2', {}, col.title), h('span', { class: 'oa-badge oa-num', 'aria-label': plural(mine.length, 'card') }, String(mine.length))),
    mine.length ? mine.map((c) => cardEl(c, idx, col)) : h('div', { class: 'oa-empty' }, h('p', {}, write ? col.hint : 'No cards here.')),
    write ? composer(col) : null);
  if (write) {
    el.addEventListener('dragover', (e) => { e.preventDefault(); el.classList.add('over'); });
    el.addEventListener('dragleave', (e) => { if (!el.contains(e.relatedTarget)) el.classList.remove('over'); });
    el.addEventListener('drop', (e) => {
      e.preventDefault();
      el.classList.remove('over');
      const card = cards.find((c) => c.id === dragId);
      if (card && card.data.col !== col.id) save(card, { col: col.id, ts: Date.now() });
    });
  }
  return el;
}

const draw = deferWhileEditing(() => {
  const open = cards.filter((c) => c.data.col !== 'done').length;
  summaryEl.textContent = cards.length
    ? plural(cards.length, 'card') + ', ' + open + ' still open.'
    : write ? 'Add cards to a column and move them along as work progresses.' : 'No cards on this board yet.';
  boardEl.replaceChildren(...COLUMNS.map(colEl));
}, boardEl);

function render() { draw(); }

window.artefactDB.subscribe('cards', debounce(load, 120));
await load();
