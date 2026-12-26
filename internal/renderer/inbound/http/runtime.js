(function () {
  'use strict';

  const scriptEl = document.currentScript || document.querySelector('script[data-oa-version]');
  const currentVersion = scriptEl ? parseInt(scriptEl.getAttribute('data-oa-version') || '0', 10) : 0;
  const artefactId = scriptEl ? (scriptEl.getAttribute('data-oa-artefact') || '') : '';
  const basePath = scriptEl ? (scriptEl.getAttribute('data-oa-base') || '') : '';
  const pageSlug = scriptEl ? (scriptEl.getAttribute('data-oa-page') || '') : '';
  const dataPrefix = scriptEl ? (scriptEl.getAttribute('data-oa-data-prefix') || '') : '';

  const appOriginAttr = scriptEl ? (scriptEl.getAttribute('data-oa-app-origin') || '') : '';
  // Shared static-library host (cdn.<artefact domain>/libs/): platform libraries only.
  const cdnBase = scriptEl ? (scriptEl.getAttribute('data-oa-cdn') || '') : '';
  function libURL(p) {
    if (!cdnBase) throw new Error('__artefact.lib: the library host is not configured');
    const u = new URL(String(p).replace(/^\/+/, ''), cdnBase);
    if (u.href.indexOf(cdnBase) !== 0) throw new Error('__artefact.lib: invalid library path');
    return u.href;
  }

  // 1. Each artefact runs on its own dedicated origin (<uuid>.<artefact domain>), so
  //    localStorage / sessionStorage / IndexedDB are real and isolated per artefact. If the
  //    browser blocks storage in this (third-party) frame, fall back to in-memory storage.
  function createMemoryStorage() {
    const store = Object.create(null);
    return {
      get length() { return Object.keys(store).length; },
      key: function (i) { return Object.keys(store)[i] ?? null; },
      getItem: function (k) { return Object.prototype.hasOwnProperty.call(store, String(k)) ? store[String(k)] : null; },
      setItem: function (k, v) { store[String(k)] = String(v); },
      removeItem: function (k) { delete store[String(k)]; },
      clear: function () { Object.keys(store).forEach(function (k) { delete store[k]; }); },
    };
  }
  ['localStorage', 'sessionStorage'].forEach(function (prop) {
    try {
      void window[prop].length;
    } catch (_) {
      try {
        Object.defineProperty(window, prop, { value: createMemoryStorage(), configurable: true });
      } catch (_) {}
    }
  });

  // 2. Legacy History API shim, only active if the document ever runs in an opaque origin.
  const isOpaqueOrigin = window.origin === 'null' || window.location.origin === 'null';
  if (isOpaqueOrigin && window.history) {
    const normalizeRoute = function (rawUrl) {
      if (rawUrl == null) return '/';
      let s = String(rawUrl);
      if (basePath && s.startsWith(basePath)) {
        s = s.slice(basePath.length) || '/';
      }
      if (!s.startsWith('/')) s = '/' + s.replace(/^#\/?/, '');
      return s;
    };
    const origPush = window.history.pushState;
    const origReplace = window.history.replaceState;
    window.history.pushState = function (state, title, url) {
      try {
        return origPush.apply(window.history, arguments);
      } catch (_) {
        if (url != null) {
          window.location.hash = '#' + normalizeRoute(url);
        }
      }
    };
    window.history.replaceState = function (state, title, url) {
      try {
        return origReplace.apply(window.history, arguments);
      } catch (_) {
        if (url != null) {
          window.location.hash = '#' + normalizeRoute(url);
        }
      }
    };
  }

  // Allowed parent origins: the configured app origin, plus plain localhost for *.localhost dev.
  function allowedAppOrigins() {
    const list = [];
    if (!appOriginAttr) return list;
    list.push(appOriginAttr);
    try {
      const u = new URL(appOriginAttr);
      if (u.hostname.endsWith('.localhost')) {
        list.push(u.protocol + '//localhost' + (u.port ? ':' + u.port : ''));
      }
    } catch (_) {}
    return list;
  }
  function resolveAppOrigin() {
    const allowed = allowedAppOrigins();
    const ancestors = window.location.ancestorOrigins;
    if (ancestors && ancestors.length > 0) {
      return allowed.indexOf(ancestors[0]) >= 0 ? ancestors[0] : null;
    }
    return allowed[0] || null;
  }

  // 3. Dedicated MessageChannel RPC bridge to the trusted same-domain Host Shell (/a/<id> or /edit/a/<id>)
  const hasParentHost = Boolean(window.parent && window.parent !== window);
  let bridgePort = null;
  let bridgeReady = false;
  let rpcSeq = 0;
  const pendingRpc = Object.create(null);
  const queuedMessages = [];

  function sendBridge(msg, transfer) {
    if (!bridgePort) return;
    if (bridgeReady) {
      bridgePort.postMessage(msg, transfer || []);
    } else {
      queuedMessages.push({ msg: msg, transfer: transfer || [] });
    }
  }

  function flushBridgeQueue() {
    if (!bridgePort || !bridgeReady) return;
    while (queuedMessages.length > 0) {
      const q = queuedMessages.shift();
      bridgePort.postMessage(q.msg, q.transfer);
    }
  }

  function rpcCall(method, params, transfer) {
    if (!hasParentHost || !bridgePort) {
      return Promise.reject(new Error('Open this artefact through the host page (/a/' + artefactId + ') to use artefactDB/getUser'));
    }
    return new Promise(function (resolve, reject) {
      const id = 'rpc_' + (++rpcSeq);
      pendingRpc[id] = { resolve: resolve, reject: reject };
      sendBridge({ type: 'oa:rpc', id: id, method: method, params: params || {} }, transfer);
    });
  }

  // 3b. Console and CSP violation relay to the Host Shell studio panel, over the bridge port
  //     only: text only (no objects, no DOM), truncated to 2 KB per message, capped at 50
  //     messages per second with a dropped counter. The Host Shell re-validates everything.
  const CONSOLE_MAX_TEXT = 2048;
  const CONSOLE_MAX_PER_SEC = 50;
  const CONSOLE_MAX_QUEUED = CONSOLE_MAX_PER_SEC;
  const consoleRelay = { windowStart: 0, count: 0, dropped: 0, timer: null, queued: 0, busy: false };

  function consoleText(v) {
    try {
      if (typeof v === 'string') return v;
      if (v === null || v === undefined || typeof v === 'number' || typeof v === 'boolean' || typeof v === 'bigint') return String(v);
      if (typeof v === 'symbol') return v.toString();
      if (typeof v === 'function') return '[function ' + (v.name || 'anonymous') + ']';
      if (v instanceof Error) return v.stack ? String(v.stack) : (v.name || 'Error') + ': ' + v.message;
      if (typeof Node !== 'undefined' && v instanceof Node) return '[' + String(v.nodeName || 'node').toLowerCase() + ']';
      const json = JSON.stringify(v);
      return typeof json === 'string' ? json : Object.prototype.toString.call(v);
    } catch (_) {
      try { return Object.prototype.toString.call(v); } catch (_e) { return '[unserializable]'; }
    }
  }

  function flushConsoleDropped() {
    consoleRelay.timer = null;
    if (consoleRelay.dropped <= 0) return;
    if (!bridgeReady) {
      consoleRelay.timer = setTimeout(flushConsoleDropped, 1000);
      return;
    }
    const count = consoleRelay.dropped;
    consoleRelay.dropped = 0;
    sendBridge({ type: 'oa:console:dropped', count: count });
  }

  function relayConsole(level, text) {
    if (!bridgePort) return;
    const now = Date.now();
    if (now - consoleRelay.windowStart >= 1000 || now < consoleRelay.windowStart) {
      consoleRelay.windowStart = now;
      consoleRelay.count = 0;
    }
    if (bridgeReady) consoleRelay.queued = 0;
    if (consoleRelay.count >= CONSOLE_MAX_PER_SEC || (!bridgeReady && consoleRelay.queued >= CONSOLE_MAX_QUEUED)) {
      consoleRelay.dropped++;
      if (!consoleRelay.timer) consoleRelay.timer = setTimeout(flushConsoleDropped, 1000);
      return;
    }
    consoleRelay.count++;
    if (!bridgeReady) consoleRelay.queued++;
    sendBridge({ type: 'oa:console', level: level, text: String(text).slice(0, CONSOLE_MAX_TEXT) });
  }

  function relayGuarded(level, build) {
    if (consoleRelay.busy) return;
    consoleRelay.busy = true;
    try {
      relayConsole(level, build());
    } catch (_) {
      /* the relay must never break the artefact */
    }
    consoleRelay.busy = false;
  }

  if (hasParentHost && typeof console === 'object' && console) {
    ['log', 'info', 'warn', 'error', 'debug'].forEach(function (level) {
      const original = console[level];
      if (typeof original !== 'function') return;
      console[level] = function () {
        const args = arguments;
        relayGuarded(level, function () {
          let out = '';
          for (let i = 0; i < args.length && out.length < CONSOLE_MAX_TEXT; i++) {
            out += (i > 0 ? ' ' : '') + consoleText(args[i]);
          }
          return out;
        });
        return original.apply(console, args);
      };
    });
    window.addEventListener('error', function (ev) {
      if (typeof ErrorEvent === 'undefined' || !(ev instanceof ErrorEvent)) return;
      relayGuarded('error', function () {
        const where = ev.filename ? ' (' + ev.filename + (ev.lineno ? ':' + ev.lineno : '') + ')' : '';
        return 'Uncaught ' + (ev.error !== undefined && ev.error !== null ? consoleText(ev.error) : String(ev.message || 'error')) + where;
      });
    });
    window.addEventListener('unhandledrejection', function (ev) {
      relayGuarded('error', function () { return 'Uncaught (in promise) ' + consoleText(ev.reason); });
    });
    document.addEventListener('securitypolicyviolation', function (ev) {
      relayGuarded('csp', function () {
        const directive = String(ev.effectiveDirective || ev.violatedDirective || 'unknown directive');
        let text = 'Blocked by Content-Security-Policy (' + directive + '): ' + String(ev.blockedURI || 'inline');
        if (ev.sourceFile) text += ' at ' + String(ev.sourceFile) + (ev.lineNumber ? ':' + ev.lineNumber : '');
        if (ev.sample) text += ' sample: ' + String(ev.sample);
        return text;
      });
    }, true);
  }

  // 4. Dirty-form tracking & Shadow-DOM live-reload banner
  let manualDirty = false;
  let userEdited = false;
  let bannerHost = null;
  let pendingVersion = null;

  function snapshotEditable(el) {
    if (el.isContentEditable && !el.hasAttribute('data-oa-init')) {
      el.setAttribute('data-oa-init', el.innerHTML);
    }
  }

  function scanEditables(root) {
    if (!root || !root.querySelectorAll) return;
    root.querySelectorAll('[contenteditable]').forEach(snapshotEditable);
  }

  function hasDirtyForms() {
    const inputs = document.querySelectorAll('input, textarea, select');
    for (let i = 0; i < inputs.length; i++) {
      const el = inputs[i];
      if (el.disabled || el.type === 'hidden' || el.type === 'submit' || el.type === 'button') continue;
      if (el.type === 'checkbox' || el.type === 'radio') {
        if (el.checked !== el.defaultChecked) return true;
      } else if (el.tagName === 'SELECT') {
        for (let j = 0; j < el.options.length; j++) {
          if (el.options[j].selected !== el.options[j].defaultSelected) return true;
        }
      } else if (el.type === 'file') {
        if (el.files && el.files.length > 0) return true;
      } else {
        if (el.value !== el.defaultValue) return true;
      }
    }
    const editables = document.querySelectorAll('[contenteditable="true"], [contenteditable=""]');
    for (let i = 0; i < editables.length; i++) {
      const el = editables[i];
      if (el.hasAttribute('data-oa-init') && el.innerHTML !== el.getAttribute('data-oa-init')) {
        return true;
      }
    }
    return false;
  }

  function isDirty() {
    return manualDirty || hasDirtyForms();
  }

  function markCleanForForm(form) {
    if (!form) return;
    form.querySelectorAll('input, textarea, select').forEach(function (el) {
      if (el.type === 'checkbox' || el.type === 'radio') {
        el.defaultChecked = el.checked;
      } else if (el.tagName === 'SELECT') {
        for (let i = 0; i < el.options.length; i++) {
          el.options[i].defaultSelected = el.options[i].selected;
        }
      } else if (el.type !== 'file') {
        el.defaultValue = el.value;
      }
    });
    userEdited = hasDirtyForms();
  }

  document.addEventListener('input', function () { userEdited = true; }, true);
  document.addEventListener('change', function () { userEdited = true; }, true);
  document.addEventListener('submit', function (e) { markCleanForForm(e.target); }, true);
  document.addEventListener('reset', function () {
    setTimeout(function () { userEdited = hasDirtyForms(); }, 0);
  }, true);

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', function () { scanEditables(document); });
  } else {
    scanEditables(document);
  }

  if (typeof MutationObserver !== 'undefined') {
    const mo = new MutationObserver(function (mutations) {
      for (let i = 0; i < mutations.length; i++) {
        mutations[i].addedNodes.forEach(function (node) {
          if (node.nodeType === 1) {
            snapshotEditable(node);
            scanEditables(node);
          }
        });
      }
    });
    mo.observe(document.documentElement, { childList: true, subtree: true });
  }

  function requestHostReload() {
    if (hasParentHost && bridgePort) {
      sendBridge({ type: 'oa:reload_request' });
    } else {
      window.location.reload();
    }
  }

  function showUpdateBanner(version) {
    pendingVersion = version;
    if (bannerHost) {
      bannerHost.remove();
      bannerHost = null;
    }
    bannerHost = document.createElement('div');
    bannerHost.setAttribute('data-oa-banner', '1');
    bannerHost.style.cssText = 'position:fixed;bottom:16px;right:16px;z-index:2147483647;';
    const shadow = bannerHost.attachShadow({ mode: 'open' });
    const style = document.createElement('style');
    style.textContent =
      '.oa-toast{font-family:system-ui,-apple-system,sans-serif;background:#0f172a;color:#f8fafc;' +
      'border:1px solid #334155;border-radius:10px;padding:12px 16px;box-shadow:0 10px 25px rgba(0,0,0,.35);' +
      'display:flex;align-items:center;gap:12px;font-size:13px;}' +
      '.oa-btn{border:0;border-radius:6px;padding:6px 12px;font-weight:600;cursor:pointer;font-size:12px;}' +
      '.oa-reload{background:#3b82f6;color:#fff;}' +
      '.oa-dismiss{background:transparent;color:#94a3b8;}';
    const box = document.createElement('div');
    box.className = 'oa-toast';
    const msg = document.createElement('span');
    msg.textContent = 'New version v' + version + ' available (unsaved changes detected)';
    const reloadBtn = document.createElement('button');
    reloadBtn.className = 'oa-btn oa-reload';
    reloadBtn.textContent = 'Reload';
    reloadBtn.onclick = requestHostReload;
    const dismissBtn = document.createElement('button');
    dismissBtn.className = 'oa-btn oa-dismiss';
    dismissBtn.textContent = 'Dismiss';
    dismissBtn.onclick = function () {
      if (bannerHost) {
        bannerHost.remove();
        bannerHost = null;
      }
    };
    box.appendChild(msg);
    box.appendChild(reloadBtn);
    box.appendChild(dismissBtn);
    shadow.appendChild(style);
    shadow.appendChild(box);
    (document.body || document.documentElement).appendChild(bannerHost);
  }

  const SOFT_MAX_FILES = 64;
  const SOFT_IMPORT_RE = /(?:\bfrom\s*|\bimport\s*\(?\s*)['"](\.{1,2}\/[^'"]+)['"]/g;
  let softEnabled = false;
  let softBaseline = null;
  let softChain = Promise.resolve();
  let softHandled = currentVersion;

  function softFetch(url) {
    return fetch(url, { credentials: 'omit', cache: 'no-store' }).then(function (res) {
      if (!res.ok) throw new Error('HTTP ' + res.status);
      return res.text();
    });
  }

  function softScope() {
    const p = location.pathname || '';
    const dir = p.endsWith('/') ? p : p.slice(0, p.lastIndexOf('/') + 1);
    if (basePath && dir.indexOf(basePath + '/') === 0) {
      return location.origin + dir;
    }
    return location.origin + basePath + '/';
  }

  function softInScope(url) {
    return url.indexOf(softScope()) === 0;
  }

  function softCollectScripts(entries) {
    const texts = Object.create(null);
    const queue = entries.slice();
    function next() {
      const url = queue.shift();
      if (url === undefined || Object.keys(texts).length >= SOFT_MAX_FILES) return Promise.resolve(texts);
      if (texts[url] !== undefined) return next();
      return softFetch(url).then(function (text) {
        texts[url] = text;
        let m;
        SOFT_IMPORT_RE.lastIndex = 0;
        while ((m = SOFT_IMPORT_RE.exec(text)) !== null) {
          const dep = new URL(m[1], url);
          dep.search = '';
          dep.hash = '';
          if (softInScope(dep.href)) queue.push(dep.href);
        }
        return next();
      });
    }
    return next();
  }

  function softSnapshot() {
    return softFetch(softScope()).then(function (html) {
      const doc = new DOMParser().parseFromString(html, 'text/html');
      const base = softScope();
      const styles = Array.prototype.map.call(doc.querySelectorAll('style'), function (el) { return el.textContent || ''; });
      const links = [];
      const scripts = [];
      doc.querySelectorAll('link[rel~="stylesheet"][href]').forEach(function (el) {
        const u = new URL(el.getAttribute('href'), base);
        if (softInScope(u.href)) links.push(u.origin + u.pathname);
      });
      doc.querySelectorAll('script[src]').forEach(function (el) {
        const u = new URL(el.getAttribute('src'), base);
        if (softInScope(u.href)) scripts.push(u.origin + u.pathname);
      });
      const shell = doc.documentElement.cloneNode(true);
      shell.querySelectorAll('style, link[rel~="stylesheet"], script[data-oa-version]').forEach(function (el) { el.remove(); });
      const snap = { shell: new XMLSerializer().serializeToString(shell), styles: styles, links: links, linkTexts: {}, scripts: {} };
      return Promise.all(links.map(function (u) {
        return softFetch(u).then(function (t) { snap.linkTexts[u] = t; });
      })).then(function () {
        return softCollectScripts(scripts);
      }).then(function (texts) {
        snap.scripts = texts;
        return snap;
      });
    });
  }

  function softTagLiveStyles(snap) {
    const live = document.querySelectorAll('style');
    if (live.length !== snap.styles.length) return;
    live.forEach(function (el, i) { el.setAttribute('data-oa-src-style', String(i)); });
  }

  function softDiff(prev, next) {
    if (prev.shell !== next.shell || prev.styles.length !== next.styles.length) return null;
    if (prev.links.join('\n') !== next.links.join('\n')) return null;
    const pk = Object.keys(prev.scripts);
    const nk = Object.keys(next.scripts);
    if (pk.length !== nk.length) return null;
    for (let i = 0; i < nk.length; i++) {
      if (prev.scripts[nk[i]] !== next.scripts[nk[i]]) return null;
    }
    const inline = [];
    next.styles.forEach(function (t, i) { if (t !== prev.styles[i]) inline.push(i); });
    const linked = next.links.filter(function (u) { return next.linkTexts[u] !== prev.linkTexts[u]; });
    return { inline: inline, linked: linked };
  }

  function softApplyInline(i, text) {
    const el = document.querySelector('style[data-oa-src-style="' + i + '"]');
    if (!el) return false;
    el.textContent = text;
    return true;
  }

  function softApplyLinked(url, version) {
    let applied = false;
    document.querySelectorAll('link[rel~="stylesheet"][href]').forEach(function (old) {
      const u = new URL(old.getAttribute('href'), softScope());
      if (u.origin + u.pathname !== url) return;
      applied = true;
      const fresh = old.cloneNode(false);
      fresh.setAttribute('href', u.origin + u.pathname + '?oa-v=' + version);
      fresh.onload = function () { old.remove(); };
      fresh.onerror = function () { fresh.remove(); };
      old.parentNode.insertBefore(fresh, old.nextSibling);
    });
    return applied;
  }

  function softUpdate(newVersion) {
    return softBaseline.then(function (prev) {
      return softSnapshot().then(function (next) {
        const diff = softDiff(prev, next);
        if (!diff) return legacyVersionUpdate(newVersion);
        let ok = true;
        diff.inline.forEach(function (i) { ok = softApplyInline(i, next.styles[i]) && ok; });
        diff.linked.forEach(function (u) { ok = softApplyLinked(u, newVersion) && ok; });
        if (!ok) return legacyVersionUpdate(newVersion);
        softBaseline = Promise.resolve(next);
        softHandled = newVersion;
      });
    });
  }

  function enableSoftReload() {
    if (softEnabled) return;
    softEnabled = true;
    softBaseline = softSnapshot();
    softBaseline.then(softTagLiveStyles, function () {});
  }

  function handleVersionUpdate(newVersion) {
    if (typeof newVersion !== 'number' || newVersion <= currentVersion) return;
    if (!softEnabled) {
      legacyVersionUpdate(newVersion);
      return;
    }
    if (newVersion <= softHandled) return;
    softChain = softChain.then(function () {
      return softUpdate(newVersion);
    }).catch(function () {
      legacyVersionUpdate(newVersion);
    });
  }

  function legacyVersionUpdate(newVersion) {
    if (!isDirty() && !userEdited) {
      requestHostReload();
      return;
    }
    if (!isDirty()) {
      requestHostReload();
      return;
    }
    showUpdateBanner(newVersion);
  }

  // 5a. Live DocumentDB change feed: the Host Shell relays the renderer WebSocket; filters
  //     (same operators as query().where) are evaluated here on documents already readable.
  const COLLECTION_RE = /^[a-zA-Z0-9][a-zA-Z0-9_-]{0,99}$/;
  const dbListeners = Object.create(null);

  // Pages of a multi-page artefact keep their DocumentDB collections and shared documents
  // apart: every name is transparently prefixed with "<page>--" (nothing on the root page).
  function scoped(name) {
    return dataPrefix + String(name == null ? '' : name);
  }
  function unscoped(name) {
    return dataPrefix && typeof name === 'string' && name.indexOf(dataPrefix) === 0 ? name.slice(dataPrefix.length) : name;
  }
  function unscopeDoc(d) {
    if (d && typeof d === 'object' && typeof d.collection === 'string') d.collection = unscoped(d.collection);
    return d;
  }
  function unscopeResult(r) {
    if (Array.isArray(r)) r.forEach(unscopeDoc);
    else if (r && Array.isArray(r.items)) r.items.forEach(unscopeDoc);
    else unscopeDoc(r);
    return r;
  }
  function unscopeStats(st) {
    if (dataPrefix && st && Array.isArray(st.collections)) {
      st.collections = st.collections
        .filter(function (c) { return c && typeof c.name === 'string' && c.name.indexOf(dataPrefix) === 0; })
        .map(function (c) { return Object.assign({}, c, { name: unscoped(c.name) }); });
    }
    return st;
  }

  function fieldValue(data, path) {
    let cur = data;
    const segs = String(path).split('.');
    for (let i = 0; i < segs.length; i++) {
      if (cur === null || typeof cur !== 'object' || !Object.prototype.hasOwnProperty.call(cur, segs[i])) return undefined;
      cur = cur[segs[i]];
    }
    return cur;
  }

  function jsonContains(a, b) {
    if (Array.isArray(b)) {
      return Array.isArray(a) && b.every(function (x) { return a.some(function (y) { return jsonContains(y, x); }); });
    }
    if (b !== null && typeof b === 'object') {
      return a !== null && typeof a === 'object' && !Array.isArray(a) &&
        Object.keys(b).every(function (k) { return Object.prototype.hasOwnProperty.call(a, k) && jsonContains(a[k], b[k]); });
    }
    return a === b;
  }

  function sameScalar(v, x) {
    return (typeof x === 'number' || typeof x === 'string' || typeof x === 'boolean') && typeof v === typeof x && v === x;
  }

  function matchOperator(v, op, x) {
    switch (op) {
      case '$eq': return x === null ? (v === undefined || v === null) : sameScalar(v, x);
      case '$ne': return x === null ? !(v === undefined || v === null) : !sameScalar(v, x);
      case '$gt': return typeof v === typeof x && (typeof x === 'number' || typeof x === 'string') && v > x;
      case '$gte': return typeof v === typeof x && (typeof x === 'number' || typeof x === 'string') && v >= x;
      case '$lt': return typeof v === typeof x && (typeof x === 'number' || typeof x === 'string') && v < x;
      case '$lte': return typeof v === typeof x && (typeof x === 'number' || typeof x === 'string') && v <= x;
      case '$in': return v !== undefined && Array.isArray(x) && x.some(function (c) { return sameScalar(v, c); });
      case '$nin': return v === undefined || !Array.isArray(x) || !x.some(function (c) { return sameScalar(v, c); });
      case '$exists': return x ? v !== undefined && v !== null : v === undefined || v === null;
      case '$contains':
        if (typeof x === 'string') {
          return (Array.isArray(v) && v.indexOf(x) >= 0) || (typeof v === 'string' && v.indexOf(x) >= 0);
        }
        if (x !== null && typeof x === 'object') return jsonContains(v, x);
        return Array.isArray(v) && v.some(function (e) { return e === x; });
      case '$icontains': {
        const needle = String(x).toLowerCase();
        if (typeof v === 'string') return v.toLowerCase().indexOf(needle) >= 0;
        return Array.isArray(v) && v.some(function (e) {
          return (typeof e === 'string' || typeof e === 'number' || typeof e === 'boolean') &&
            String(e).toLowerCase().indexOf(needle) >= 0;
        });
      }
      case '$prefix': return typeof v === 'string' && v.toLowerCase().indexOf(String(x).toLowerCase()) === 0;
      default: return false;
    }
  }

  function isOperatorMap(v) {
    return v !== null && typeof v === 'object' && !Array.isArray(v) &&
      Object.keys(v).some(function (k) { return k.charAt(0) === '$'; });
  }

  function matchWhere(where, doc) {
    if (!where || typeof where !== 'object') return true;
    return Object.keys(where).every(function (k) {
      const cond = where[k];
      if (k === '$and') return Array.isArray(cond) && cond.every(function (w) { return matchWhere(w, doc); });
      if (k === '$or') return Array.isArray(cond) && cond.some(function (w) { return matchWhere(w, doc); });
      if (k === '$not') return !matchWhere(cond, doc);
      const v = (k === 'created_at' || k === 'updated_at') ? doc[k] : fieldValue(doc.data, k);
      if (isOperatorMap(cond)) {
        return Object.keys(cond).every(function (op) { return matchOperator(v, op, cond[op]); });
      }
      if (cond !== null && typeof cond === 'object') return jsonContains(v, cond);
      return v === cond;
    });
  }

  function dispatchDocChange(msg) {
    const listeners = dbListeners[msg.collection];
    if (!listeners) return;
    listeners.slice().forEach(function (l) {
      let evt;
      if (msg.op === 'put' && msg.document) {
        evt = matchWhere(l.where, msg.document)
          ? { type: 'put', collection: unscoped(msg.collection), id: msg.id, document: unscopeDoc(Object.assign({}, msg.document)) }
          : { type: 'delete', collection: unscoped(msg.collection), id: msg.id, filtered: true };
      } else if (msg.op === 'delete') {
        evt = { type: 'delete', collection: unscoped(msg.collection), id: msg.id };
      } else {
        return;
      }
      try {
        l.cb(evt);
      } catch (err) {
        setTimeout(function () { throw err; });
      }
    });
  }

  function subscribe(collection, whereOrCb, maybeCb) {
    const cb = typeof whereOrCb === 'function' ? whereOrCb : maybeCb;
    const where = typeof whereOrCb === 'function' ? null : (whereOrCb || null);
    collection = scoped(collection);
    if (!COLLECTION_RE.test(collection)) throw new Error('artefactDB.subscribe: invalid collection name');
    if (typeof cb !== 'function') throw new Error('artefactDB.subscribe: a callback is required');
    if (!hasParentHost) throw new Error('Open this artefact through the host page (/a/' + artefactId + ') to use artefactDB.subscribe');
    const entry = { where: where, cb: cb };
    if (!dbListeners[collection]) {
      dbListeners[collection] = [];
      sendBridge({ type: 'oa:db:subscribe', collection: collection });
    }
    dbListeners[collection].push(entry);
    let active = true;
    return function unsubscribe() {
      if (!active) return;
      active = false;
      const list = dbListeners[collection];
      if (!list) return;
      const i = list.indexOf(entry);
      if (i >= 0) list.splice(i, 1);
      if (list.length === 0) {
        delete dbListeners[collection];
        sendBridge({ type: 'oa:db:unsubscribe', collection: collection });
      }
    };
  }

  // 5. Public Artefact SDKs (window.artefactDB & window.__artefact) routed strictly through Host Shell RPC
  window.artefactDB = Object.freeze({
    subscribe: subscribe,
    stats: function () {
      return rpcCall('db:stats', {}).then(unscopeStats);
    },
    list: function (collection, opts) {
      return rpcCall('db:list', { collection: scoped(collection), opts: opts || {} }).then(unscopeResult);
    },
    query: function (collection, spec) {
      return rpcCall('db:query', { collection: scoped(collection), spec: spec || {} }).then(unscopeResult);
    },
    get: function (collection, id) {
      return rpcCall('db:get', { collection: scoped(collection), id: id }).then(unscopeResult);
    },
    put: function (collection, id, data, expectedVersion) {
      return rpcCall('db:put', { collection: scoped(collection), id: id, data: data, expectedVersion: expectedVersion }).then(unscopeResult);
    },
    delete: function (collection, id) {
      return rpcCall('db:delete', { collection: scoped(collection), id: id });
    },
  });

  // 5a. Visitor files (window.artefactFiles): uploads go through the Host Shell, which
  //     re-validates and sends them to /_r/<id>/_files/*; the bytes are served back only
  //     from this origin at /t/<token>/_files/<id>. Buckets are page-scoped like collections.
  //     There is no live feed for files yet (no subscribe): poll list() instead.
  const FILE_ID_RE = /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/;

  function filesError(code, message) {
    const err = new Error(message);
    err.code = code;
    return err;
  }
  function fileURL(fileId) {
    if (typeof fileId !== 'string' || !FILE_ID_RE.test(fileId)) throw filesError('FILE_NOT_FOUND', 'invalid file id');
    return basePath + '/_files/' + fileId.toLowerCase();
  }
  function unscopeFile(f) {
    if (f && typeof f === 'object' && typeof f.id === 'string') {
      if (typeof f.bucket === 'string') f.bucket = unscoped(f.bucket);
      try { f.url = fileURL(f.id); } catch (_) {}
    }
    return f;
  }
  function unscopeFiles(r) {
    if (r && Array.isArray(r.items)) r.items.forEach(unscopeFile);
    return r;
  }
  function toArrayBuffer(data) {
    if (data instanceof ArrayBuffer) return Promise.resolve(data.slice(0));
    if (ArrayBuffer.isView(data)) return Promise.resolve(data.buffer.slice(data.byteOffset, data.byteOffset + data.byteLength));
    if (typeof Blob !== 'undefined' && data instanceof Blob) return data.arrayBuffer();
    return Promise.reject(filesError('INVALID_FILE', 'upload expects a File, Blob, ArrayBuffer or typed array'));
  }
  const DOWNLOAD_MAX_BYTES = 100 * 1024 * 1024;

  function transferDownload(buf, name, mimeHint) {
    if (buf.byteLength === 0) return;
    if (buf.byteLength > DOWNLOAD_MAX_BYTES) {
      throw filesError('FILE_TOO_LARGE', 'file exceeds the maximum download size');
    }
    const filename = typeof name === 'string' && name ? name : 'download';
    const mime = typeof mimeHint === 'string' && mimeHint ? mimeHint : 'application/octet-stream';
    // Transfer bytes to the Host Shell so the download runs from the app origin (Firefox
    // and WebKit block <a href="blob:..." download> inside iframes against frame-src).
    sendBridge({ type: 'oa:download', filename: filename, mime: mime, data: buf }, [buf]);
  }

  function sendDownload(data, name, mimeHint) {
    const filename = typeof name === 'string' && name ? name : 'download';
    const isBlob = typeof Blob !== 'undefined' && data instanceof Blob;
    const mime = typeof mimeHint === 'string' && mimeHint
      ? mimeHint
      : (isBlob && typeof data.type === 'string' && data.type ? data.type : 'application/octet-stream');
    if (hasParentHost && bridgePort) {
      return toArrayBuffer(data).then(function (buf) {
        transferDownload(buf, filename, mime);
      });
    }
    const blob = isBlob ? data : new Blob([data], { type: mime });
    saveExport(blob, filename);
    return Promise.resolve();
  }

  function downloadFile(fileId, name) {
    let href;
    try { href = fileURL(fileId); } catch (err) { return Promise.reject(err); }
    return fetch(href, { credentials: 'omit' }).then(function (res) {
      if (!res.ok) throw filesError(res.status === 404 ? 'FILE_NOT_FOUND' : 'DOWNLOAD_FAILED', 'download failed (' + res.status + ')');
      const filename = typeof name === 'string' && name ? name : 'file';
      const ct = res.headers.get('content-type') || '';
      if (hasParentHost && bridgePort) {
        return res.arrayBuffer().then(function (buf) {
          transferDownload(buf, filename, ct);
        });
      }
      return res.blob().then(function (blob) {
        saveExport(blob, filename);
      });
    });
  }

  window.artefactFiles = Object.freeze({
    upload: function (bucket, file, opts) {
      const name = opts && typeof opts.name === 'string' && opts.name ? opts.name
        : (file && typeof file.name === 'string' && file.name ? file.name : 'file');
      return toArrayBuffer(file).then(function (buf) {
        return rpcCall('files:upload', { bucket: scoped(bucket), name: name, data: buf }, [buf]);
      }).then(unscopeFile);
    },
    list: function (bucket, opts) {
      const o = opts || {};
      return rpcCall('files:list', { bucket: scoped(bucket), opts: { mine: !!o.mine, limit: o.limit, offset: o.offset } }).then(unscopeFiles);
    },
    get: function (bucket, fileId) {
      return rpcCall('files:get', { bucket: scoped(bucket), id: fileId }).then(unscopeFile);
    },
    url: fileURL,
    delete: function (bucket, fileId) {
      return rpcCall('files:delete', { bucket: scoped(bucket), id: fileId }).then(function () {});
    },
    download: downloadFile,
  });

  // 5b. Presence & ephemeral broadcast (never persisted). The Host Shell owns the roster
  //     and relays it; states and messages are capped at 4 KiB and rate limited server-side.
  const MAX_PRESENCE_PAYLOAD = 4096;
  const presenceState = { self: null, peers: [] };
  const presenceChangeCbs = [];
  const presenceMessageCbs = [];
  let pendingPresence;
  let presenceTimer = null;

  function payloadSize(v) {
    const s = JSON.stringify(v === undefined ? null : v);
    return typeof TextEncoder !== 'undefined' ? new TextEncoder().encode(s).length : s.length;
  }

  function copyPeer(p) {
    return Object.freeze({ id: p.id, user: p.user, name: p.name, color: p.color, anonymous: !!p.anonymous, state: p.state === undefined ? null : p.state });
  }

  function notifyPresence() {
    const list = presenceState.peers.map(copyPeer);
    presenceChangeCbs.slice().forEach(function (cb) {
      try { cb(list); } catch (err) { setTimeout(function () { throw err; }); }
    });
  }

  // Presence states and messages carry the page they come from, so the tabs of one page
  // never see the cursors or broadcasts of another page.
  const PAGE_KEY = '__oa_page';
  function pageWrap(key, v) {
    const out = {};
    out[PAGE_KEY] = pageSlug;
    out[key] = v === undefined ? null : v;
    return out;
  }
  function pageOf(v) {
    return v !== null && typeof v === 'object' && Object.prototype.hasOwnProperty.call(v, PAGE_KEY) ? v[PAGE_KEY] : null;
  }
  function samePage(v) {
    const p = pageOf(v);
    return p === null || p === pageSlug;
  }
  function pageUnwrap(key, v) {
    return pageOf(v) === null ? v : v[key];
  }
  function presencePeer(p) {
    return Object.assign({}, p, { state: pageUnwrap('state', p.state) });
  }
  let presenceRoster = [];
  function refreshPeers() {
    presenceState.peers = presenceRoster.filter(function (p) { return samePage(p.state); }).map(presencePeer);
    notifyPresence();
  }

  function onPresenceMessage(msg) {
    if (msg.type === 'oa:presence:peers') {
      presenceState.self = msg.self && typeof msg.self === 'object' ? copyPeer(presencePeer(msg.self)) : null;
      presenceRoster = Array.isArray(msg.peers) ? msg.peers.filter(function (p) { return p && typeof p.id === 'string'; }) : [];
      refreshPeers();
    } else if (msg.type === 'oa:presence:state') {
      const peer = presenceRoster.find(function (p) { return p.id === msg.id; });
      if (!peer) return;
      peer.state = msg.state;
      refreshPeers();
    } else if (msg.type === 'oa:presence:message') {
      if (!samePage(msg.data)) return;
      const from = presenceState.peers.find(function (p) { return p.id === msg.from; });
      const evt = { from: from ? copyPeer(from) : { id: msg.from }, data: pageUnwrap('data', msg.data) };
      presenceMessageCbs.slice().forEach(function (cb) {
        try { cb(evt); } catch (err) { setTimeout(function () { throw err; }); }
      });
    }
  }

  function addCallback(list, cb, initial) {
    if (typeof cb !== 'function') throw new Error('a callback is required');
    list.push(cb);
    if (initial) initial(cb);
    return function () {
      const i = list.indexOf(cb);
      if (i >= 0) list.splice(i, 1);
    };
  }

  const presence = Object.freeze({
    self: function () { return presenceState.self; },
    peers: function () { return presenceState.peers.map(copyPeer); },
    set: function (state) {
      const wrapped = pageWrap('state', state);
      if (payloadSize(wrapped) > MAX_PRESENCE_PAYLOAD) throw new Error('__artefact.presence.set: state exceeds 4 KiB');
      pendingPresence = wrapped;
      if (presenceTimer !== null) return;
      presenceTimer = setTimeout(function () {
        presenceTimer = null;
        sendBridge({ type: 'oa:presence:set', state: pendingPresence });
      }, 50);
    },
    send: function (data) {
      if (data === undefined) throw new Error('__artefact.presence.send: data is required');
      const wrapped = pageWrap('data', data);
      if (payloadSize(wrapped) > MAX_PRESENCE_PAYLOAD) throw new Error('__artefact.presence.send: data exceeds 4 KiB');
      sendBridge({ type: 'oa:presence:send', data: wrapped });
    },
    onChange: function (cb) {
      return addCallback(presenceChangeCbs, cb, function (fn) {
        const list = presenceState.peers.map(copyPeer);
        setTimeout(function () { fn(list); }, 0);
      });
    },
    onMessage: function (cb) {
      return addCallback(presenceMessageCbs, cb);
    },
  });

  // 5c. Shared Yjs documents: the server is a relay that stores an opaque, bounded update
  //     log per document and never parses it. Writers (contribute+) upload batched updates
  //     and compact the log into a snapshot when asked; read viewers only receive updates.
  const CRDT_MAX_UPDATE = 1 << 20;
  const CRDT_WRITE_ROLES = ['contribute', 'editor', 'owner'];
  const crdtDocs = Object.create(null);
  let yjsPromise = null;

  function loadYjs() {
    if (window.Y && typeof window.Y.Doc === 'function') return Promise.resolve(window.Y);
    if (yjsPromise) return yjsPromise;
    yjsPromise = new Promise(function (resolve, reject) {
      const el = document.createElement('script');
      el.src = '/_runtime/libs/yjs.min.js';
      el.async = true;
      el.onload = function () {
        if (window.Y && typeof window.Y.Doc === 'function') resolve(window.Y);
        else reject(new Error('__artefact.yjs: Yjs failed to initialise'));
      };
      el.onerror = function () {
        yjsPromise = null;
        reject(new Error('__artefact.yjs: could not load /_runtime/libs/yjs.min.js'));
      };
      (document.head || document.documentElement).appendChild(el);
    });
    return yjsPromise;
  }

  function bytesToB64(u8) {
    let bin = '';
    for (let i = 0; i < u8.length; i += 0x8000) {
      bin += String.fromCharCode.apply(null, u8.subarray(i, i + 0x8000));
    }
    return btoa(bin);
  }

  function b64ToBytes(b64) {
    const bin = atob(b64 || '');
    const out = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
    return out;
  }

  function createSharedDoc(Y, name, readOnly) {
    const REMOTE = { remote: true };
    const doc = new Y.Doc();
    const st = {
      lastSeq: 0, synced: false, readOnly: readOnly, destroyed: false,
      loading: null, again: false, buffer: [], pending: [], sending: false,
      flushTimer: null, compactTimer: null, compacting: false, backoff: 0,
      syncCbs: [], errorCbs: [],
    };

    function emitError(err) {
      st.errorCbs.slice().forEach(function (cb) {
        try { cb(err); } catch (e) { setTimeout(function () { throw e; }); }
      });
      if (st.errorCbs.length === 0) console.warn('[artefact] shared document "' + name + '":', err && err.message ? err.message : err);
    }

    function apply(b64) {
      Y.applyUpdate(doc, b64ToBytes(b64), REMOTE);
    }

    function onRemoteUpdate(evt) {
      if (st.destroyed) return;
      if (st.loading) { st.buffer.push(evt); return; }
      if (typeof evt.seq !== 'number' || evt.seq <= st.lastSeq) return;
      apply(evt.update);
      if (evt.seq === st.lastSeq + 1) st.lastSeq = evt.seq;
      else resync();
    }

    function resync() {
      if (st.destroyed) return Promise.resolve();
      if (st.loading) { st.again = true; return st.loading; }
      st.loading = rpcCall('crdt:load', { doc: name, since: st.lastSeq }).then(function (res) {
        Y.transact(doc, function () {
          if (res.snapshot) apply(res.snapshot);
          (res.updates || []).forEach(function (u) { apply(u.update); });
        }, REMOTE);
        st.lastSeq = res.head_seq || 0;
        if (res.compact) scheduleCompact();
        if (!st.synced) {
          st.synced = true;
          st.syncCbs.splice(0).forEach(function (cb) { try { cb(); } catch (e) { setTimeout(function () { throw e; }); } });
        }
      }).finally(function () {
        st.loading = null;
        const buffered = st.buffer.splice(0);
        buffered.forEach(onRemoteUpdate);
        if (st.again) { st.again = false; resync().catch(emitError); }
      });
      return st.loading;
    }

    function scheduleFlush(delay) {
      if (st.flushTimer !== null || st.sending || st.destroyed) return;
      st.flushTimer = setTimeout(function () { st.flushTimer = null; flush(); }, delay);
    }

    function nextBatch() {
      let size = 0;
      let n = 0;
      while (n < st.pending.length && (n === 0 || size + st.pending[n].length <= CRDT_MAX_UPDATE)) {
        size += st.pending[n].length;
        n++;
      }
      const merged = n === 1 ? st.pending[0] : Y.mergeUpdates(st.pending.slice(0, n));
      return { n: n, update: merged };
    }

    function flush() {
      if (st.sending || st.pending.length === 0) return Promise.resolve();
      if (st.readOnly) { st.pending = []; return Promise.resolve(); }
      const batch = nextBatch();
      if (batch.update.length > CRDT_MAX_UPDATE) {
        st.pending.splice(0, batch.n);
        emitError(new Error('a single change exceeds the 1 MiB update limit and was not shared'));
        return flush();
      }
      st.sending = true;
      return rpcCall('crdt:append', { doc: name, update: bytesToB64(batch.update) }).then(function (res) {
        st.pending.splice(0, batch.n);
        st.backoff = 0;
        if (res && res.compact) scheduleCompact();
      }, function (err) {
        if (err.code === 'CRDT_COMPACTION_REQUIRED') {
          st.backoff = 250;
          return resync().then(compact).catch(emitError);
        }
        if (err.status === 403) {
          st.readOnly = true;
          st.pending = [];
          emitError(err);
          return;
        }
        if (err.status === 429 || !err.status || err.status >= 500) {
          st.backoff = Math.min(Math.max(st.backoff * 2, 500), 15000);
          return;
        }
        st.pending.splice(0, batch.n);
        emitError(err);
      }).finally(function () {
        st.sending = false;
        if (st.pending.length > 0) scheduleFlush(st.backoff || 100);
      });
    }

    function scheduleCompact() {
      if (st.readOnly || st.compactTimer !== null || st.destroyed) return;
      st.compactTimer = setTimeout(function () { st.compactTimer = null; compact(); }, 200 + Math.floor(Math.random() * 800));
    }

    function compact() {
      if (st.readOnly || st.compacting || st.lastSeq <= 0) return Promise.resolve();
      st.compacting = true;
      return Promise.resolve(st.loading).then(function () {
        return rpcCall('crdt:compact', {
          doc: name,
          snapshot: bytesToB64(Y.encodeStateAsUpdate(doc)),
          upto_seq: st.lastSeq,
        });
      }).catch(function (err) {
        if (err.code !== 'CRDT_SNAPSHOT_STALE') emitError(err);
      }).finally(function () {
        st.compacting = false;
      });
    }

    function onLocalUpdate(update, origin) {
      if (origin === REMOTE || st.destroyed) return;
      if (st.readOnly) return;
      st.pending.push(update);
      scheduleFlush(100);
    }
    doc.on('update', onLocalUpdate);

    const handle = {
      onSubscribed: function () { resync().catch(emitError); },
      onUpdate: onRemoteUpdate,
      onResync: function () { resync().catch(emitError); },
    };
    crdtDocs[name] = handle;
    sendBridge({ type: 'oa:crdt:subscribe', doc: name });
    function onVisibilityChange() {
      if (document.visibilityState === 'hidden') flush();
    }
    document.addEventListener('visibilitychange', onVisibilityChange);

    const provider = Object.freeze({
      name: name,
      doc: doc,
      Y: Y,
      get synced() { return st.synced; },
      get readOnly() { return st.readOnly; },
      whenSynced: function () {
        if (st.synced) return Promise.resolve();
        return new Promise(function (resolve) { st.syncCbs.push(resolve); });
      },
      onError: function (cb) { return addCallback(st.errorCbs, cb); },
      flush: function () { return flush(); },
      destroy: function () {
        if (st.destroyed) return;
        flush();
        st.destroyed = true;
        if (st.flushTimer !== null) { clearTimeout(st.flushTimer); st.flushTimer = null; }
        if (st.compactTimer !== null) { clearTimeout(st.compactTimer); st.compactTimer = null; }
        document.removeEventListener('visibilitychange', onVisibilityChange);
        doc.off('update', onLocalUpdate);
        if (crdtDocs[name] === handle) delete crdtDocs[name];
        sendBridge({ type: 'oa:crdt:unsubscribe', doc: name });
      },
    });
    handle.provider = provider;
    return resync().then(function () { return provider; }, function (err) {
      provider.destroy();
      throw err;
    });
  }

  const crdtOpening = Object.create(null);
  function openSharedDoc(name) {
    name = scoped(name || '');
    if (!COLLECTION_RE.test(name)) return Promise.reject(new Error('__artefact.yjs: invalid document name'));
    if (!hasParentHost) return Promise.reject(new Error('Open this artefact through the host page (/a/' + artefactId + ') to use __artefact.yjs'));
    if (crdtDocs[name] && crdtDocs[name].provider) return Promise.resolve(crdtDocs[name].provider);
    if (crdtOpening[name]) return crdtOpening[name];
    crdtOpening[name] = Promise.all([loadYjs(), getUser().catch(function () { return { role: 'read' }; })]).then(function (r) {
      const role = r[1] && r[1].role;
      return createSharedDoc(r[0], name, CRDT_WRITE_ROLES.indexOf(role) < 0);
    }).finally(function () {
      delete crdtOpening[name];
    });
    return crdtOpening[name];
  }

  function onCRDTMessage(msg) {
    const h = crdtDocs[msg.doc];
    if (!h) return;
    if (msg.type === 'oa:crdt:subscribed') h.onSubscribed();
    else if (msg.type === 'oa:crdt:update' && typeof msg.update === 'string') h.onUpdate({ seq: msg.seq, update: msg.update });
    else if (msg.type === 'oa:crdt:resync') h.onResync();
  }

  // 5d. PDF/PPTX export. Nothing is loaded until an export runs: the Host Shell records it
  //     first (signed-in readers and above, rate limited per user, refused for anonymous
  //     sessions), then html2canvas-pro, jsPDF and pptxgenjs are imported from the platform
  //     CDN, the current page is captured in this frame and the resulting bytes are
  //     transferred over the authenticated MessageChannel to the Host Shell to trigger the
  //     download (Firefox and WebKit block <a href="blob:..." download> inside iframes
  //     against the parent's frame-src CSP). Decks (section.slide) give one page or slide
  //     per slide;
  //     any other page is cut into A4 portrait pages. .oa-no-print elements are blanked (the
  //     layout is kept), data-oa-export-ignore elements and the platform overlays left out.
  const EXPORT_LIBS = Object.freeze({
    html2canvas: 'html2canvas-pro@2.7.0/html2canvas-pro.mjs',
    jspdf: 'jspdf@4.2.1/jspdf.mjs',
    pptx: 'pptxgenjs@4.0.1/pptxgen.mjs',
  });
  const EXPORT_MAX_SIDE = 16384;
  const EXPORT_MAX_AREA = 48 * 1024 * 1024;
  const EXPORT_CHUNK_CSS = 8000;
  const EXPORT_MAX_PAGES = 150;
  const EXPORT_MAX_SLIDES = 150;
  const EXPORT_NAME_MAX = 120;
  const EXPORT_TICKET_RE = /^[A-Za-z0-9_-]{8,64}$/;
  const EXPORT_SLIDE_PT = 960;
  let exportBusy = false;

  function exportError(code, message) {
    const err = new Error(message);
    err.code = code;
    return err;
  }

  function exportLib(key) {
    let href;
    try {
      href = libURL(EXPORT_LIBS[key]);
    } catch (err) {
      return Promise.reject(exportError('EXPORT_UNAVAILABLE', err.message));
    }
    return import(href);
  }

  function exportSlides() {
    return Array.prototype.slice.call(document.querySelectorAll('section.slide'));
  }

  function exportIgnored(el) {
    if (!el || el.nodeType !== 1) return false;
    return el.hasAttribute('data-oa-annotations') || el.hasAttribute('data-oa-banner') || el.hasAttribute('data-oa-export-ignore');
  }

  function hideNoPrint(doc) {
    Array.prototype.forEach.call(doc.querySelectorAll('.oa-no-print'), function (el) {
      el.style.setProperty('visibility', 'hidden', 'important');
    });
  }

  function exportBackground() {
    const pick = function (el) {
      if (!el) return null;
      const c = getComputedStyle(el).backgroundColor;
      return c && c !== 'transparent' && !/^rgba\(.*,\s*0\)$/.test(c) ? c : null;
    };
    return pick(document.body) || pick(document.documentElement) || '#ffffff';
  }

  function exportScale(w, h) {
    const base = Math.min(2, Math.max(1, window.devicePixelRatio || 1));
    const fit = Math.min(EXPORT_MAX_SIDE / Math.max(w, 1), EXPORT_MAX_SIDE / Math.max(h, 1), Math.sqrt(EXPORT_MAX_AREA / Math.max(w * h, 1)));
    return Math.max(0.25, Math.min(base, fit));
  }

  function exportFileName(name, ext) {
    let base = Array.from(typeof name === 'string' ? name : '')
      .filter(function (ch) { return !/[\u0000-\u001f\u007f-\u009f‎‏‪-‮⁦-⁩<>:"/\\|?*]/.test(ch); })
      .join('').replace(/\s+/g, ' ').trim();
    if (base.toLowerCase().endsWith('.' + ext)) base = base.slice(0, -(ext.length + 1));
    base = Array.from(base).slice(0, EXPORT_NAME_MAX).join('').replace(/^\.+|\.+$/g, '').trim();
    return (base || 'artefact') + '.' + ext;
  }

  function exportSequence(items, fn) {
    return items.reduce(function (p, item, i) {
      return p.then(function () { return fn(item, i); });
    }, Promise.resolve());
  }

  function exportFontsReady() {
    try {
      return document.fonts && document.fonts.ready ? document.fonts.ready.catch(function () {}) : Promise.resolve();
    } catch (_) {
      return Promise.resolve();
    }
  }

  function exportCapture(h2c, el, opts) {
    return h2c(el, Object.assign({
      useCORS: true,
      logging: false,
      backgroundColor: exportBackground(),
      ignoreElements: exportIgnored,
    }, opts));
  }

  function prepareSlideClone(doc, clone, liveHidden) {
    const style = doc.createElement('style');
    style.textContent = '*,*::before,*::after{transition:none!important;animation:none!important}';
    (doc.head || doc.documentElement).appendChild(style);
    hideNoPrint(doc);
    clone.classList.add('active');
    clone.style.setProperty('transform', 'none', 'important');
    Array.prototype.forEach.call(clone.querySelectorAll('[data-step]'), function (step) {
      step.classList.add('revealed');
      step.style.setProperty('opacity', '1', 'important');
      step.style.setProperty('transform', 'none', 'important');
    });
    if (liveHidden) {
      Array.prototype.forEach.call(clone.querySelectorAll('svg, svg *'), function (el) {
        if (el.style) el.style.removeProperty('visibility');
      });
    }
    const view = doc.defaultView || window;
    for (let el = clone; el && el.nodeType === 1; el = el.parentElement) {
      const cs = view.getComputedStyle(el);
      if (cs.display === 'none') el.style.setProperty('display', 'block', 'important');
      if (cs.visibility !== 'visible') el.style.setProperty('visibility', 'visible', 'important');
      if (parseFloat(cs.opacity) < 1) el.style.setProperty('opacity', '1', 'important');
    }
  }

  function captureSlide(h2c, slide) {
    const r = slide.getBoundingClientRect();
    const scale = exportScale(Math.max(r.width, window.innerWidth), Math.max(r.height, window.innerHeight));
    const liveHidden = getComputedStyle(slide).visibility !== 'visible';
    return exportCapture(h2c, slide, {
      scale: scale,
      onclone: function (doc, clone) { prepareSlideClone(doc, clone, liveHidden); },
    });
  }

  function exportDeckPDF(h2c, JsPDF, slides) {
    let pdf = null;
    return exportSequence(slides, function (slide) {
      return captureSlide(h2c, slide).then(function (canvas) {
        const w = EXPORT_SLIDE_PT;
        const h = Math.max(1, Math.round(EXPORT_SLIDE_PT * canvas.height / Math.max(canvas.width, 1)));
        const orientation = w >= h ? 'landscape' : 'portrait';
        if (!pdf) pdf = new JsPDF({ orientation: orientation, unit: 'pt', format: [w, h], compress: true });
        else pdf.addPage([w, h], orientation);
        pdf.addImage(canvas, 'JPEG', 0, 0, w, h, undefined, 'FAST');
      });
    }).then(function () { return pdf.output('blob'); });
  }

  function exportPagePDF(h2c, JsPDF) {
    const root = document.documentElement;
    const body = document.body || root;
    const width = Math.max(root.scrollWidth, body.scrollWidth, root.clientWidth, 1);
    const height = Math.max(root.scrollHeight, body.scrollHeight, 1);
    const pageCss = Math.max(1, Math.round(width * 297 / 210));
    const pages = Math.min(EXPORT_MAX_PAGES, Math.ceil(height / pageCss));
    const total = Math.min(height, pages * pageCss);
    const chunkCss = pageCss * Math.max(1, Math.floor(EXPORT_CHUNK_CSS / pageCss));
    const scale = exportScale(width, Math.min(chunkCss, total));
    const bg = exportBackground();
    const pdf = new JsPDF({ orientation: 'portrait', unit: 'mm', format: 'a4', compress: true });
    const offsets = [];
    for (let y = 0; y < total; y += chunkCss) offsets.push(y);
    let first = true;
    return exportSequence(offsets, function (y) {
      const h = Math.min(chunkCss, total - y);
      return exportCapture(h2c, body, {
        scale: scale, x: 0, y: y, width: width, height: h, scrollX: 0, scrollY: 0,
        windowWidth: root.clientWidth || width, windowHeight: window.innerHeight, onclone: hideNoPrint,
      }).then(function (canvas) {
        for (let py = 0; py < h; py += pageCss) {
          const sliceCss = Math.min(pageCss, h - py);
          const slice = document.createElement('canvas');
          slice.width = canvas.width;
          slice.height = Math.max(1, Math.round(sliceCss * canvas.width / width));
          const ctx = slice.getContext('2d');
          ctx.fillStyle = bg;
          ctx.fillRect(0, 0, slice.width, slice.height);
          ctx.drawImage(canvas, 0, Math.round(py * canvas.width / width), canvas.width, slice.height, 0, 0, slice.width, slice.height);
          if (!first) pdf.addPage('a4', 'portrait');
          first = false;
          pdf.addImage(slice, 'JPEG', 0, 0, 210, sliceCss * 210 / width, undefined, 'FAST');
        }
      });
    }).then(function () { return pdf.output('blob'); });
  }

  function exportDeckPPTX(h2c, PptxGen, slides) {
    const pptx = new PptxGen();
    pptx.layout = 'LAYOUT_WIDE';
    pptx.title = String(document.title || '').slice(0, 200);
    const W = 13.333;
    const H = 7.5;
    return exportSequence(slides, function (slide) {
      return captureSlide(h2c, slide).then(function (canvas) {
        const ratio = canvas.width / Math.max(canvas.height, 1);
        let w = W;
        let h = W / ratio;
        if (h > H) { h = H; w = H * ratio; }
        const s = pptx.addSlide();
        s.addImage({ data: canvas.toDataURL('image/jpeg', 0.92), x: (W - w) / 2, y: (H - h) / 2, w: w, h: h });
        const notes = slide.getAttribute('data-notes');
        if (notes) s.addNotes(String(notes).slice(0, 10000));
      });
    }).then(function () { return pptx.write({ outputType: 'blob' }); });
  }

  function saveExport(blob, name) {
    const objURL = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = objURL;
    a.download = name;
    a.rel = 'noopener';
    a.style.display = 'none';
    a.setAttribute('data-oa-export-ignore', '1');
    (document.body || document.documentElement).appendChild(a);
    a.click();
    a.remove();
    setTimeout(function () { URL.revokeObjectURL(objURL); }, 60000);
  }

  function runExport(format, filename, transferToHost) {
    if (format !== 'pdf' && format !== 'pptx') return Promise.reject(exportError('INVALID_ARGUMENT', "export format must be 'pdf' or 'pptx'"));
    if (exportBusy) return Promise.reject(exportError('EXPORT_BUSY', 'an export is already running'));
    exportBusy = true;
    const slides = exportSlides().slice(0, EXPORT_MAX_SLIDES);
    const job = format === 'pptx'
      ? (slides.length
        ? Promise.all([exportLib('html2canvas'), exportLib('pptx'), exportFontsReady()]).then(function (m) {
          return exportDeckPPTX(m[0].default || m[0].html2canvas, m[1].default, slides);
        })
        : Promise.reject(exportError('PPTX_UNAVAILABLE', 'PowerPoint export needs a slide deck (section.slide elements)')))
      : Promise.all([exportLib('html2canvas'), exportLib('jspdf'), exportFontsReady()]).then(function (m) {
        const h2c = m[0].default || m[0].html2canvas;
        const JsPDF = m[1].jsPDF || m[1].default;
        return slides.length ? exportDeckPDF(h2c, JsPDF, slides) : exportPagePDF(h2c, JsPDF);
      });
    return job.then(function (blob) {
      const name = exportFileName(filename, format);
      if (transferToHost) {
        return blob.arrayBuffer().then(function (buf) {
          exportBusy = false;
          return { format: format, filename: name, data: buf };
        });
      }
      saveExport(blob, name);
      exportBusy = false;
      return { format: format, filename: name };
    }).catch(function (err) {
      exportBusy = false;
      throw err && err.code ? err : exportError('EXPORT_FAILED', 'export failed: ' + ((err && err.message) || String(err)));
    });
  }

  function reportExport(ticket, err, data) {
    if (typeof ticket !== 'string' || !EXPORT_TICKET_RE.test(ticket)) return;
    const msg = {
      type: 'oa:export:result',
      ticket: ticket,
      ok: !err,
      error: err ? { code: String(err.code || 'EXPORT_FAILED').slice(0, 64), message: String(err.message || 'export failed').slice(0, 300) } : null,
    };
    const transfer = [];
    if (!err && data instanceof ArrayBuffer) {
      msg.data = data;
      transfer.push(data);
    }
    sendBridge(msg, transfer);
  }

  function exportFromSDK(format) {
    if (format !== 'pdf' && format !== 'pptx') return Promise.reject(exportError('INVALID_ARGUMENT', "export format must be 'pdf' or 'pptx'"));
    if (exportBusy) return Promise.reject(exportError('EXPORT_BUSY', 'an export is already running'));
    return rpcCall('export:start', { format: format, slides: exportSlides().length }).then(function (res) {
      if (res && res.mode === 'server') return { format: format, filename: typeof res.filename === 'string' ? res.filename : '' };
      const ticket = res && res.ticket;
      const transferToHost = typeof ticket === 'string' && EXPORT_TICKET_RE.test(ticket) && Boolean(hasParentHost && bridgePort);
      return runExport(format, res && res.filename, transferToHost).then(function (done) {
        reportExport(ticket, null, done.data);
        return { format: done.format, filename: done.filename };
      }, function (err) {
        reportExport(ticket, err);
        throw err;
      });
    });
  }

  function onExportRun(msg) {
    if (typeof msg.ticket !== 'string' || !EXPORT_TICKET_RE.test(msg.ticket)) return;
    runExport(msg.format, msg.filename, true).then(function (done) {
      reportExport(msg.ticket, null, done.data);
    }, function (err) {
      reportExport(msg.ticket, err);
    });
  }

  function reportExportInfo() {
    sendBridge({ type: 'oa:export:info', slides: Math.min(exportSlides().length, EXPORT_MAX_SLIDES) });
  }

  let cachedUserPromise = null;
  function getUser(forceRefresh) {
    if (!forceRefresh && cachedUserPromise) return cachedUserPromise;
    cachedUserPromise = rpcCall('auth:me', {}).catch(function (err) {
      cachedUserPromise = null;
      throw err;
    });
    return cachedUserPromise;
  }

  // Effective user theme, pushed by the Host Shell over the authenticated port.
  // Informational only: no capability is granted and no new RPC is exposed.
  let currentTheme = null;
  const themeCbs = [];

  window.__artefact = Object.freeze({
    version: currentVersion,
    artefactId: artefactId,
    basePath: basePath,
    page: pageSlug,
    isDirty: isDirty,
    setDirty: function (v) {
      manualDirty = Boolean(v);
      if (!isDirty() && pendingVersion !== null) {
        requestHostReload();
      }
    },
    reload: requestHostReload,
    getUser: getUser,
    presence: presence,
    yjs: openSharedDoc,
    cdn: cdnBase,
    lib: libURL,
    export: exportFromSDK,
    download: function (data, name) { return sendDownload(data, name); },
    get theme() { return currentTheme; },
    onThemeChange: function (cb) {
      return addCallback(themeCbs, cb, function (fn) {
        setTimeout(function () { fn(currentTheme); }, 0);
      });
    },
  });

  // 6. Localized Comment Annotations Overlay (Shadow DOM, zero CSS leak — Pin Anywhere, Text, HTML Tag + Inline Popover)
  let annotateMode = 'off'; // 'off' | 'pin' | 'text' | 'element'
  let syncedComments = [];
  let activeCommentId = null;
  let openPopoverId = null;
  let draftPinAnchor = null;
  let pulsingCommentId = null;
  let pulseTimer = null;
  let rafPending = false;
  let hoveredEl = null;

  let overlayHost = null;
  let overlayShadow = null;
  let pinsLayer = null;
  let popoverEl = null;
  let pinGhost = null;
  let hoverBox = null;
  let hoverTag = null;
  let selBtn = null;
  let pendingSelAnchor = null;

  function cssEscapeSafe(val) {
    if (typeof CSS !== 'undefined' && typeof CSS.escape === 'function') {
      return CSS.escape(val);
    }
    return String(val).replace(/[^a-zA-Z0-9_-]/g, '\\$&');
  }

  function buildSelector(el) {
    if (!el || el.nodeType !== 1 || el === document.body || el === document.documentElement) {
      return 'body';
    }
    if (el.id) {
      const idSel = '#' + cssEscapeSafe(el.id);
      try {
        if (document.querySelectorAll(idSel).length === 1) return idSel;
      } catch (_) {}
    }
    const parts = [];
    let cur = el;
    let depth = 0;
    while (cur && cur.nodeType === 1 && cur !== document.body && depth < 6) {
      const tag = cur.tagName.toLowerCase();
      if (cur.id) {
        const idSel = '#' + cssEscapeSafe(cur.id);
        try {
          if (document.querySelectorAll(idSel).length === 1) {
            parts.unshift(idSel);
            break;
          }
        } catch (_) {}
      }
      let nth = 1;
      let sib = cur.previousElementSibling;
      while (sib) {
        if (sib.tagName === cur.tagName) nth++;
        sib = sib.previousElementSibling;
      }
      let sameTagCount = nth;
      sib = cur.nextElementSibling;
      while (sib) {
        if (sib.tagName === cur.tagName) { sameTagCount++; break; }
        sib = sib.nextElementSibling;
      }
      parts.unshift(sameTagCount > 1 ? tag + ':nth-of-type(' + nth + ')' : tag);
      cur = cur.parentElement;
      depth++;
    }
    return parts.join(' > ') || 'body';
  }

  function formatElementBadge(el) {
    if (!el || el.nodeType !== 1) return '';
    let label = '<' + el.tagName.toLowerCase();
    if (el.id) label += '#' + el.id;
    if (el.className && typeof el.className === 'string') {
      const cls = el.className.trim().split(/\s+/).filter(Boolean).slice(0, 2);
      if (cls.length) label += '.' + cls.join('.');
    }
    return label + '>';
  }

  function ensureOverlay() {
    if (overlayHost && overlayHost.isConnected) return;
    overlayHost = document.createElement('div');
    overlayHost.setAttribute('data-oa-annotations', '1');
    overlayHost.style.cssText = 'position:fixed;inset:0;pointer-events:none;z-index:2147483646;';
    overlayShadow = overlayHost.attachShadow({ mode: 'open' });
    const style = document.createElement('style');
    style.textContent =
      '.oa-layer{position:fixed;inset:0;pointer-events:none;font-family:system-ui,-apple-system,sans-serif;}' +
      '.oa-hl{position:fixed;background:rgba(251,191,36,0.28);border-bottom:2px solid rgba(245,158,11,0.9);border-radius:3px;pointer-events:none;transition:background .15s;}' +
      '.oa-hl.active{background:rgba(99,102,241,0.28);border-bottom:2px solid #6366f1;box-shadow:0 0 0 2px rgba(99,102,241,0.35);}' +
      '.oa-hl.el-box{background:rgba(99,102,241,0.10);border:2px solid rgba(99,102,241,0.75);border-radius:6px;}' +
      '.oa-hl.pulse{animation:oa-pulse 0.8s ease-in-out 2;}' +
      '@keyframes oa-pulse{0%,100%{box-shadow:0 0 0 2px rgba(99,102,241,0.35);}50%{box-shadow:0 0 0 8px rgba(99,102,241,0.55);}}' +
      '.oa-pin{position:fixed;pointer-events:auto;min-width:22px;height:22px;padding:0 5px;border-radius:999px;border:2px solid #fff;' +
      'background:#f59e0b;color:#111827;font-size:11px;font-weight:700;display:flex;align-items:center;justify-content:center;' +
      'box-shadow:0 3px 10px rgba(0,0,0,0.35);cursor:pointer;transform:translate(-50%,-50%);transition:transform .12s,background .12s;}' +
      '.oa-pin:hover{transform:translate(-50%,-50%) scale(1.14);}' +
      '.oa-pin.active{background:#6366f1;color:#fff;transform:translate(-50%,-50%) scale(1.16);z-index:2;}' +
      '.oa-pin.resolved{background:#10b981;color:#fff;opacity:0.8;}' +
      '.oa-pin.draft{background:#ec4899;color:#fff;animation:oa-pulse 1s ease-in-out infinite;z-index:3;}' +
      '.oa-pin-ghost{position:fixed;pointer-events:none;display:none;align-items:center;gap:5px;padding:3px 9px;' +
      'border-radius:999px;background:#4f46e5;color:#fff;font-size:11px;font-weight:600;border:2px solid #fff;' +
      'box-shadow:0 6px 18px rgba(0,0,0,0.35);transform:translate(10px,-14px);white-space:nowrap;z-index:4;}' +
      '.oa-popover{position:fixed;pointer-events:auto;display:none;width:270px;max-width:calc(100vw - 24px);' +
      'background:#0f172a;color:#f8fafc;border:1px solid #334155;border-radius:12px;padding:11px 13px;' +
      'box-shadow:0 16px 40px rgba(0,0,0,0.45);font-size:12.5px;line-height:1.45;z-index:5;}' +
      '.oa-pop-head{display:flex;align-items:center;justify-content:space-between;gap:8px;margin-bottom:6px;}' +
      '.oa-pop-author{font-weight:700;font-size:12px;color:#e2e8f0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;}' +
      '.oa-pop-close{background:transparent;border:0;color:#94a3b8;cursor:pointer;font-size:15px;line-height:1;padding:0 3px;}' +
      '.oa-pop-close:hover{color:#fff;}' +
      '.oa-pop-anchor{font-size:11px;color:#a5b4fc;background:rgba(99,102,241,0.14);border:1px solid rgba(99,102,241,0.28);' +
      'border-radius:6px;padding:3px 7px;margin-bottom:6px;word-break:break-word;}' +
      '.oa-pop-body{color:#f1f5f9;white-space:pre-wrap;word-break:break-word;margin:0 0 8px;}' +
      '.oa-pop-foot{display:flex;justify-content:flex-end;}' +
      '.oa-pop-btn{background:#4f46e5;color:#fff;border:0;border-radius:6px;padding:4px 9px;font-size:11px;font-weight:600;cursor:pointer;}' +
      '.oa-pop-btn:hover{background:#4338ca;}' +
      '.oa-hover{position:fixed;border:2px solid #6366f1;background:rgba(99,102,241,0.10);border-radius:4px;pointer-events:none;display:none;}' +
      '.oa-hover-tag{position:fixed;background:#4f46e5;color:#fff;font-size:11px;font-weight:600;padding:2px 7px;border-radius:5px;' +
      'font-family:ui-monospace,SFMono-Regular,monospace;box-shadow:0 4px 12px rgba(0,0,0,0.3);pointer-events:none;display:none;white-space:nowrap;}' +
      '.oa-sel-btn{position:fixed;pointer-events:auto;display:none;align-items:center;gap:6px;background:#4f46e5;color:#fff;' +
      'border:1px solid rgba(255,255,255,0.22);border-radius:8px;padding:6px 11px;font-size:12px;font-weight:600;cursor:pointer;' +
      'box-shadow:0 8px 24px rgba(0,0,0,0.38);transform:translate(-50%,-100%);}' +
      '.oa-sel-btn:hover{background:#4338ca;}';
    overlayShadow.appendChild(style);
    pinsLayer = document.createElement('div');
    pinsLayer.className = 'oa-layer';
    overlayShadow.appendChild(pinsLayer);

    popoverEl = document.createElement('div');
    popoverEl.className = 'oa-popover';
    popoverEl.setAttribute('data-oa-popover', '1');
    overlayShadow.appendChild(popoverEl);

    pinGhost = document.createElement('div');
    pinGhost.className = 'oa-pin-ghost';
    pinGhost.textContent = '+ Comment here';
    overlayShadow.appendChild(pinGhost);

    hoverBox = document.createElement('div');
    hoverBox.className = 'oa-hover';
    overlayShadow.appendChild(hoverBox);

    hoverTag = document.createElement('div');
    hoverTag.className = 'oa-hover-tag';
    overlayShadow.appendChild(hoverTag);

    selBtn = document.createElement('button');
    selBtn.type = 'button';
    selBtn.className = 'oa-sel-btn';
    selBtn.textContent = 'Comment on selection';
    selBtn.addEventListener('mousedown', function (e) {
      e.preventDefault();
      e.stopPropagation();
    });
    selBtn.addEventListener('click', function (e) {
      e.preventDefault();
      e.stopPropagation();
      if (pendingSelAnchor) {
        sendBridge({ type: 'oa:annotations:draft', artefactId: artefactId, anchorData: pendingSelAnchor });
        hideSelectionButton();
        try { window.getSelection().removeAllRanges(); } catch (_) {}
      }
    });
    overlayShadow.appendChild(selBtn);
    (document.body || document.documentElement).appendChild(overlayHost);
  }

  function hideSelectionButton() {
    pendingSelAnchor = null;
    if (selBtn) selBtn.style.display = 'none';
  }

  function hideHover() {
    hoveredEl = null;
    if (hoverBox) hoverBox.style.display = 'none';
    if (hoverTag) hoverTag.style.display = 'none';
    if (pinGhost) pinGhost.style.display = 'none';
  }

  function hidePopover() {
    openPopoverId = null;
    if (popoverEl) popoverEl.style.display = 'none';
  }

  function renderInlinePopover(c, pinX, pinY) {
    if (!popoverEl || !c) return;
    popoverEl.innerHTML = '';
    const head = document.createElement('div');
    head.className = 'oa-pop-head';
    const author = document.createElement('span');
    author.className = 'oa-pop-author';
    author.textContent = '#' + (c.index || '') + ' · ' + (c.authorName || 'User');
    const closeBtn = document.createElement('button');
    closeBtn.type = 'button';
    closeBtn.className = 'oa-pop-close';
    closeBtn.textContent = '\u00d7';
    closeBtn.onclick = function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      hidePopover();
    };
    head.append(author, closeBtn);
    popoverEl.appendChild(head);

    if (c.anchor) {
      const anc = document.createElement('div');
      anc.className = 'oa-pop-anchor';
      anc.textContent = c.anchor;
      popoverEl.appendChild(anc);
    }

    const body = document.createElement('p');
    body.className = 'oa-pop-body';
    body.textContent = c.body || '';
    popoverEl.appendChild(body);

    const foot = document.createElement('div');
    foot.className = 'oa-pop-foot';
    const openBtn = document.createElement('button');
    openBtn.type = 'button';
    openBtn.className = 'oa-pop-btn';
    openBtn.textContent = 'Open thread';
    openBtn.onclick = function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      sendBridge({ type: 'oa:annotations:select', artefactId: artefactId, id: c.id });
    };
    foot.appendChild(openBtn);
    popoverEl.appendChild(foot);

    const popW = 276;
    const left = pinX + 18 + popW > window.innerWidth ? Math.max(12, pinX - popW - 14) : Math.max(12, pinX + 16);
    const top = Math.min(window.innerHeight - 160, Math.max(12, pinY - 14));
    popoverEl.style.left = left + 'px';
    popoverEl.style.top = top + 'px';
    popoverEl.style.display = 'block';
  }

  function searchQuoteInRoot(root, quote, prefix, suffix) {
    if (!root) return null;
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, null);
    const nodes = [];
    let full = '';
    let n;
    while ((n = walker.nextNode())) {
      if (!n.nodeValue) continue;
      const p = n.parentElement;
      if (!p || p.tagName === 'SCRIPT' || p.tagName === 'STYLE' || p.hasAttribute('data-oa-annotations')) continue;
      const start = full.length;
      full += n.nodeValue;
      nodes.push({ node: n, start: start, end: full.length });
    }
    if (!full) return null;

    let bestIdx = -1;
    let bestScore = -1;
    let from = 0;
    while (from <= full.length) {
      const idx = full.indexOf(quote, from);
      if (idx === -1) break;
      let score = 0;
      if (prefix && full.slice(Math.max(0, idx - prefix.length), idx).indexOf(prefix.slice(-12)) !== -1) score += 2;
      if (suffix && full.slice(idx + quote.length, idx + quote.length + suffix.length).indexOf(suffix.slice(0, 12)) !== -1) score += 2;
      if (score > bestScore) {
        bestScore = score;
        bestIdx = idx;
      }
      from = idx + 1;
    }
    if (bestIdx === -1) return null;
    const endIdx = bestIdx + quote.length;
    let startNode = null, startOff = 0, endNode = null, endOff = 0;
    for (let i = 0; i < nodes.length; i++) {
      const item = nodes[i];
      if (!startNode && bestIdx >= item.start && bestIdx < item.end) {
        startNode = item.node;
        startOff = bestIdx - item.start;
      }
      if (endIdx > item.start && endIdx <= item.end) {
        endNode = item.node;
        endOff = endIdx - item.start;
        break;
      }
    }
    if (!startNode || !endNode) return null;
    try {
      const r = document.createRange();
      r.setStart(startNode, startOff);
      r.setEnd(endNode, endOff);
      return r;
    } catch (_) {
      return null;
    }
  }

  function findTextRange(anchor) {
    if (!anchor || !anchor.quote) return null;
    const quote = anchor.quote.trim();
    if (!quote) return null;
    let root = null;
    if (anchor.selector) {
      try { root = document.querySelector(anchor.selector); } catch (_) {}
    }
    const range = searchQuoteInRoot(root || document.body, quote, anchor.prefix || '', anchor.suffix || '');
    if (range) return range;
    if (root && root !== document.body) {
      return searchQuoteInRoot(document.body, quote, anchor.prefix || '', anchor.suffix || '');
    }
    return null;
  }

  function resolveAnchorVisual(anchor) {
    if (!anchor) return null;
    if (anchor.kind === 'point' && typeof anchor.x_pct === 'number' && typeof anchor.y_pct === 'number') {
      const docW = Math.max(document.documentElement.scrollWidth, window.innerWidth, 1);
      const docH = Math.max(document.documentElement.scrollHeight, window.innerHeight, 1);
      const pageX = (anchor.x_pct / 100) * docW;
      const pageY = (anchor.y_pct / 100) * docH;
      return {
        isElement: false,
        rects: [],
        pinX: pageX - window.scrollX,
        pinY: pageY - window.scrollY,
        scrollFn: function () {
          window.scrollTo({ top: Math.max(0, pageY - window.innerHeight / 2), behavior: 'smooth' });
        },
      };
    }
    if (anchor.kind === 'text' && anchor.quote) {
      const range = findTextRange(anchor);
      if (range) {
        const rects = Array.from(range.getClientRects()).filter(function (rc) { return rc.width > 0 && rc.height > 0; });
        if (rects.length > 0) {
          const first = rects[0];
          return {
            isElement: false,
            rects: rects,
            pinX: Math.min(window.innerWidth - 16, first.right + 4),
            pinY: Math.max(16, first.top),
            scrollFn: function () {
              const el = range.startContainer.nodeType === 1 ? range.startContainer : range.startContainer.parentElement;
              if (el && el.scrollIntoView) el.scrollIntoView({ behavior: 'smooth', block: 'center' });
            },
          };
        }
      }
    }
    if (anchor.selector) {
      let el = null;
      try { el = document.querySelector(anchor.selector); } catch (_) {}
      if (el) {
        const rc = el.getBoundingClientRect();
        if (rc.width > 0 || rc.height > 0) {
          return {
            isElement: true,
            rects: [rc],
            pinX: Math.min(window.innerWidth - 16, Math.max(16, rc.right - 6)),
            pinY: Math.max(16, rc.top + 6),
            scrollFn: function () {
              if (el.scrollIntoView) el.scrollIntoView({ behavior: 'smooth', block: 'center' });
            },
          };
        }
      }
    }
    if (typeof anchor.x_pct === 'number' && typeof anchor.y_pct === 'number') {
      const docW = Math.max(document.documentElement.scrollWidth, window.innerWidth);
      const docH = Math.max(document.documentElement.scrollHeight, window.innerHeight);
      const pageX = (anchor.x_pct / 100) * docW;
      const pageY = (anchor.y_pct / 100) * docH;
      return {
        isElement: false,
        rects: [],
        pinX: pageX - window.scrollX,
        pinY: pageY - window.scrollY,
        scrollFn: function () {
          window.scrollTo({ top: Math.max(0, pageY - window.innerHeight / 2), behavior: 'smooth' });
        },
      };
    }
    return null;
  }

  function renderPins() {
    rafPending = false;
    if (!syncedComments.length && !draftPinAnchor) {
      if (pinsLayer) pinsLayer.innerHTML = '';
      hidePopover();
      return;
    }
    ensureOverlay();
    pinsLayer.innerHTML = '';

    let popoverTarget = null;
    for (let i = 0; i < syncedComments.length; i++) {
      const c = syncedComments[i];
      if (!c || !c.anchorData) continue;
      const isActive = c.id === activeCommentId;
      if (c.resolved && !isActive) continue;
      const vis = resolveAnchorVisual(c.anchorData);
      if (!vis) continue;

      const isPulsing = c.id === pulsingCommentId;
      for (let r = 0; r < vis.rects.length; r++) {
        const rc = vis.rects[r];
        if (vis.isElement && !isActive && !isPulsing) continue;
        const hl = document.createElement('div');
        hl.className = 'oa-hl' + (vis.isElement ? ' el-box' : '') + (isActive ? ' active' : '') + (isPulsing ? ' pulse' : '');
        hl.style.left = rc.left + 'px';
        hl.style.top = rc.top + 'px';
        hl.style.width = rc.width + 'px';
        hl.style.height = rc.height + 'px';
        pinsLayer.appendChild(hl);
      }

      const pin = document.createElement('button');
      pin.type = 'button';
      pin.className = 'oa-pin' + (isActive ? ' active' : '') + (c.resolved ? ' resolved' : '');
      pin.textContent = String(c.index || (i + 1));
      pin.title = (c.authorName ? c.authorName + ': ' : '') + (c.body || '');
      pin.style.left = vis.pinX + 'px';
      pin.style.top = vis.pinY + 'px';
      (function (commentObj) {
        pin.addEventListener('click', function (ev) {
          ev.preventDefault();
          ev.stopPropagation();
          activeCommentId = commentObj.id;
          openPopoverId = openPopoverId === commentObj.id ? null : commentObj.id;
          renderPins();
          sendBridge({ type: 'oa:annotations:select', artefactId: artefactId, id: commentObj.id });
        });
      })(c);
      pinsLayer.appendChild(pin);

      if (c.id === openPopoverId) {
        popoverTarget = { comment: c, pinX: vis.pinX, pinY: vis.pinY };
      }
    }

    if (draftPinAnchor) {
      const dvis = resolveAnchorVisual(draftPinAnchor);
      if (dvis) {
        const dpin = document.createElement('div');
        dpin.className = 'oa-pin draft';
        dpin.textContent = '+';
        dpin.style.left = dvis.pinX + 'px';
        dpin.style.top = dvis.pinY + 'px';
        pinsLayer.appendChild(dpin);
      }
    }

    if (popoverTarget) {
      renderInlinePopover(popoverTarget.comment, popoverTarget.pinX, popoverTarget.pinY);
    } else if (popoverEl) {
      popoverEl.style.display = 'none';
    }
  }

  function scheduleRenderPins() {
    if (rafPending) return;
    rafPending = true;
    requestAnimationFrame(renderPins);
  }

  function captureTextSelection() {
    if (annotateMode !== 'text') {
      hideSelectionButton();
      return;
    }
    const sel = window.getSelection();
    if (!sel || sel.isCollapsed || sel.rangeCount === 0) {
      hideSelectionButton();
      return;
    }
    const quote = sel.toString().trim();
    if (!quote || quote.length > 300) {
      hideSelectionButton();
      return;
    }
    const range = sel.getRangeAt(0);
    const rect = range.getBoundingClientRect();
    if (rect.width === 0 && rect.height === 0) {
      hideSelectionButton();
      return;
    }
    const containerEl = range.commonAncestorContainer.nodeType === 1
      ? range.commonAncestorContainer
      : range.commonAncestorContainer.parentElement;
    const selector = buildSelector(containerEl);
    const tag = containerEl && containerEl.tagName ? containerEl.tagName.toLowerCase() : '';
    let prefix = '';
    let suffix = '';
    try {
      const txt = (containerEl && containerEl.textContent) || '';
      const idx = txt.indexOf(quote);
      if (idx >= 0) {
        prefix = txt.slice(Math.max(0, idx - 32), idx);
        suffix = txt.slice(idx + quote.length, idx + quote.length + 32);
      }
    } catch (_) {}
    const docW = Math.max(document.documentElement.scrollWidth, window.innerWidth, 1);
    const docH = Math.max(document.documentElement.scrollHeight, window.innerHeight, 1);
    pendingSelAnchor = {
      kind: 'text',
      quote: quote,
      prefix: prefix,
      suffix: suffix,
      selector: selector,
      tag: tag,
      x_pct: Math.min(100, Math.max(0, Math.round(((rect.left + rect.width / 2 + window.scrollX) / docW) * 1000) / 10)),
      y_pct: Math.min(100, Math.max(0, Math.round(((rect.top + window.scrollY) / docH) * 1000) / 10)),
    };
    ensureOverlay();
    selBtn.style.left = Math.min(window.innerWidth - 90, Math.max(90, rect.left + rect.width / 2)) + 'px';
    selBtn.style.top = Math.max(42, rect.top - 8) + 'px';
    selBtn.style.display = 'inline-flex';
  }

  document.addEventListener('mouseup', function () {
    if (annotateMode === 'text') setTimeout(captureTextSelection, 10);
  }, true);
  document.addEventListener('keyup', function () {
    if (annotateMode === 'text') setTimeout(captureTextSelection, 10);
  }, true);

  document.addEventListener('mousemove', function (e) {
    if (annotateMode === 'pin') {
      ensureOverlay();
      if (pinGhost) {
        pinGhost.style.display = 'inline-flex';
        pinGhost.style.left = Math.min(window.innerWidth - 140, Math.max(8, e.clientX)) + 'px';
        pinGhost.style.top = Math.max(24, e.clientY) + 'px';
      }
      return;
    }
    if (annotateMode !== 'element') return;
    const el = document.elementFromPoint(e.clientX, e.clientY);
    if (!el || el === overlayHost || el === document.documentElement || el === document.body) {
      hideHover();
      return;
    }
    hoveredEl = el;
    ensureOverlay();
    const rc = el.getBoundingClientRect();
    hoverBox.style.display = 'block';
    hoverBox.style.left = rc.left + 'px';
    hoverBox.style.top = rc.top + 'px';
    hoverBox.style.width = rc.width + 'px';
    hoverBox.style.height = rc.height + 'px';

    hoverTag.textContent = formatElementBadge(el);
    hoverTag.style.display = 'block';
    hoverTag.style.left = Math.max(4, Math.min(window.innerWidth - 180, rc.left)) + 'px';
    hoverTag.style.top = Math.max(4, rc.top > 28 ? rc.top - 24 : rc.bottom + 4) + 'px';
  }, true);

  document.addEventListener('click', function (e) {
    if (annotateMode === 'pin') {
      if (e.target === overlayHost) return;
      e.preventDefault();
      e.stopImmediatePropagation();
      const el = document.elementFromPoint(e.clientX, e.clientY);
      const docW = Math.max(document.documentElement.scrollWidth, window.innerWidth, 1);
      const docH = Math.max(document.documentElement.scrollHeight, window.innerHeight, 1);
      const xPct = Math.min(100, Math.max(0, Math.round(((e.clientX + window.scrollX) / docW) * 1000) / 10));
      const yPct = Math.min(100, Math.max(0, Math.round(((e.clientY + window.scrollY) / docH) * 1000) / 10));
      const hasEl = el && el !== overlayHost && el !== document.documentElement && el !== document.body;
      const anchorData = {
        kind: 'point',
        x_pct: xPct,
        y_pct: yPct,
        selector: hasEl ? buildSelector(el) : '',
        tag: hasEl && el.tagName ? el.tagName.toLowerCase() : '',
      };
      draftPinAnchor = anchorData;
      hideHover();
      scheduleRenderPins();
      sendBridge({ type: 'oa:annotations:draft', artefactId: artefactId, anchorData: anchorData });
      return;
    }
    if (annotateMode !== 'element') return;
    const el = hoveredEl || document.elementFromPoint(e.clientX, e.clientY);
    if (!el || el === overlayHost || el === document.documentElement) return;
    e.preventDefault();
    e.stopImmediatePropagation();
    const rc = el.getBoundingClientRect();
    const docW = Math.max(document.documentElement.scrollWidth, window.innerWidth, 1);
    const docH = Math.max(document.documentElement.scrollHeight, window.innerHeight, 1);
    const rawText = (el.innerText || el.getAttribute('aria-label') || el.getAttribute('alt') || '').trim().replace(/\s+/g, ' ');
    const quote = rawText.length > 90 ? rawText.slice(0, 89) + '\u2026' : rawText;
    const anchorData = {
      kind: 'element',
      selector: buildSelector(el),
      tag: el.tagName.toLowerCase(),
      quote: quote,
      x_pct: Math.min(100, Math.max(0, Math.round(((rc.left + rc.width / 2 + window.scrollX) / docW) * 1000) / 10)),
      y_pct: Math.min(100, Math.max(0, Math.round(((rc.top + rc.height / 2 + window.scrollY) / docH) * 1000) / 10)),
    };
    hideHover();
    sendBridge({ type: 'oa:annotations:draft', artefactId: artefactId, anchorData: anchorData });
  }, true);

  window.addEventListener('scroll', scheduleRenderPins, true);
  window.addEventListener('resize', scheduleRenderPins);

  // Initialize MessageChannel handshake with the trusted Host Shell
  if (hasParentHost && typeof MessageChannel !== 'undefined') {
    const ch = new MessageChannel();
    bridgePort = ch.port1;
    bridgePort.onmessage = function (ev) {
      const msg = ev.data;
      if (!msg || typeof msg !== 'object') return;
      if (msg.type === 'oa:bridge:ready') {
        bridgeReady = true;
        flushBridgeQueue();
      } else if (msg.type === 'oa:rpc:res' && msg.id && pendingRpc[msg.id]) {
        const entry = pendingRpc[msg.id];
        delete pendingRpc[msg.id];
        if (msg.ok) {
          entry.resolve(msg.result);
        } else {
          const err = new Error((msg.error && msg.error.message) || 'RPC error');
          if (msg.error && typeof msg.error.status === 'number') err.status = msg.error.status;
          if (msg.error && msg.error.code) err.code = msg.error.code;
          entry.reject(err);
        }
      } else if (msg.type === 'oa:files:download') {
        if (typeof msg.id === 'string' && FILE_ID_RE.test(msg.id)) {
          downloadFile(msg.id, typeof msg.name === 'string' ? msg.name.slice(0, 255) : '').catch(function () {});
        }
      } else if (msg.type === 'oa:export:run') {
        onExportRun(msg);
      } else if (msg.type === 'oa:export:probe') {
        reportExportInfo();
      } else if (msg.type === 'oa:softreload') {
        enableSoftReload();
      } else if (msg.type === 'oa:version_updated') {
        handleVersionUpdate(msg.version);
      } else if (msg.type === 'oa:db:change' && typeof msg.collection === 'string') {
        dispatchDocChange(msg);
      } else if (typeof msg.type === 'string' && msg.type.indexOf('oa:crdt:') === 0 && typeof msg.doc === 'string') {
        onCRDTMessage(msg);
      } else if (typeof msg.type === 'string' && msg.type.indexOf('oa:presence:') === 0) {
        onPresenceMessage(msg);
      } else if (msg.type === 'oa:theme') {
        if (msg.theme !== 'light' && msg.theme !== 'dark') return;
        currentTheme = msg.theme;
        try { document.documentElement.setAttribute('data-oa-theme', msg.theme); } catch (_) {}
        themeCbs.slice().forEach(function (cb) {
          try { cb(msg.theme); } catch (err) { setTimeout(function () { throw err; }); }
        });
      } else if (msg.type === 'oa:annotations:sync') {
        syncedComments = Array.isArray(msg.comments) ? msg.comments : [];
        activeCommentId = msg.activeId || null;
        if (!msg.hasDraft) draftPinAnchor = null;
        scheduleRenderPins();
      } else if (msg.type === 'oa:annotations:mode') {
        annotateMode = (msg.mode === 'pin' || msg.mode === 'text' || msg.mode === 'element') ? msg.mode : 'off';
        if (annotateMode !== 'element' && annotateMode !== 'pin') hideHover();
        if (annotateMode !== 'text') hideSelectionButton();
        if (document.body) {
          document.body.style.cursor = (annotateMode === 'element' || annotateMode === 'pin') ? 'crosshair' : '';
        }
      } else if (msg.type === 'oa:annotations:focus') {
        activeCommentId = msg.id || null;
        openPopoverId = msg.id || null;
        pulsingCommentId = msg.id || null;
        if (pulseTimer) clearTimeout(pulseTimer);
        pulseTimer = setTimeout(function () {
          pulsingCommentId = null;
          scheduleRenderPins();
        }, 1800);
        const found = syncedComments.find(function (c) { return c.id === msg.id; });
        if (found && found.anchorData) {
          const vis = resolveAnchorVisual(found.anchorData);
          if (vis && vis.scrollFn) vis.scrollFn();
        }
        setTimeout(scheduleRenderPins, 250);
        scheduleRenderPins();
      }
    };
    bridgePort.start();
    if (document.readyState === 'complete') setTimeout(reportExportInfo, 0);
    else window.addEventListener('load', function () { setTimeout(reportExportInfo, 0); });
    // The private MessagePort is only ever handed to the trusted app origin (frame-ancestors
    // already restricts who may frame us; targetOrigin makes the browser enforce it again).
    const target = resolveAppOrigin();
    if (!target) return;
    window.parent.postMessage({ type: 'oa:bridge:init', artefactId: artefactId, version: currentVersion, page: pageSlug }, target, [ch.port2]);
  }
})();
