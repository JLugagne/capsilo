// Whiteboard starter: the real Excalidraw editor, collaborative through the
// platform's generic Yjs relay and presence channel.
//
// Comments are NOT implemented here. The platform's own annotation overlay
// (Pin / Text / HTML tag in the artefact topbar, backed by /api/v1/.../comments)
// is injected into every artefact by the renderer runtime and works unchanged
// over the canvas. Adding a second, in-canvas comment concept would duplicate
// that system.
(async function () {
  'use strict';

  const LIB_VERSION = '0.18.1';
  const LIB_DIR = 'excalidraw@' + LIB_VERSION + '/';
  const WRITE_DELAY = 80;
  const SAFE_TX_BYTES = 700 * 1024; // the CRDT relay caps one update at 1 MiB
  const MAX_FILE_BYTES = 600 * 1024;
  const LOCAL = { whiteboard: true };

  const A = window.__artefact;
  const root = document.getElementById('board');
  const hud = document.getElementById('oa-wb-hud');
  const statusEl = document.getElementById('oa-wb-status');
  const errorEl = document.getElementById('oa-wb-error');

  let engine = null;
  let api = null;
  let provider = null;
  let store = null;
  let elsMap = null;
  let filesMap = null;
  let readOnly = false;
  let applyingRemote = 0;
  let writeTimer = null;
  let pendingElements = null;
  let pendingFiles = null;
  let peers = [];
  let currentTheme = null;
  const knownFiles = new Set();

  // The Host Shell pushes the resolved user theme (light/dark) over the
  // authenticated bridge. It can arrive after mount, so apply it live too.
  function resolveTheme() {
    const t = A && A.theme;
    if (t === 'dark' || t === 'light') return t;
    const attr = document.documentElement.getAttribute('data-oa-theme');
    if (attr === 'dark' || attr === 'light') return attr;
    return (window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches) ? 'dark' : 'light';
  }

  // Excalidraw's dark theme inverts the canvas via CSS
  // (filter: invert(0.93) hue-rotate(180deg)), so the scene background must
  // stay WHITE in both themes. Passing a dark viewBackgroundColor would be
  // inverted back into a light grey canvas.
  function canvasBackground() {
    return '#ffffff';
  }

  function applyTheme(theme) {
    if (theme !== 'dark' && theme !== 'light') return;
    currentTheme = theme;
    document.documentElement.setAttribute('data-oa-theme', theme);
    if (!api || !engine) return;
    try {
      api.updateScene({
        appState: { theme: theme, viewBackgroundColor: canvasBackground() },
        captureUpdate: engine.CaptureUpdateAction.NEVER,
      });
    } catch (_) {}
  }

  function fail(message) {
    hud.hidden = true;
    root.hidden = true;
    errorEl.hidden = false;
    errorEl.textContent = message;
  }

  function setStatus(text, offline) {
    statusEl.textContent = text;
    statusEl.classList.toggle('is-offline', !!offline);
  }

  // A tiny stand-in for Y.Doc so the board still works when it is opened
  // outside the platform (no Host Shell). Same surface, no persistence.
  function makeLocalDoc() {
    const maps = new Map();
    let origin = null;
    return {
      transact: function (fn, o) {
        const prev = origin;
        origin = o || null;
        try { fn(); } finally { origin = prev; }
      },
      getMap: function (name) {
        if (!maps.has(name)) {
          const data = new Map();
          const cbs = new Set();
          const notify = function () {
            const ev = { transaction: { origin: origin } };
            cbs.forEach(function (cb) { try { cb(ev); } catch (e) { console.error(e); } });
          };
          maps.set(name, {
            get: function (k) { return data.get(k); },
            set: function (k, v) { if (data.get(k) === v) return; data.set(k, v); notify(); },
            delete: function (k) { if (data.delete(k)) notify(); },
            keys: function () { return Array.from(data.keys()); },
            values: function () { return Array.from(data.values()); },
            observe: function (cb) { cbs.add(cb); return function () { cbs.delete(cb); }; },
          });
        }
        return maps.get(name);
      },
    };
  }

  function parseAll(map) {
    const out = [];
    for (const raw of map.values()) {
      try { out.push(JSON.parse(raw)); } catch (_) { /* ignore a corrupt entry */ }
    }
    return out;
  }

  function readElements() {
    const out = parseAll(elsMap);
    out.sort(function (a, b) {
      const ai = a && a.index ? String(a.index) : '';
      const bi = b && b.index ? String(b.index) : '';
      if (ai !== bi) return ai < bi ? -1 : 1;
      return String(a.id).localeCompare(String(b.id));
    });
    return out;
  }

  function readFiles() {
    const out = {};
    for (const f of parseAll(filesMap)) {
      if (f && f.id) out[f.id] = f;
    }
    return out;
  }

  // Write the scene in transactions small enough for the 1 MiB CRDT update
  // limit. Storing each element as a JSON string keeps replacements atomic and
  // avoids Yjs merging nested objects behind our back.
  function writeScene(elements, files) {
    if (readOnly) return;
    const next = new Map();
    for (const el of elements) {
      if (!el || el.isDeleted || !el.id) continue;
      try { next.set(el.id, JSON.stringify(el)); } catch (_) {}
    }
    const ops = [];
    for (const entry of next) {
      if (elsMap.get(entry[0]) !== entry[1]) {
        ops.push({ kind: 'set', map: elsMap, key: entry[0], value: entry[1] });
      }
    }
    for (const id of Array.from(elsMap.keys())) {
      if (!next.has(id)) ops.push({ kind: 'delete', map: elsMap, key: id });
    }

    const present = new Set();
    for (const f of Object.values(files || {})) {
      if (!f || !f.id) continue;
      present.add(f.id);
      let json;
      try { json = JSON.stringify(f); } catch (_) { continue; }
      if (json.length > MAX_FILE_BYTES) {
        setStatus('Large images are not shared', true);
        continue;
      }
      if (filesMap.get(f.id) !== json) {
        ops.push({ kind: 'set', map: filesMap, key: f.id, value: json });
      }
    }
    for (const id of Array.from(filesMap.keys())) {
      if (!present.has(id)) ops.push({ kind: 'delete', map: filesMap, key: id });
    }

    let batch = [];
    let bytes = 0;
    const flush = function () {
      if (!batch.length) return;
      store.transact(function () {
        for (const op of batch) {
          if (op.kind === 'set') op.map.set(op.key, op.value);
          else op.map.delete(op.key);
        }
      }, LOCAL);
      batch = [];
      bytes = 0;
    };
    for (const op of ops) {
      const size = (op.value || '').length + String(op.key).length;
      if (batch.length && bytes + size > SAFE_TX_BYTES) flush();
      batch.push(op);
      bytes += size;
    }
    flush();
  }

  function applyRemote() {
    if (!api || !engine) return;
    applyingRemote++;
    try {
      api.updateScene({
        elements: readElements(),
        captureUpdate: engine.CaptureUpdateAction.NEVER,
      });
    } finally {
      // onChange may fire on the next microtask, after updateScene returns.
      setTimeout(function () { applyingRemote = Math.max(0, applyingRemote - 1); }, 0);
    }
    const fresh = [];
    for (const f of parseAll(filesMap)) {
      if (f && f.id && !knownFiles.has(f.id)) { knownFiles.add(f.id); fresh.push(f); }
    }
    if (fresh.length) { try { api.addFiles(fresh); } catch (_) {} }
  }

  function statusFromPeers() {
    if (!provider) return setStatus('Local mode (not saved)', true);
    if (readOnly) return setStatus('Read-only (live)');
    const n = peers.length;
    setStatus('Live' + (n ? ' · ' + (n + 1) + ' online' : ''));
  }

  function mount() {
    const initialElements = readElements();
    const initialFiles = readFiles();
    Object.keys(initialFiles).forEach(function (id) { knownFiles.add(id); });

    const mountPoint = document.createElement('div');
    mountPoint.id = 'oa-wb-mount';
    mountPoint.style.width = '100%';
    mountPoint.style.height = '100%';
    root.appendChild(mountPoint);

    engine.createRoot(mountPoint).render(
      engine.React.createElement(engine.Excalidraw, {
        excalidrawAPI: function (instance) {
          api = instance;
          root.setAttribute('data-testid', 'whiteboard-ready');
          statusFromPeers();
        },
        initialData: {
          elements: initialElements,
          appState: {
            theme: currentTheme,
            viewBackgroundColor: canvasBackground(),
          },
          files: initialFiles,
          scrollToContent: false,
        },
        onChange: function (elements, appState, files) {
          if (applyingRemote > 0 || readOnly) return;
          pendingElements = elements;
          pendingFiles = files;
          if (writeTimer !== null) return;
          writeTimer = setTimeout(function () {
            writeTimer = null;
            if (pendingElements) writeScene(pendingElements, pendingFiles);
            pendingElements = null;
            pendingFiles = null;
          }, WRITE_DELAY);
        },
        onPointerUpdate: function (payload) {
          if (!A.presence || readOnly || !payload || !payload.pointer) return;
          try {
            A.presence.set({ cursor: { x: payload.pointer.x, y: payload.pointer.y }, button: payload.button });
          } catch (_) {}
        },
        isCollaborating: !!provider,
        viewModeEnabled: readOnly,
        langCode: 'en',
        theme: currentTheme,
        // The platform owns Open / Save / Help, and Excalidraw's own menu links
        // to third-party sites the artefact CSP forbids. Its trigger is hidden
        // in style.css; the disabled actions below guard the corresponding
        // shortcuts. Image export stays available (Ctrl+Shift+E).
        UIOptions: {
          canvasActions: {
            changeViewBackgroundColor: false,
            clearCanvas: false,
            loadScene: false,
            saveToActiveFile: false,
            toggleTheme: false,
          },
          tools: { image: true },
        },
      })
    );
  }

  // ---- boot -----------------------------------------------------------------
  if (!A || typeof A.lib !== 'function') {
    fail('This whiteboard needs the Capsilo runtime. Open it from the app instead of loading the file directly.');
    return;
  }

  const libBase = A.lib(LIB_DIR);
  // Excalidraw resolves its fonts and locale chunks relative to this base. The
  // vendored build has its third-party esm.sh fallback neutralised (see
  // tools/cdnlibs/build.mjs), so nothing leaves the two allowed origins.
  window.EXCALIDRAW_ASSET_PATH = libBase;

  const css = document.createElement('link');
  css.rel = 'stylesheet';
  css.href = libBase + 'index.css';
  document.head.appendChild(css);

  try {
    engine = await import(A.lib(LIB_DIR + 'index.mjs'));
  } catch (err) {
    fail('The Excalidraw library is not available on this instance. An operator can install it through CAPSILO_RUNTIME__EXTRA_LIBS_DIR.');
    return;
  }

  try {
    // Kept as the literal SDK call: the embedded-catalogue Go test asserts the
    // whiteboard still goes through the platform CRDT relay.
    provider = await window.__artefact.yjs('board');
  } catch (err) {
    provider = null;
  }
  store = provider && provider.doc ? provider.doc : makeLocalDoc();
  readOnly = !!(provider && provider.readOnly);
  elsMap = store.getMap('elements');
  filesMap = store.getMap('files');

  const onRemote = function (ev) {
    if (ev && ev.transaction && ev.transaction.origin === LOCAL) return;
    applyRemote();
  };
  elsMap.observe(onRemote);
  filesMap.observe(onRemote);

  if (provider && provider.onError) {
    provider.onError(function (err) {
      setStatus(err && err.status === 403 ? 'Read-only (live)' : 'Offline – retrying', true);
    });
  }
  if (A.presence && A.presence.onChange) {
    A.presence.onChange(function (list) {
      peers = Array.isArray(list) ? list : [];
      statusFromPeers();
      if (!api || !engine) return;
      const collaborators = new Map();
      peers.forEach(function (p) {
        const cursor = p.state && p.state.cursor;
        if (!cursor || typeof cursor.x !== 'number' || typeof cursor.y !== 'number') return;
        collaborators.set(p.id, {
          id: p.id,
          username: p.name || 'Guest',
          pointer: { x: cursor.x, y: cursor.y, tool: 'pointer' },
          button: p.state.button === 'down' ? 'down' : 'up',
          color: { background: p.color || '#6366f1', stroke: p.color || '#4338ca' },
        });
      });
      try {
        api.updateScene({ collaborators: collaborators, captureUpdate: engine.CaptureUpdateAction.NEVER });
      } catch (_) {}
    });
  }

  // Resolve a sensible theme before the first paint, then follow the user's
  // preference live (including when the bridge message arrives after mount).
  applyTheme(resolveTheme());
  if (A.onThemeChange) A.onThemeChange(applyTheme);

  mount();
})();
