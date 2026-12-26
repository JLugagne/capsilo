import React, { useEffect, useMemo, useState } from 'react';
import { Trash2 } from 'lucide-react';
import { api, Folder } from '../api';

function subtreeIds(folders: Folder[], rootId: string): string[] {
  const out = [rootId];
  const seen = new Set(out);
  for (let i = 0; i < out.length; i++) {
    for (const f of folders) {
      if (f.parent_id === out[i] && !seen.has(f.id)) {
        seen.add(f.id);
        out.push(f.id);
      }
    }
  }
  return out;
}

/**
 * Confirms a folder deletion and lets the owner choose whether the artefacts inside it
 * (subfolders included) are kept at the root or deleted with it.
 */
export function DeleteFolderModal({
  folder,
  folders,
  onClose,
  onDeleted,
}: {
  folder: Folder;
  folders: Folder[];
  onClose: () => void;
  onDeleted: (withContents: boolean, count: number) => void;
}) {
  const ids = useMemo(() => subtreeIds(folders, folder.id), [folders, folder.id]);
  const subfolders = ids.length - 1;
  const [count, setCount] = useState<number | null>(null);
  const [withContents, setWithContents] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  useEffect(() => {
    let alive = true;
    Promise.all(ids.map((id) => api.listMyArtefacts(id)))
      .then((lists) => { if (alive) setCount(lists.reduce((n, l) => n + l.length, 0)); })
      .catch((e) => { if (alive) setErr((e as Error).message); });
    return () => { alive = false; };
  }, [ids]);

  const empty = count === 0 && subfolders === 0;
  const contentsLabel = [
    count ? `${count} artefact${count > 1 ? 's' : ''}` : null,
    subfolders ? `${subfolders} subfolder${subfolders > 1 ? 's' : ''}` : null,
  ].filter(Boolean).join(' and ');

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setErr(null);
    try {
      await api.deleteFolder(folder.id, withContents);
      onDeleted(withContents, withContents ? count ?? 0 : 0);
    } catch (ex) {
      setErr((ex as Error).message);
      setBusy(false);
    }
  };

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <form
        className="modal col"
        role="dialog"
        aria-modal="true"
        aria-labelledby="delete-folder-title"
        data-testid="delete-folder-modal"
        style={{ gap: 16, maxWidth: 480 }}
        onSubmit={submit}
        onClick={(e) => e.stopPropagation()}
      >
        <h2 id="delete-folder-title" style={{ margin: 0, fontSize: 18 }}>
          Delete the folder “{folder.name}”?
        </h2>

        {count === null && !err && <p className="subtle" style={{ margin: 0 }}>Checking what it contains…</p>}
        {empty && <p className="subtle" style={{ margin: 0 }}>This folder is empty.</p>}

        {count !== null && !empty && (
          <fieldset className="col" style={{ gap: 10, border: 0, padding: 0, margin: 0 }}>
            <legend className="subtle" style={{ marginBottom: 10 }}>It contains {contentsLabel}.</legend>
            <label className="row" style={{ alignItems: 'flex-start', gap: 10 }}>
              <input
                type="radio"
                name="folder-contents"
                checked={!withContents}
                onChange={() => setWithContents(false)}
                data-testid="folder-keep-contents"
              />
              <span>
                <strong>Keep the artefacts</strong>
                <span className="subtle" style={{ display: 'block' }}>
                  They move to My artefacts{subfolders ? ' and the subfolders move to the top level' : ''}.
                </span>
              </span>
            </label>
            {count > 0 && (
              <label className="row" style={{ alignItems: 'flex-start', gap: 10 }}>
                <input
                  type="radio"
                  name="folder-contents"
                  checked={withContents}
                  onChange={() => setWithContents(true)}
                  data-testid="folder-delete-contents"
                />
                <span>
                  <strong>Delete the artefacts too</strong>
                  <span className="subtle" style={{ display: 'block' }}>
                    The {count} artefact{count > 1 ? 's' : ''}
                    {subfolders ? ' in this folder and its subfolders' : ''} go to the trash
                    {subfolders ? ', and the subfolders are deleted' : ''}.
                  </span>
                </span>
              </label>
            )}
          </fieldset>
        )}

        {err && (
          <div className="toast toast-error" style={{ maxWidth: 'none', boxShadow: 'none' }}>{err}</div>
        )}

        <div className="row" style={{ justifyContent: 'flex-end', gap: 8 }}>
          <button type="button" className="btn" onClick={onClose} disabled={busy}>Cancel</button>
          <button type="submit" className="btn btn-danger" disabled={busy || count === null} data-testid="confirm-delete-folder">
            <Trash2 size={14} /> {withContents ? 'Delete folder and artefacts' : 'Delete folder'}
          </button>
        </div>
      </form>
    </div>
  );
}
