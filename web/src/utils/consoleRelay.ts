/**
 * Console and CSP violation relay (S1). The artefact runtime posts `console.*` output,
 * uncaught errors and `securitypolicyviolation` events over the authenticated
 * MessageChannel bridge. Artefact code is hostile and owns the port, so every message is
 * re-validated here: exact shape, allowlisted level, primitive string text truncated to
 * CONSOLE_MAX_TEXT, rate-capped, and rendered by the studio strictly as React text.
 * Entries never leave the browser (nothing is sent to the backend).
 */

export type ConsoleLevel = 'log' | 'info' | 'warn' | 'error' | 'debug' | 'csp';

export type ConsoleEntryLevel = ConsoleLevel | 'dropped' | 'system';

export interface ConsoleEntry {
  id: number;
  level: ConsoleEntryLevel;
  text: string;
  /** Milliseconds since the epoch, taken by the Host Shell (never by the artefact). */
  at: number;
}

export type ConsoleRelayMessage =
  | { kind: 'entry'; level: ConsoleLevel; text: string }
  | { kind: 'dropped'; count: number };

/** Maximum characters kept from one relayed message (the runtime truncates to the same). */
export const CONSOLE_MAX_TEXT = 2048;
/** Messages accepted per second per frame; the rest are counted as dropped. */
export const CONSOLE_MAX_PER_SECOND = 50;
/** Entries kept in the studio panel (oldest are discarded first). */
export const CONSOLE_MAX_ENTRIES = 500;

const LEVELS: ReadonlySet<string> = new Set(['log', 'info', 'warn', 'error', 'debug', 'csp']);
const ENTRY_KEYS: ReadonlySet<string> = new Set(['type', 'level', 'text']);
const DROPPED_KEYS: ReadonlySet<string> = new Set(['type', 'count']);
const UNSAFE_CHARS = /[\u0000-\u0008\u000B-\u001F\u007F‎‏‪-‮⁦-⁩]/g;

function hasOnlyKeys(m: Record<string, unknown>, allowed: ReadonlySet<string>): boolean {
  return Object.keys(m).every((k) => allowed.has(k));
}

/** Truncates relayed text and strips control and bidi-override characters (spoofing). */
export function sanitizeConsoleText(raw: string): string {
  const cut = raw.length > CONSOLE_MAX_TEXT ? `${raw.slice(0, CONSOLE_MAX_TEXT)}…` : raw;
  return cut.replace(UNSAFE_CHARS, '');
}

/**
 * Validates a message received on the bridge port. Returns null for anything that is not
 * exactly `{type:'oa:console', level, text}` or `{type:'oa:console:dropped', count}`.
 */
export function parseConsoleMessage(d: unknown): ConsoleRelayMessage | null {
  if (!d || typeof d !== 'object' || Array.isArray(d)) return null;
  const m = d as Record<string, unknown>;
  if (m.type === 'oa:console') {
    if (!hasOnlyKeys(m, ENTRY_KEYS)) return null;
    if (typeof m.level !== 'string' || !LEVELS.has(m.level)) return null;
    if (typeof m.text !== 'string') return null;
    return { kind: 'entry', level: m.level as ConsoleLevel, text: sanitizeConsoleText(m.text) };
  }
  if (m.type === 'oa:console:dropped') {
    if (!hasOnlyKeys(m, DROPPED_KEYS)) return null;
    const count = m.count;
    if (typeof count !== 'number' || !Number.isSafeInteger(count) || count < 1 || count > 1_000_000_000) return null;
    return { kind: 'dropped', count };
  }
  return null;
}

/** Fixed one-second window limiter for relayed console messages. */
export class ConsoleRateLimiter {
  private windowStart = 0;
  private count = 0;

  constructor(private readonly maxPerSecond = CONSOLE_MAX_PER_SECOND) {}

  allow(now: number): boolean {
    if (now - this.windowStart >= 1000 || now < this.windowStart) {
      this.windowStart = now;
      this.count = 0;
    }
    if (this.count >= this.maxPerSecond) return false;
    this.count++;
    return true;
  }
}

/** Appends a batch to the panel entries, keeping at most CONSOLE_MAX_ENTRIES. */
export function appendConsoleEntries(prev: ConsoleEntry[], batch: ConsoleEntry[]): ConsoleEntry[] {
  if (batch.length === 0) return prev;
  const next = prev.concat(batch);
  return next.length > CONSOLE_MAX_ENTRIES ? next.slice(next.length - CONSOLE_MAX_ENTRIES) : next;
}

export function droppedText(count: number, byHost: boolean): string {
  const noun = count === 1 ? 'message' : 'messages';
  return byHost
    ? `${count} ${noun} dropped by the studio (more than ${CONSOLE_MAX_PER_SECOND} per second)`
    : `${count} ${noun} dropped by the artefact runtime (more than ${CONSOLE_MAX_PER_SECOND} per second)`;
}
