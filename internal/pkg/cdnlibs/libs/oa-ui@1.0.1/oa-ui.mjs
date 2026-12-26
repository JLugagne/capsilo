// oa-ui — behaviour companion of the Open-Artefacts template kit.
//
//   <link rel="stylesheet" href="/_runtime/libs/oa-ui@1/oa-ui.css">
//   <script type="module">
//     import { h, user, onTheme, confirm, act } from 'oa-ui';
//   </script>
//
// Everything is optional and framework-free. Nothing here talks to the network
// except through window.__artefact / window.artefactDB, which the runtime provides.

const ROLE_RANK = { none: 0, read: 1, contribute: 2, editor: 3, owner: 4 };

// ---------- Theme ----------

/** Current effective theme: 'light' or 'dark'. */
export function theme() {
  const attr = document.documentElement.getAttribute('data-oa-theme');
  if (attr === 'light' || attr === 'dark') return attr;
  return window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
}

/**
 * Calls cb(theme) now and whenever the user's theme changes (the host pushes it
 * live). Use it to redraw anything that cannot follow CSS variables on its own:
 * canvas, Chart.js, Mermaid, inline SVG colours. Returns an unsubscribe function.
 */
export function onTheme(cb) {
  let last = theme();
  const fire = () => {
    const t = theme();
    if (t === last) return;
    last = t;
    cb(t);
  };
  const mo = new MutationObserver(fire);
  mo.observe(document.documentElement, { attributes: true, attributeFilter: ['data-oa-theme'] });
  const mq = window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null;
  if (mq) mq.addEventListener('change', fire);
  cb(last);
  return () => {
    mo.disconnect();
    if (mq) mq.removeEventListener('change', fire);
  };
}

/** Resolved value of a kit token, e.g. token('accent') reads --oa-accent. */
export function token(name) {
  return getComputedStyle(document.documentElement).getPropertyValue('--oa-' + name).trim();
}

/** The eight categorical chart colours of the current theme. */
export function palette() {
  const out = [];
  for (let i = 1; i <= 8; i++) out.push(token('series-' + i));
  return out;
}

// ---------- DOM ----------

function build(el, attrs, kids) {
  for (const k in attrs || {}) {
    const v = attrs[k];
    if (v === false || v == null) continue;
    if (k === 'class' || k === 'className') el.setAttribute('class', Array.isArray(v) ? v.filter(Boolean).join(' ') : v);
    else if (k === 'style' && typeof v === 'object') for (const [prop, val] of Object.entries(v)) {
      if (val == null || val === false) continue;
      if (prop.startsWith('--')) el.style.setProperty(prop, String(val));
      else el.style[prop] = val;
    }
    else if (k === 'dataset' && typeof v === 'object') Object.assign(el.dataset, v);
    else if (k.startsWith('on') && typeof v === 'function') el.addEventListener(k.slice(2).toLowerCase(), v);
    else if (k === 'value' && 'value' in el) el.value = v;
    else if (k === 'checked' && 'checked' in el) el.checked = !!v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  for (const c of kids.flat(Infinity)) {
    if (c == null || c === false || c === true) continue;
    el.append(c instanceof Node ? c : String(c));
  }
  return el;
}

/**
 * Creates an HTML element. attrs: class (string or array), style (object),
 * dataset, on<event> listeners, value/checked as properties; false/null skip.
 * Children are nodes or strings (always inserted as text, never parsed as HTML).
 */
export function h(tag, attrs, ...kids) {
  return build(document.createElement(tag), attrs, kids);
}

/** Same as h() for SVG elements. */
export function svg(tag, attrs, ...kids) {
  return build(document.createElementNS('http://www.w3.org/2000/svg', tag), attrs, kids);
}

/**
 * Wraps a render function so it never runs while the user is typing in a field
 * inside root: the call is replayed once focus leaves the field. Use it for
 * re-renders triggered by remote changes, so teammates' edits never wipe a draft.
 */
export function deferWhileEditing(render, root = document) {
  let pending = false;
  const editing = () => {
    const a = document.activeElement;
    return !!a && root.contains(a) && a.matches('input:not([type=checkbox],[type=radio],[type=range],[type=file],[type=button]), textarea, select, [contenteditable=""], [contenteditable="true"]');
  };
  const onOut = () => {
    setTimeout(() => {
      if (!pending || editing()) return;
      pending = false;
      render();
    }, 0);
  };
  root.addEventListener('focusout', onOut);
  return function request() {
    if (editing()) {
      pending = true;
      return;
    }
    pending = false;
    render();
  };
}

/** Returns a function that runs fn once calls have paused for ms milliseconds. */
export function debounce(fn, ms = 200) {
  let t = null;
  return function (...args) {
    clearTimeout(t);
    t = setTimeout(() => fn.apply(this, args), ms);
  };
}

// ---------- User & role ----------

let userPromise = null;

/**
 * The current visitor, cached: { authenticated, id?, display_name?, role }.
 * Never rejects: outside the host page it resolves to an anonymous reader.
 * Also sets <html data-oa-role> so .oa-write-only / .oa-edit-only / .oa-read-only
 * elements show or hide without any extra code.
 */
export function user() {
  if (!userPromise) {
    const get = window.__artefact && window.__artefact.getUser;
    userPromise = (get ? Promise.resolve().then(() => get()) : Promise.reject(new Error('no runtime')))
      .catch(() => ({ authenticated: false, role: 'read' }))
      .then((u) => {
        const role = ROLE_RANK[u && u.role] ? u.role : 'read';
        document.documentElement.setAttribute('data-oa-role', role);
        document.documentElement.setAttribute('data-oa-auth', u && u.authenticated ? 'user' : 'anonymous');
        return Object.assign({}, u, { role });
      });
  }
  return userPromise;
}

/** True when the role may add or change its own content (contribute and above). */
export function canWrite(u) {
  return (ROLE_RANK[u && u.role] || 0) >= ROLE_RANK.contribute;
}

/** True when the role may change the artefact's structure (editor and owner). */
export function canEdit(u) {
  return (ROLE_RANK[u && u.role] || 0) >= ROLE_RANK.editor;
}

/** Short display name for the visitor, e.g. "Alice Martin" or "Anonymous visitor". */
export function displayName(u) {
  return (u && u.authenticated && u.display_name) || 'Anonymous visitor';
}

/** Up to two initials for an avatar. */
export function initials(name) {
  const parts = String(name || '?').trim().split(/\s+/).filter(Boolean);
  return ((parts[0] || '?')[0] + (parts.length > 1 ? parts[parts.length - 1][0] : '')).toUpperCase();
}

// ---------- Errors ----------

/** True for an artefactDB optimistic-concurrency conflict (someone saved first). */
export function isConflict(err) {
  return !!err && (err.status === 409 || /CONFLICT/.test(String(err.code || '')));
}

/** True when the visitor is not allowed to perform the write. */
export function isForbidden(err) {
  return !!err && (err.status === 403 || err.code === 'FORBIDDEN');
}

/** A human message for an error raised by artefactDB, getUser or the network. */
export function errorMessage(err) {
  if (isConflict(err)) return 'Someone else changed this at the same time. The latest version is shown; try again.';
  if (isForbidden(err)) return 'You do not have permission to change this artefact.';
  if (err && err.status === 429) return 'Too many changes at once. Wait a moment and try again.';
  if (err && err.status === 413) return 'This is too large to save.';
  return (err && err.message) || 'Something went wrong.';
}

// ---------- Feedback ----------

let toastRegion = null;

/**
 * Shows a short non-blocking message. tone: 'info' (default), 'ok' or 'danger'.
 * Danger toasts are announced assertively to screen readers.
 */
export function toast(message, { tone = 'info', timeout = tone === 'danger' ? 6000 : 2800 } = {}) {
  if (!toastRegion || !toastRegion.isConnected) {
    toastRegion = h('div', { class: 'oa-toasts', role: 'status', 'aria-live': 'polite', popover: 'manual' });
    document.body.append(toastRegion);
  }
  if (typeof toastRegion.showPopover === 'function') {
    if (toastRegion.matches(':popover-open')) toastRegion.hidePopover();
    toastRegion.showPopover();
  }
  const el = h('div', { class: ['oa-toast', tone !== 'info' && 'oa-toast--' + tone], role: tone === 'danger' ? 'alert' : null }, message);
  toastRegion.append(el);
  setTimeout(() => {
    el.classList.add('is-leaving');
    setTimeout(() => el.remove(), 220);
  }, timeout);
  return el;
}

/**
 * Asks for confirmation in a modal dialog and resolves to true or false.
 * window.confirm() is unavailable: artefacts run in a sandbox without modals.
 */
export function confirm({ title = 'Are you sure?', message = '', confirmLabel = 'Confirm', cancelLabel = 'Cancel', danger = false } = {}) {
  return new Promise((resolve) => {
    const cancel = h('button', { type: 'button', value: 'cancel' }, cancelLabel);
    const ok = h('button', { type: 'button', class: danger ? 'oa-btn--danger-solid' : 'oa-btn--primary', value: 'ok' }, confirmLabel);
    const dlg = h('dialog', { class: 'oa-dialog', 'aria-label': title },
      h('div', { class: 'oa-dialog__body' }, h('h2', null, title), message ? h('p', null, message) : null),
      h('div', { class: 'oa-dialog__actions' }, cancel, ok));
    let result = false;
    cancel.addEventListener('click', () => dlg.close());
    ok.addEventListener('click', () => { result = true; dlg.close(); });
    dlg.addEventListener('close', () => { dlg.remove(); resolve(result); });
    dlg.addEventListener('click', (e) => { if (e.target === dlg) dlg.close(); });
    document.body.append(dlg);
    dlg.showModal();
    (danger ? cancel : ok).focus();
  });
}

/**
 * Runs an async write and reports the outcome: an optional success toast, or a
 * danger toast with a human message on failure. Never throws.
 * Resolves to { ok: true, value } or { ok: false, error, conflict }.
 * Pass onConflict to reload state when someone else saved first.
 */
export async function act(fn, { success, error, onConflict } = {}) {
  try {
    const value = await (typeof fn === 'function' ? fn() : fn);
    if (success) toast(success, { tone: 'ok' });
    return { ok: true, value };
  } catch (err) {
    const conflict = isConflict(err);
    toast(error && !conflict ? error + ' ' + errorMessage(err) : errorMessage(err), { tone: 'danger' });
    if (conflict && onConflict) {
      try { await onConflict(err); } catch (_) { /* reload failures are already visible */ }
    }
    return { ok: false, error: err, conflict };
  }
}

// ---------- Formatting ----------

/** "1 vote", "3 votes"; pass many for irregular plurals. */
export function plural(n, one, many) {
  return n + ' ' + (n === 1 ? one : many || one + 's');
}

/** Locale date (and optional time) from a Date, ISO string or epoch milliseconds. */
export function formatDate(value, { time = false, ...opts } = {}) {
  const d = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(d.getTime())) return '';
  const base = { year: 'numeric', month: 'short', day: 'numeric' };
  if (time) Object.assign(base, { hour: '2-digit', minute: '2-digit' });
  return d.toLocaleString(undefined, Object.assign(base, opts));
}

/** "just now", "5 min ago", "3 days ago", or a date beyond a month. */
export function relativeTime(value) {
  const d = value instanceof Date ? value : new Date(value);
  const s = Math.round((Date.now() - d.getTime()) / 1000);
  if (Number.isNaN(s)) return '';
  if (s < 45) return 'just now';
  const units = [[60, 'min', 60], [3600, 'hour', 24], [86400, 'day', 30]];
  for (const [secs, unit, max] of units) {
    const n = Math.round(s / secs);
    if (n < max) return n + ' ' + (unit === 'min' ? 'min' : n === 1 ? unit : unit + 's') + ' ago';
  }
  return formatDate(d);
}

/** Compact number: 1234 -> "1.2K", 0.456 with digits 1 -> "0.5". */
export function formatNumber(n, { digits = 1, compact = true } = {}) {
  if (typeof n !== 'number' || !Number.isFinite(n)) return '';
  return new Intl.NumberFormat(undefined, compact && Math.abs(n) >= 10000
    ? { notation: 'compact', maximumFractionDigits: digits }
    : { maximumFractionDigits: digits }).format(n);
}
