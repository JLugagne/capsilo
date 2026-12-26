import React from 'react';
import { PresencePeer } from '../utils/presence';

function initials(name: string): string {
  const parts = name.trim().split(/[\s._-]+/).filter(Boolean);
  if (parts.length === 0) return '?';
  return (parts[0][0] + (parts.length > 1 ? parts[parts.length - 1][0] : '')).toUpperCase();
}

/** PresenceAvatars shows the other viewers of an artefact, one avatar per viewer (not per tab). */
export function PresenceAvatars({ peers, max = 5 }: { peers: PresencePeer[]; max?: number }) {
  const byUser = new Map<string, PresencePeer>();
  for (const p of peers) if (!byUser.has(p.user)) byUser.set(p.user, p);
  const viewers = [...byUser.values()];
  if (viewers.length === 0) return null;
  const shown = viewers.slice(0, max);
  const rest = viewers.length - shown.length;
  const label = `${viewers.length} other ${viewers.length === 1 ? 'viewer' : 'viewers'}: ${viewers.map((v) => v.name).join(', ')}`;
  return (
    <div className="row" style={{ gap: 0 }} data-testid="presence-avatars" aria-label={label} title={label}>
      {shown.map((p, i) => (
        <span
          key={p.user}
          data-testid="presence-avatar"
          title={p.name}
          style={{
            width: 24,
            height: 24,
            borderRadius: '50%',
            background: p.color,
            color: '#fff',
            fontSize: 10,
            fontWeight: 700,
            display: 'inline-flex',
            alignItems: 'center',
            justifyContent: 'center',
            border: '2px solid var(--bg, #111)',
            marginLeft: i === 0 ? 0 : -6,
          }}
        >
          {initials(p.name)}
        </span>
      ))}
      {rest > 0 && (
        <span className="subtle" style={{ fontSize: 11, marginLeft: 6 }}>+{rest}</span>
      )}
    </div>
  );
}
