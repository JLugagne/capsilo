import React, { useEffect, useState } from 'react';
import { Package } from 'lucide-react';
import '../styles/versions.css';
import { api, TemplateConflict, TemplatePageUpdate, TemplateResolution, TemplateUpdate } from '../api';
import { FileDiffView } from './VersionsPanel';

const CACHE_MAX_ENTRIES = 50;
const CACHE_TTL_MS = 2 * 60 * 1000;
const cache = new Map<string, { promise: Promise<TemplateUpdate | null>; expiresAt: number }>();

/** Fetches the template update report once per artefact version; evicts failures and bounds size/TTL. */
function loadUpdate(artefactId: string, version: number): Promise<TemplateUpdate | null> {
  const key = `${artefactId}@${version}`;
  const now = Date.now();
  const entry = cache.get(key);
  if (entry && entry.expiresAt > now) {
    cache.delete(key);
    cache.set(key, entry);
    return entry.promise;
  }
  if (entry) cache.delete(key);
  const promise = api.getTemplateUpdate(artefactId).catch(() => {
    cache.delete(key);
    return null;
  });
  if (cache.size >= CACHE_MAX_ENTRIES) {
    const oldestKey = cache.keys().next().value;
    if (oldestKey !== undefined) cache.delete(oldestKey);
  }
  cache.set(key, { promise, expiresAt: now + CACHE_TTL_MS });
  return promise;
}

const CONFLICT_LABEL: Record<string, string> = {
  both_changed: 'Changed here and in the template',
  deleted_locally: 'Deleted here, changed in the template',
  added_both: 'Added here and in the template',
  removed_in_template: 'Changed here, removed from the template',
  entry_file_removed: 'Entry file removed or renamed in the template',
};

function pageName(p: TemplatePageUpdate): string {
  return p.page === '' ? 'Main page' : `Page ${p.page}`;
}

function PathList({ label, paths }: { label: string; paths: string[] }) {
  if (paths.length === 0) return null;
  return (
    <div className="tplup-list">
      <span className="tplup-list-label">{label}</span>
      {paths.map((p) => (
        <code key={p} className="tplup-path">{p}</code>
      ))}
    </div>
  );
}

function ConflictRow({
  conflict,
  value,
  onChange,
}: {
  conflict: TemplateConflict;
  value: TemplateResolution;
  onChange: (v: TemplateResolution) => void;
}) {
  const name = `tplup-${conflict.path}`;
  return (
    <div className="tplup-conflict" data-testid="template-update-conflict" data-path={conflict.path}>
      <div className="tplup-conflict-head">
        <code className="tplup-path">{conflict.path}</code>
        <span className="tplup-kind">{CONFLICT_LABEL[conflict.kind] ?? conflict.kind}</span>
        {!conflict.resolvable ? (
          <span className="tplup-choice" data-testid="template-update-kept">
            Kept: an update never removes the entry file
          </span>
        ) : (
          <span className="tplup-choice" role="radiogroup" aria-label={`Resolution for ${conflict.path}`}>
            <label>
              <input type="radio" name={name} checked={value === 'mine'} onChange={() => onChange('mine')} data-testid="template-update-keep-mine" />
              Keep mine
            </label>
            <label>
              <input type="radio" name={name} checked={value === 'template'} onChange={() => onChange('template')} data-testid="template-update-take-template" />
              Take template
            </label>
          </span>
        )}
      </div>
      <FileDiffView f={conflict.diff} testId="template-update-diff" />
    </div>
  );
}

function TemplateUpdateDialog({
  artefactId,
  update,
  blocked,
  onClose,
  onApplied,
  notify,
}: {
  artefactId: string;
  update: TemplateUpdate;
  blocked: boolean;
  onClose: () => void;
  onApplied: () => void | Promise<void>;
  notify: (msg: string, kind?: 'ok' | 'error') => void;
}) {
  const [choices, setChoices] = useState<Record<string, Record<string, TemplateResolution>>>({});
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const pages = update.pages.filter((p) => p.status === 'update_available');

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const choose = (page: string, path: string, v: TemplateResolution) =>
    setChoices((prev) => ({ ...prev, [page]: { ...(prev[page] ?? {}), [path]: v } }));

  const apply = async () => {
    setBusy(true);
    setErr(null);
    try {
      const d = await api.applyTemplateUpdate(artefactId, update.version, choices);
      notify(`Template update applied as v${d.version.version}`, 'ok');
      await onApplied();
      onClose();
    } catch (ex) {
      const e = ex as Error & { code?: string };
      setErr(e.code === 'STALE_VERSION' ? 'The artefact changed in the meantime: reload it and review the update again.' : e.message);
      setBusy(false);
    }
  };

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div
        className="modal col"
        role="dialog"
        aria-modal="true"
        aria-labelledby="tplup-title"
        data-testid="template-update-dialog"
        style={{ gap: 14, maxWidth: 860, width: '100%', maxHeight: '85vh', overflowY: 'auto' }}
        onClick={(e) => e.stopPropagation()}
      >
        <h2 id="tplup-title" style={{ margin: 0, fontSize: 18 }}>
          Template update
        </h2>
        <p className="muted" style={{ margin: 0, fontSize: 13 }}>
          Applying publishes one new version (v{update.version + 1}); the history keeps the current one. Files you changed are
          listed as conflicts: keep yours or take the template's.
        </p>
        {update.truncated && (
          <div className="vdiff-note" role="status">
            Some diffs are too large to show in full.
          </div>
        )}
        {pages.map((p) => (
          <section key={p.page} className="tplup-page" data-testid="template-update-page">
            <h3 className="tplup-page-title">
              {pageName(p)} · <span className="muted">{p.template_label || p.template_key}</span>
            </h3>
            <PathList label="Added" paths={p.added} />
            <PathList label="Updated" paths={p.replaced} />
            <PathList label="Removed" paths={p.removed} />
            <PathList label="New data rules" paths={p.rules_added} />
            {p.default_rule && (
              <div className="vdiff-note" role="note" data-testid="template-update-default-rule">
                The template now uses <code>{p.default_rule.template}</code> for collections without a rule; this artefact keeps{' '}
                <code>{p.default_rule.current}</code>. Change it in the data rules panel if you want it.
              </div>
            )}
            {p.db_expected && (
              <div className="vdiff-note" role="note" data-testid="template-update-db-expected">
                The template expects a DocumentDB, which is off for this artefact. The update does not enable it: the owner can enable it
                in the settings if the new files need it.
              </div>
            )}
            {p.conflicts.map((c) => (
              <ConflictRow key={c.path} conflict={c} value={choices[p.page]?.[c.path] ?? 'mine'} onChange={(v) => choose(p.page, c.path, v)} />
            ))}
          </section>
        ))}
        {blocked && (
          <div className="vdiff-note" role="status">
            Publish or discard your unsaved edits before applying the update.
          </div>
        )}
        {err && (
          <div className="access-warning" role="alert">
            {err}
          </div>
        )}
        <div className="row" style={{ justifyContent: 'flex-end', gap: 8 }}>
          <button type="button" className="btn btn-ghost" onClick={onClose}>
            Cancel
          </button>
          <button type="button" className="btn btn-primary" disabled={busy || blocked} onClick={() => void apply()} data-testid="template-update-apply">
            {busy ? 'Applying…' : 'Apply update'}
          </button>
        </div>
      </div>
    </div>
  );
}

/**
 * "Template update available" banner for editors and owners of an artefact created from a
 * template. The report is fetched lazily, once per version; diffs are rendered as text.
 */
export function TemplateUpdateBanner({
  artefactId,
  version,
  canEdit,
  blocked = false,
  onApplied,
  notify,
}: {
  artefactId: string;
  version: number;
  canEdit: boolean;
  /** True while the editor holds unsaved edits: applying would discard them. */
  blocked?: boolean;
  onApplied: () => void | Promise<void>;
  notify: (msg: string, kind?: 'ok' | 'error') => void;
}) {
  const [update, setUpdate] = useState<TemplateUpdate | null>(null);
  const [open, setOpen] = useState(false);
  const [dismissed, setDismissed] = useState<string | null>(null);

  useEffect(() => {
    setUpdate(null);
    if (!canEdit || version <= 0) return;
    let alive = true;
    void loadUpdate(artefactId, version).then((u) => {
      if (alive) setUpdate(u);
    });
    return () => {
      alive = false;
    };
  }, [artefactId, version, canEdit]);

  const key = `${artefactId}@${version}`;
  if (!update?.available || update.version !== version || dismissed === key) return null;
  const labels = Array.from(new Set(update.pages.filter((p) => p.status === 'update_available').map((p) => p.template_label || p.template_key)));
  const conflicts = update.pages.reduce((n, p) => n + p.conflicts.length, 0);

  return (
    <>
      <div className="viewer-pinned-banner tplup-banner" role="status" data-testid="template-update-banner">
        <Package size={13} aria-hidden="true" />
        <span>
          Template update available{labels.length ? ` (${labels.join(', ')})` : ''}
          {conflicts > 0 ? ` · ${conflicts} conflict${conflicts > 1 ? 's' : ''}` : ''}
        </span>
        <button type="button" className="btn btn-ghost btn-sm" onClick={() => setOpen(true)} data-testid="template-update-review">
          Review
        </button>
        <button type="button" className="btn btn-ghost btn-sm" onClick={() => setDismissed(key)} aria-label="Dismiss">
          Later
        </button>
      </div>
      {open && (
        <TemplateUpdateDialog
          artefactId={artefactId}
          update={update}
          blocked={blocked}
          onClose={() => setOpen(false)}
          onApplied={onApplied}
          notify={notify}
        />
      )}
    </>
  );
}
