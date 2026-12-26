import React, { useCallback, useEffect, useRef, useState } from 'react';
import { Activity, RefreshCw, ShieldCheck } from 'lucide-react';
import '../styles/activity.css';
import { api } from '../api';
import { actionLabel, detailEntries, formatEventDate } from '../utils/events';
import { ViewsChart } from './ViewsChart';

interface ListedEvent {
  id: string;
  action: string;
  actor_name?: string;
  details: Record<string, string>;
  created_at: string;
}

type Notify = (msg: string, kind?: 'ok' | 'error') => void;

/** Renders events strictly as React text: actions, actors and details are untrusted. */
function EventList({ items, showActor }: { items: ListedEvent[]; showActor: boolean }) {
  return (
    <ul className="activity-list">
      {items.map((ev) => {
        const details = detailEntries(ev.details);
        return (
          <li key={ev.id} className="activity-item" data-testid="activity-item" data-action={ev.action}>
            <div className="activity-head">
              <span className="activity-action">{actionLabel(ev.action)}</span>
              {showActor && <span className="activity-actor">by {ev.actor_name || 'anonymous visitor'}</span>}
              <span className="activity-date tabular">{formatEventDate(ev.created_at)}</span>
            </div>
            {details.length > 0 && (
              <dl className="activity-details">
                {details.map(([label, value]) => (
                  <React.Fragment key={label}>
                    <dt>{label}</dt>
                    <dd data-testid="activity-detail">{value}</dd>
                  </React.Fragment>
                ))}
              </dl>
            )}
          </li>
        );
      })}
    </ul>
  );
}

function usePagedEvents<T extends ListedEvent>(load: (before?: string) => Promise<{ items: T[]; next_before?: string }>, notify: Notify) {
  const [items, setItems] = useState<T[] | null>(null);
  const [next, setNext] = useState<string | undefined>();
  const [busy, setBusy] = useState(false);
  const notifyRef = useRef(notify);
  notifyRef.current = notify;

  const refresh = useCallback(async () => {
    setBusy(true);
    try {
      const page = await load();
      setItems(page.items);
      setNext(page.next_before);
    } catch (e) {
      notifyRef.current((e as Error).message, 'error');
      setItems([]);
    } finally {
      setBusy(false);
    }
  }, [load]);

  const more = useCallback(async () => {
    if (!next) return;
    setBusy(true);
    try {
      const page = await load(next);
      setItems((prev) => [...(prev ?? []), ...page.items]);
      setNext(page.next_before);
    } catch (e) {
      notifyRef.current((e as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  }, [load, next]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  return { items, next, busy, refresh, more };
}

/** Owner-only event log of one artefact (the server answers 403/404 to anyone else). */
export function ActivityPanel({ artefactId, notify }: { artefactId: string; notify: Notify }) {
  const load = useCallback((before?: string) => api.listEvents(artefactId, before), [artefactId]);
  const { items, next, busy, refresh, more } = usePagedEvents(load, notify);
  return (
    <div className="activity-panel" data-testid="activity-panel">
      <div className="row between">
        <strong className="activity-title">
          <Activity size={14} /> Activity
        </strong>
        <button type="button" className="btn btn-ghost btn-sm" onClick={() => void refresh()} disabled={busy} title="Refresh">
          <RefreshCw size={12} />
        </button>
      </div>
      <ViewsChart artefactId={artefactId} notify={notify} />
      <p className="activity-hint">Only you, the owner, see this log. Entries are kept 180 days.</p>
      {items === null ? (
        <span className="activity-empty">Loading…</span>
      ) : items.length === 0 ? (
        <span className="activity-empty">No activity recorded yet.</span>
      ) : (
        <EventList items={items} showActor />
      )}
      {next && (
        <button type="button" className="btn btn-ghost btn-sm" onClick={() => void more()} disabled={busy}>
          Load older entries
        </button>
      )}
    </div>
  );
}

/** The signed-in user's own security events (sign-ins, tokens, MCP authorizations). */
export function SecurityActivity({ notify }: { notify: Notify }) {
  const load = useCallback((before?: string) => api.listSecurityEvents(before), []);
  const { items, next, busy, refresh, more } = usePagedEvents(load, notify);
  return (
    <div className="panel col activity-panel" style={{ gap: 12 }} data-testid="security-activity">
      <div className="row between">
        <strong className="activity-title">
          <ShieldCheck size={16} color="var(--accent)" /> Security activity
        </strong>
        <button type="button" className="btn btn-ghost btn-sm" onClick={() => void refresh()} disabled={busy} title="Refresh">
          <RefreshCw size={12} /> Refresh
        </button>
      </div>
      <p className="activity-hint">
        Sign-ins, access tokens and MCP client authorizations on your account over the last 180 days. No IP address is stored.
      </p>
      {items === null ? (
        <span className="activity-empty">Loading…</span>
      ) : items.length === 0 ? (
        <span className="activity-empty">No security events yet.</span>
      ) : (
        <EventList items={items} showActor={false} />
      )}
      {next && (
        <button type="button" className="btn btn-ghost btn-sm" onClick={() => void more()} disabled={busy}>
          Load older entries
        </button>
      )}
    </div>
  );
}
