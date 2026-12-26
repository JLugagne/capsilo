import React, { useEffect, useRef, useState } from 'react';
import { KeyRound } from 'lucide-react';
import { api, CommentAnchor, CommentItem, ExportFormat, Page } from '../api';
import { previewSession, PreviewSession } from '../preview';
import { fitsPresencePayload, parseSelf, PresencePeer, PresenceRoster } from '../utils/presence';
import { isPageSlug, parseSessionPages, safePageDir } from '../utils/pages';
import {
  CONSOLE_MAX_ENTRIES,
  ConsoleEntry,
  ConsoleRateLimiter,
  droppedText,
  parseConsoleMessage,
} from '../utils/consoleRelay';

// The user's theme preference is browser-local (capsilo_theme in localStorage plus
// <html data-theme>), so push the resolved value over the authenticated port.
// A second useTheme() hook would hold stale local state here; reading the DOM
// is the reliable source for this component. Outbound and informational only:
// it grants the artefact no capability and adds no RPC method.
const publishTheme = (port: MessagePort | null): void => {
  if (!port) return;
  const attr = document.documentElement.getAttribute('data-theme');
  const theme = attr === 'dark' || attr === 'light'
    ? attr
    : (window.matchMedia?.('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
  port.postMessage({ type: 'oa:theme', theme });
};

export interface SandboxedArtefactFrameProps {
  artefactId: string;
  title?: string;
  authenticated: boolean;
  className?: string;
  style?: React.CSSProperties;
  /** Increment to force a fresh render session & reload the sandboxed iframe. */
  reloadTick?: number;
  /**
   * Renders exactly this version, read-only (`/a/<id>?v=<n>`). The render ticket and
   * session are bound to it server-side and clamped to role read; signed-in viewers only.
   */
  pinnedVersion?: number;
  comments?: CommentItem[];
  activeCommentId?: string | null;
  hasDraftAnchor?: boolean;
  annotateMode?: 'off' | 'pin' | 'text' | 'element';
  focusComment?: { id: string; tick: number } | null;
  onDraftAnchor?: (anchor: CommentAnchor) => void;
  onSelectComment?: (id: string) => void;
  /**
   * title: the artefact title, available only after the session is admitted.
   * pages: the validated pages of the version the session renders (empty when not reported).
   * anonymous: no signed-in user behind the session (public link visitor), who cannot export.
   */
  onSessionReady?: (info: { role: string; assetToken: string; title: string; pages: Page[]; anonymous: boolean }) => void;
  onSessionError?: (status: number, message: string) => void;
  /** Receives the other tabs currently viewing the artefact (display name and colour only). */
  onPeersChange?: (peers: PresencePeer[]) => void;
  /**
   * Receives batches of the artefact's console output and CSP violations, already
   * validated, rate-capped and truncated (text only). Without it the relay is ignored.
   */
  onConsole?: (entries: ConsoleEntry[]) => void;
  /**
   * Studio preview: asks the runtime to apply CSS-only saves in place and reload only when
   * HTML or JS changed. Carries no data and grants the artefact nothing.
   */
  softReload?: boolean;
  /**
   * Page of a multi-page artefact to render: "" (root) or pages/<slug>. Anything else is
   * ignored and the default page is rendered. Changing it reloads the frame in the same session.
   */
  pageDir?: string;
  /**
   * The frame reports the page it loaded ("" for the root / default page), already
   * validated against the slug shape, including pages reached by in-artefact links.
   * Return that page's dir ("" or pages/<slug>) when it is known, so the frame does not
   * reload when pageDir follows it; null for an unknown page.
   */
  onPageLoaded?: (slug: string) => string | null;
  /**
   * Studio Files panel: asks the mounted artefact to download one of its visitor files
   * from its own origin (bump tick to repeat). Only a validated file id and a display name
   * cross the port; the app never fetches the bytes.
   */
  downloadRequest?: { id: string; name: string; tick: number } | null;
  /**
   * Toolbar PDF/PPTX export of the page shown (bump tick to repeat). Like `__artefact.export`,
   * it is recorded through the app API first (signed-in readers only), then built inside the
   * frame, or by the server for a slides.json presentation. Refused for anonymous sessions.
   */
  exportRequest?: { format: ExportFormat; tick: number } | null;
  /** Progress of every export, started from the toolbar or by the artefact. */
  onExportState?: (state: ExportState) => void;
  /** Number of `section.slide` elements the loaded page reports (0 when it is not a deck). */
  onExportInfo?: (info: { slides: number }) => void;
  /** Kind of the page shown: a presentation page tries the server's editable PPTX first. */
  pageKind?: string;
}

export interface ExportState {
  phase: 'running' | 'done' | 'error';
  format: ExportFormat;
  filename?: string;
  code?: string;
  message?: string;
}

/** loadedDir value when the page shown by the frame is not known. */
const UNKNOWN_DIR = '\u0000unknown';

interface RenderSessionState {
  assetToken: string;
  tabToken: string;
  role: string;
  /** Dedicated origin of this artefact: scheme://<artefactId>.<artefact domain>[:port]. */
  renderOrigin: string;
  /** No signed-in user behind the session (public link, with or without password). */
  anonymous: boolean;
  /** Artefact title reported by the admitted session (empty when omitted). */
  title: string;
  pages: Page[];
  /** Largest visitor upload the server accepts (exchange `file_max_bytes`). */
  fileMaxBytes: number;
}

const DEFAULT_FILE_MAX_BYTES = 10 * 1024 * 1024;
const MAX_FILE_NAME_CHARS = 255;
const FILE_ID_RE = /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/;

function fileMaxBytes(v: unknown): number {
  return typeof v === 'number' && Number.isSafeInteger(v) && v > 0 ? v : DEFAULT_FILE_MAX_BYTES;
}

function sessionTitle(v: unknown): string {
  return typeof v === 'string' ? v : '';
}

function optionalCount(v: unknown, name: string): number | undefined {
  if (v === undefined || v === null) return undefined;
  if (typeof v !== 'number' || !Number.isSafeInteger(v) || v < 0) {
    throw Object.assign(new Error(`invalid ${name}`), { status: 400, code: 'INVALID_ARGUMENT' });
  }
  return v;
}

const ASSET_TOKEN_RE = /^[A-Za-z0-9_-]{4,128}$/;
const EXPORT_TIMEOUT_MS = 180_000;
const EXPORT_MAX_SLIDES = 150;
const EXPORT_MAX_BYTES = 100 * 1024 * 1024;
const EXPORT_ERROR_CODE_RE = /^[A-Z0-9_]{1,64}$/;
const EXPORT_MIME: Record<ExportFormat, string> = {
  pdf: 'application/pdf',
  pptx: 'application/vnd.openxmlformats-officedocument.presentationml.presentation',
};

function validateExportBytes(format: ExportFormat, raw: unknown): ArrayBuffer | null {
  if (!(raw instanceof ArrayBuffer)) return null;
  if (raw.byteLength === 0 || raw.byteLength > EXPORT_MAX_BYTES) return null;
  const head = new Uint8Array(raw, 0, Math.min(raw.byteLength, 5));
  if (format === 'pdf') {
    if (head.length < 5 || head[0] !== 0x25 || head[1] !== 0x50 || head[2] !== 0x44 || head[3] !== 0x46 || head[4] !== 0x2d) {
      return null;
    }
    return raw;
  }
  if (format === 'pptx') {
    if (head.length < 4 || head[0] !== 0x50 || head[1] !== 0x4b || head[2] !== 0x03 || head[3] !== 0x04) {
      return null;
    }
    return raw;
  }
  return null;
}

function exportTicket(): string {
  const bytes = new Uint8Array(18);
  window.crypto.getRandomValues(bytes);
  return btoa(String.fromCharCode(...bytes)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

function slideCount(v: unknown): number {
  return typeof v === 'number' && Number.isSafeInteger(v) && v > 0 ? Math.min(v, EXPORT_MAX_SLIDES) : 0;
}

function saveBlob(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  a.rel = 'noopener';
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
}

const DOWNLOAD_MAX_BYTES = 100 * 1024 * 1024;
const DOWNLOAD_MAX_NAME_CHARS = 200;
const DOWNLOAD_MAX_PER_WINDOW = 5;
const DOWNLOAD_WINDOW_MS = 10_000;
const DOWNLOAD_KEYS: ReadonlySet<string> = new Set(['type', 'filename', 'mime', 'data']);
const DOWNLOAD_UNSAFE_NAME_RE = /[\u0000-\u001f\u007f-\u009f\u200e\u200f\u202a-\u202e\u2066-\u2069<>:"/\\|?*]/g;
const SAFE_DOWNLOAD_MIMES: ReadonlySet<string> = new Set([
  'video/webm',
  'video/mp4',
  'video/ogg',
  'image/png',
  'image/jpeg',
  'image/webp',
  'image/gif',
  'image/avif',
  'audio/mpeg',
  'audio/ogg',
  'audio/wav',
  'audio/webm',
  'audio/mp4',
  'application/pdf',
  'text/plain',
  'text/csv',
  'application/json',
  'application/octet-stream',
]);

function sanitizeDownloadFilename(raw: unknown): string {
  if (typeof raw !== 'string') return 'download';
  const cleaned = raw
    .slice(0, 1024)
    .replace(DOWNLOAD_UNSAFE_NAME_RE, '')
    .replace(/\s+/g, ' ')
    .trim()
    .replace(/^\.+/, '');
  const capped = Array.from(cleaned).slice(0, DOWNLOAD_MAX_NAME_CHARS).join('');
  const stripped = capped.replace(/^\.+|\.+$/g, '').trim();
  return stripped || 'download';
}

function safeDownloadMime(raw: unknown): string {
  if (typeof raw !== 'string') return 'application/octet-stream';
  const base = raw.split(';', 1)[0].trim().toLowerCase();
  return SAFE_DOWNLOAD_MIMES.has(base) ? base : 'application/octet-stream';
}

function validateHostDownload(d: unknown): { filename: string; mime: string; data: ArrayBuffer } | null {
  if (!d || typeof d !== 'object' || Array.isArray(d)) return null;
  const m = d as Record<string, unknown>;
  if (m.type !== 'oa:download') return null;
  if (!Object.keys(m).every((k) => DOWNLOAD_KEYS.has(k))) return null;
  if (!(m.data instanceof ArrayBuffer)) return null;
  if (m.data.byteLength === 0 || m.data.byteLength > DOWNLOAD_MAX_BYTES) return null;
  return {
    filename: sanitizeDownloadFilename(m.filename),
    mime: safeDownloadMime(m.mime),
    data: m.data,
  };
}

/**
 * Password prompt of a protected public link. The password lives only in this
 * component's memory and in the exchange request body: never in storage, the URL or
 * the artefact frame.
 */
function PasswordGate({ error, busy, onSubmit }: { error?: string; busy: boolean; onSubmit: (password: string) => void }) {
  const [value, setValue] = useState('');
  return (
    <div className="empty-state" style={{ margin: 24, display: 'flex', justifyContent: 'center' }}>
      <form
        className="panel col"
        style={{ gap: 12, maxWidth: 420, width: '100%', padding: 24, textAlign: 'left' }}
        data-testid="public-password-gate"
        onSubmit={(e) => {
          e.preventDefault();
          if (value) onSubmit(value);
          setValue('');
        }}
      >
        <div className="row" style={{ gap: 8 }}>
          <KeyRound size={18} color="var(--accent)" />
          <strong style={{ fontSize: 15 }}>This link is protected by a password</strong>
        </div>
        <p className="subtle" style={{ margin: 0 }}>Enter the password the owner gave you to open the artefact.</p>
        <input
          className="input"
          type="password"
          autoComplete="off"
          autoFocus
          value={value}
          maxLength={512}
          aria-label="Password"
          onChange={(e) => setValue(e.target.value)}
          data-testid="public-password-gate-input"
        />
        {error && (
          <p style={{ margin: 0, color: 'var(--danger, #f87171)' }} role="alert" data-testid="public-password-gate-error">
            {error}
          </p>
        )}
        <button type="submit" className="btn btn-primary" disabled={busy || !value} data-testid="public-password-gate-submit">
          Open
        </button>
      </form>
    </div>
  );
}

/**
 * Validates the render origin returned by the renderer before anything is mounted:
 * it MUST be http(s), MUST be exactly <artefactId>.<something> with no path/credentials,
 * and MUST NOT be the app's own origin (artefact code must never run with the app origin).
 * Returns the normalized origin or null.
 */
const ANCHOR_CTRL_RE = /[\u0000-\u001F\u007F\u202A-\u202E\u2066-\u2069]/g;

function cleanAnchorStr(v: unknown, max: number): string | undefined {
  if (typeof v !== 'string') return undefined;
  const s = v.replace(ANCHOR_CTRL_RE, '').slice(0, max);
  return s.length > 0 ? s : undefined;
}

function parseDraftAnchor(raw: unknown): CommentAnchor | null {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return null;
  const o = raw as Record<string, unknown>;
  const kind = o.kind;
  if (kind !== 'point' && kind !== 'text' && kind !== 'element' && kind !== 'slide') return null;
  const out: CommentAnchor = { kind };
  const quote = cleanAnchorStr(o.quote, 500);
  if (quote !== undefined) out.quote = quote;
  const prefix = cleanAnchorStr(o.prefix, 120);
  if (prefix !== undefined) out.prefix = prefix;
  const suffix = cleanAnchorStr(o.suffix, 120);
  if (suffix !== undefined) out.suffix = suffix;
  const selector = cleanAnchorStr(o.selector, 512);
  if (selector !== undefined) out.selector = selector;
  const tag = cleanAnchorStr(o.tag, 32);
  if (tag !== undefined) out.tag = tag;
  const slideId = cleanAnchorStr(o.slide_id, 128);
  if (slideId !== undefined) out.slide_id = slideId;
  if (typeof o.x_pct === 'number' && Number.isFinite(o.x_pct) && o.x_pct >= 0 && o.x_pct <= 100) {
    out.x_pct = o.x_pct;
  }
  if (typeof o.y_pct === 'number' && Number.isFinite(o.y_pct) && o.y_pct >= 0 && o.y_pct <= 100) {
    out.y_pct = o.y_pct;
  }
  if (typeof o.slide_index === 'number' && Number.isInteger(o.slide_index) && o.slide_index >= 0 && o.slide_index <= 10000) {
    out.slide_index = o.slide_index;
  }
  return out;
}

const UUID_LOWER_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

export function validateRenderOrigin(raw: unknown, artefactId: string, appOrigin: string): string | null {
  if (typeof raw !== 'string' || raw === '') return null;
  const id = artefactId.toLowerCase();
  if (!UUID_LOWER_RE.test(id)) return null;
  let u: URL;
  try {
    u = new URL(raw);
  } catch {
    return null;
  }
  if (u.protocol !== 'https:' && u.protocol !== 'http:') return null;
  if (appOrigin.startsWith('https:') && u.protocol !== 'https:') return null;
  if (u.username || u.password || (u.pathname !== '/' && u.pathname !== '') || u.search || u.hash) return null;
  if (u.hostname.endsWith('.')) return null;
  const prefix = `${id}.`;
  if (!u.hostname.startsWith(prefix)) return null;
  const rest = u.hostname.slice(prefix.length);
  const labels = rest.split('.');
  if (labels.length < 2 || labels.some((l) => l.length === 0)) return null;
  if (u.origin === appOrigin) return null;
  return u.origin;
}

/**
 * SandboxedArtefactFrame is the ONLY component allowed to mount untrusted artefact HTML.
 *
 * IMMUTABLE SECURITY INVARIANTS (per-artefact origin model):
 *   1. The <iframe> is loaded ONLY from the artefact's dedicated origin
 *      (<artefactId>.<artefact domain>, a different site than the app, validated by
 *      validateRenderOrigin) with `sandbox="allow-scripts allow-forms allow-popups
 *      allow-downloads allow-same-origin"`. allow-same-origin gives the artefact its OWN origin
 *      (real localStorage/IndexedDB) and is safe ONLY because that origin is never the app's:
 *      SOP still blocks the app's cookies, storage, DOM and credentialed API calls. Never add
 *      allow-top-navigation*, allow-popups-to-escape-sandbox or allow-modals, and never point
 *      the iframe at the app origin.
 *   2. The MessageChannel handshake authenticates the iframe strictly via
 *      `ev.source === iframeRef.current?.contentWindow` AND `ev.origin === renderOrigin`
 *      (never by trusting payload fields).
 *   3. Every RPC forwarded by this Host Shell is HARD-BOUND to `props.artefactId` and
 *      executes with `credentials: 'omit'` + `Authorization: Bearer <tabToken>` ONLY against
 *      the allowlisted `/_r/<artefactId>/_db/*` and `/_r/<artefactId>/_auth/me` endpoints.
 *      It NEVER proxies `/api/v1/*`, `/auth/*`, `/oauth/*`, or `/mcp`.
 *   4. Console / CSP relay messages (`oa:console*`) are re-validated by parseConsoleMessage
 *      (exact shape, text only, truncated, rate-capped), shown as React text and never sent
 *      to the backend.
 *   5. Exports (`export:start`, toolbar) are not a proxy: the app itself calls its two fixed
 *      export endpoints for `props.artefactId` (record, slides.json PPTX), with only a
 *      validated format, page slug and pinned version. Anonymous sessions are refused, and
 *      the artefact only receives an opaque ticket and the server's file name.
 */
const ANON_KEY_STORAGE = 'capsilo_anon_key';
let memoryAnonKey = '';

/**
 * Per-tab secret identifying an anonymous visitor to the DocumentDB collection rules
 * (owner_write / read_own). It lives in the app origin's sessionStorage, is sent only
 * as the `X-OA-Anon-Key` header of Host Shell requests, and is never given to the artefact.
 */
const COLLECTION_RE = /^[a-zA-Z0-9][a-zA-Z0-9_-]{0,99}$/;
/** Same shape as the server's document ids: never a dot segment, slash or escape. */
const DOC_ID_RE = /^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,127}$/;
const MAX_CRDT_SUBSCRIPTIONS = 8;
const MAX_DB_SUBSCRIPTIONS = 32;
/** RPCs refused locally for pinned versions (the server refuses them too: the session is read). */
const PINNED_WRITE_METHODS = new Set(['db:put', 'db:delete', 'crdt:append', 'crdt:compact', 'files:upload', 'files:delete']);

function anonKey(): string {
  try {
    const stored = window.sessionStorage.getItem(ANON_KEY_STORAGE);
    if (stored) return stored;
  } catch {
    if (memoryAnonKey) return memoryAnonKey;
  }
  if (!memoryAnonKey) {
    const bytes = new Uint8Array(32);
    window.crypto.getRandomValues(bytes);
    memoryAnonKey = btoa(String.fromCharCode(...bytes)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  }
  try {
    window.sessionStorage.setItem(ANON_KEY_STORAGE, memoryAnonKey);
  } catch {
    /* storage unavailable: keep the in-memory key */
  }
  return memoryAnonKey;
}

export function SandboxedArtefactFrame({
  artefactId,
  title = 'Artefact',
  authenticated,
  className,
  style,
  reloadTick = 0,
  pinnedVersion,
  comments = [],
  activeCommentId = null,
  hasDraftAnchor = false,
  annotateMode = 'off',
  focusComment = null,
  onDraftAnchor,
  onSelectComment,
  onSessionReady,
  onSessionError,
  onPeersChange,
  onConsole,
  softReload = false,
  pageDir = '',
  onPageLoaded,
  downloadRequest = null,
  exportRequest = null,
  onExportState,
  onExportInfo,
  pageKind,
}: SandboxedArtefactFrameProps) {
  const iframeRef = useRef<HTMLIFrameElement>(null);
  const portRef = useRef<MessagePort | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const wsReadyRef = useRef(false);
  const dbSubsRef = useRef<Set<string>>(new Set());
  const crdtSubsRef = useRef<Set<string>>(new Set());
  const rosterRef = useRef(new PresenceRoster());
  const selfRef = useRef<PresencePeer | null>(null);
  const peersCbRef = useRef(onPeersChange);
  peersCbRef.current = onPeersChange;
  const softReloadRef = useRef(softReload);
  softReloadRef.current = softReload;
  const [session, setSession] = useState<RenderSessionState | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [passwordGate, setPasswordGate] = useState<{ error?: string } | null>(null);
  const [passwordTick, setPasswordTick] = useState(0);
  // Public link password typed by the visitor: memory only, reused to re-open the session on reload.
  const passwordRef = useRef('');
  const passwordArtefactRef = useRef(artefactId);
  if (passwordArtefactRef.current !== artefactId) {
    passwordArtefactRef.current = artefactId;
    passwordRef.current = '';
  }
  const [frameReloadKey, setFrameReloadKey] = useState(0);
  const requestedDir = safePageDir(pageDir) ?? '';
  const requestedDirRef = useRef(requestedDir);
  requestedDirRef.current = requestedDir;
  // srcDir is the page the iframe src points to; loadedDirRef the page the frame reports
  // showing (it differs after an in-artefact link). navTick remounts the frame on a switch.
  const [srcDir, setSrcDir] = useState(requestedDir);
  const [navTick, setNavTick] = useState(0);
  const loadedDirRef = useRef<string>(requestedDir);
  const pinned = typeof pinnedVersion === 'number' && Number.isSafeInteger(pinnedVersion) && pinnedVersion > 0 ? pinnedVersion : 0;
  // Export state shared by the toolbar and the artefact's `__artefact.export`: one at a time.
  const exportBusyRef = useRef(false);
  const exportRunnerRef = useRef<((format: ExportFormat) => Promise<void>) | null>(null);
  const exportTickRef = useRef(exportRequest?.tick ?? 0);
  const slidesRef = useRef(0);

  // Keep latest callbacks & annotation state in refs so MessageChannel handler never stales.
  const latestRef = useRef({
    comments,
    activeCommentId,
    hasDraftAnchor,
    annotateMode,
    onDraftAnchor,
    onSelectComment,
    onSessionReady,
    onSessionError,
    onConsole,
    onPageLoaded,
    onExportState,
    onExportInfo,
    pageKind,
  });
  latestRef.current = {
    comments,
    activeCommentId,
    hasDraftAnchor,
    annotateMode,
    onDraftAnchor,
    onSelectComment,
    onSessionReady,
    onSessionError,
    onConsole,
    onPageLoaded,
    onExportState,
    onExportInfo,
    pageKind,
  };

  useEffect(() => {
    if (requestedDir === loadedDirRef.current) return;
    loadedDirRef.current = requestedDir;
    setSrcDir(requestedDir);
    setNavTick((n) => n + 1);
  }, [requestedDir]);

  // 1. Mint or validate a capability session for `artefactId` (no renderer cookie but the
  //    HttpOnly public-link unlock cookie, which only the public-link exchange sends).
  useEffect(() => {
    let cancelled = false;
    setSession(null);
    setErrorMsg(null);
    setPasswordGate(null);
    portRef.current?.close();
    portRef.current = null;

    const fail = (status: number, msg: string) => {
      setErrorMsg(msg);
      latestRef.current.onSessionError?.(status, msg);
    };

    // Public link exchange: counts a view, and for a password-protected link sends the
    // password typed by the visitor (request body only) to open an anonymous session.
    // SECURITY INVARIANT EXCEPTION: this is the ONLY /_r/* call with credentials. It
    // carries the HttpOnly unlock cookie (Path=/_r/<id>/_auth/exchange) that the server
    // sets after a correct password, so a reload re-opens the session without asking
    // again. A refused cookie is cleared by the server and answers the generic 401:
    // the exchange is then retried once without credentials to show the right state.
    const anonymousSession = async (): Promise<RenderSessionState | null> => {
      const password = passwordRef.current;
      const exchange = (credentials: RequestCredentials) =>
        fetch(`/_r/${encodeURIComponent(artefactId)}/_auth/exchange`, {
          method: 'POST',
          credentials,
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(password ? { password } : {}),
        });
      let res = await exchange('include');
      if (cancelled) return null;
      let data = (await res.json().catch(() => ({}))) as Record<string, unknown>;
      if (cancelled) return null;
      if (!password && res.status === 401 && data.code === 'UNAUTHORIZED') {
        res = await exchange('omit');
        if (cancelled) return null;
        data = (await res.json().catch(() => ({}))) as Record<string, unknown>;
        if (cancelled) return null;
      }
      if (!res.ok) {
        const code = typeof data.code === 'string' ? data.code : '';
        if (res.status === 401 && (code === 'PASSWORD_REQUIRED' || code === 'PASSWORD_INVALID')) {
          passwordRef.current = '';
          setPasswordGate({ error: password ? 'Wrong password. Try again.' : undefined });
          return null;
        }
        if (res.status === 429) {
          passwordRef.current = '';
          if (password) {
            setPasswordGate({ error: 'Too many attempts. Wait a minute, then try again.' });
            return null;
          }
          fail(429, 'Too many visits right now. Wait a minute, then reload.');
          return null;
        }
        fail(res.status, res.status === 401 ? 'This artefact is private. Sign in to view it.' : `Artefact unavailable (${res.status})`);
        return null;
      }
      const renderOrigin = validateRenderOrigin(data.render_origin, artefactId, window.location.origin);
      const assetToken = typeof data.asset_token === 'string' ? data.asset_token : '';
      if (!renderOrigin || !ASSET_TOKEN_RE.test(assetToken)) {
        throw Object.assign(new Error('Invalid artefact render origin'), { status: 502 });
      }
      return {
        assetToken,
        tabToken: typeof data.tab_token === 'string' ? data.tab_token : '',
        role: data.role === 'contribute' ? 'contribute' : 'read',
        renderOrigin,
        anonymous: true,
        title: sessionTitle(data.title),
        pages: parseSessionPages(data.pages),
        fileMaxBytes: fileMaxBytes(data.file_max_bytes),
      };
    };

    (async () => {
      try {
        // Preview link (#capsilo-preview=<ticket>): exchange the captured read-only ticket once.
        const preview = pinned ? null : previewSession(artefactId);
        if (pinned && !authenticated) {
          throw Object.assign(new Error('Sign in to view a pinned version of this artefact.'), { status: 401 });
        }
        let next: RenderSessionState | null = null;
        if (preview || authenticated) {
          let data: PreviewSession | null = null;
          if (preview) {
            data = await preview;
          } else {
            let tk: { ticket: string } | null = null;
            try {
              tk = await api.renderTicket(artefactId, pinned || undefined);
            } catch (e) {
              // No access of their own: signed-in users go through the public link like anyone.
              if (pinned || (e as { status?: number }).status !== 404) throw e;
            }
            if (cancelled) return;
            if (tk) {
              const exRes = await fetch(`/_r/${encodeURIComponent(artefactId)}/_auth/exchange`, {
                method: 'POST',
                credentials: 'omit',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ ticket: tk.ticket }),
              });
              if (!exRes.ok) {
                const errData = await exRes.json().catch(() => ({}));
                throw Object.assign(new Error(errData.message || `Sandbox token exchange failed (${exRes.status})`), {
                  status: exRes.status,
                });
              }
              data = (await exRes.json()) as PreviewSession;
            }
          }
          if (cancelled) return;
          if (data) {
            const renderOrigin = validateRenderOrigin(data.render_origin, artefactId, window.location.origin);
            const assetToken = typeof data.asset_token === 'string' ? data.asset_token : '';
            if (!renderOrigin || !ASSET_TOKEN_RE.test(assetToken)) {
              throw Object.assign(new Error('Invalid artefact render origin'), { status: 502 });
            }
            if (pinned && (data.version !== pinned || data.role !== 'read')) {
              throw Object.assign(new Error('The pinned version session could not be established'), { status: 502 });
            }
            next = {
              assetToken,
              tabToken: data.tab_token,
              role: data.role,
              renderOrigin,
              anonymous: Boolean(preview) || !authenticated || (data as { anonymous?: unknown }).anonymous === true,
              title: sessionTitle((data as { title?: unknown }).title),
              pages: parseSessionPages((data as { pages?: unknown }).pages),
              fileMaxBytes: fileMaxBytes((data as { file_max_bytes?: unknown }).file_max_bytes),
            };
          }
        }
        if (!next) {
          next = await anonymousSession();
          if (cancelled || !next) return;
        }
        loadedDirRef.current = requestedDirRef.current;
        setSrcDir(requestedDirRef.current);
        setSession(next);
        latestRef.current.onSessionReady?.({
          role: next.role,
          assetToken: next.assetToken,
          title: next.title,
          pages: next.pages,
          anonymous: next.anonymous,
        });
      } catch (e) {
        if (cancelled) return;
        const err = e as Error & { status?: number };
        fail(err.status || 403, err.message || 'Could not load this artefact');
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [artefactId, authenticated, reloadTick, pinned, passwordTick]);

  // Helper to push current annotations over an active MessagePort.
  const sendAnnotationsOverPort = (port: MessagePort | null) => {
    if (!port) return;
    const { comments: list, activeCommentId: activeId, hasDraftAnchor: hasDraft, annotateMode: mode } = latestRef.current;
    port.postMessage({
      type: 'oa:annotations:sync',
      activeId,
      hasDraft,
      comments: list.filter((c) => !c.parent_id).map((c, idx) => ({
        id: c.id,
        index: idx + 1,
        resolved: c.resolved,
        authorName: c.author_name || 'User',
        body: c.body,
        anchor: c.anchor,
        anchorData: c.anchor_data || null,
      })),
    });
    port.postMessage({ type: 'oa:annotations:mode', mode });
  };

  const publishRoster = (port: MessagePort | null = portRef.current) => {
    const peers = rosterRef.current.list();
    port?.postMessage({ type: 'oa:presence:peers', self: selfRef.current, peers });
    peersCbRef.current?.(peers);
  };

  const wsSend = (msg: Record<string, unknown>) => {
    if (wsReadyRef.current && wsRef.current?.readyState === WebSocket.OPEN) {
      wsRef.current.send(JSON.stringify(msg));
    }
  };

  // 2. Listen for private MessageChannel handshake strictly from our own iframe's contentWindow.
  useEffect(() => {
    if (!session) return;
    const tabToken = session.tabToken;
    const anonymousSession = session.anonymous;
    const expectedOrigin = session.renderOrigin;
    const maxFileBytes = session.fileMaxBytes;

    const renderFetch = async (subpath: string, init: RequestInit = {}) => {
      const headers: Record<string, string> = {};
      if (tabToken) headers['Authorization'] = `Bearer ${tabToken}`;
      if (!tabToken || anonymousSession) headers['X-OA-Anon-Key'] = anonKey();
      if (init.body) headers['Content-Type'] = 'application/json';
      const res = await fetch(`/_r/${encodeURIComponent(artefactId)}${subpath}`, {
        ...init,
        credentials: 'omit', // SECURITY INVARIANT: never send dashboard session cookies!
        headers: { ...headers, ...(init.headers as Record<string, string> | undefined) },
      });
      if (res.status === 204) return null;
      const body = await res.json().catch(() => ({}));
      if (!res.ok) {
        const err = new Error(body.message || `HTTP ${res.status}`) as Error & {
          status?: number;
          code?: string;
        };
        err.status = res.status;
        err.code = body.code;
        throw err;
      }
      return body;
    };

    let downloadWindowStart = 0;
    let downloadCount = 0;
    const allowHostDownload = (now: number): boolean => {
      if (now - downloadWindowStart >= DOWNLOAD_WINDOW_MS || now < downloadWindowStart) {
        downloadWindowStart = now;
        downloadCount = 0;
      }
      if (downloadCount >= DOWNLOAD_MAX_PER_WINDOW) return false;
      downloadCount++;
      return true;
    };

    const handleHostDownload = (d: unknown) => {
      const req = validateHostDownload(d);
      if (!req) return;
      if (!allowHostDownload(Date.now())) return;
      saveBlob(new Blob([req.data], { type: req.mime }), req.filename);
    };

    const consoleLimiter = new ConsoleRateLimiter();
    let consoleSeq = 0;
    let consolePending: ConsoleEntry[] = [];
    let consoleHostDropped = 0;
    let consoleTimer: number | null = null;

    const flushConsole = () => {
      consoleTimer = null;
      const batch = consolePending;
      consolePending = [];
      if (consoleHostDropped > 0) {
        batch.push({ id: ++consoleSeq, level: 'dropped', text: droppedText(consoleHostDropped, true), at: Date.now() });
        consoleHostDropped = 0;
      }
      if (batch.length > 0) latestRef.current.onConsole?.(batch);
    };

    const pushConsole = (level: ConsoleEntry['level'], text: string) => {
      consolePending.push({ id: ++consoleSeq, level, text, at: Date.now() });
      if (consolePending.length > CONSOLE_MAX_ENTRIES) consolePending.shift();
      if (consoleTimer === null) consoleTimer = window.setTimeout(flushConsole, 100);
    };

    const relayConsole = (d: unknown) => {
      if (!latestRef.current.onConsole) return;
      const msg = parseConsoleMessage(d);
      if (!msg) return;
      if (!consoleLimiter.allow(Date.now())) {
        consoleHostDropped++;
        if (consoleTimer === null) consoleTimer = window.setTimeout(flushConsole, 1000);
        return;
      }
      if (msg.kind === 'dropped') pushConsole('dropped', droppedText(msg.count, false));
      else pushConsole(msg.level, msg.text);
    };

    const crdtDocParam = (v: unknown): string => {
      const doc = typeof v === 'string' ? v : '';
      if (!COLLECTION_RE.test(doc)) {
        throw Object.assign(new Error('invalid shared document name'), { status: 400, code: 'INVALID_CRDT_DOC' });
      }
      return doc;
    };

    // The artefact chooses these names: they are validated before being put in a
    // /_r/<artefactId>/ URL so no path segment can climb to another artefact or the app.
    const collectionParam = (v: unknown): string => {
      const col = typeof v === 'string' ? v : '';
      if (!COLLECTION_RE.test(col)) {
        throw Object.assign(new Error('invalid collection name'), { status: 400, code: 'INVALID_COLLECTION' });
      }
      return col;
    };

    const docIdParam = (v: unknown): string => {
      const docId = typeof v === 'string' ? v : typeof v === 'number' && Number.isSafeInteger(v) && v >= 0 ? String(v) : '';
      if (!DOC_ID_RE.test(docId)) {
        throw Object.assign(new Error('invalid document id'), { status: 400, code: 'INVALID_DOCUMENT_ID' });
      }
      return docId;
    };

    const bucketParam = (v: unknown): string => {
      const bucket = typeof v === 'string' ? v : '';
      if (!COLLECTION_RE.test(bucket)) {
        throw Object.assign(new Error('invalid bucket name'), { status: 400, code: 'INVALID_BUCKET' });
      }
      return bucket;
    };

    const fileIdParam = (v: unknown): string => {
      const fileId = typeof v === 'string' ? v : '';
      if (!FILE_ID_RE.test(fileId)) {
        throw Object.assign(new Error('invalid file id'), { status: 404, code: 'FILE_NOT_FOUND' });
      }
      return fileId.toLowerCase();
    };

    const fileDataParam = (v: unknown): ArrayBuffer => {
      if (!(v instanceof ArrayBuffer)) {
        throw Object.assign(new Error('upload expects file bytes'), { status: 400, code: 'INVALID_FILE' });
      }
      if (v.byteLength === 0) {
        throw Object.assign(new Error('the file is empty'), { status: 400, code: 'EMPTY_FILE' });
      }
      if (v.byteLength > maxFileBytes) {
        throw Object.assign(new Error(`the file exceeds the maximum upload size (${maxFileBytes} bytes)`), {
          status: 413,
          code: 'FILE_TOO_LARGE',
        });
      }
      return v;
    };

    const fileNameParam = (v: unknown): string => {
      const name = typeof v === 'string' ? Array.from(v).slice(0, MAX_FILE_NAME_CHARS).join('') : '';
      return name || 'file';
    };

    // Exports: the app records the export through its own API (cookie session, read access,
    // rate limited) before anything is built; the artefact never gets an app credential, and
    // only an opaque ticket, the format and the server's file name cross the port.
    const pendingExports = new Map<string, { format: ExportFormat; filename: string; timer: number }>();

    const exportState = (state: ExportState) => latestRef.current.onExportState?.(state);

    const exportPage = (): string => {
      const dir = requestedDirRef.current;
      return dir.startsWith('pages/') ? dir.slice('pages/'.length) : '';
    };

    const finishExport = (ticket: string, ok: boolean, error?: unknown, data?: unknown) => {
      const pending = pendingExports.get(ticket);
      if (!pending) return;
      pendingExports.delete(ticket);
      window.clearTimeout(pending.timer);
      exportBusyRef.current = false;
      if (ok) {
        const bytes = validateExportBytes(pending.format, data);
        if (!bytes) {
          exportState({
            phase: 'error',
            format: pending.format,
            code: 'EXPORT_FAILED',
            message: 'The exported file was invalid or empty',
          });
          return;
        }
        // Save from the app origin using the server-issued filename and format-derived MIME
        // type (Firefox and WebKit block <a href="blob:..." download> inside iframes under
        // the parent's frame-src CSP).
        saveBlob(new Blob([bytes], { type: EXPORT_MIME[pending.format] }), pending.filename);
        exportState({ phase: 'done', format: pending.format, filename: pending.filename });
        return;
      }
      const e = error && typeof error === 'object' ? (error as { code?: unknown; message?: unknown }) : {};
      exportState({
        phase: 'error',
        format: pending.format,
        code: typeof e.code === 'string' && EXPORT_ERROR_CODE_RE.test(e.code) ? e.code : 'EXPORT_FAILED',
        message: typeof e.message === 'string' ? Array.from(e.message).slice(0, 300).join('') : 'The export failed',
      });
    };

    const failPendingExports = (code: string, message: string) => {
      for (const ticket of Array.from(pendingExports.keys())) finishExport(ticket, false, { code, message });
    };

    const beginExport = async (
      format: ExportFormat,
      slides: number,
    ): Promise<{ mode: 'server'; filename: string } | { mode: 'frame'; filename: string; ticket: string }> => {
      if (anonymousSession || !authenticated) {
        throw Object.assign(new Error('Sign in to export this artefact'), { status: 401, code: 'SIGN_IN_REQUIRED' });
      }
      if (exportBusyRef.current) {
        throw Object.assign(new Error('An export is already running'), { status: 409, code: 'EXPORT_BUSY' });
      }
      exportBusyRef.current = true;
      exportState({ phase: 'running', format });
      try {
        const page = exportPage();
        if (format === 'pptx' && latestRef.current.pageKind === 'presentation') {
          try {
            const file = await api.downloadPresentationPPTX(artefactId, page, pinned || undefined);
            saveBlob(file.blob, file.filename);
            exportBusyRef.current = false;
            exportState({ phase: 'done', format, filename: file.filename });
            return { mode: 'server', filename: file.filename };
          } catch (e) {
            if ((e as { code?: string }).code !== 'PPTX_UNAVAILABLE') throw e;
          }
        }
        if (format === 'pptx' && slides <= 0) {
          throw Object.assign(new Error('PowerPoint export needs a slide deck'), { status: 404, code: 'PPTX_UNAVAILABLE' });
        }
        const record = await api.recordExport(artefactId, { format, page, version: pinned || undefined });
        const ticket = exportTicket();
        const timer = window.setTimeout(
          () => finishExport(ticket, false, { code: 'EXPORT_TIMEOUT', message: 'The export took too long' }),
          EXPORT_TIMEOUT_MS,
        );
        pendingExports.set(ticket, { format, filename: record.filename, timer });
        return { mode: 'frame', filename: record.filename, ticket };
      } catch (e) {
        exportBusyRef.current = false;
        const err = e as Error & { status?: number; code?: string };
        exportState({ phase: 'error', format, code: err.code || 'EXPORT_FAILED', message: err.message || 'The export failed' });
        throw e;
      }
    };

    exportRunnerRef.current = async (format: ExportFormat) => {
      const started = await beginExport(format, slidesRef.current);
      if (started.mode !== 'frame') return;
      const port = portRef.current;
      if (!port) {
        finishExport(started.ticket, false, { code: 'EXPORT_FAILED', message: 'The artefact is not ready' });
        return;
      }
      port.postMessage({ type: 'oa:export:run', ticket: started.ticket, format, filename: started.filename });
    };

    const handleRPC = async (port: MessagePort, id: string, method: string, params: Record<string, unknown>) => {
      try {
        if (pinned && PINNED_WRITE_METHODS.has(method)) {
          throw Object.assign(new Error('This pinned version is read-only'), { status: 403, code: 'PINNED_READ_ONLY' });
        }
        let result: unknown;
        switch (method) {
          case 'db:stats':
            result = await renderFetch('/_db/stats');
            break;
          case 'db:list': {
            const col = collectionParam(params.collection);
            const opts = (params.opts as Record<string, unknown>) || {};
            const qs = new URLSearchParams();
            if (opts.filter) qs.set('filter', JSON.stringify(opts.filter));
            if (opts.limit) qs.set('limit', String(opts.limit));
            if (opts.offset) qs.set('offset', String(opts.offset));
            const suffix = qs.toString() ? `?${qs.toString()}` : '';
            result = await renderFetch(`/_db/collections/${encodeURIComponent(col)}/documents${suffix}`);
            break;
          }
          case 'db:query': {
            const col = collectionParam(params.collection);
            const spec = (params.spec as Record<string, unknown>) || {};
            result = await renderFetch(`/_db/collections/${encodeURIComponent(col)}/query`, {
              method: 'POST',
              body: JSON.stringify(spec),
            });
            break;
          }
          case 'db:get': {
            const col = collectionParam(params.collection);
            const docId = docIdParam(params.id);
            result = await renderFetch(
              `/_db/collections/${encodeURIComponent(col)}/documents/${encodeURIComponent(docId)}`,
            );
            break;
          }
          case 'db:put': {
            const col = collectionParam(params.collection);
            const docId = docIdParam(params.id);
            const payload: Record<string, unknown> = { data: params.data };
            if (typeof params.expectedVersion === 'number') {
              payload.expected_version = params.expectedVersion;
            }
            result = await renderFetch(
              `/_db/collections/${encodeURIComponent(col)}/documents/${encodeURIComponent(docId)}`,
              { method: 'PUT', body: JSON.stringify(payload) },
            );
            break;
          }
          case 'db:delete': {
            const col = collectionParam(params.collection);
            const docId = docIdParam(params.id);
            result = await renderFetch(
              `/_db/collections/${encodeURIComponent(col)}/documents/${encodeURIComponent(docId)}`,
              { method: 'DELETE' },
            );
            break;
          }
          case 'auth:me':
            result = await renderFetch('/_auth/me');
            break;
          case 'files:upload': {
            const bucket = bucketParam(params.bucket);
            const data = fileDataParam(params.data);
            const name = fileNameParam(params.name);
            result = await renderFetch(`/_files/${encodeURIComponent(bucket)}`, {
              method: 'POST',
              body: data,
              headers: { 'Content-Type': 'application/octet-stream', 'X-OA-File-Name': encodeURIComponent(name) },
            });
            break;
          }
          case 'files:list': {
            const bucket = bucketParam(params.bucket);
            const opts = params.opts && typeof params.opts === 'object' ? (params.opts as Record<string, unknown>) : {};
            const qs = new URLSearchParams();
            if (opts.mine === true) qs.set('mine', 'true');
            const limit = optionalCount(opts.limit, 'limit');
            const offset = optionalCount(opts.offset, 'offset');
            if (limit !== undefined) qs.set('limit', String(limit));
            if (offset !== undefined) qs.set('offset', String(offset));
            const suffix = qs.toString() ? `?${qs.toString()}` : '';
            result = await renderFetch(`/_files/${encodeURIComponent(bucket)}${suffix}`);
            break;
          }
          case 'files:get': {
            const bucket = bucketParam(params.bucket);
            const fileId = fileIdParam(params.id);
            result = await renderFetch(`/_files/${encodeURIComponent(bucket)}/${fileId}`);
            break;
          }
          case 'files:delete': {
            const bucket = bucketParam(params.bucket);
            const fileId = fileIdParam(params.id);
            result = await renderFetch(`/_files/${encodeURIComponent(bucket)}/${fileId}`, { method: 'DELETE' });
            break;
          }
          case 'crdt:load': {
            const doc = crdtDocParam(params.doc);
            const since = Number.isSafeInteger(params.since) && Number(params.since) > 0 ? Number(params.since) : 0;
            result = await renderFetch(`/_db/crdt/${encodeURIComponent(doc)}?since=${since}`);
            break;
          }
          case 'crdt:append': {
            const doc = crdtDocParam(params.doc);
            result = await renderFetch(`/_db/crdt/${encodeURIComponent(doc)}/updates`, {
              method: 'POST',
              body: JSON.stringify({ update: String(params.update || '') }),
            });
            break;
          }
          case 'crdt:compact': {
            const doc = crdtDocParam(params.doc);
            result = await renderFetch(`/_db/crdt/${encodeURIComponent(doc)}/snapshot`, {
              method: 'PUT',
              body: JSON.stringify({ snapshot: String(params.snapshot || ''), upto_seq: Number(params.upto_seq) || 0 }),
            });
            break;
          }
          case 'export:start': {
            const format = params.format;
            if (format !== 'pdf' && format !== 'pptx') {
              throw Object.assign(new Error("export format must be 'pdf' or 'pptx'"), { status: 400, code: 'INVALID_ARGUMENT' });
            }
            try {
              result = await beginExport(format, Math.max(slideCount(params.slides), slidesRef.current));
            } catch (e) {
              const code = (e as { code?: string }).code;
              if (code === 'SIGN_IN_REQUIRED' || code === 'EXPORT_BUSY' || code === 'PPTX_UNAVAILABLE') {
                throw e;
              }
              // Normalize backend errors so the untrusted artefact cannot probe auth/access status codes.
              throw Object.assign(new Error('Export could not be started'), { status: 400, code: 'EXPORT_FAILED' });
            }
            break;
          }
          default:
            throw Object.assign(new Error(`RPC method not allowed: ${method}`), {
              status: 403,
              code: 'FORBIDDEN_METHOD',
            });
        }
        port.postMessage({ type: 'oa:rpc:res', id, ok: true, result });
      } catch (e) {
        const err = e as Error & { status?: number; code?: string };
        port.postMessage({
          type: 'oa:rpc:res',
          id,
          ok: false,
          error: {
            message: err.message || 'RPC error',
            status: err.status || 500,
            code: err.code || 'INTERNAL_ERROR',
          },
        });
      }
    };

    const onWindowMessage = (ev: MessageEvent) => {
      // SECURITY INVARIANT: verify sender is strictly our mounted sandboxed iframe, running on
      // this artefact's dedicated origin (not a page it navigated to).
      if (!iframeRef.current?.contentWindow || ev.source !== iframeRef.current.contentWindow) return;
      if (ev.origin !== expectedOrigin) return;
      const msg = ev.data;
      if (!msg || typeof msg !== 'object' || msg.type !== 'oa:bridge:init' || !ev.ports?.[0]) return;
      const loadedPage = (msg as { page?: unknown }).page;
      failPendingExports('EXPORT_INTERRUPTED', 'The page changed during the export');
      slidesRef.current = 0;
      latestRef.current.onExportInfo?.({ slides: 0 });
      if (loadedPage === '' || isPageSlug(loadedPage)) {
        const dir = latestRef.current.onPageLoaded?.(loadedPage);
        loadedDirRef.current = typeof dir === 'string' && safePageDir(dir) !== null ? dir : UNKNOWN_DIR;
      }

      portRef.current?.close();
      const port = ev.ports[0];
      portRef.current = port;
      for (const col of dbSubsRef.current) wsSend({ type: 'unsubscribe', collection: col });
      dbSubsRef.current.clear();
      for (const doc of crdtSubsRef.current) wsSend({ type: 'crdt_unsubscribe', doc });
      crdtSubsRef.current.clear();
      wsSend({ type: 'presence', state: null });
      if (latestRef.current.onConsole) pushConsole('system', 'Artefact page loaded');
      port.onmessage = (portEv: MessageEvent) => {
        const d = portEv.data;
        if (!d || typeof d !== 'object') return;
        if (d.type === 'oa:rpc' && typeof d.id === 'string' && typeof d.method === 'string') {
          void handleRPC(port, d.id, d.method, (d.params as Record<string, unknown>) || {});
        } else if ((d.type === 'oa:db:subscribe' || d.type === 'oa:db:unsubscribe') && typeof d.collection === 'string') {
          const col = d.collection;
          if (!COLLECTION_RE.test(col)) return;
          if (d.type === 'oa:db:subscribe') {
            if (dbSubsRef.current.has(col) || dbSubsRef.current.size >= MAX_DB_SUBSCRIPTIONS) return;
            dbSubsRef.current.add(col);
            wsSend({ type: 'subscribe', collection: col });
          } else if (dbSubsRef.current.delete(col)) {
            wsSend({ type: 'unsubscribe', collection: col });
          }
        } else if ((d.type === 'oa:crdt:subscribe' || d.type === 'oa:crdt:unsubscribe') && typeof d.doc === 'string') {
          const doc = d.doc;
          if (!COLLECTION_RE.test(doc)) return;
          if (d.type === 'oa:crdt:subscribe') {
            if (crdtSubsRef.current.has(doc) || crdtSubsRef.current.size >= MAX_CRDT_SUBSCRIPTIONS) return;
            crdtSubsRef.current.add(doc);
            wsSend({ type: 'crdt_subscribe', doc });
          } else if (crdtSubsRef.current.delete(doc)) {
            wsSend({ type: 'crdt_unsubscribe', doc });
          }
        } else if (d.type === 'oa:presence:set') {
          if (fitsPresencePayload(d.state)) wsSend({ type: 'presence', state: d.state ?? null });
        } else if (d.type === 'oa:presence:send') {
          if (d.data !== undefined && fitsPresencePayload(d.data)) wsSend({ type: 'broadcast', data: d.data });
        } else if (d.type === 'oa:reload_request') {
          if (loadedDirRef.current !== UNKNOWN_DIR) setSrcDir(loadedDirRef.current);
          setFrameReloadKey((k) => k + 1);
        } else if (d.type === 'oa:annotations:draft' && d.anchorData) {
          if (latestRef.current.annotateMode && latestRef.current.annotateMode !== 'off') {
            const parsed = parseDraftAnchor(d.anchorData);
            if (parsed) latestRef.current.onDraftAnchor?.(parsed);
          }
        } else if (d.type === 'oa:annotations:select' && typeof d.id === 'string') {
          latestRef.current.onSelectComment?.(d.id);
        } else if (d.type === 'oa:console' || d.type === 'oa:console:dropped') {
          relayConsole(d);
        } else if (d.type === 'oa:download') {
          handleHostDownload(d);
        } else if (d.type === 'oa:export:result' && typeof d.ticket === 'string') {
          finishExport(d.ticket, d.ok === true, d.error, d.data);
        } else if (d.type === 'oa:export:info') {
          slidesRef.current = slideCount(d.slides);
          latestRef.current.onExportInfo?.({ slides: slidesRef.current });
        }
      };
      port.start();
      port.postMessage({ type: 'oa:bridge:ready' });
      if (softReloadRef.current) port.postMessage({ type: 'oa:softreload' });
      publishRoster(port);
      sendAnnotationsOverPort(port);
      publishTheme(port);
    };

    window.addEventListener('message', onWindowMessage);
    return () => {
      window.removeEventListener('message', onWindowMessage);
      exportRunnerRef.current = null;
      failPendingExports('EXPORT_INTERRUPTED', 'The artefact was reloaded during the export');
      if (consoleTimer !== null) window.clearTimeout(consoleTimer);
      dbSubsRef.current.clear();
      crdtSubsRef.current.clear();
      rosterRef.current.clear();
      selfRef.current = null;
      peersCbRef.current?.([]);
      portRef.current?.close();
      portRef.current = null;
    };
  }, [artefactId, session, pinned]);

  // Re-push the resolved theme whenever the user toggles it (applyTheme sets or
  // removes <html data-theme>) or the OS colour scheme changes. Independent of
  // the session effect so a reload does not tear down the listener.
  useEffect(() => {
    const media = window.matchMedia?.('(prefers-color-scheme: dark)');
    const onChange = () => publishTheme(portRef.current);
    const observer = new MutationObserver(onChange);
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
    media?.addEventListener('change', onChange);
    return () => {
      observer.disconnect();
      media?.removeEventListener('change', onChange);
    };
  }, []);

  // 3. Host-side WebSocket live-reload -> relays version_updated into the sandboxed iframe via MessagePort.
  useEffect(() => {
    if (!session) return;
    let closed = false;
    let ws: WebSocket | null = null;
    let retryTimer: number | null = null;

    const connect = () => {
      if (closed) return;
      const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
      const socket = new WebSocket(`${proto}//${window.location.host}/_r/${encodeURIComponent(artefactId)}/_ws`);
      ws = socket;
      wsRef.current = socket;
      wsReadyRef.current = false;
      socket.onopen = () => {
        const auth: Record<string, string> = { type: 'auth' };
        if (session.tabToken) auth.token = session.tabToken;
        if (!session.tabToken || session.anonymous) auth.anon_key = anonKey();
        socket.send(JSON.stringify(auth));
      };
      socket.onmessage = (ev) => {
        let msg: Record<string, unknown>;
        try {
          msg = JSON.parse(String(ev.data || '{}'));
        } catch {
          return;
        }
        const rosterChange = rosterRef.current.apply(msg, Date.now());
        if (rosterChange === 'roster') {
          publishRoster();
        } else if (rosterChange === 'state' && typeof msg.id === 'string') {
          portRef.current?.postMessage({ type: 'oa:presence:state', id: msg.id, state: msg.state ?? null });
          peersCbRef.current?.(rosterRef.current.list());
        } else if (msg.type === 'broadcast' && typeof msg.from === 'string') {
          portRef.current?.postMessage({ type: 'oa:presence:message', from: msg.from, data: msg.data });
        } else if (msg.type === 'ready') {
          wsReadyRef.current = true;
          selfRef.current = parseSelf(msg.self);
          for (const col of dbSubsRef.current) socket.send(JSON.stringify({ type: 'subscribe', collection: col }));
          for (const doc of crdtSubsRef.current) socket.send(JSON.stringify({ type: 'crdt_subscribe', doc }));
        } else if (msg.type === 'version_updated' && typeof msg.version === 'number' && !pinned) {
          portRef.current?.postMessage({ type: 'oa:version_updated', version: msg.version });
        } else if (
          (msg.type === 'crdt_subscribed' || msg.type === 'crdt_update' || msg.type === 'crdt_resync') &&
          typeof msg.doc === 'string' &&
          crdtSubsRef.current.has(msg.doc)
        ) {
          portRef.current?.postMessage({
            type: `oa:${msg.type.replace('_', ':')}`,
            doc: msg.doc,
            seq: typeof msg.seq === 'number' ? msg.seq : undefined,
            update: typeof msg.update === 'string' ? msg.update : undefined,
          });
        } else if (msg.type === 'doc_changed' && typeof msg.collection === 'string' && dbSubsRef.current.has(msg.collection)) {
          portRef.current?.postMessage({
            type: 'oa:db:change',
            collection: msg.collection,
            id: msg.id,
            op: msg.op,
            document: msg.document,
          });
        }
      };
      socket.onclose = (ev) => {
        if (wsRef.current === socket) {
          wsRef.current = null;
          wsReadyRef.current = false;
          selfRef.current = null;
          rosterRef.current.clear();
          publishRoster();
        }
        // Stop reconnecting on 1008 (policy violation / unauthorized or revoked session).
        if (!closed && ev.code !== 1008) {
          retryTimer = window.setTimeout(connect, 3000);
        }
      };
    };

    connect();
    const pruneTimer = window.setInterval(() => {
      if (rosterRef.current.prune(Date.now())) publishRoster();
    }, 15_000);
    return () => {
      closed = true;
      window.clearInterval(pruneTimer);
      if (retryTimer !== null) window.clearTimeout(retryTimer);
      try { ws?.close(); } catch { /* ignore */ }
    };
  }, [artefactId, session, pinned]);

  // 4. Keep comments, activeCommentId, draft pin, annotateMode, and focus synced into the iframe.
  useEffect(() => {
    sendAnnotationsOverPort(portRef.current);
  }, [comments, activeCommentId, hasDraftAnchor, annotateMode]);

  useEffect(() => {
    if (!downloadRequest || !portRef.current || !FILE_ID_RE.test(downloadRequest.id)) return;
    portRef.current.postMessage({
      type: 'oa:files:download',
      id: downloadRequest.id.toLowerCase(),
      name: Array.from(String(downloadRequest.name || '')).slice(0, MAX_FILE_NAME_CHARS).join(''),
    });
  }, [downloadRequest]);

  useEffect(() => {
    if (!exportRequest || exportRequest.tick === exportTickRef.current) return;
    exportTickRef.current = exportRequest.tick;
    if (exportRequest.format !== 'pdf' && exportRequest.format !== 'pptx') return;
    const run = exportRunnerRef.current;
    if (!run) {
      latestRef.current.onExportState?.({ phase: 'error', format: exportRequest.format, code: 'EXPORT_FAILED', message: 'The artefact is not ready' });
      return;
    }
    run(exportRequest.format).catch(() => {
      /* reported through onExportState */
    });
  }, [exportRequest]);

  useEffect(() => {
    if (focusComment && portRef.current) {
      portRef.current.postMessage({ type: 'oa:annotations:focus', id: focusComment.id });
    }
  }, [focusComment]);

  if (passwordGate) {
    return (
      <PasswordGate
        error={passwordGate.error}
        busy={false}
        onSubmit={(password) => {
          passwordRef.current = password;
          setPasswordGate(null);
          setPasswordTick((n) => n + 1);
        }}
      />
    );
  }

  if (errorMsg) {
    return (
      <div className="empty-state" style={{ margin: 24 }}>
        <p style={{ margin: 0, color: 'var(--danger, #f87171)' }}>{errorMsg}</p>
      </div>
    );
  }

  if (!session) {
    return (
      <div className="empty-state" style={{ margin: 24 }}>
        Starting the sandbox…
      </div>
    );
  }

  const dir = safePageDir(srcDir) ?? '';
  const iframeSrc = `${session.renderOrigin}/t/${encodeURIComponent(session.assetToken)}/${dir ? `${dir}/` : ''}${
    frameReloadKey > 0 ? `?r=${frameReloadKey}` : ''
  }`;

  return (
    <iframe
      ref={iframeRef}
      key={`${artefactId}-${session.assetToken}-${navTick}-${frameReloadKey}`}
      src={iframeSrc}
      title={title}
      data-testid="sandboxed-artefact-frame"
      className={className}
      style={style}
      // IMMUTABLE SECURITY INVARIANT: dedicated artefact origin only (see header). NEVER add
      // allow-top-navigation*, allow-popups-to-escape-sandbox or allow-modals.
      sandbox="allow-scripts allow-forms allow-popups allow-downloads allow-same-origin"
    />
  );
}
