import React, { useCallback, useEffect, useState } from 'react';
import { RotateCcw, Trash2 } from 'lucide-react';
import { api, TrashItem } from '../api';

function daysLeft(iso: string): string {
  const days = Math.ceil((new Date(iso).getTime() - Date.now()) / 86_400_000);
  if (days <= 0) return 'purged soon';
  return days === 1 ? '1 day left' : `${days} days left`;
}

export function TrashView({
  notify,
  onRestored,
}: {
  notify: (msg: string, kind?: 'ok' | 'error') => void;
  onRestored: (id: string) => void;
}) {
  const [items, setItems] = useState<TrashItem[] | null>(null);
  const [confirmPurge, setConfirmPurge] = useState<string | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [confirmEmpty, setConfirmEmpty] = useState(false);
  const [emptying, setEmptying] = useState(false);

  const load = useCallback(() => {
    api
      .listTrash()
      .then(setItems)
      .catch((e) => notify((e as Error).message, 'error'));
  }, [notify]);

  useEffect(() => {
    load();
  }, [load]);

  const restore = async (id: string) => {
    setBusy(id);
    try {
      await api.restoreArtefact(id);
      notify('Artefact restored (public link stays off)', 'ok');
      onRestored(id);
    } catch (e) {
      notify((e as Error).message, 'error');
      load();
    } finally {
      setBusy(null);
    }
  };

  const purge = async (id: string) => {
    setBusy(id);
    try {
      await api.purgeTrashedArtefact(id);
      notify('Artefact deleted for good', 'ok');
      setConfirmPurge(null);
      load();
    } catch (e) {
      notify((e as Error).message, 'error');
    } finally {
      setBusy(null);
    }
  };

  const emptyTrash = async () => {
    setEmptying(true);
    try {
      const { purged } = await api.emptyTrash();
      notify(`Trash emptied: ${purged} artefact${purged === 1 ? '' : 's'} deleted for good`, 'ok');
      setConfirmEmpty(false);
    } catch (e) {
      notify((e as Error).message, 'error');
    } finally {
      setEmptying(false);
      load();
    }
  };

  const count = items?.length ?? 0;

  return (
    <div className="page-body">
      <div className="col" style={{ maxWidth: 860, gap: 18 }}>
        <div className="row between" style={{ alignItems: 'flex-start', gap: 16 }}>
          <div>
            <h1 className="dash-title">Trash</h1>
            <p className="muted" style={{ margin: '4px 0 0' }}>
              Deleted artefacts are hidden from everyone and lose their public link. Restore them before they are purged
              with their versions, shares, comments and DocumentDB.
            </p>
          </div>
          {count > 0 && (
            <button className="btn btn-danger" style={{ flexShrink: 0 }} onClick={() => setConfirmEmpty(true)} data-testid="empty-trash">
              <Trash2 size={14} /> Empty trash
            </button>
          )}
        </div>
        {items === null ? (
          <p className="subtle">Loading…</p>
        ) : items.length === 0 ? (
          <div className="panel">
            <p className="subtle" style={{ margin: 0 }}>The trash is empty.</p>
          </div>
        ) : (
          <div className="panel col" style={{ gap: 0, padding: 0 }}>
            {items.map((it, i) => (
              <div
                key={it.artefact.id}
                className="row between"
                style={{ padding: '12px 16px', borderTop: i === 0 ? 'none' : '1px solid var(--border)', gap: 12 }}
              >
                <div className="col" style={{ gap: 2, minWidth: 0 }}>
                  <strong style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{it.artefact.title}</strong>
                  <span className="subtle" style={{ fontSize: 12 }}>
                    Deleted {new Date(it.deleted_at).toLocaleString('en-US')} · {daysLeft(it.purge_at)}
                  </span>
                </div>
                <div className="row" style={{ gap: 8, flexShrink: 0 }}>
                  {confirmPurge === it.artefact.id ? (
                    <>
                      <button className="btn btn-sm btn-danger" disabled={busy === it.artefact.id} onClick={() => purge(it.artefact.id)}>
                        Delete for good
                      </button>
                      <button className="btn btn-sm btn-ghost" onClick={() => setConfirmPurge(null)}>Cancel</button>
                    </>
                  ) : (
                    <>
                      <button className="btn btn-sm" disabled={busy === it.artefact.id} onClick={() => restore(it.artefact.id)}>
                        <RotateCcw size={13} /> Restore
                      </button>
                      <button
                        className="btn btn-sm btn-ghost"
                        aria-label="Delete for good"
                        title="Delete for good"
                        onClick={() => setConfirmPurge(it.artefact.id)}
                      >
                        <Trash2 size={13} />
                      </button>
                    </>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
      </div>
      {confirmEmpty && (
        <div className="modal-backdrop" onClick={() => !emptying && setConfirmEmpty(false)}>
          <div
            className="modal col"
            role="dialog"
            aria-modal="true"
            aria-labelledby="empty-trash-title"
            data-testid="empty-trash-modal"
            style={{ gap: 16, maxWidth: 460 }}
            onClick={(e) => e.stopPropagation()}
          >
            <h2 id="empty-trash-title" style={{ margin: 0, fontSize: 18 }}>Empty the trash?</h2>
            <p className="subtle" style={{ margin: 0 }}>
              The {count} artefact{count === 1 ? '' : 's'} in the trash will be deleted for good, with their versions,
              shares, comments and DocumentDB. This cannot be undone.
            </p>
            <div className="row" style={{ justifyContent: 'flex-end', gap: 8 }}>
              <button className="btn" onClick={() => setConfirmEmpty(false)} disabled={emptying}>Cancel</button>
              <button className="btn btn-danger" onClick={emptyTrash} disabled={emptying} data-testid="confirm-empty-trash">
                <Trash2 size={14} /> Delete {count} for good
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
