// In-page stand-in for the Capsilo runtime (internal/renderer/inbound/http/runtime.js),
// injected by server.mjs before any template script. It mirrors the public SDK surface
// (window.__artefact, window.artefactDB) with an in-memory store persisted to localStorage.
//
// Query params: ?theme=light|dark|auto (auto: no theme pushed yet)  ?role=read|contribute|editor|owner  ?anon=1
// Test hooks:   window.__oaSetTheme(t)  window.__oaResetDB()  window.__oaFailNext(collection, op, err)
//               window.__oaExports (formats passed to __artefact.export)  window.__oaHoldExport (resolver)
// export() is refused with SIGN_IN_REQUIRED for ?anon=1 (as the Host Shell does) and held
// until __oaHoldExport() is called when ?export=hold.
(function () {
  'use strict';
  const params = new URLSearchParams(location.search);
  const requested = params.get('theme') || 'dark';
  let theme = requested === 'light' || requested === 'dark' ? requested : null;
  const role = params.get('role') || 'owner';
  const anon = params.get('anon') === '1';
  if (theme) document.documentElement.setAttribute('data-oa-theme', theme);

  const KEY = '__oa_stub_db';
  let db = {};
  try { db = JSON.parse(localStorage.getItem(KEY) || '{}'); } catch (_) { db = {}; }
  const save = () => { try { localStorage.setItem(KEY, JSON.stringify(db)); } catch (_) {} };
  const listeners = {};
  const failures = [];
  const nowIso = () => new Date().toISOString();
  const rid = () => Math.random().toString(36).slice(2, 10) + Date.now().toString(36);
  const clone = (v) => JSON.parse(JSON.stringify(v));
  const rpcError = (status, code, message) => Object.assign(new Error(message), { status, code });

  function takeFailure(collection, op) {
    const i = failures.findIndex((f) => (f.collection === '*' || f.collection === collection) && (f.op === '*' || f.op === op));
    if (i < 0) return null;
    return failures.splice(i, 1)[0].err;
  }

  function field(doc, p) {
    if (p === 'created_at' || p === 'updated_at' || p === 'id') return doc[p];
    return String(p).split('.').reduce((o, k) => (o == null ? undefined : o[k]), doc.data);
  }
  function opMatch(v, op, arg) {
    switch (op) {
      case '$eq': return v === arg;
      case '$ne': return v !== arg;
      case '$gt': return v > arg;
      case '$gte': return v >= arg;
      case '$lt': return v < arg;
      case '$lte': return v <= arg;
      case '$in': return Array.isArray(arg) && arg.includes(v);
      case '$nin': return Array.isArray(arg) && !arg.includes(v);
      case '$exists': return (v !== undefined) === !!arg;
      case '$contains': return typeof v === 'string' ? v.includes(arg) : Array.isArray(v) && v.includes(arg);
      default: return true;
    }
  }
  function match(where, doc) {
    if (!where || typeof where !== 'object') return true;
    return Object.keys(where).every((k) => {
      const c = where[k];
      if (k === '$and') return c.every((w) => match(w, doc));
      if (k === '$or') return c.some((w) => match(w, doc));
      if (k === '$not') return !match(c, doc);
      const v = field(doc, k);
      if (c && typeof c === 'object' && !Array.isArray(c) && Object.keys(c).some((x) => x[0] === '$')) {
        return Object.keys(c).every((op) => opMatch(v, op, c[op]));
      }
      return v === c;
    });
  }
  function run(collection, spec) {
    spec = spec || {};
    let items = Object.values(db[collection] || {}).filter((d) => match(spec.where, d));
    const sort = spec.sort || [];
    (Array.isArray(sort) ? sort : [sort]).slice().reverse().forEach((s) => {
      const f = s.field || s;
      const dir = (s.dir || 'asc') === 'desc' ? -1 : 1;
      items.sort((a, b) => {
        const x = field(a, f), y = field(b, f);
        return x === y ? 0 : (x > y ? dir : -dir);
      });
    });
    const total = items.length;
    const offset = spec.offset || 0;
    if (spec.limit) items = items.slice(offset, offset + spec.limit);
    return { items: clone(items).map(withMine), total, next_cursor: null };
  }
  function withMine(d) {
    return Object.assign(d, { mine: !anon && d.created_by === 'u-alice' });
  }
  function emit(collection, evt) {
    (listeners[collection] || []).slice().forEach((l) => {
      const e = evt.type === 'put' && !match(l.where, evt.document)
        ? { type: 'delete', collection, id: evt.id, filtered: true }
        : evt;
      try { l.cb(e); } catch (err) { setTimeout(() => { throw err; }); }
    });
  }
  const later = (v) => new Promise((r) => setTimeout(() => r(v), 5));
  const writable = role !== 'read';

  window.artefactDB = Object.freeze({
    stats: () => later({ collections: Object.keys(db).length }),
    list: (c, opts) => later(run(c, opts)),
    query: (c, spec) => later(run(c, spec)),
    get: (c, id) => {
      const d = (db[c] || {})[id];
      if (!d) return Promise.reject(rpcError(404, 'NOT_FOUND', 'document not found'));
      return later(withMine(clone(d)));
    },
    put: (c, id, data, expectedVersion) => {
      const injected = takeFailure(c, 'put');
      if (injected) return Promise.reject(injected);
      if (!writable) return Promise.reject(rpcError(403, 'FORBIDDEN', 'operation not permitted'));
      db[c] = db[c] || {};
      id = id || rid();
      const prev = db[c][id];
      if (expectedVersion != null && (!prev || prev.version !== expectedVersion)) {
        return Promise.reject(rpcError(409, 'CONFLICT', 'conflicting state'));
      }
      const doc = {
        id, collection: c, data: clone(data), version: prev ? prev.version + 1 : 1,
        created_at: prev ? prev.created_at : nowIso(), updated_at: nowIso(),
        created_by: prev ? prev.created_by : (anon ? null : 'u-alice'),
      };
      db[c][id] = doc;
      save();
      emit(c, { type: 'put', collection: c, id, document: clone(doc) });
      return later(withMine(clone(doc)));
    },
    delete: (c, id) => {
      const injected = takeFailure(c, 'delete');
      if (injected) return Promise.reject(injected);
      if (!writable) return Promise.reject(rpcError(403, 'FORBIDDEN', 'operation not permitted'));
      if (db[c]) delete db[c][id];
      save();
      emit(c, { type: 'delete', collection: c, id });
      return later({ ok: true });
    },
    subscribe: (c, whereOrCb, maybeCb) => {
      const cb = typeof whereOrCb === 'function' ? whereOrCb : maybeCb;
      const where = typeof whereOrCb === 'function' ? null : whereOrCb;
      const entry = { where, cb };
      (listeners[c] = listeners[c] || []).push(entry);
      return () => {
        const l = listeners[c] || [];
        const i = l.indexOf(entry);
        if (i >= 0) l.splice(i, 1);
      };
    },
  });

  const user = anon
    ? { authenticated: false, role: role === 'owner' || role === 'editor' ? 'read' : role }
    : { authenticated: true, id: 'u-alice', email: 'alice@example.com', display_name: 'Alice Martin', groups: [], role };
  const self = { id: 'u-alice', name: anon ? 'Anonymous' : user.display_name, color: '#2447d8' };
  const themeCbs = [];
  const cdn = location.origin + '/cdn/libs/';
  const exportMode = params.get('export') || '';
  window.__oaExports = [];
  function exportStub(format) {
    if (format !== 'pdf' && format !== 'pptx') return Promise.reject(rpcError(400, 'INVALID_ARGUMENT', "export format must be 'pdf' or 'pptx'"));
    window.__oaExports.push(format);
    if (anon) return Promise.reject(rpcError(401, 'SIGN_IN_REQUIRED', 'Sign in to export this artefact'));
    const done = { format, filename: 'artefact.' + format };
    if (exportMode !== 'hold') return later(done);
    return new Promise((res) => { window.__oaHoldExport = () => res(done); });
  }

  let yPromise = null;
  function loadY() {
    if (window.Y) return Promise.resolve(window.Y);
    yPromise = yPromise || new Promise((res, rej) => {
      const s = document.createElement('script');
      s.src = '/_runtime/libs/yjs.min.js';
      s.onload = () => res(window.Y);
      s.onerror = rej;
      document.head.appendChild(s);
    });
    return yPromise;
  }
  const docs = {};
  function yjs(name) {
    if (docs[name]) return Promise.resolve(docs[name]);
    return loadY().then((Y) => {
      const doc = new Y.Doc();
      const k = '__oa_stub_y_' + name;
      try {
        const b = localStorage.getItem(k);
        if (b) Y.applyUpdate(doc, Uint8Array.from(atob(b), (ch) => ch.charCodeAt(0)));
      } catch (_) {}
      doc.on('update', () => {
        try {
          let s = '';
          Y.encodeStateAsUpdate(doc).forEach((x) => { s += String.fromCharCode(x); });
          localStorage.setItem(k, btoa(s));
        } catch (_) {}
      });
      docs[name] = Object.freeze({
        name, doc, Y, synced: true, readOnly: !writable,
        whenSynced: () => Promise.resolve(), onError: () => () => {}, flush: () => Promise.resolve(), destroy: () => {},
      });
      return docs[name];
    });
  }

  window.__artefact = Object.freeze({
    version: 1,
    artefactId: '00000000-0000-4000-8000-000000000000',
    basePath: '/',
    isDirty: () => false,
    setDirty: () => {},
    reload: () => location.reload(),
    getUser: () => later(clone(user)),
    presence: Object.freeze({
      self: () => self,
      peers: () => [],
      set: () => {}, update: () => {}, setState: () => {}, broadcast: () => {}, send: () => {},
      onChange: () => () => {},
      onMessage: () => () => {},
    }),
    yjs,
    cdn,
    lib: (p) => cdn + String(p).replace(/^\/+/, ''),
    export: exportStub,
    get theme() { return theme; },
    onThemeChange: (cb) => {
      themeCbs.push(cb);
      setTimeout(() => cb(theme), 0);
      return () => {};
    },
  });

  window.__oaSetTheme = function (t) {
    theme = t;
    document.documentElement.setAttribute('data-oa-theme', t);
    themeCbs.slice().forEach((cb) => { try { cb(t); } catch (e) { setTimeout(() => { throw e; }); } });
  };
  window.__oaResetDB = function () {
    Object.keys(localStorage).filter((k) => k.startsWith('__oa_stub')).forEach((k) => localStorage.removeItem(k));
  };
  window.__oaFailNext = function (collection, op, status, code) {
    failures.push({ collection, op, err: rpcError(status || 500, code || 'INTERNAL', 'simulated failure') });
  };
})();
