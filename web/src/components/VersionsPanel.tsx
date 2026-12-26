import React, { useCallback, useEffect, useState } from 'react';
import { Check, Copy, Download, Eye, GitCompare, History, Maximize2, Minimize2, Pencil, RotateCcw, X } from 'lucide-react';
import '../styles/studio.css';
import '../styles/versions.css';
import { api, FileDiff, Version, VersionDiff } from '../api';
import { VersionOrigin } from './ProvenancePanel';

const LABEL_MAX = 80;

/** App-relative link pinned to one version; artefactId is a route-validated UUID. */
export function pinnedPath(artefactId: string, version: number): string {
  return `/a/${encodeURIComponent(artefactId)}?v=${version}`;
}

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

function formatDate(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? '' : d.toLocaleString('en-US', { dateStyle: 'medium', timeStyle: 'short' });
}

const STATUS_LABEL: Record<FileDiff['status'], string> = {
  added: 'Added',
  removed: 'Removed',
  modified: 'Modified',
  binary_changed: 'Binary changed',
};

/** Renders a server-computed diff strictly as text lines (never as HTML). */
export function DiffView({ diff }: { diff: VersionDiff }) {
  if (diff.files.length === 0) {
    return (
      <p className="vdiff-empty" data-testid="diff-view">
        v{diff.from} and v{diff.to} have identical files ({diff.unchanged} unchanged).
      </p>
    );
  }
  return (
    <div className="vdiff" data-testid="diff-view">
      <div className="vdiff-summary">
        v{diff.from} → v{diff.to}: {diff.files.length} changed file(s), {diff.unchanged} unchanged
      </div>
      {diff.truncated && (
        <div className="vdiff-note" role="status">
          This diff is too large to show in full: it was cut at the size limits.
        </div>
      )}
      {diff.files.map((f) => (
        <FileDiffView key={f.path} f={f} />
      ))}
    </div>
  );
}

/** One file of a diff. Every path and line is rendered as React text, never as HTML. */
export function FileDiffView({ f, testId = 'diff-file' }: { f: FileDiff; testId?: string }) {
  return (
    <section className="vdiff-file" data-testid={testId}>
      <header className="vdiff-file-head">
        <span className={`vdiff-status vdiff-status-${f.status}`}>{STATUS_LABEL[f.status] ?? f.status}</span>
        <code className="vdiff-path">{f.path}</code>
        {!f.binary && !f.too_large && (
          <span className="vdiff-counts tabular">
            <span className="vdiff-add-count">+{f.additions}</span> <span className="vdiff-del-count">-{f.deletions}</span>
          </span>
        )}
      </header>
      {f.binary ? (
        <div className="vdiff-note">Binary file: contents are not compared line by line.</div>
      ) : f.too_large ? (
        <div className="vdiff-note">File too large to compare line by line.</div>
      ) : (
        <div className="vdiff-lines mono" role="table" aria-label={`Changes in ${f.path}`}>
          {f.hunks.map((h, hi) => (
            <React.Fragment key={hi}>
              <div className="vdiff-hunk" role="row">
                @@ -{h.from_line},{h.from_count} +{h.to_line},{h.to_count} @@
              </div>
              {h.lines.map((l, li) => (
                <div key={li} className={`vdiff-line vdiff-${l.kind}`} role="row" data-testid="diff-line">
                  <span className="vdiff-sign" aria-hidden="true">
                    {l.kind === 'add' ? '+' : l.kind === 'delete' ? '-' : ' '}
                  </span>
                  <span className="vdiff-text">{l.text}</span>
                </div>
              ))}
            </React.Fragment>
          ))}
          {f.truncated && <div className="vdiff-note">Remaining changes in this file are not shown.</div>}
        </div>
      )}
    </section>
  );
}

interface VersionsPanelProps {
  artefactId: string;
  role: string;
  currentVersion: number;
  /** The version currently displayed by a pinned link, if any. */
  pinnedVersion?: number;
  /** Bumped by the parent to reload the list (after a publish, for instance). */
  refreshKey?: number;
  notify: (msg: string, kind?: 'ok' | 'error') => void;
  onOpenVersion: (version: number) => void;
  onRestored: () => void | Promise<void>;
}

/**
 * Version history: labels, compare any two versions, restore (as a new version) and
 * pinned read-only links. Every label, message and diff line is rendered as React text.
 */
export function VersionsPanel({
  artefactId,
  role,
  currentVersion,
  pinnedVersion,
  refreshKey = 0,
  notify,
  onOpenVersion,
  onRestored,
}: VersionsPanelProps) {
  const canEdit = role === 'editor' || role === 'owner';
  const [versions, setVersions] = useState<Version[]>([]);
  const [from, setFrom] = useState<number>(0);
  const [to, setTo] = useState<number>(0);
  const [diff, setDiff] = useState<VersionDiff | null>(null);
  const [diffBusy, setDiffBusy] = useState(false);
  const [diffFull, setDiffFull] = useState(false);
  const [editing, setEditing] = useState<number | null>(null);
  const [labelDraft, setLabelDraft] = useState('');
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const list = await api.listVersions(artefactId);
      setVersions(list);
      if (list.length >= 2) {
        setTo((cur) => (cur && list.some((v) => v.version === cur) ? cur : list[0].version));
        setFrom((cur) => (cur && list.some((v) => v.version === cur) ? cur : list[1].version));
      } else if (list.length === 1) {
        setFrom(list[0].version);
        setTo(list[0].version);
      }
    } catch (e) {
      notify((e as Error).message, 'error');
    }
  }, [artefactId, notify]);

  useEffect(() => {
    void load();
  }, [load, refreshKey, currentVersion]);

  useEffect(() => {
    if (!diffFull) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setDiffFull(false);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [diffFull]);

  const compare = async (a: number, b: number) => {
    if (!a || !b) return;
    setFrom(a);
    setTo(b);
    setDiffBusy(true);
    try {
      setDiff(await api.diffVersions(artefactId, a, b));
    } catch (e) {
      notify((e as Error).message, 'error');
    } finally {
      setDiffBusy(false);
    }
  };

  const saveLabel = async (version: number) => {
    const label = labelDraft.trim();
    if ([...label].length > LABEL_MAX) {
      notify(`Labels are at most ${LABEL_MAX} characters`, 'error');
      return;
    }
    setBusy(true);
    try {
      const updated = await api.labelVersion(artefactId, version, label);
      setVersions((list) => list.map((v) => (v.version === version ? { ...v, label: updated.label } : v)));
      setEditing(null);
      notify(label ? `v${version} labelled` : `Label removed from v${version}`, 'ok');
    } catch (e) {
      notify((e as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  const restore = async (version: number) => {
    if (!window.confirm(`Restore v${version}? This publishes a new version with its files; history is kept.`)) return;
    setBusy(true);
    try {
      const d = await api.rollbackVersion(artefactId, version);
      notify(`Restored v${version} as v${d.version.version}`, 'ok');
      await onRestored();
      await load();
    } catch (e) {
      notify((e as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  const copyPinned = async (version: number) => {
    const link = `${window.location.origin}${pinnedPath(artefactId, version)}`;
    try {
      await navigator.clipboard.writeText(link);
      notify(`Pinned link to v${version} copied`, 'ok');
    } catch {
      window.prompt('Copy this pinned link', link);
    }
  };

  return (
    <div className="versions-panel" data-testid="versions-panel">
      <div className="versions-title">
        <History size={14} aria-hidden="true" />
        <strong>History ({versions.length})</strong>
      </div>

      {versions.length >= 2 && (
        <form
          className="versions-compare"
          onSubmit={(e) => {
            e.preventDefault();
            void compare(from, to);
          }}
        >
          <label>
            <span>From</span>
            <select value={from} onChange={(e) => setFrom(Number(e.target.value))} data-testid="diff-from">
              {versions.map((v) => (
                <option key={v.id} value={v.version}>
                  v{v.version}{v.label ? ` · ${v.label}` : ''}
                </option>
              ))}
            </select>
          </label>
          <label>
            <span>To</span>
            <select value={to} onChange={(e) => setTo(Number(e.target.value))} data-testid="diff-to">
              {versions.map((v) => (
                <option key={v.id} value={v.version}>
                  v{v.version}{v.label ? ` · ${v.label}` : ''}
                </option>
              ))}
            </select>
          </label>
          <button type="submit" className="btn btn-sm btn-primary" disabled={diffBusy || from === to} data-testid="diff-compare">
            <GitCompare size={12} /> {diffBusy ? 'Comparing…' : 'Compare'}
          </button>
        </form>
      )}

      {diff && (
        <div className={`versions-diff ${diffFull ? 'is-full' : ''}`}>
          <div className="versions-diff-bar">
            <strong>Changes v{diff.from} → v{diff.to}</strong>
            <span className="versions-diff-actions">
              <button
                type="button"
                className="btn btn-ghost btn-sm"
                onClick={() => setDiffFull((f) => !f)}
                title={diffFull ? 'Exit full screen' : 'Full screen'}
                aria-label={diffFull ? 'Exit full screen' : 'Full screen'}
              >
                {diffFull ? <Minimize2 size={12} /> : <Maximize2 size={12} />}
              </button>
              <button type="button" className="btn btn-ghost btn-sm" onClick={() => { setDiff(null); setDiffFull(false); }} aria-label="Close diff">
                <X size={12} />
              </button>
            </span>
          </div>
          <DiffView diff={diff} />
        </div>
      )}

      <ul className="versions-list">
        {versions.map((v) => {
          const isCurrent = v.version === currentVersion;
          const isPinned = v.version === pinnedVersion;
          return (
            <li key={v.id} className={`versions-item ${isPinned ? 'is-pinned' : ''}`} data-testid="version-row" data-version={v.version}>
              <div className="versions-item-head">
                <span className={`studio-vtag mono tabular ${isCurrent ? 'is-current' : ''}`}>v{v.version}</span>
                {isCurrent && <span className="versions-badge">current</span>}
                {isPinned && <span className="versions-badge versions-badge-pinned">viewing</span>}
                {v.label && editing !== v.version && (
                  <span className="versions-label" data-testid="version-label" title={v.label}>
                    {v.label}
                  </span>
                )}
              </div>
              {editing === v.version ? (
                <form
                  className="versions-label-form"
                  onSubmit={(e) => {
                    e.preventDefault();
                    void saveLabel(v.version);
                  }}
                >
                  <input
                    className="input"
                    value={labelDraft}
                    maxLength={LABEL_MAX}
                    placeholder="Name this version (empty removes the label)"
                    aria-label={`Label for v${v.version}`}
                    data-testid="version-label-input"
                    autoFocus
                    onChange={(e) => setLabelDraft(e.target.value)}
                  />
                  <button type="submit" className="btn btn-sm btn-primary" disabled={busy} aria-label="Save label">
                    <Check size={12} />
                  </button>
                  <button type="button" className="btn btn-sm btn-ghost" onClick={() => setEditing(null)} aria-label="Cancel">
                    <X size={12} />
                  </button>
                </form>
              ) : null}
              <div className="versions-msg">{v.message || '—'}</div>
              <VersionOrigin origin={v.origin} />
              <div className="versions-meta tabular">
                {formatDate(v.created_at)} · {formatBytes(v.total_size_bytes)} · {v.file_count} file(s)
              </div>
              <div className="versions-actions">
                <a
                  className="studio-tool"
                  href={pinnedPath(artefactId, v.version)}
                  onClick={(e) => {
                    e.preventDefault();
                    onOpenVersion(v.version);
                  }}
                  title={`View v${v.version} (read-only)`}
                  data-testid="version-open"
                >
                  <Eye size={12} /> View
                </a>
                <button type="button" className="studio-tool" onClick={() => void copyPinned(v.version)} title="Copy a read-only link to exactly this version" data-testid="version-copy-link">
                  <Copy size={12} /> Copy pinned link
                </button>
                {!isCurrent && (
                  <button type="button" className="studio-tool" onClick={() => void compare(v.version, currentVersion)} title={`Compare v${v.version} with the current version`}>
                    <GitCompare size={12} /> Diff
                  </button>
                )}
                {canEdit && (
                  <button
                    type="button"
                    className="studio-tool"
                    onClick={() => {
                      setEditing(v.version);
                      setLabelDraft(v.label || '');
                    }}
                    title="Name this version"
                    data-testid="version-label-edit"
                  >
                    <Pencil size={12} /> Label
                  </button>
                )}
                {canEdit && !isCurrent && (
                  <button type="button" className="studio-tool" disabled={busy} onClick={() => void restore(v.version)} data-testid="version-restore">
                    <RotateCcw size={12} /> Restore this version
                  </button>
                )}
                {canEdit && (
                  <a className="studio-tool" href={api.exportURL(artefactId, v.version)} download title={`Download v${v.version} as a zip`}>
                    <Download size={12} /> Zip
                  </a>
                )}
              </div>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
