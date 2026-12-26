import React, { useEffect, useRef, useState } from 'react';
import { ShieldAlert, Terminal, Trash2 } from 'lucide-react';
import '../styles/console.css';
import { ConsoleEntry, ConsoleEntryLevel, CONSOLE_MAX_ENTRIES } from '../utils/consoleRelay';

type ConsoleFilter = 'all' | 'errors' | 'warnings' | 'csp';

const FILTERS: { id: ConsoleFilter; label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'errors', label: 'Errors' },
  { id: 'warnings', label: 'Warnings' },
  { id: 'csp', label: 'CSP' },
];

const LEVEL_LABEL: Record<ConsoleEntryLevel, string> = {
  log: 'log',
  info: 'info',
  warn: 'warn',
  error: 'error',
  debug: 'debug',
  csp: 'CSP',
  dropped: 'dropped',
  system: 'studio',
};

function matches(filter: ConsoleFilter, level: ConsoleEntryLevel): boolean {
  switch (filter) {
    case 'errors':
      return level === 'error';
    case 'warnings':
      return level === 'warn';
    case 'csp':
      return level === 'csp';
    default:
      return true;
  }
}

function formatTime(at: number): string {
  const d = new Date(at);
  const pad = (n: number, w = 2) => String(n).padStart(w, '0');
  return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}.${pad(d.getMilliseconds(), 3)}`;
}

/**
 * Studio console: the artefact's console output, uncaught errors and CSP violations,
 * relayed by the Host Shell. Every entry is untrusted artefact text and is rendered as
 * React text only; nothing here is sent to the backend.
 */
export function ConsolePanel({ entries, onClear }: { entries: ConsoleEntry[]; onClear: () => void }) {
  const [filter, setFilter] = useState<ConsoleFilter>('all');
  const listRef = useRef<HTMLOListElement>(null);
  const visible = entries.filter((e) => matches(filter, e.level));
  const cspCount = entries.filter((e) => e.level === 'csp').length;

  useEffect(() => {
    const el = listRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [entries.length, filter]);

  return (
    <div className="console-panel" data-testid="console-panel">
      <div className="console-head">
        <span className="console-title">
          <Terminal size={14} /> Console
        </span>
        <button type="button" className="btn btn-ghost btn-sm" onClick={onClear} data-testid="console-clear" disabled={entries.length === 0}>
          <Trash2 size={13} /> Clear
        </button>
      </div>
      <div className="segmented console-filters" role="group" aria-label="Console filter">
        {FILTERS.map((f) => (
          <button
            key={f.id}
            type="button"
            className={`seg-btn ${filter === f.id ? 'active' : ''}`}
            aria-pressed={filter === f.id}
            onClick={() => setFilter(f.id)}
            data-testid={`console-filter-${f.id}`}
          >
            {f.label}
          </button>
        ))}
      </div>
      <p className="console-hint">
        Output of this browser tab only, never stored. Messages are truncated to 2 KB and capped at 50 per second; the
        last {CONSOLE_MAX_ENTRIES} are kept.
        {cspCount > 0 && (
          <span className="console-hint-csp">
            <ShieldAlert size={12} /> {cspCount} blocked by the artefact Content-Security-Policy.
          </span>
        )}
      </p>
      {visible.length === 0 ? (
        <p className="console-empty" data-testid="console-empty">
          No messages.
        </p>
      ) : (
        <ol className="console-list mono" ref={listRef}>
          {visible.map((e) => (
            <li key={e.id} className={`console-entry console-${e.level}`} data-testid="console-entry" data-level={e.level}>
              <span className="console-meta">
                <span className="console-time tabular">{formatTime(e.at)}</span>
                <span className="console-level">{LEVEL_LABEL[e.level]}</span>
              </span>
              <span className="console-text" data-testid="console-text">
                {e.text}
              </span>
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}
