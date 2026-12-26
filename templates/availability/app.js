import { h, user, canWrite, canEdit, act, confirm, debounce, plural } from 'oa-ui';

const me = await user();
const write = canWrite(me);
const edit = canEdit(me);

const gridEl = document.getElementById('grid');
const topEl = document.getElementById('top');
const belowEl = document.getElementById('below');
const legendEl = document.getElementById('legend');
const summaryEl = document.getElementById('summary');
const tabMine = document.getElementById('tab-mine');
const tabGroup = document.getElementById('tab-group');

let cfg = defaultConfig();
let cfgDoc = null;
let docs = [];
let mode = write ? 'mine' : 'group';
let mine = {};
let dirty = false;
let paint = null;
let picked = null;
const hidden = new Set();

function pad(n) {
  return String(n).padStart(2, '0');
}

function defaultConfig() {
  const d = new Date();
  return { start: `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`, days: 5, from: 9, to: 17, weekdays: true };
}

function clamp(n, lo, hi, dflt) {
  n = Number(n);
  return Number.isFinite(n) ? Math.min(hi, Math.max(lo, Math.round(n))) : dflt;
}

function normalise(c) {
  const d = defaultConfig();
  const start = /^\d{4}-\d{2}-\d{2}$/.test(String(c.start)) ? c.start : d.start;
  const from = clamp(c.from, 0, 23, 9);
  return { start, days: clamp(c.days, 1, 14, 5), from, to: Math.max(from + 1, clamp(c.to, 1, 24, 17)), weekdays: c.weekdays !== false };
}

function dayList() {
  const [y, m, d] = cfg.start.split('-').map(Number);
  const out = [];
  for (let i = 0; out.length < cfg.days && i < 400; i++) {
    const dt = new Date(Date.UTC(y, m - 1, d + i));
    const wd = dt.getUTCDay();
    if (cfg.weekdays && (wd === 0 || wd === 6)) continue;
    out.push({ key: dt.toISOString().slice(0, 10), date: dt });
  }
  return out;
}

function fmtDay(date, long) {
  const wd = date.toLocaleDateString('en', { weekday: 'short', timeZone: 'UTC' });
  const dm = date.toLocaleDateString('en', long ? { day: 'numeric', month: 'short', timeZone: 'UTC' } : { day: 'numeric', timeZone: 'UTC' });
  return `${wd} ${dm}`;
}

function slotLabel(day, hr, days) {
  const spanWeek = days.length > 7 || (days.length > 1 && (days[days.length - 1].date - days[0].date) / 864e5 >= 7);
  const name = spanWeek ? fmtDay(day.date, true) : day.date.toLocaleDateString('en', { weekday: 'short', timeZone: 'UTC' });
  return `${name} ${pad(hr)}:00`;
}

function myId() {
  if (me.authenticated && me.id) return 'a-' + String(me.id).replace(/[^a-zA-Z0-9_-]/g, '').slice(0, 60);
  let k = null;
  try { k = localStorage.getItem('avail-id'); } catch (_) {}
  if (!k) {
    k = 'a-anon' + Math.random().toString(36).slice(2, 12);
    try { localStorage.setItem('avail-id', k); } catch (_) {}
  }
  return k;
}

function ownDoc() {
  return docs.find((d) => d.id === myId());
}

async function load() {
  try {
    cfgDoc = await window.artefactDB.get('config', 'grid');
    if (cfgDoc && cfgDoc.data) cfg = normalise(cfgDoc.data);
  } catch (_) {}
  try {
    const res = await window.artefactDB.query('availability', { limit: 200 });
    docs = (res.items || []).filter((d) => d.data && d.data.cells);
  } catch (_) {
    docs = [];
  }
  const own = ownDoc();
  if (!paint && !dirty) mine = own ? { ...own.data.cells } : {};
  render();
}

function includedDocs() {
  return docs.filter((d) => !hidden.has(d.id));
}

function scores() {
  const out = {};
  includedDocs().forEach((doc) => {
    Object.keys(doc.data.cells).forEach((k) => {
      const v = doc.data.cells[k];
      if (v !== 1 && v !== 2) return;
      const e = out[k] || (out[k] = { yes: [], maybe: [] });
      (v === 1 ? e.yes : e.maybe).push(String(doc.data.name || 'Anonymous'));
    });
  });
  return out;
}

async function saveMine() {
  const own = ownDoc();
  let name = me.display_name || 'Anonymous';
  try { name = (window.__artefact.presence.self() || {}).name || name; } catch (_) {}
  const r = await act(() => window.artefactDB.put('availability', myId(), { name, cells: mine }, own ? own.version : undefined), { success: 'Availability saved', onConflict: load });
  if (!r.ok) return;
  dirty = false;
  await load();
}

async function clearMine() {
  const ok = await confirm({ title: 'Clear your availability?', message: 'All the slots you marked will be removed for everyone.', confirmLabel: 'Clear', danger: true });
  if (!ok) return;
  if (ownDoc()) {
    const r = await act(() => window.artefactDB.delete('availability', myId()), { success: 'Availability cleared', onConflict: load });
    if (!r.ok) return;
  }
  mine = {};
  dirty = false;
  await load();
}

function cellValue(key) {
  return mine[key] || 0;
}

function setCell(key, value) {
  dirty = true;
  if (value === 0) delete mine[key]; else mine[key] = value;
}

function paintCell(el) {
  const v = cellValue(el.dataset.key);
  el.classList.toggle('y', v === 1);
  el.classList.toggle('m', v === 2);
  el.textContent = v === 1 ? 'Yes' : v === 2 ? 'Maybe' : '';
  el.setAttribute('aria-label', `${el.dataset.label}: ${v === 1 ? 'available' : v === 2 ? 'if need be' : 'not set'}`);
  const save = document.getElementById('save');
  if (save) save.disabled = !dirty;
  const status = document.getElementById('dirty');
  if (status) status.textContent = dirty ? 'Unsaved changes' : '';
}

function cellAt(e) {
  const el = document.elementFromPoint(e.clientX, e.clientY);
  return el && el.closest ? el.closest('.cell[data-key]') : null;
}

function wirePainting() {
  gridEl.addEventListener('pointerdown', (e) => {
    const cell = e.target.closest && e.target.closest('.cell[data-key]');
    if (!cell || mode !== 'mine' || !write || (e.pointerType === 'mouse' && e.button !== 0)) return;
    e.preventDefault();
    try { cell.releasePointerCapture(e.pointerId); } catch (_) {}
    const next = (cellValue(cell.dataset.key) + 1) % 3;
    paint = { value: next, id: e.pointerId };
    setCell(cell.dataset.key, next);
    paintCell(cell);
  });
  gridEl.addEventListener('pointermove', (e) => {
    if (!paint || paint.id !== e.pointerId) return;
    const cell = cellAt(e);
    if (cell && cellValue(cell.dataset.key) !== paint.value) {
      setCell(cell.dataset.key, paint.value);
      paintCell(cell);
    }
  });
  const stop = (e) => { if (paint && paint.id === e.pointerId) paint = null; };
  document.addEventListener('pointerup', stop);
  document.addEventListener('pointercancel', stop);
  gridEl.addEventListener('click', (e) => {
    const cell = e.target.closest && e.target.closest('.cell[data-key]');
    if (!cell) return;
    if (mode === 'mine') {
      if (e.detail === 0 && write) {
        setCell(cell.dataset.key, (cellValue(cell.dataset.key) + 1) % 3);
        paintCell(cell);
      }
    } else {
      picked = picked === cell.dataset.key ? null : cell.dataset.key;
      render();
    }
  });
}

function bestSlots(sc, days) {
  const ranked = [];
  days.forEach((day) => {
    for (let hr = cfg.from; hr < cfg.to; hr++) {
      const e = sc[`${day.key}-${hr}`];
      if (e && e.yes.length) ranked.push({ key: `${day.key}-${hr}`, label: slotLabel(day, hr, days), yes: e.yes.length, maybe: e.maybe.length });
    }
  });
  ranked.sort((a, b) => b.yes - a.yes || b.maybe - a.maybe);
  return ranked;
}

function render() {
  const days = dayList();
  const inc = includedDocs();
  const total = inc.length;
  tabMine.setAttribute('aria-selected', String(mode === 'mine'));
  tabGroup.setAttribute('aria-selected', String(mode === 'group'));
  summaryEl.textContent = docs.length
    ? `${plural(docs.length, 'person', 'people')} answered · ${days.length ? fmtDay(days[0].date, true) : ''}${days.length > 1 ? ' to ' + fmtDay(days[days.length - 1].date, true) : ''}`
    : write ? 'Mark the times you can attend, then save.' : 'Nobody has shared their availability yet.';

  const sc = mode === 'group' ? scores() : {};
  const ranked = mode === 'group' ? bestSlots(sc, days) : [];
  const top = ranked[0];
  gridEl.classList.toggle('paintable', mode === 'mine' && write);
  gridEl.parentElement.classList.toggle('mine', mode === 'mine');
  gridEl.style.gridTemplateColumns = `48px repeat(${days.length}, minmax(46px, 1fr))`;

  const cells = [h('div', { role: 'presentation' })];
  days.forEach((d) => cells.push(h('div', { class: 'hd', role: 'columnheader' }, fmtDay(d.date))));
  for (let hr = cfg.from; hr < cfg.to; hr++) {
    cells.push(h('div', { class: 'tm', role: 'rowheader' }, `${pad(hr)}:00`));
    days.forEach((d) => {
      const key = `${d.key}-${hr}`;
      const label = slotLabel(d, hr, days);
      const cell = h('button', { type: 'button', class: 'cell', role: 'gridcell', 'data-key': key, 'data-label': label });
      if (mode === 'mine') {
        paintCell(cell);
        if (!write) cell.disabled = true;
      } else {
        const e = sc[key];
        const yes = e ? e.yes.length : 0;
        const maybe = e ? e.maybe.length : 0;
        if (yes + maybe > 0) {
          cell.classList.add('heat');
          cell.style.setProperty('--heat', `${Math.round(12 + 48 * (yes / Math.max(1, total)))}%`);
          cell.textContent = String(yes) + (maybe ? `+${maybe}` : '');
        }
        if (top && yes === top.yes && maybe === top.maybe) cell.classList.add('best');
        if (picked === key) cell.classList.add('picked');
        cell.setAttribute('aria-label', `${label}: ${yes} of ${total} available${maybe ? `, ${maybe} if need be` : ''}`);
      }
      cells.push(cell);
    });
  }
  gridEl.replaceChildren(...cells);

  renderLegend(total);
  renderTop(top, ranked, total);
  renderBelow(sc, ranked, days);
}

function renderLegend(total) {
  if (mode === 'mine') {
    legendEl.replaceChildren(
      h('span', { class: 'key' }, h('i', { class: 'sw' }), 'Not set'),
      h('span', { class: 'key' }, h('i', { class: 'sw y' }), 'Yes'),
      h('span', { class: 'key' }, h('i', { class: 'sw m' }), 'Maybe (if need be)'),
      write ? h('span', { class: 'oa-xs' }, 'Tap or drag to paint. Each tap cycles the value.') : null,
      write ? h('span', { class: 'actions' },
        h('span', { id: 'dirty', class: 'oa-small' }, dirty ? 'Unsaved changes' : ''),
        h('button', { type: 'button', class: 'oa-btn--danger', onclick: clearMine }, 'Clear mine'),
        h('button', { id: 'save', type: 'button', class: 'oa-btn--primary', disabled: !dirty, onclick: saveMine }, 'Save my availability')) : null,
    );
  } else {
    legendEl.replaceChildren(
      h('span', { class: 'key' }, h('i', { class: 'sw scale' }), `Few to all of ${plural(total, 'person', 'people')} available`),
      h('span', { class: 'oa-xs' }, 'Cells show yes + maybe. The outlined cell is the best slot.'),
    );
  }
}

function renderTop(top, ranked, total) {
  if (mode !== 'group') { topEl.replaceChildren(); return; }
  if (!docs.length) {
    topEl.replaceChildren(h('div', { class: 'oa-empty' },
      h('h3', {}, 'No availability yet'),
      h('p', {}, write ? 'Mark the times you can attend and everyone will see the best slot here.' : 'The best slot will appear as soon as people reply.'),
      write ? h('button', { type: 'button', class: 'oa-btn--primary', onclick: () => { mode = 'mine'; render(); } }, 'Add my availability') : null));
    return;
  }
  const people = h('div', { class: 'people' }, docs.map((d) => h('label', { class: 'oa-check' },
    h('input', { type: 'checkbox', checked: !hidden.has(d.id), onchange: (e) => { if (e.target.checked) hidden.delete(d.id); else hidden.add(d.id); render(); } }),
    String(d.data.name || 'Anonymous'))));
  const best = top
    ? h('div', { class: 'oa-callout oa-callout--ok best-callout', role: 'status' },
      h('strong', {}, `Best: ${top.label} · ${top.yes} of ${total} people`),
      top.maybe ? h('span', { class: 'oa-small' }, `${plural(top.maybe, 'more person', 'more people')} if need be`) : null,
      ranked.length > 1 ? h('span', { class: 'oa-small' }, 'Next: ' + ranked.slice(1, 4).map((r) => `${r.label} (${r.yes})`).join(', ')) : null)
    : h('div', { class: 'oa-callout' }, 'No slot works for anyone yet among the selected people.');
  topEl.replaceChildren(best, h('div', {}, h('div', { class: 'oa-eyebrow' }, 'People shown'), people));
}

function renderBelow(sc, ranked, days) {
  if (mode !== 'group' || !picked) { belowEl.replaceChildren(); return; }
  const e = sc[picked] || { yes: [], maybe: [] };
  const names = includedDocs().map((d) => String(d.data.name || 'Anonymous'));
  const away = names.filter((n) => !e.yes.includes(n) && !e.maybe.includes(n));
  const [dkey, hr] = [picked.slice(0, 10), Number(picked.slice(11))];
  const day = days.find((d) => d.key === dkey);
  belowEl.replaceChildren(h('div', { class: 'oa-card oa-card--tight oa-card--sunken oa-stack oa-stack--sm' },
    h('strong', {}, day ? slotLabel(day, hr, days) : picked),
    h('span', { class: 'oa-small' }, `Available: ${e.yes.join(', ') || 'nobody'}`),
    e.maybe.length ? h('span', { class: 'oa-small' }, `If need be: ${e.maybe.join(', ')}`) : null,
    away.length ? h('span', { class: 'oa-small oa-muted' }, `Not available: ${away.join(', ')}`) : null));
}

function openSettings() {
  const f = (id, label, attrs) => h('div', { class: 'oa-field' }, h('label', { for: id }, label), h('input', { id, ...attrs }));
  const start = f('s-start', 'First day', { type: 'date', value: cfg.start });
  const nDays = f('s-days', 'Number of days (1 to 14)', { type: 'number', min: '1', max: '14', value: String(cfg.days) });
  const from = f('s-from', 'From hour', { type: 'number', min: '0', max: '23', value: String(cfg.from) });
  const to = f('s-to', 'Until hour', { type: 'number', min: '1', max: '24', value: String(cfg.to) });
  const wk = h('input', { id: 's-wk', type: 'checkbox', checked: cfg.weekdays });
  const dlg = h('dialog', { class: 'oa-dialog dlg', 'aria-label': 'Settings' });
  const form = h('form', { novalidate: true, onsubmit: async (e) => {
    e.preventDefault();
    const next = normalise({
      start: start.querySelector('input').value,
      days: nDays.querySelector('input').value,
      from: from.querySelector('input').value,
      to: to.querySelector('input').value,
      weekdays: wk.checked,
    });
    const r = await act(() => window.artefactDB.put('config', 'grid', next, cfgDoc ? cfgDoc.version : undefined), { success: 'Settings saved', onConflict: load });
    if (r.ok) { dlg.close(); await load(); }
  } },
  h('h2', {}, 'Settings'),
  start, nDays,
  h('div', { class: 'two' }, from, to),
  h('label', { class: 'oa-check' }, wk, 'Skip weekends'),
  h('div', { class: 'oa-row oa-row--end' },
    h('button', { type: 'button', onclick: () => dlg.close() }, 'Cancel'),
    h('button', { type: 'submit', class: 'oa-btn--primary' }, 'Save settings')));
  dlg.append(form);
  dlg.addEventListener('close', () => dlg.remove());
  dlg.addEventListener('click', (e) => { if (e.target === dlg) dlg.close(); });
  document.body.append(dlg);
  dlg.showModal();
}

tabMine.addEventListener('click', () => { mode = 'mine'; render(); });
tabGroup.addEventListener('click', () => { mode = 'group'; render(); });
document.getElementById('settings').addEventListener('click', () => { if (edit) openSettings(); });

wirePainting();
const refresh = debounce(load, 250);
window.artefactDB.subscribe('availability', refresh);
window.artefactDB.subscribe('config', refresh);
await load();
