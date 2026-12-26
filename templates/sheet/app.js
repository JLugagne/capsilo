import { h, act, user, canWrite, plural } from 'oa-ui';

const COLS = 20;
const ROWS = 40;
const $ = (id) => document.getElementById(id);
const raw = new Map();
const docs = new Map();
const tds = new Map();
const colHeads = [];
const rowHeads = [];
let sel = 'A1';
let editing = null;

const me = await user();
const write = canWrite(me);

function colName(i) { return String.fromCharCode(65 + i); }
function parseRef(r) {
  const m = /^([A-Z])([0-9]{1,3})$/.exec(r);
  if (!m) return null;
  const c = m[1].charCodeAt(0) - 65;
  const n = Number(m[2]);
  return c < COLS && n >= 1 && n <= ROWS ? { c, r: n } : null;
}

function tokenize(src) {
  const out = [];
  const re = /\s*(?:(\d+\.?\d*|\.\d+)|("(?:[^"]|"")*")|([A-Za-z_][A-Za-z0-9_.]*)|(<=|>=|<>|[-+*\/^&=<>(),:%]))/y;
  let pos = 0;
  while (pos < src.length) {
    re.lastIndex = pos;
    const m = re.exec(src);
    if (!m) {
      if (/^\s*$/.test(src.slice(pos))) break;
      throw new Error('#SYNTAX!');
    }
    pos = re.lastIndex;
    if (m[1] != null) out.push({ t: 'num', v: Number(m[1]) });
    else if (m[2] != null) out.push({ t: 'str', v: m[2].slice(1, -1).replace(/""/g, '"') });
    else if (m[3] != null) out.push({ t: 'id', v: m[3].toUpperCase() });
    else out.push({ t: 'op', v: m[4] });
  }
  return out;
}

function parse(src) {
  const tk = tokenize(src);
  let i = 0;
  const peek = () => tk[i];
  const isOp = (v) => tk[i] && tk[i].t === 'op' && tk[i].v === v;
  function expect(v) { if (!isOp(v)) throw new Error('#SYNTAX!'); i++; }
  function cmp() {
    let l = cat();
    while (tk[i] && tk[i].t === 'op' && ['=', '<>', '<', '>', '<=', '>='].includes(tk[i].v)) {
      const op = tk[i++].v;
      l = { k: 'bin', op, l, r: cat() };
    }
    return l;
  }
  function cat() {
    let l = add();
    while (isOp('&')) { i++; l = { k: 'bin', op: '&', l, r: add() }; }
    return l;
  }
  function add() {
    let l = mul();
    while (isOp('+') || isOp('-')) { const op = tk[i++].v; l = { k: 'bin', op, l, r: mul() }; }
    return l;
  }
  function mul() {
    let l = pow();
    while (isOp('*') || isOp('/')) { const op = tk[i++].v; l = { k: 'bin', op, l, r: pow() }; }
    return l;
  }
  function pow() {
    const l = unary();
    if (isOp('^')) { i++; return { k: 'bin', op: '^', l, r: pow() }; }
    return l;
  }
  function unary() {
    if (isOp('-')) { i++; return { k: 'neg', e: unary() }; }
    if (isOp('+')) { i++; return unary(); }
    let e = primary();
    while (isOp('%')) { i++; e = { k: 'bin', op: '/', l: e, r: { k: 'lit', v: 100 } }; }
    return e;
  }
  function primary() {
    const t = peek();
    if (!t) throw new Error('#SYNTAX!');
    i++;
    if (t.t === 'num' || t.t === 'str') return { k: 'lit', v: t.v };
    if (t.t === 'op' && t.v === '(') { const e = cmp(); expect(')'); return e; }
    if (t.t === 'id') {
      if (isOp('(')) {
        i++;
        const args = [];
        if (!isOp(')')) {
          args.push(cmp());
          while (isOp(',')) { i++; args.push(cmp()); }
        }
        expect(')');
        return { k: 'call', name: t.v, args };
      }
      if (t.v === 'TRUE' || t.v === 'FALSE') return { k: 'lit', v: t.v === 'TRUE' };
      if (!parseRef(t.v)) throw new Error('#NAME?');
      if (isOp(':')) {
        i++;
        const e = peek();
        if (!e || e.t !== 'id' || !parseRef(e.v)) throw new Error('#SYNTAX!');
        i++;
        return { k: 'range', a: t.v, b: e.v };
      }
      return { k: 'ref', r: t.v };
    }
    throw new Error('#SYNTAX!');
  }
  const ast = cmp();
  if (i < tk.length) throw new Error('#SYNTAX!');
  return ast;
}

const cache = new Map();
const visiting = new Set();

function cellValue(ref) {
  if (cache.has(ref)) return cache.get(ref);
  if (visiting.has(ref)) throw new Error('#CYCLE!');
  visiting.add(ref);
  let v;
  try {
    const text = raw.has(ref) ? raw.get(ref) : '';
    if (text.startsWith('=')) v = evalNode(parse(text.slice(1)));
    else if (text.trim() !== '' && !Number.isNaN(Number(text))) v = Number(text);
    else v = text;
  } catch (err) {
    v = new Error(err && err.message && err.message[0] === '#' ? err.message : '#ERROR!');
  } finally {
    visiting.delete(ref);
  }
  cache.set(ref, v);
  return v;
}

function rangeRefs(a, b) {
  const x = parseRef(a);
  const y = parseRef(b);
  const out = [];
  for (let r = Math.min(x.r, y.r); r <= Math.max(x.r, y.r); r++) {
    for (let c = Math.min(x.c, y.c); c <= Math.max(x.c, y.c); c++) out.push(colName(c) + r);
  }
  return out;
}

const toNum = (v) => {
  if (v instanceof Error) throw v;
  if (typeof v === 'boolean') return v ? 1 : 0;
  if (v === '' || v == null) return 0;
  const n = Number(v);
  if (Number.isNaN(n)) throw new Error('#VALUE!');
  return n;
};
const toStr = (v) => {
  if (v instanceof Error) throw v;
  return v == null ? '' : String(v);
};

function flat(args) {
  const out = [];
  for (const a of args) {
    if (Array.isArray(a)) for (const v of a) { if (v instanceof Error) throw v; if (typeof v === 'number') out.push(v); } else out.push(toNum(a));
  }
  return out;
}

const FN = {
  SUM: (a) => flat(a).reduce((x, y) => x + y, 0),
  PRODUCT: (a) => flat(a).reduce((x, y) => x * y, 1),
  AVERAGE: (a) => { const v = flat(a); if (!v.length) throw new Error('#DIV/0!'); return v.reduce((x, y) => x + y, 0) / v.length; },
  MIN: (a) => Math.min(...flat(a)),
  MAX: (a) => Math.max(...flat(a)),
  COUNT: (a) => flat(a).length,
  MEDIAN: (a) => { const v = flat(a).sort((x, y) => x - y); if (!v.length) throw new Error('#NUM!'); const m = v.length >> 1; return v.length % 2 ? v[m] : (v[m - 1] + v[m]) / 2; },
  ROUND: (a) => { const f = 10 ** (a[1] == null ? 0 : toNum(a[1])); return Math.round(toNum(a[0]) * f) / f; },
  ABS: (a) => Math.abs(toNum(a[0])),
  SQRT: (a) => { const n = toNum(a[0]); if (n < 0) throw new Error('#NUM!'); return Math.sqrt(n); },
  POWER: (a) => toNum(a[0]) ** toNum(a[1]),
  MOD: (a) => { const d = toNum(a[1]); if (d === 0) throw new Error('#DIV/0!'); return toNum(a[0]) % d; },
  AND: (a) => a.every((v) => toNum(v) !== 0),
  OR: (a) => a.some((v) => toNum(v) !== 0),
  NOT: (a) => toNum(a[0]) === 0,
  CONCAT: (a) => a.map((v) => (Array.isArray(v) ? v.map(toStr).join('') : toStr(v))).join(''),
  LEN: (a) => toStr(a[0]).length,
  UPPER: (a) => toStr(a[0]).toUpperCase(),
  LOWER: (a) => toStr(a[0]).toLowerCase(),
};

function evalNode(n) {
  switch (n.k) {
    case 'lit': return n.v;
    case 'ref': { const v = cellValue(n.r); if (v instanceof Error) throw v; return v; }
    case 'range': return rangeRefs(n.a, n.b).map(cellValue);
    case 'neg': return -toNum(evalNode(n.e));
    case 'call': {
      if (n.name === 'IF') {
        if (n.args.length < 2) throw new Error('#ARGS!');
        const c = evalNode(n.args[0]);
        const truthy = typeof c === 'string' ? c !== '' : toNum(c) !== 0;
        return truthy ? evalNode(n.args[1]) : n.args[2] ? evalNode(n.args[2]) : false;
      }
      const f = Object.prototype.hasOwnProperty.call(FN, n.name) ? FN[n.name] : null;
      if (!f) throw new Error('#NAME?');
      return f(n.args.map(evalNode));
    }
    case 'bin': {
      const l = evalNode(n.l);
      const r = evalNode(n.r);
      switch (n.op) {
        case '+': return toNum(l) + toNum(r);
        case '-': return toNum(l) - toNum(r);
        case '*': return toNum(l) * toNum(r);
        case '/': { const d = toNum(r); if (d === 0) throw new Error('#DIV/0!'); return toNum(l) / d; }
        case '^': return toNum(l) ** toNum(r);
        case '&': return toStr(l) + toStr(r);
        default: {
          const bothNum = typeof l === 'number' && typeof r === 'number';
          const a = bothNum ? l : toStr(l);
          const b = bothNum ? r : toStr(r);
          return { '=': a === b, '<>': a !== b, '<': a < b, '>': a > b, '<=': a <= b, '>=': a >= b }[n.op];
        }
      }
    }
    default: throw new Error('#SYNTAX!');
  }
}

const ERROR_HELP = {
  '#CYCLE!': 'Circular reference: this formula depends on its own result.',
  '#DIV/0!': 'Division by zero.',
  '#NAME?': 'Unknown function or cell name.',
  '#SYNTAX!': 'This formula could not be read.',
  '#VALUE!': 'A value has the wrong type for this operation.',
  '#NUM!': 'The result is not a valid number.',
  '#ARGS!': 'Wrong number of arguments.',
  '#ERROR!': 'This formula could not be evaluated.',
};

function show(ref) {
  const td = tds.get(ref);
  if (!td) return;
  const v = cellValue(ref);
  const isSel = ref === sel;
  td.className = isSel ? 'sel' : '';
  td.setAttribute('aria-selected', isSel ? 'true' : 'false');
  td.removeAttribute('title');
  td.removeAttribute('aria-invalid');
  if (editing && editing.ref === ref) {
    td.classList.add('editing');
    return;
  }
  if (v instanceof Error) {
    td.textContent = v.message;
    td.classList.add('err');
    td.setAttribute('aria-invalid', 'true');
    td.title = v.message + ' ' + (ERROR_HELP[v.message] || '');
  } else if (typeof v === 'number') {
    td.textContent = String(Math.round(v * 1e9) / 1e9);
    td.classList.add('num');
  } else {
    td.textContent = typeof v === 'boolean' ? String(v).toUpperCase() : String(v);
    if (td.textContent.length > 18) td.title = td.textContent;
  }
}

function updateSummary() {
  $('empty').hidden = raw.size > 0;
  $('who').textContent = (write ? 'Everyone with access edits this sheet live.' : 'Live view of this sheet.') + ' ' + (raw.size ? plural(raw.size, 'filled cell') + '.' : '');
}

function refreshAll() {
  cache.clear();
  for (const ref of tds.keys()) show(ref);
  updateSummary();
}

function select(ref, { focus = false } = {}) {
  const prev = sel;
  sel = ref;
  const p = parseRef(ref);
  const q = parseRef(prev);
  tds.get(prev).tabIndex = -1;
  tds.get(ref).tabIndex = 0;
  colHeads[q.c].classList.remove('active');
  rowHeads[q.r - 1].classList.remove('active');
  colHeads[p.c].classList.add('active');
  rowHeads[p.r - 1].classList.add('active');
  show(prev);
  show(ref);
  $('addr').textContent = ref;
  $('bar').value = raw.get(ref) || '';
  if (focus) tds.get(ref).focus();
}

const pending = new Map();
let writeGen = 0;
let reloadTimer = null;
const scheduleLoad = () => { clearTimeout(reloadTimer); reloadTimer = setTimeout(load, 150); };

async function commit(ref, text) {
  const id = ref;
  if ((raw.get(ref) || '') === text) return;
  if (text === '') raw.delete(ref); else raw.set(ref, text);
  refreshAll();
  pending.set(ref, text);
  let ok = true;
  try {
    if (text === '') {
      if (docs.has(id)) {
        const r = await act(() => window.artefactDB.delete('cells', id), { onConflict: scheduleLoad });
        ok = r.ok;
        if (ok) docs.delete(id);
      }
    } else {
      const r = await act(() => window.artefactDB.put('cells', id, { v: text }), { onConflict: scheduleLoad });
      ok = r.ok;
      if (ok) docs.set(id, r.value);
    }
  } finally {
    if (pending.get(ref) === text) pending.delete(ref);
    writeGen++;
  }
  if (!ok) scheduleLoad();
}

async function load() {
  const startGen = writeGen;
  const next = new Map();
  for (let offset = 0; offset < COLS * ROWS; offset += 200) {
    let res;
    try { res = await window.artefactDB.query('cells', { limit: 200, offset }); } catch (_) { break; }
    const items = res.items || [];
    for (const d of items) {
      if (parseRef(d.id) && d.data && typeof d.data.v === 'string') {
        next.set(d.id, d.data.v);
        docs.set(d.id, d);
      }
    }
    if (items.length < 200) break;
  }
  if (writeGen !== startGen) { scheduleLoad(); return; }
  for (const [k, v] of pending) { if (v === '') next.delete(k); else next.set(k, v); }
  raw.clear();
  for (const [k, v] of next) raw.set(k, v);
  for (const k of docs.keys()) if (!next.has(k)) docs.delete(k);
  refreshAll();
  const a = document.activeElement;
  if (a !== $('bar') && !(editing && a === editing.input)) $('bar').value = raw.get(sel) || '';
}

function startEdit(ref, initial) {
  if (!write) return;
  if (editing) stopEdit(true);
  select(ref);
  const td = tds.get(ref);
  const input = h('input', {
    class: 'cell-editor',
    value: initial == null ? raw.get(ref) || '' : initial,
    'aria-label': 'Edit cell ' + ref,
    autocomplete: 'off',
    spellcheck: 'false',
    maxlength: '1000',
  });
  editing = { ref, input };
  td.classList.add('editing');
  td.replaceChildren(input);
  $('bar').value = input.value;
  input.addEventListener('input', () => { $('bar').value = input.value; });
  input.addEventListener('blur', () => { if (editing && editing.input === input) stopEdit(true); });
  input.focus();
  input.setSelectionRange(input.value.length, input.value.length);
}

function stopEdit(save, { refocus = false } = {}) {
  if (!editing) return;
  const { ref, input } = editing;
  const value = input.value;
  editing = null;
  if (save) commit(ref, value);
  show(ref);
  $('bar').value = raw.get(sel) || '';
  if (refocus) tds.get(ref).focus();
}

function move(dc, dr) {
  const p = parseRef(sel);
  const c = Math.max(0, Math.min(COLS - 1, p.c + dc));
  const r = Math.max(1, Math.min(ROWS, p.r + dr));
  select(colName(c) + r, { focus: true });
}

function editorKey(e) {
  const keys = { Enter: [0, 1], ArrowDown: [0, 1], ArrowUp: [0, -1], Tab: [1, 0] };
  if (e.key === 'Escape') {
    e.preventDefault();
    stopEdit(false, { refocus: true });
  } else if (keys[e.key]) {
    e.preventDefault();
    let [dc, dr] = keys[e.key];
    if (e.shiftKey) { dc = -dc; dr = -dr; }
    stopEdit(true);
    move(dc, dr);
  }
}

function cellKey(e) {
  if (e.ctrlKey || e.metaKey || e.altKey) return;
  const moves = { ArrowUp: [0, -1], ArrowDown: [0, 1], ArrowLeft: [-1, 0], ArrowRight: [1, 0] };
  const p = parseRef(sel);
  if (moves[e.key]) {
    e.preventDefault();
    move(moves[e.key][0], moves[e.key][1]);
  } else if (e.key === 'Home') {
    e.preventDefault();
    select('A' + p.r, { focus: true });
  } else if (e.key === 'End') {
    e.preventDefault();
    select(colName(COLS - 1) + p.r, { focus: true });
  } else if (write && (e.key === 'Delete' || e.key === 'Backspace')) {
    e.preventDefault();
    commit(sel, '');
    $('bar').value = '';
  } else if (write && (e.key === 'Enter' || e.key === 'F2')) {
    e.preventDefault();
    startEdit(sel);
  } else if (write && e.key.length === 1) {
    e.preventDefault();
    startEdit(sel, e.key);
  }
}

$('bar').readOnly = !write;
$('bar').placeholder = write ? 'Value or =formula' : '';

const grid = $('grid');
const headRow = h('tr', {}, h('th', { class: 'rh corner', scope: 'col' }));
for (let c = 0; c < COLS; c++) {
  const th = h('th', { scope: 'col' }, colName(c));
  colHeads.push(th);
  headRow.append(th);
}
const tbody = h('tbody');
for (let r = 1; r <= ROWS; r++) {
  const rh = h('th', { class: 'rh', scope: 'row' }, String(r));
  rowHeads.push(rh);
  const tr = h('tr', {}, rh);
  for (let c = 0; c < COLS; c++) {
    const ref = colName(c) + r;
    const td = h('td', { role: 'gridcell', tabindex: '-1', 'data-ref': ref, 'aria-selected': 'false' });
    td.addEventListener('mousedown', (e) => {
      if (e.target !== td) return;
      if (editing) stopEdit(true);
      else if (write) commit(sel, $('bar').value);
      select(ref);
    });
    td.addEventListener('dblclick', () => startEdit(ref));
    tds.set(ref, td);
    tr.append(td);
  }
  tbody.append(tr);
}
grid.append(h('thead', {}, headRow), tbody);
grid.setAttribute('aria-readonly', String(!write));
grid.addEventListener('keydown', (e) => {
  if (e.target.classList && e.target.classList.contains('cell-editor')) editorKey(e);
  else if (e.target.matches && e.target.matches('td[data-ref]')) cellKey(e);
});

$('bar').addEventListener('keydown', (e) => {
  if (!write) return;
  if (e.key === 'Enter' || e.key === 'Tab') {
    e.preventDefault();
    commit(sel, $('bar').value);
    const p = parseRef(sel);
    const next = e.key === 'Enter' ? colName(p.c) + Math.min(ROWS, p.r + 1) : colName(Math.min(COLS - 1, p.c + 1)) + p.r;
    select(next);
    $('bar').focus();
  } else if (e.key === 'Escape') {
    $('bar').value = raw.get(sel) || '';
  }
});
$('bar').addEventListener('blur', () => { if (write) commit(sel, $('bar').value); });
$('start').addEventListener('click', () => { select('A1', { focus: true }); startEdit('A1'); });

select('A1');
await load();
window.artefactDB.subscribe('cells', scheduleLoad);
