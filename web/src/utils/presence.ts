/** A tab viewing the same artefact, as described by the renderer (never an email). */
export interface PresencePeer {
  id: string;
  user: string;
  name: string;
  color: string;
  anonymous: boolean;
  state?: unknown;
}

/** Maximum serialized size of a presence state or broadcast payload, enforced server-side too. */
export const MAX_PRESENCE_PAYLOAD = 4096;

/** Peers not confirmed by a heartbeat for this long belong to a vanished replica. */
export const PRESENCE_TTL_MS = 75_000;

function asPeer(raw: unknown): PresencePeer | null {
  if (!raw || typeof raw !== 'object') return null;
  const p = raw as Record<string, unknown>;
  if (typeof p.id !== 'string' || typeof p.name !== 'string') return null;
  return {
    id: p.id,
    user: typeof p.user === 'string' ? p.user : p.id,
    name: p.name.slice(0, 64),
    color: typeof p.color === 'string' && /^hsl\(\d{1,3} \d{1,3}% \d{1,3}%\)$/.test(p.color) ? p.color : 'hsl(220 10% 60%)',
    anonymous: Boolean(p.anonymous),
  };
}

/** PresenceRoster tracks the other tabs of an artefact from the renderer presence events. */
export class PresenceRoster {
  private peers = new Map<string, { peer: PresencePeer; seen: number }>();

  constructor(private readonly ttlMs = PRESENCE_TTL_MS) {}

  /** Applies a renderer message; returns 'roster' when membership changed, 'state' for a state update. */
  apply(msg: Record<string, unknown>, now: number): 'roster' | 'state' | null {
    switch (msg.type) {
      case 'presence_sync': {
        this.peers.clear();
        for (const raw of Array.isArray(msg.peers) ? msg.peers : []) {
          const peer = asPeer(raw);
          if (peer) this.peers.set(peer.id, { peer: { ...peer, state: (raw as { state?: unknown }).state }, seen: now });
        }
        return 'roster';
      }
      case 'presence_join': {
        const peer = asPeer(msg.peer);
        if (!peer) return null;
        this.peers.set(peer.id, { peer: { ...peer, state: msg.state ?? undefined }, seen: now });
        return 'roster';
      }
      case 'presence_update': {
        const entry = typeof msg.id === 'string' ? this.peers.get(msg.id) : undefined;
        if (!entry) return null;
        entry.peer = { ...entry.peer, state: msg.state ?? undefined };
        entry.seen = now;
        return 'state';
      }
      case 'presence_leave':
        return typeof msg.id === 'string' && this.peers.delete(msg.id) ? 'roster' : null;
      case 'presence_alive':
        for (const id of Array.isArray(msg.ids) ? msg.ids : []) {
          const entry = typeof id === 'string' ? this.peers.get(id) : undefined;
          if (entry) entry.seen = now;
        }
        return null;
      default:
        return null;
    }
  }

  /** Drops peers whose replica stopped sending heartbeats; returns whether any was removed. */
  prune(now: number): boolean {
    let changed = false;
    for (const [id, entry] of this.peers) {
      if (now - entry.seen > this.ttlMs) {
        this.peers.delete(id);
        changed = true;
      }
    }
    return changed;
  }

  get(id: string): PresencePeer | undefined {
    return this.peers.get(id)?.peer;
  }

  list(): PresencePeer[] {
    return [...this.peers.values()].map((e) => e.peer);
  }

  clear(): void {
    this.peers.clear();
  }
}

/** Parses a renderer self descriptor. */
export function parseSelf(raw: unknown): PresencePeer | null {
  return asPeer(raw);
}

/** Reports whether a value fits the presence payload limit once serialized. */
export function fitsPresencePayload(v: unknown): boolean {
  try {
    const s = JSON.stringify(v ?? null);
    return new TextEncoder().encode(s).length <= MAX_PRESENCE_PAYLOAD;
  } catch {
    return false;
  }
}
