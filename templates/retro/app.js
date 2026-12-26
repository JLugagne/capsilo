import { h, act, confirm, debounce, deferWhileEditing, user, canWrite, canEdit, plural, toast } from 'oa-ui';

const COLUMNS = [
  { id: 'good', title: 'Went well', cls: 'c0', hint: 'What should we keep doing?' },
  { id: 'bad', title: 'To improve', cls: 'c1', hint: 'What slowed us down?' },
  { id: 'action', title: 'Action items', cls: 'c2', hint: 'What will we change next?' },
];
const MAX_VOTES = 5;
const colsEl = document.getElementById('cols');
const timerEl = document.getElementById('timer');
const votesLeftEl = document.getElementById('votes-left');
const sortBtn = document.getElementById('sort');
let me = { authenticated: false, role: 'read' };
let notes = [];
let votes = [];
let endsAt = 0;
let byVotes = false;

me = await user();
const write = canWrite(me);
const edit = canEdit(me);
document.getElementById('who').textContent = write
  ? 'Add notes in each column, then spend your ' + MAX_VOTES + ' votes on what matters most.'
  : 'You are viewing this retrospective.';

function voterKey() {
  if (me.authenticated && me.id) return String(me.id).replace(/[^a-zA-Z0-9_-]/g, '').slice(0, 40);
  let k = null;
  try { k = localStorage.getItem('retro-vid'); } catch (_) {}
  if (!k) {
    k = 'anon' + Math.random().toString(36).slice(2, 12);
    try { localStorage.setItem('retro-vid', k); } catch (_) {}
  }
  return k;
}

async function load() {
  try {
    const n = await window.artefactDB.query('notes', { sort: [{ field: 'created_at', dir: 'asc' }], limit: 200 });
    notes = (n.items || []).filter((d) => d.data && COLUMNS.some((c) => c.id === d.data.col));
  } catch (_) { notes = []; }
  try {
    const v = await window.artefactDB.query('votes', { limit: 200 });
    votes = (v.items || []).filter((d) => d.data && d.data.note);
  } catch (_) { votes = []; }
  try {
    const t = await window.artefactDB.get('meta', 'timer');
    endsAt = t && t.data ? Number(t.data.endsAt) || 0 : 0;
  } catch (_) { endsAt = 0; }
  render();
}

const countFor = (note) => votes.filter((v) => v.data.note === note.id).length;
const myVotes = () => votes.filter((v) => v.mine && notes.some((n) => n.id === v.data.note));

async function toggleVote(note) {
  const id = 'v-' + note.id + '-' + voterKey();
  const existing = votes.find((v) => v.id === id);
  if (existing) await act(() => window.artefactDB.delete('votes', id), { onConflict: load });
  else if (myVotes().length >= MAX_VOTES) return toast('You have used all ' + MAX_VOTES + ' votes. Remove one to vote again.', { tone: 'danger' });
  else await act(() => window.artefactDB.put('votes', id, { note: note.id }), { onConflict: load });
  await load();
}

async function removeNote(note) {
  const noteVotes = votes.filter((v) => v.data.note === note.id);
  const removableVotes = edit ? noteVotes : noteVotes.filter((v) => v.mine);
  const hasOthersVotes = !edit && noteVotes.length > removableVotes.length;
  const message = hasOthersVotes
    ? 'The note and your vote will be removed. Votes from other participants cannot be deleted without editor access.'
    : 'The note and its votes will be removed for everyone.';
  const ok = await confirm({ title: 'Delete this note?', message, confirmLabel: 'Delete', danger: true });
  if (!ok) return;
  const r = await act(() => window.artefactDB.delete('notes', note.id), { success: 'Note deleted' });
  if (!r.ok) return;
  if (removableVotes.length) {
    await Promise.allSettled(removableVotes.map((v) => window.artefactDB.delete('votes', v.id)));
  }
  await load();
}

function stickyEl(col, note) {
  const count = countFor(note);
  const voted = votes.some((v) => v.mine && v.data.note === note.id);
  const vote = write
    ? h('button', { type: 'button', class: 'vote oa-btn--sm', 'aria-label': 'Vote', 'aria-pressed': String(voted), title: voted ? 'Remove your vote' : 'Vote for this note', onclick: () => toggleVote(note) }, '▲ ' + count)
    : h('span', { class: 'oa-badge oa-num', title: plural(count, 'vote') }, '▲ ' + count);
  const del = write && (note.mine || edit)
    ? h('button', { type: 'button', class: 'oa-btn--sm oa-btn--ghost oa-btn--danger', 'aria-label': 'Delete note', onclick: () => removeNote(note) }, 'Delete')
    : null;
  return h('article', { class: 'stk' },
    h('p', {}, String(note.data.text || '')),
    h('div', { class: 'meta' }, vote, note.mine ? h('span', { class: 'oa-badge oa-badge--outline' }, 'Yours') : null, h('span', { class: 'oa-spacer' }), del));
}

function composer(col) {
  const ta = h('textarea', { rows: '1', maxlength: '500', placeholder: 'Add a note…', 'aria-label': 'New note in ' + col.title });
  const btn = h('button', { type: 'button', class: 'oa-btn--primary' }, 'Add');
  const submit = async () => {
    const text = ta.value.trim();
    if (!text) return;
    btn.disabled = true;
    const r = await act(() => window.artefactDB.put('notes', 'n-' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6), { text, col: col.id }));
    btn.disabled = false;
    if (!r.ok) return;
    ta.value = '';
    await load();
  };
  btn.addEventListener('click', submit);
  ta.addEventListener('keydown', (e) => { if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) { e.preventDefault(); submit(); } });
  return h('div', { class: 'composer' }, ta, btn);
}

function colEl(col) {
  const mine = notes.filter((n) => n.data.col === col.id);
  if (byVotes) mine.sort((a, b) => countFor(b) - countFor(a));
  const empty = h('div', { class: 'oa-empty' }, h('p', {}, write ? col.hint + ' Add the first note below.' : 'No notes in this column yet.'));
  return h('div', { class: 'col ' + col.cls, 'aria-label': col.title },
    h('div', { class: 'col-head' }, h('span', { class: 'oa-dot' }), h('h2', {}, col.title), h('span', { class: 'oa-badge oa-num' }, String(mine.length))),
    mine.length ? mine.map((n) => stickyEl(col, n)) : empty,
    write ? composer(col) : null);
}

const draw = deferWhileEditing(() => {
  const left = MAX_VOTES - myVotes().length;
  votesLeftEl.hidden = !write;
  votesLeftEl.textContent = plural(Math.max(0, left), 'vote') + ' left';
  colsEl.replaceChildren(...COLUMNS.map(colEl));
}, colsEl);

function render() { draw(); }

function tick() {
  const left = endsAt - Date.now();
  timerEl.hidden = !endsAt;
  if (!endsAt) return;
  if (left <= 0) { timerEl.textContent = "Time's up"; timerEl.classList.add('up'); return; }
  timerEl.classList.remove('up');
  const s = Math.ceil(left / 1000);
  timerEl.textContent = String(Math.floor(s / 60)).padStart(2, '0') + ':' + String(s % 60).padStart(2, '0');
}
setInterval(tick, 500);

sortBtn.addEventListener('click', () => {
  byVotes = !byVotes;
  sortBtn.setAttribute('aria-pressed', String(byVotes));
  sortBtn.textContent = byVotes ? 'Sorted by votes' : 'Sort by votes';
  render();
});

document.querySelectorAll('[data-min]').forEach((b) => b.addEventListener('click', async () => {
  const min = Number(b.getAttribute('data-min'));
  let cur = null;
  try { cur = await window.artefactDB.get('meta', 'timer'); } catch (_) {}
  const r = await act(() => window.artefactDB.put('meta', 'timer', { endsAt: min ? Date.now() + min * 60000 : 0 }, cur ? cur.version : undefined), { onConflict: load });
  if (r.ok) await load();
}));

const refresh = debounce(load, 150);
['notes', 'votes', 'meta'].forEach((c) => window.artefactDB.subscribe(c, refresh));
await load();
tick();
