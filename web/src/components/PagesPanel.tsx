import React, { useEffect, useState } from 'react';
import { ArrowDown, ArrowUp, Check, Eye, FilePlus2, Files, Pencil, Trash2, X } from 'lucide-react';
import '../styles/pages.css';
import { api, ArtefactDetail, ArtefactKind, ArtefactTemplate, Page } from '../api';

const BLANK = '';
const KINDS: ArtefactKind[] = ['code', 'document', 'presentation'];

function blankPageHTML(title: string): string {
  const esc = title.replace(/[&<>"']/g, (ch) => `&#${ch.charCodeAt(0)};`);
  return `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>${esc}</title>
</head>
<body>
  <h1>${esc}</h1>
</body>
</html>
`;
}

/** Lets the caller confirm that a page operation will drop unsaved editor changes. */
function confirmDiscard(hasUnsavedEdits: boolean | undefined): boolean {
  return !hasUnsavedEdits || window.confirm('Page changes publish a new version from the saved files: your unsaved edits will be lost. Continue?');
}

/** Form adding one page from a catalogue template or a blank HTML page. */
export function AddPageForm({
  artefactId,
  hasUnsavedEdits,
  onAdded,
  onCancel,
  notify,
}: {
  artefactId: string;
  hasUnsavedEdits?: boolean;
  onAdded: (detail: ArtefactDetail, slug: string) => void | Promise<void>;
  onCancel?: () => void;
  notify: (msg: string, kind?: 'ok' | 'error') => void;
}) {
  const [templates, setTemplates] = useState<ArtefactTemplate[] | null>(null);
  const [tpl, setTpl] = useState(BLANK);
  const [title, setTitle] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let alive = true;
    api
      .listTemplates()
      .then((list) => alive && setTemplates(list))
      .catch(() => alive && setTemplates([]));
    return () => {
      alive = false;
    };
  }, []);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    const t = title.trim();
    if (!t || busy || !confirmDiscard(hasUnsavedEdits)) return;
    setBusy(true);
    try {
      const detail = await api.addPage(
        artefactId,
        tpl === BLANK
          ? { title: t, kind: 'code', entry_file: 'index.html', files: [{ path: 'index.html', content: blankPageHTML(t), mime_type: 'text/html' }] }
          : { title: t, template: tpl },
      );
      const added = detail.pages[detail.pages.length - 1];
      notify(`Page "${t}" added (v${detail.version.version})`, 'ok');
      setTitle('');
      await onAdded(detail, added?.slug ?? '');
    } catch (ex) {
      notify((ex as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <form className="pages-add col" onSubmit={submit} data-testid="page-add-form">
      <label className="col" style={{ gap: 4 }}>
        <span className="subtle">Page title</span>
        <input className="input" value={title} maxLength={120} onChange={(e) => setTitle(e.target.value)} placeholder="Design B" required autoFocus data-testid="page-add-title" />
      </label>
      <label className="col" style={{ gap: 4 }}>
        <span className="subtle">Start from</span>
        <select className="select" value={tpl} onChange={(e) => setTpl(e.target.value)} data-testid="page-add-template">
          <option value={BLANK}>Blank HTML page</option>
          {templates?.map((t) => (
            <option key={t.key} value={t.key}>
              {t.label}
              {t.scope === 'group' ? ` (group ${t.group_name ?? ''})` : t.scope === 'org' ? ' (organisation)' : ''}
            </option>
          ))}
        </select>
      </label>
      <div className="row" style={{ justifyContent: 'flex-end', gap: 6 }}>
        {onCancel && (
          <button type="button" className="btn btn-ghost btn-sm" onClick={onCancel}>
            Cancel
          </button>
        )}
        <button type="submit" className="btn btn-primary btn-sm" disabled={busy || !title.trim()} data-testid="page-add-submit">
          <FilePlus2 size={12} /> {busy ? 'Adding…' : 'Add page'}
        </button>
      </div>
    </form>
  );
}

/** Modal around AddPageForm (viewer). */
export function AddPageModal(props: React.ComponentProps<typeof AddPageForm> & { onClose: () => void }) {
  const { onClose, ...rest } = props;
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);
  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal col" role="dialog" aria-modal="true" aria-label="Add a page" style={{ gap: 14, maxWidth: 440 }} onClick={(e) => e.stopPropagation()}>
        <div className="row between">
          <h3 style={{ fontSize: 16, margin: 0 }}>Add a page</h3>
          <button type="button" className="btn btn-ghost btn-icon" onClick={onClose} aria-label="Close">
            <X size={15} />
          </button>
        </div>
        <p className="subtle" style={{ margin: 0, fontSize: 12 }}>
          The page gets its own directory, DocumentDB collections and shared documents. Adding it publishes a new version.
        </p>
        <AddPageForm {...rest} onCancel={onClose} />
      </div>
    </div>
  );
}

/** Studio page management: select, add, rename, reorder and delete pages. */
export function PagesPanel({
  artefactId,
  pages,
  current,
  canEdit,
  hasUnsavedEdits,
  onSelect,
  onChanged,
  notify,
}: {
  artefactId: string;
  pages: Page[];
  current: string;
  canEdit: boolean;
  hasUnsavedEdits: boolean;
  onSelect: (slug: string) => void;
  /** Receives the published detail of every page operation. */
  onChanged: (detail: ArtefactDetail, select?: string) => Promise<void>;
  notify: (msg: string, kind?: 'ok' | 'error') => void;
}) {
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<string | null>(null);
  const [draft, setDraft] = useState<{ title: string; kind: ArtefactKind; entry: string }>({ title: '', kind: 'code', entry: '' });
  const [deleting, setDeleting] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [dragSlug, setDragSlug] = useState<string | null>(null);

  const run = async (op: () => Promise<ArtefactDetail>, ok: string, select?: string) => {
    if (busy || !confirmDiscard(hasUnsavedEdits)) return false;
    setBusy(true);
    try {
      const detail = await op();
      await onChanged(detail, select);
      notify(`${ok} (v${detail.version.version})`, 'ok');
      return true;
    } catch (ex) {
      const err = ex as Error & { code?: string };
      notify(err.code === 'LAST_PAGE' ? 'An artefact keeps at least one page.' : err.message, 'error');
      return false;
    } finally {
      setBusy(false);
    }
  };

  const reorder = (slugs: string[]) => {
    if (slugs.join('/') === pages.map((p) => p.slug).join('/')) return;
    void run(() => api.reorderPages(artefactId, slugs), 'Pages reordered', current || undefined);
  };

  const moveTo = (slug: string, to: number) => {
    const order = pages.map((p) => p.slug).filter((s) => s !== slug);
    order.splice(Math.max(0, Math.min(order.length, to)), 0, slug);
    reorder(order);
  };

  const saveEdit = async (p: Page) => {
    const title = draft.title.trim();
    if (!title) return;
    const input: { title?: string; kind?: ArtefactKind; entry_file?: string } = {};
    if (title !== p.title) input.title = title;
    if (draft.kind !== p.kind) input.kind = draft.kind;
    const entry = draft.entry.trim();
    if (entry && entry !== p.entry_file) input.entry_file = entry;
    if (Object.keys(input).length === 0) {
      setEditing(null);
      return;
    }
    if (await run(() => api.updatePage(artefactId, p.slug, input), `Page "${title}" updated`)) setEditing(null);
  };

  return (
    <div className="pages-panel col" data-testid="pages-panel">
      <div className="row between">
        <strong className="row" style={{ gap: 6 }}>
          <Files size={14} className="studio-ic-accent" /> Pages ({pages.length})
        </strong>
        {canEdit && !adding && (
          <button type="button" className="btn btn-sm btn-ghost" onClick={() => setAdding(true)} data-testid="pages-add-open">
            <FilePlus2 size={12} /> Add page
          </button>
        )}
      </div>

      {adding && canEdit && (
        <div className="panel" style={{ padding: 12 }}>
          <AddPageForm
            artefactId={artefactId}
            hasUnsavedEdits={hasUnsavedEdits}
            onCancel={() => setAdding(false)}
            onAdded={async (detail, slug) => {
              setAdding(false);
              await onChanged(detail, slug || undefined);
            }}
            notify={notify}
          />
        </div>
      )}

      <ol className="pages-list">
        {pages.map((p, i) => {
          const isCurrent = p.slug === current;
          return (
            <li
              key={p.slug}
              className={`pages-item ${isCurrent ? 'is-current' : ''} ${dragSlug === p.slug ? 'is-dragging' : ''}`}
              data-testid="pages-item"
              data-slug={p.slug}
              draggable={canEdit && !busy && editing === null}
              onDragStart={(e) => {
                setDragSlug(p.slug);
                e.dataTransfer.effectAllowed = 'move';
              }}
              onDragEnd={() => setDragSlug(null)}
              onDragOver={(e) => {
                if (dragSlug && dragSlug !== p.slug) e.preventDefault();
              }}
              onDrop={(e) => {
                e.preventDefault();
                if (dragSlug && dragSlug !== p.slug) moveTo(dragSlug, i);
                setDragSlug(null);
              }}
            >
              <div className="pages-item-head">
                <span className="pages-item-num tabular">{i + 1}</span>
                <button type="button" className="pages-item-title" onClick={() => onSelect(p.slug)} aria-current={isCurrent ? 'page' : undefined} title="Preview this page">
                  {p.title || p.slug}
                </button>
                {isCurrent && <Eye size={12} className="studio-ic-accent" aria-label="Previewed" />}
              </div>
              <div className="pages-item-meta mono">
                {p.dir === '' ? 'root' : `${p.dir}/`}
                {p.entry_file} · {p.kind}
                {p.template ? ` · ${p.template}` : ''}
              </div>

              {editing === p.slug ? (
                <form
                  className="pages-edit col"
                  onSubmit={(e) => {
                    e.preventDefault();
                    void saveEdit(p);
                  }}
                >
                  <input
                    className="input"
                    value={draft.title}
                    maxLength={120}
                    aria-label="Page title"
                    autoFocus
                    onChange={(e) => setDraft((d) => ({ ...d, title: e.target.value }))}
                    onKeyDown={(e) => {
                      if (e.key === 'Escape') setEditing(null);
                    }}
                    data-testid="page-rename-input"
                  />
                  <div className="row" style={{ gap: 6 }}>
                    <select className="select" value={draft.kind} aria-label="Page kind" onChange={(e) => setDraft((d) => ({ ...d, kind: e.target.value as ArtefactKind }))}>
                      {KINDS.map((k) => (
                        <option key={k} value={k}>
                          {k}
                        </option>
                      ))}
                    </select>
                    <input
                      className="input mono"
                      value={draft.entry}
                      aria-label="Entry file"
                      placeholder="index.html"
                      onChange={(e) => setDraft((d) => ({ ...d, entry: e.target.value }))}
                      style={{ flex: 1, minWidth: 0 }}
                    />
                  </div>
                  <div className="row" style={{ justifyContent: 'flex-end', gap: 6 }}>
                    <button type="button" className="btn btn-ghost btn-sm" onClick={() => setEditing(null)}>
                      Cancel
                    </button>
                    <button type="submit" className="btn btn-primary btn-sm" disabled={busy || !draft.title.trim()} data-testid="page-rename-save">
                      <Check size={12} /> Save
                    </button>
                  </div>
                </form>
              ) : deleting === p.slug ? (
                <div className="pages-confirm" role="alert">
                  <span>
                    {p.dir === ''
                      ? 'Delete the root page and every file outside pages/?'
                      : `Delete this page and every file under ${p.dir}/?`}{' '}
                    Its DocumentDB data is kept.
                  </span>
                  <div className="row" style={{ gap: 6 }}>
                    <button
                      type="button"
                      className="btn btn-danger btn-sm"
                      disabled={busy}
                      data-testid="page-delete-confirm"
                      onClick={async () => {
                        const next = pages.find((x) => x.slug !== p.slug)?.slug;
                        if (await run(() => api.deletePage(artefactId, p.slug), `Page "${p.title}" deleted`, isCurrent ? next : undefined)) setDeleting(null);
                      }}
                    >
                      Delete
                    </button>
                    <button type="button" className="btn btn-ghost btn-sm" onClick={() => setDeleting(null)}>
                      Cancel
                    </button>
                  </div>
                </div>
              ) : (
                canEdit && (
                  <div className="pages-item-actions">
                    <button type="button" className="studio-c-iconbtn" disabled={busy || i === 0} onClick={() => moveTo(p.slug, i - 1)} title="Move up" aria-label={`Move ${p.title} up`}>
                      <ArrowUp size={13} />
                    </button>
                    <button type="button" className="studio-c-iconbtn" disabled={busy || i === pages.length - 1} onClick={() => moveTo(p.slug, i + 1)} title="Move down" aria-label={`Move ${p.title} down`}>
                      <ArrowDown size={13} />
                    </button>
                    <button
                      type="button"
                      className="studio-c-iconbtn"
                      disabled={busy}
                      onClick={() => {
                        setEditing(p.slug);
                        setDeleting(null);
                        setDraft({ title: p.title, kind: p.kind, entry: p.entry_file });
                      }}
                      title="Rename or change the entry file"
                      aria-label={`Edit ${p.title}`}
                      data-testid="page-rename"
                    >
                      <Pencil size={13} />
                    </button>
                    {pages.length > 1 && (
                      <button
                        type="button"
                        className="studio-c-iconbtn"
                        disabled={busy}
                        onClick={() => {
                          setDeleting(p.slug);
                          setEditing(null);
                        }}
                        title="Delete page"
                        aria-label={`Delete ${p.title}`}
                        data-testid="page-delete"
                      >
                        <Trash2 size={13} className="studio-ic-rose" />
                      </button>
                    )}
                  </div>
                )
              )}
            </li>
          );
        })}
      </ol>
      {canEdit && pages.length > 1 && <p className="subtle" style={{ margin: 0, fontSize: 11.5 }}>Drag pages or use the arrows to reorder them.</p>}
    </div>
  );
}
