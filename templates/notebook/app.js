import { h, svg, user, canEdit, act, confirm, toast, plural, deferWhileEditing, debounce, onTheme, token, palette } from 'oa-ui';

const MAX_STEPS = 400000;
const MAX_LEN = 100000;
const SAMPLE = [
  { kind: 'md', text: '# Compound growth\nChange the **rate** below and every cell updates. Cells only share variables defined above them.' },
  { kind: 'calc', text: 'rate = 0.07\nyears = range(0, 31)\nbalance = map(years, y => 1000 * pow(1 + rate, y))\nround(balance[30], 2)' },
  { kind: 'chart', text: 'line map(years, y => [y, balance[y]])' },
  { kind: 'calc', text: 'mean(map(range(1, 11), x => x * x))' },
];
const KIND_LABEL = { md: 'Markdown', calc: 'Calculation', chart: 'Chart' };
const NEW_CELL = {
  md: 'Write some **markdown**',
  calc: 'x = 1 + 1',
  chart: 'line map(range(0, 20), x => [x, x * x])',
};

let Plot = null;
try {
  Plot = await import(window.__artefact.lib('plot@0.6.19/plot.mjs'));
} catch (_) {
  Plot = null;
}

function tokenize(src) {
  const out = [];
  const re = /\s*(?:(\d+\.?\d*(?:[eE][-+]?\d+)?|\.\d+)|("(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')|([A-Za-z_$][A-Za-z0-9_$]*)|(=>|\*\*|<=|>=|===|!==|==|!=|&&|\|\||[-+*\/%<>=!?:,;.()\[\]{}]))/y;
  let pos = 0;
  while (pos < src.length) {
    re.lastIndex = pos;
    const m = re.exec(src);
    if (!m) {
      if (/^\s*$/.test(src.slice(pos))) break;
      throw new Error('Unexpected character near "' + src.slice(pos, pos + 8).trim() + '"');
    }
    pos = re.lastIndex;
    if (m[1] != null) out.push({ t: 'num', v: Number(m[1]) });
    else if (m[2] != null) out.push({ t: 'str', v: m[2].slice(1, -1).replace(/\\(.)/g, (_, c) => ({ n: '\n', t: '\t' }[c] || c)) });
    else if (m[3] != null) out.push({ t: 'id', v: m[3] });
    else out.push({ t: 'op', v: m[4] });
  }
  return out;
}

function parseExpr(tk, start) {
  let i = start;
  const isOp = (v) => tk[i] && tk[i].t === 'op' && tk[i].v === v;
  const eat = (v) => { if (!isOp(v)) throw new Error('Expected "' + v + '"'); i++; };
  function expr() { return ternary(); }
  function ternary() {
    const c = binary(0);
    if (isOp('?')) {
      i++;
      const a = expr();
      eat(':');
      return { k: 'cond', c, a, b: expr() };
    }
    return c;
  }
  const LEVELS = [['||'], ['&&'], ['==', '!=', '===', '!=='], ['<', '>', '<=', '>='], ['+', '-'], ['*', '/', '%']];
  function binary(level) {
    if (level === LEVELS.length) return power();
    let l = binary(level + 1);
    while (tk[i] && tk[i].t === 'op' && LEVELS[level].includes(tk[i].v)) {
      const op = tk[i++].v;
      l = { k: 'bin', op, l, r: binary(level + 1) };
    }
    return l;
  }
  function power() {
    const l = unary();
    if (isOp('**')) { i++; return { k: 'bin', op: '**', l, r: power() }; }
    return l;
  }
  function unary() {
    if (isOp('-')) { i++; return { k: 'neg', e: unary() }; }
    if (isOp('!')) { i++; return { k: 'not', e: unary() }; }
    return postfix();
  }
  function postfix() {
    let e = primary();
    for (;;) {
      if (isOp('(')) {
        i++;
        const args = [];
        if (!isOp(')')) { args.push(expr()); while (isOp(',')) { i++; args.push(expr()); } }
        eat(')');
        e = { k: 'call', f: e, args };
      } else if (isOp('[')) { i++; const ix = expr(); eat(']'); e = { k: 'idx', o: e, i: ix }; }
      else if (isOp('.')) {
        i++;
        if (!tk[i] || tk[i].t !== 'id') throw new Error('Expected a property name');
        e = { k: 'idx', o: e, i: { k: 'lit', v: tk[i++].v } };
      } else return e;
    }
  }
  function lambdaAhead() {
    if (tk[i] && tk[i].t === 'id' && tk[i + 1] && tk[i + 1].v === '=>') return 1;
    if (!isOp('(')) return 0;
    let j = i + 1;
    while (tk[j] && tk[j].t === 'id') { j++; if (tk[j] && tk[j].v === ',') j++; else break; }
    return tk[j] && tk[j].v === ')' && tk[j + 1] && tk[j + 1].v === '=>' ? 2 : 0;
  }
  function primary() {
    const kind = lambdaAhead();
    if (kind) {
      const params = [];
      if (kind === 1) params.push(tk[i++].v);
      else { i++; while (!isOp(')')) { if (tk[i].t === 'id') params.push(tk[i].v); i++; } i++; }
      eat('=>');
      return { k: 'fn', params, body: expr() };
    }
    const t = tk[i++];
    if (!t) throw new Error('Unexpected end of expression');
    if (t.t === 'num' || t.t === 'str') return { k: 'lit', v: t.v };
    if (t.t === 'id') {
      if (t.v === 'true') return { k: 'lit', v: true };
      if (t.v === 'false') return { k: 'lit', v: false };
      if (t.v === 'null') return { k: 'lit', v: null };
      return { k: 'var', n: t.v };
    }
    if (t.v === '(') { const e = expr(); eat(')'); return e; }
    if (t.v === '[') {
      const items = [];
      if (!isOp(']')) { items.push(expr()); while (isOp(',')) { i++; if (isOp(']')) break; items.push(expr()); } }
      eat(']');
      return { k: 'arr', items };
    }
    if (t.v === '{') {
      const props = [];
      while (!isOp('}')) {
        const key = tk[i++];
        if (!key || (key.t !== 'id' && key.t !== 'str')) throw new Error('Expected an object key');
        if (isOp(':')) { i++; props.push([String(key.v), expr()]); } else props.push([String(key.v), { k: 'var', n: key.v }]);
        if (isOp(',')) i++;
      }
      eat('}');
      return { k: 'obj', props };
    }
    throw new Error('Unexpected "' + t.v + '"');
  }
  const node = expr();
  return { node, next: i };
}

function parseProgram(src) {
  const stmts = [];
  const chunks = src.split(/\n|;/);
  for (const line of chunks) {
    if (!line.trim()) continue;
    const tk = tokenize(line);
    let name = null;
    let from = 0;
    if (tk.length > 2 && tk[0].t === 'id' && tk[1].t === 'op' && tk[1].v === '=') { name = tk[0].v; from = 2; }
    const { node, next } = parseExpr(tk, from);
    if (next < tk.length) throw new Error('Unexpected "' + tk[next].v + '"');
    stmts.push({ name, node });
  }
  return stmts;
}

const FORBIDDEN = new Set(['__proto__', 'constructor', 'prototype']);
function makeBuiltins(budget) {
  const num = (v) => { if (typeof v !== 'number') throw new Error('Expected a number, got ' + typeof v); return v; };
  const arr = (v) => { if (!Array.isArray(v)) throw new Error('Expected an array'); return v; };
  const call = (f, ...a) => { if (typeof f !== 'function') throw new Error('Expected a function'); budget.tick(); return f(...a); };
  const b = {
    PI: Math.PI, E: Math.E,
    sqrt: (x) => Math.sqrt(num(x)), pow: (x, y) => num(x) ** num(y), abs: (x) => Math.abs(num(x)),
    floor: (x) => Math.floor(num(x)), ceil: (x) => Math.ceil(num(x)), log: (x) => Math.log(num(x)), exp: (x) => Math.exp(num(x)),
    sin: (x) => Math.sin(num(x)), cos: (x) => Math.cos(num(x)), tan: (x) => Math.tan(num(x)),
    round: (x, d) => { const f = 10 ** (d == null ? 0 : num(d)); return Math.round(num(x) * f) / f; },
    sum: (a) => arr(a).reduce((x, y) => x + num(y), 0),
    mean: (a) => arr(a).reduce((x, y) => x + num(y), 0) / (a.length || 1),
    median: (a) => { const s = arr(a).map(num).sort((x, y) => x - y); const m = s.length >> 1; return s.length === 0 ? NaN : s.length % 2 ? s[m] : (s[m - 1] + s[m]) / 2; },
    min: (...a) => Math.min(...(a.length === 1 && Array.isArray(a[0]) ? a[0] : a).map(num)),
    max: (...a) => Math.max(...(a.length === 1 && Array.isArray(a[0]) ? a[0] : a).map(num)),
    len: (a) => (typeof a === 'string' || Array.isArray(a) ? a.length : (() => { throw new Error('len expects an array or string'); })()),
    range: (a, c, st) => {
      let from = 0; let to = num(a); let step = 1;
      if (c != null) { from = num(a); to = num(c); }
      if (st != null) step = num(st);
      if (step === 0 || (to - from) / step > MAX_LEN) throw new Error('range too large');
      const out = [];
      for (let x = from; step > 0 ? x < to : x > to; x += step) out.push(x);
      return out;
    },
    linspace: (a, c, n) => { const k = Math.min(MAX_LEN, Math.max(2, num(n))); return Array.from({ length: k }, (_, i) => num(a) + ((num(c) - num(a)) * i) / (k - 1)); },
    map: (a, f) => arr(a).map((x, i) => call(f, x, i)),
    filter: (a, f) => arr(a).filter((x, i) => call(f, x, i)),
    reduce: (a, f, init) => arr(a).reduce((acc, x, i) => call(f, acc, x, i), init),
    sort: (a, f) => arr(a).slice().sort(f ? (x, y) => num(call(f, x, y)) : (x, y) => (x < y ? -1 : x > y ? 1 : 0)),
    zip: (a, c) => arr(a).map((x, i) => [x, arr(c)[i]]),
    cumsum: (a) => { let t = 0; return arr(a).map((x) => (t += num(x))); },
    join: (a, sep) => arr(a).map(String).join(sep == null ? ',' : String(sep)),
    str: (x) => String(x),
    num: (x) => Number(x),
  };
  return b;
}

function evaluate(node, scope, budget) {
  const ev = (n, sc) => {
    budget.tick();
    switch (n.k) {
      case 'lit': return n.v;
      case 'var': {
        if (FORBIDDEN.has(n.n)) throw new Error('Forbidden name');
        if (sc.has(n.n)) return sc.get(n.n);
        throw new Error('Unknown name "' + n.n + '"');
      }
      case 'neg': return -ev(n.e, sc);
      case 'not': return !ev(n.e, sc);
      case 'cond': return ev(n.c, sc) ? ev(n.a, sc) : ev(n.b, sc);
      case 'arr': return n.items.map((x) => ev(x, sc));
      case 'obj': { const o = Object.create(null); for (const [k, v] of n.props) { if (FORBIDDEN.has(k)) throw new Error('Forbidden key'); o[k] = ev(v, sc); } return o; }
      case 'fn': return (...args) => { const inner = new Map(sc); n.params.forEach((p, i) => inner.set(p, args[i])); return ev(n.body, inner); };
      case 'idx': {
        const o = ev(n.o, sc);
        const k = ev(n.i, sc);
        if (o == null) throw new Error('Cannot index null');
        if (typeof k === 'number') return Array.isArray(o) || typeof o === 'string' ? o[k] : undefined;
        if (typeof k !== 'string') return undefined;
        if (FORBIDDEN.has(k)) return undefined;
        if (Array.isArray(o) || typeof o === 'string') return k === 'length' ? o.length : undefined;
        return Object.prototype.hasOwnProperty.call(o, k) ? o[k] : undefined;
      }
      case 'call': {
        const f = ev(n.f, sc);
        if (typeof f !== 'function') throw new Error('Not a function');
        return f(...n.args.map((a) => ev(a, sc)));
      }
      case 'bin': {
        if (n.op === '&&') { const l = ev(n.l, sc); return l ? ev(n.r, sc) : l; }
        if (n.op === '||') { const l = ev(n.l, sc); return l ? l : ev(n.r, sc); }
        const l = ev(n.l, sc);
        const r = ev(n.r, sc);
        switch (n.op) {
          case '+': return l + r;
          case '-': return l - r;
          case '*': return l * r;
          case '/': return l / r;
          case '%': return l % r;
          case '**': return l ** r;
          case '<': return l < r;
          case '>': return l > r;
          case '<=': return l <= r;
          case '>=': return l >= r;
          case '==': case '===': return l === r;
          default: return l !== r;
        }
      }
      default: throw new Error('Unsupported expression');
    }
  };
  return ev(node, scope);
}

function fmt(v) {
  if (typeof v === 'function') return '[function]';
  if (v === undefined) return 'undefined';
  if (typeof v === 'number') return String(Math.round(v * 1e10) / 1e10);
  try {
    const s = JSON.stringify(v, (_, x) => (typeof x === 'number' ? Math.round(x * 1e10) / 1e10 : typeof x === 'function' ? '[function]' : x));
    return s.length > 4000 ? s.slice(0, 4000) + '…' : s;
  } catch (_) {
    return String(v);
  }
}

function runAll(list) {
  const budget = { steps: 0, tick() { if (++this.steps > MAX_STEPS) throw new Error('Computation budget exceeded'); } };
  const scope = new Map(Object.entries(makeBuiltins(budget)));
  const results = new Map();
  for (const c of list) {
    if (c.data.kind === 'md') continue;
    try {
      if (c.data.kind === 'calc') {
        let last;
        const defs = [];
        for (const st of parseProgram(String(c.data.text || ''))) {
          last = evaluate(st.node, scope, budget);
          if (st.name) { scope.set(st.name, last); defs.push(st.name + ' = ' + fmt(last)); }
        }
        results.set(c.id, { text: defs.length && last === undefined ? defs.join('\n') : fmt(last) });
      } else if (c.data.kind === 'chart') {
        const m = /^\s*(line|bar|dot)\s+([\s\S]+)$/.exec(String(c.data.text || ''));
        if (!m) throw new Error('Chart cells start with line, bar or dot followed by an expression');
        const { node, next } = parseExpr(tokenize(m[2]), 0);
        if (next < tokenize(m[2]).length) throw new Error('Unexpected token');
        const data = evaluate(node, scope, budget);
        if (!Array.isArray(data) || data.length > 5000) throw new Error('The chart expression must give an array of at most 5000 items');
        const pts = data.map((d, i) => (Array.isArray(d) ? { x: Number(d[0]), y: Number(d[1]) } : d && typeof d === 'object' ? { x: Number(d.x), y: Number(d.y) } : { x: i, y: Number(d) }));
        results.set(c.id, { chart: { type: m[1], pts } });
      }
    } catch (err) {
      results.set(c.id, { error: err && err.message ? err.message : String(err) });
    }
  }
  return results;
}

function inline(text) {
  const out = [];
  const re = /(\*\*[^*]+\*\*|\*[^*]+\*|`[^`]+`|\[[^\]]+\]\([^)\s]+\))/g;
  let last = 0;
  let m;
  while ((m = re.exec(text))) {
    if (m.index > last) out.push(text.slice(last, m.index));
    const t = m[0];
    if (t.startsWith('**')) out.push(h('strong', {}, t.slice(2, -2)));
    else if (t.startsWith('`')) out.push(h('code', {}, t.slice(1, -1)));
    else if (t.startsWith('[')) {
      const cut = t.indexOf('](');
      const href = t.slice(cut + 2, -1);
      const label = t.slice(1, cut);
      if (/^(https?:|\/(?!\/)|#)/i.test(href)) out.push(h('a', { href, target: '_blank', rel: 'noopener noreferrer nofollow' }, label));
      else out.push(label);
    } else out.push(h('em', {}, t.slice(1, -1)));
    last = m.index + t.length;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}

function markdown(text) {
  const root = h('div', { class: 'md oa-prose' });
  let list = null;
  for (const line of text.split('\n')) {
    const hd = /^(#{1,3})\s+(.*)$/.exec(line);
    const li = /^\s*[-*]\s+(.*)$/.exec(line);
    if (li) {
      if (!list) { list = h('ul'); root.append(list); }
      list.append(h('li', {}, inline(li[1])));
      continue;
    }
    list = null;
    if (hd) root.append(h('h' + hd[1].length, {}, inline(hd[2])));
    else if (line.trim()) root.append(h('p', {}, inline(line)));
  }
  return root;
}


const ICONS = {
  up: 'M6 15l6-6 6 6', down: 'M6 9l6 6 6-6', edit: 'M4 20h4L19 9l-4-4L4 16v4zM13.5 6.5l4 4',
  trash: 'M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3', play: 'M7 5l12 7-12 7z', check: 'M5 12l5 5 9-10', x: 'M6 6l12 12M18 6L6 18',
  plus: 'M12 5v14M5 12h14', zin: 'M11 4a7 7 0 100 14 7 7 0 000-14zM21 21l-4.3-4.3M11 8v6M8 11h6', zout: 'M11 4a7 7 0 100 14 7 7 0 000-14zM21 21l-4.3-4.3M8 11h6',
  reset: 'M4 12a8 8 0 108-8M4 4v5h5', full: 'M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5', warn: 'M12 4l9 16H3zM12 10v4M12 17v.5',
};
const ico = (name) => svg('svg', { viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', 'stroke-width': '2', 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true', width: '16', height: '16' }, svg('path', { d: ICONS[name] }));
const iconBtn = (name, label, onclick) => h('button', { type: 'button', class: 'oa-btn--icon oa-btn--ghost oa-btn--sm', 'aria-label': label, title: label, onclick }, ico(name));

const me = await user();
const editor = canEdit(me);
const cellsEl = document.getElementById('cells');
let cells = [];
let sampleMode = false;
let editing = null;
let draft = null;
const charts = new Set();

function chartBox(spec) {
  let k = 1;
  let lastW = 0;
  const inner = h('div', { class: 'inner' });
  const stage = h('div', { class: 'stage' }, inner);
  const box = h('div', { class: 'chart' });
  const handle = { el: box, draw: () => {} };
  const draw = () => {
    if (!Plot) { inner.replaceChildren(h('p', { class: 'oa-muted' }, 'Charts are not available: the library host could not be reached.')); return; }
    const w = Math.max(240, Math.floor(stage.clientWidth));
    lastW = w;
    const full = document.fullscreenElement === box;
    const base = full ? Math.max(240, stage.clientHeight - 24) : Math.min(360, Math.max(220, Math.round(w * 0.5)));
    const color = palette()[0];
    const mark = { line: () => Plot.line(spec.pts, { x: 'x', y: 'y', stroke: color, strokeWidth: 2 }), bar: () => Plot.barY(spec.pts, { x: 'x', y: 'y', fill: color }), dot: () => Plot.dot(spec.pts, { x: 'x', y: 'y', fill: color, r: 3 }) }[spec.type]();
    inner.replaceChildren(Plot.plot({
      width: Math.round(w * k), height: Math.round(base * k), marginLeft: 50, grid: true,
      style: { background: 'transparent', color: token('fg-2'), fontFamily: token('font'), fontSize: '12px', overflow: 'visible' },
      marks: [mark, Plot.ruleY([0], { stroke: token('border-strong') })],
    }));
  };
  handle.draw = draw;
  charts.add(handle);
  const zoom = (f) => { k = f === 0 ? 1 : Math.min(4, Math.max(0.5, k * f)); draw(); };
  const ctl = h('div', { class: 'chart__ctl' },
    iconBtn('zin', 'Zoom in', () => zoom(1.25)), iconBtn('zout', 'Zoom out', () => zoom(0.8)), iconBtn('reset', 'Reset zoom', () => zoom(0)),
    iconBtn('full', 'Fullscreen', () => { if (document.fullscreenElement) document.exitFullscreen(); else box.requestFullscreen().catch(() => toast('Fullscreen is not available here.')); }));
  box.append(ctl, stage);
  new ResizeObserver(() => { if (Math.abs(Math.floor(stage.clientWidth) - lastW) > 1) draw(); }).observe(stage);
  requestAnimationFrame(draw);
  return box;
}

onTheme(() => {
  for (const c of charts) {
    if (c.el.isConnected) c.draw();
    else charts.delete(c);
  }
});

const sampleDocs = () => SAMPLE.map((s, i) => ({ id: 'sample-' + (i + 1), version: 0, data: Object.assign({ order: i + 1 }, s) }));

async function persistSample() {
  for (const d of sampleDocs()) await window.artefactDB.put('cells', d.id, d.data);
}

async function load() {
  let real = [];
  try {
    const res = await window.artefactDB.query('cells', { limit: 200 });
    real = (res.items || []).filter((d) => d.data && ['md', 'calc', 'chart'].includes(d.data.kind));
    real.sort((a, b) => (a.data.order || 0) - (b.data.order || 0));
  } catch (_) { real = []; }
  sampleMode = real.length === 0;
  cells = sampleMode ? sampleDocs() : real;
  if (editing && !cells.some((c) => c.id === editing)) { editing = null; draft = null; }
  request();
}

async function save(c, patch) {
  const r = await act(() => window.artefactDB.put('cells', c.id, Object.assign({}, c.data, patch), c.version), { success: 'Cell saved', onConflict: load });
  if (r.ok) { editing = null; draft = null; await load(); }
}

async function move(id, dir) {
  const i = cells.findIndex((c) => c.id === id);
  const j = i + dir;
  if (i < 0 || j < 0 || j >= cells.length) return;
  const a = cells[i];
  const b = cells[j];
  const r = await act(async () => {
    await window.artefactDB.put('cells', a.id, Object.assign({}, a.data, { order: b.data.order }), a.version);
    await window.artefactDB.put('cells', b.id, Object.assign({}, b.data, { order: a.data.order }), b.version);
  }, { onConflict: load });
  if (r.ok) await load();
}

async function addCell(kind) {
  const fresh = sampleMode;
  const order = cells.length ? Math.max(...cells.map((c) => c.data.order || 0)) + 1 : 1;
  const id = 'c-' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6);
  const r = await act(async () => {
    if (fresh) await persistSample();
    await window.artefactDB.put('cells', id, { kind, text: NEW_CELL[kind], order });
  }, { success: KIND_LABEL[kind] + ' cell added', onConflict: load });
  if (!r.ok) return;
  await load();
  const last = cellsEl.querySelector('.cell:last-of-type');
  if (last) last.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
}

async function remove(c) {
  if (!await confirm({ title: 'Delete this cell?', message: 'It will be removed for everyone.', confirmLabel: 'Delete cell', danger: true })) return;
  const r = await act(() => window.artefactDB.delete('cells', c.id), { success: 'Cell deleted' });
  if (r.ok) await load();
}

function outputEl(kind, res, text) {
  if (kind === 'md') return markdown(String(text || ''));
  if (!res) return null;
  if (res.error) return h('div', { class: 'out err', role: 'alert' }, ico('warn'), h('span', null, h('strong', null, 'Error: '), res.error));
  if (res.chart) return chartBox(res.chart);
  return h('div', { class: 'out' }, h('span', { class: 'out__label' }, 'Result'), h('code', { class: 'out__value' }, res.text));
}

function editBlock(c, index) {
  const ta = h('textarea', { rows: '6', spellcheck: 'false', 'aria-label': 'Cell source', class: 'nb-src' });
  ta.value = draft != null ? draft : String(c.data.text || '');
  const slot = h('div', { class: 'nb-preview' });
  const run = () => {
    draft = ta.value;
    const list = cells.map((x) => (x.id === c.id ? Object.assign({}, x, { data: Object.assign({}, x.data, { text: ta.value }) }) : x));
    const out = outputEl(c.data.kind, runAll(list).get(c.id), ta.value);
    slot.replaceChildren(...(out ? [out] : []));
  };
  const commit = () => save(c, { text: ta.value.slice(0, 20000) });
  ta.addEventListener('input', () => { draft = ta.value; });
  ta.addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && e.shiftKey) { e.preventDefault(); run(); }
    else if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) { e.preventDefault(); commit(); }
  });
  return [
    h('div', { class: 'cell__tools' },
      h('button', { type: 'button', class: 'oa-btn--sm', title: 'Run without saving (Shift+Enter)', onclick: run }, ico('play'), 'Run'),
      h('button', { type: 'button', class: 'oa-btn--primary oa-btn--sm', title: 'Save (Ctrl+Enter)', onclick: commit }, ico('check'), 'Save'),
      h('button', { type: 'button', class: 'oa-btn--ghost oa-btn--sm', onclick: () => { editing = null; draft = null; render(); } }, 'Cancel')),
    ta,
    h('span', { class: 'oa-hint' }, 'Shift+Enter runs the cell, Ctrl+Enter saves.'),
    slot,
  ];
}

function cellEl(c, res, index) {
  const kind = c.data.kind;
  const isEditing = editing === c.id && editor && !sampleMode;
  const head = editor && !sampleMode ? h('div', { class: 'cell__head oa-edit-only' },
    h('span', { class: 'oa-badge oa-badge--outline' }, KIND_LABEL[kind]),
    h('span', { class: 'oa-spacer' }),
    isEditing ? null : h('div', { class: 'cell__tools' },
      iconBtn('up', 'Move up', () => move(c.id, -1)), iconBtn('down', 'Move down', () => move(c.id, 1)),
      iconBtn('edit', 'Edit', () => { editing = c.id; draft = null; render(); }), iconBtn('trash', 'Delete', () => remove(c)))) : null;
  const body = [];
  if (isEditing) body.push(...editBlock(c, index));
  else if (kind === 'md') body.push(markdown(String(c.data.text || '')));
  else body.push(h('pre', { class: 'src' }, String(c.data.text || '')), outputEl(kind, res, c.data.text));
  return h('article', { class: 'cell cell--' + kind }, head, body);
}

function render() {
  const results = runAll(cells);
  const nodes = cells.map((c, i) => cellEl(c, results.get(c.id), i));
  document.getElementById('sub').textContent = sampleMode ? 'Example notebook to show how cells work' : plural(cells.length, 'cell') + ' · recalculated live';
  document.getElementById('head-actions').replaceChildren(...[
    sampleMode ? h('span', { class: 'oa-badge oa-badge--accent' }, 'Sample') : null,
    editor ? null : h('span', { class: 'oa-pill oa-read-only' }, 'Read only'),
  ].filter(Boolean));
  const notice = document.getElementById('notice');
  notice.replaceChildren(...(sampleMode && editor ? [h('div', { class: 'oa-callout oa-edit-only' }, h('div', { class: 'oa-stack oa-stack--sm' },
    h('strong', null, 'This is a sample notebook'),
    h('span', null, 'Everyone sees it until you add a cell of your own. Adding a cell keeps the sample and appends yours.'),
    h('div', { class: 'oa-row' }, h('button', { type: 'button', class: 'oa-btn--primary', onclick: async () => {
      const r = await act(persistSample, { success: 'Sample saved, you can now edit it', onConflict: load });
      if (r.ok) await load();
    } }, 'Keep this sample'))))] : []));
  cellsEl.replaceChildren(...nodes);
}

const request = deferWhileEditing(render, cellsEl);
const add = document.getElementById('add');
if (editor) {
  add.hidden = false;
  document.getElementById('add-md').addEventListener('click', () => addCell('md'));
  document.getElementById('add-calc').addEventListener('click', () => addCell('calc'));
  document.getElementById('add-chart').addEventListener('click', () => addCell('chart'));
}
await load();
window.artefactDB.subscribe('cells', debounce(load, 150));
