/**
 * Preview links (`/a/<id>#capsilo-preview=<ticket>`, minted by the MCP `create_preview_url`
 * tool) carry a single-use, read-only render ticket in the URL FRAGMENT, which browsers
 * never send to the server. The ticket is captured once at startup, removed from the
 * address bar, and exchanged exactly once at `/_r/<id>/_auth/exchange` like any viewer
 * ticket. It never reaches the artefact frame.
 */

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

interface CapturedPreview {
  artefactId: string;
  ticket: string;
}

export interface PreviewSession {
  asset_token: string;
  tab_token: string;
  role: string;
  render_origin: string;
  /** Pinned version of the session, 0 for the current version. */
  version?: number;
  /** Artefact title, sent only once the session is admitted. */
  title?: string;
}

function capture(): CapturedPreview | null {
  try {
    const hash = window.location.hash || '';
    if (!hash.startsWith('#capsilo-preview=')) return null;
    // Strip the secret from the address bar and history right away, even if decoding fails.
    window.history.replaceState(window.history.state, '', window.location.pathname + window.location.search);
    const ticket = decodeURIComponent(hash.slice('#capsilo-preview='.length));
    const m = /^\/a\/([^/]+)\/?$/.exec(window.location.pathname);
    const artefactId = m ? m[1].toLowerCase() : '';
    if (!UUID_RE.test(artefactId) || !/^[A-Za-z0-9_-]{16,128}$/.test(ticket)) return null;
    return { artefactId, ticket };
  } catch {
    return null;
  }
}

const captured = capture();
let exchange: Promise<PreviewSession> | null = null;

/** True when this page load is a preview of `artefactId` (renders chromeless). */
export function isPreviewOf(artefactId: string): boolean {
  return captured !== null && captured.artefactId === artefactId.toLowerCase();
}

/**
 * Exchanges the captured preview ticket for `artefactId`, at most once per page load
 * (memoized, so React StrictMode double effects and frame reloads reuse the session).
 * Returns null when this page load is not a preview of `artefactId`.
 */
export function previewSession(artefactId: string): Promise<PreviewSession> | null {
  if (!isPreviewOf(artefactId) || !captured) return null;
  if (!exchange) {
    exchange = fetch(`/_r/${encodeURIComponent(artefactId)}/_auth/exchange`, {
      method: 'POST',
      credentials: 'omit',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ticket: captured.ticket }),
    }).then(async (res) => {
      if (!res.ok) {
        throw Object.assign(new Error('This preview link is invalid, expired or already used.'), { status: res.status });
      }
      return (await res.json()) as PreviewSession;
    });
  }
  return exchange;
}
