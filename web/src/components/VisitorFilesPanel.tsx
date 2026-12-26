import React, { useCallback, useEffect, useState } from 'react';
import { Download, FolderOpen, Plus, RefreshCw, Save, ShieldCheck, Trash2, Upload } from 'lucide-react';
import { api, FilePolicy, FileRules, VisitorFile, VisitorFileBucket } from '../api';

const POLICIES: { value: FilePolicy; label: string; hint: string }[] = [
  { value: 'owner_write', label: 'Owner write', hint: 'Contributors upload and only delete their own files.' },
  { value: 'open', label: 'Open', hint: 'Any contributor uploads and deletes any file.' },
  { value: 'append_only', label: 'Append only', hint: 'Contributors can only upload.' },
  { value: 'read_own', label: 'Read own', hint: 'Owner write, and non-editors only see their own files.' },
  { value: 'editor_only', label: 'Editors only', hint: 'Only editors and owners upload.' },
];

const BUCKET_RE = /^[a-zA-Z0-9][a-zA-Z0-9_-]{0,99}$/;
const PAGE_SIZE = 50;

function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}

interface RuleRow {
  bucket: string;
  policy: FilePolicy;
}

/**
 * Studio panel for visitor uploads (editors and owners): the uploads switch, the bucket
 * access rules (owner only) and the uploaded files. It only ever handles metadata: file bytes are
 * never fetched or rendered by the app. Downloads go through the mounted artefact frame
 * (onDownload), which fetches the file from its own origin.
 */
export function VisitorFilesPanel({
  artefactId,
  uploadsEnabled,
  canEdit,
  isOwner,
  onChanged,
  onDownload,
  notify,
}: {
  artefactId: string;
  uploadsEnabled: boolean;
  canEdit: boolean;
  /** Bucket rules are owner only, like DocumentDB rules. */
  isOwner: boolean;
  onChanged: () => Promise<void>;
  /** Undefined when no artefact frame is mounted (code layout). */
  onDownload?: (file: VisitorFile) => void;
  notify: (m: string, k?: 'ok' | 'error') => void;
}) {
  const [enabled, setEnabled] = useState(uploadsEnabled);
  const [switching, setSwitching] = useState(false);
  const [def, setDef] = useState<FilePolicy>('owner_write');
  const [rows, setRows] = useState<RuleRow[]>([]);
  const [savingRules, setSavingRules] = useState(false);
  const [buckets, setBuckets] = useState<VisitorFileBucket[]>([]);
  const [active, setActive] = useState('');
  const [files, setFiles] = useState<VisitorFile[]>([]);
  const [total, setTotal] = useState(0);

  useEffect(() => setEnabled(uploadsEnabled), [uploadsEnabled]);

  const loadBuckets = useCallback(async () => {
    try {
      const list = await api.visitorFileBuckets(artefactId);
      setBuckets(list);
      setActive((cur) => (cur && list.some((b) => b.bucket === cur) ? cur : list[0]?.bucket ?? ''));
    } catch (e) {
      notify((e as Error).message, 'error');
    }
  }, [artefactId, notify]);

  useEffect(() => {
    let cancelled = false;
    api
      .getFileRules(artefactId)
      .then((r) => {
        if (cancelled) return;
        setDef(r.default);
        setRows(Object.entries(r.buckets).map(([bucket, policy]) => ({ bucket, policy })));
      })
      .catch((e) => notify((e as Error).message, 'error'));
    void loadBuckets();
    return () => {
      cancelled = true;
    };
  }, [artefactId, notify, loadBuckets]);

  useEffect(() => {
    if (!active) {
      setFiles([]);
      setTotal(0);
      return;
    }
    let cancelled = false;
    api
      .listVisitorFiles(artefactId, active, PAGE_SIZE, 0)
      .then((r) => {
        if (cancelled) return;
        setFiles(r.items);
        setTotal(r.total);
      })
      .catch((e) => notify((e as Error).message, 'error'));
    return () => {
      cancelled = true;
    };
  }, [artefactId, active, notify]);

  const toggle = async (next: boolean) => {
    setSwitching(true);
    try {
      const r = await api.setVisitorUploads(artefactId, next);
      setEnabled(r.uploads_enabled);
      await onChanged();
      notify(r.uploads_enabled ? 'Visitor uploads turned on' : 'Visitor uploads turned off', 'ok');
    } catch (e) {
      notify((e as Error).message, 'error');
    } finally {
      setSwitching(false);
    }
  };

  const saveRules = async () => {
    const out: FileRules['buckets'] = {};
    for (const r of rows) {
      const name = r.bucket.trim();
      if (!BUCKET_RE.test(name)) {
        notify(`Invalid bucket name: "${name}"`, 'error');
        return;
      }
      out[name] = r.policy;
    }
    setSavingRules(true);
    try {
      const saved = await api.setFileRules(artefactId, { default: def, buckets: out });
      setDef(saved.default);
      setRows(Object.entries(saved.buckets).map(([bucket, policy]) => ({ bucket, policy })));
      notify('Bucket rules saved', 'ok');
      await loadBuckets();
    } catch (e) {
      notify((e as Error).message, 'error');
    } finally {
      setSavingRules(false);
    }
  };

  const loadMore = async () => {
    try {
      const r = await api.listVisitorFiles(artefactId, active, PAGE_SIZE, files.length);
      setFiles([...files, ...r.items]);
      setTotal(r.total);
    } catch (e) {
      notify((e as Error).message, 'error');
    }
  };

  const remove = async (f: VisitorFile) => {
    try {
      await api.deleteVisitorFile(artefactId, f.id);
      setFiles(files.filter((x) => x.id !== f.id));
      setTotal((t) => Math.max(0, t - 1));
      notify('File deleted', 'ok');
      await loadBuckets();
    } catch (e) {
      notify((e as Error).message, 'error');
    }
  };

  const hint = (p: FilePolicy) => POLICIES.find((x) => x.value === p)?.hint ?? '';

  return (
    <div className="col" style={{ gap: 16 }} data-testid="visitor-files-panel">
      <div className="panel col" style={{ gap: 8 }}>
        <label className="row" style={{ gap: 8, alignItems: 'center' }}>
          <input
            type="checkbox"
            data-testid="visitor-uploads-toggle"
            checked={enabled}
            disabled={!canEdit || switching}
            onChange={(e) => void toggle(e.target.checked)}
          />
          <Upload size={14} className="studio-ic-accent" />
          <strong>Visitor uploads</strong>
        </label>
        <span className="subtle" style={{ fontSize: 12 }}>
          Signed-in contributors upload images, audio, video, PDF, text, CSV and JSON files through{' '}
          <code>window.artefactFiles</code>. Anonymous visitors never upload. Files count toward the artefact data quota
          (shared with the DocumentDB) and your storage usage. Turning uploads off keeps existing files.
        </span>
      </div>

      <div className="panel col" style={{ gap: 10 }} data-testid="visitor-file-rules">
        <div className="row between">
          <div className="row">
            <ShieldCheck size={16} className="studio-ic-accent" />
            <strong>Bucket rules</strong>
          </div>
          <span className="subtle" style={{ fontSize: 12 }}>Editors and owners bypass every rule</span>
        </div>
        {!isOwner && (
          <span className="subtle" style={{ fontSize: 12 }} data-testid="visitor-file-rules-owner-only">
            Only the owner changes bucket rules (here, through MCP or in their artefact.json), like DocumentDB rules.
          </span>
        )}
        <div className="row" style={{ gap: 8, alignItems: 'center' }}>
          <span style={{ width: 180 }}>Default (other buckets)</span>
          <select className="input" value={def} disabled={!isOwner} onChange={(e) => setDef(e.target.value as FilePolicy)}>
            {POLICIES.map((p) => (
              <option key={p.value} value={p.value}>{p.label}</option>
            ))}
          </select>
          <span className="subtle" style={{ fontSize: 12 }}>{hint(def)}</span>
        </div>
        {rows.map((r, i) => (
          <div key={i} className="row" style={{ gap: 8, alignItems: 'center' }}>
            <input
              className="input mono"
              style={{ width: 180 }}
              value={r.bucket}
              disabled={!isOwner}
              placeholder="bucket"
              onChange={(e) => setRows(rows.map((x, j) => (j === i ? { ...x, bucket: e.target.value } : x)))}
            />
            <select
              className="input"
              value={r.policy}
              disabled={!isOwner}
              onChange={(e) => setRows(rows.map((x, j) => (j === i ? { ...x, policy: e.target.value as FilePolicy } : x)))}
            >
              {POLICIES.map((p) => (
                <option key={p.value} value={p.value}>{p.label}</option>
              ))}
            </select>
            <span className="subtle" style={{ fontSize: 12, flex: 1 }}>{hint(r.policy)}</span>
            {isOwner && (
              <button className="btn btn-sm" aria-label="Remove rule" onClick={() => setRows(rows.filter((_, j) => j !== i))}>
                <Trash2 size={13} />
              </button>
            )}
          </div>
        ))}
        {isOwner && (
          <div className="row" style={{ gap: 8 }}>
            <button className="btn btn-sm" onClick={() => setRows([...rows, { bucket: '', policy: 'append_only' }])}>
              <Plus size={13} /> Bucket rule
            </button>
            <button className="btn btn-sm btn-primary" disabled={savingRules} onClick={saveRules}>
              <Save size={13} /> Save rules
            </button>
          </div>
        )}
      </div>

      <div className="panel col" style={{ gap: 10 }}>
        <div className="row between">
          <div className="row">
            <FolderOpen size={16} className="studio-ic-accent" />
            <strong>Uploaded files</strong>
          </div>
          <button className="btn btn-sm" aria-label="Refresh files" onClick={() => void loadBuckets()}>
            <RefreshCw size={13} />
          </button>
        </div>
        {buckets.length === 0 ? (
          <span className="subtle">No visitor files yet.</span>
        ) : (
          <div className="row" style={{ flexWrap: 'wrap' }}>
            {buckets.map((b) => (
              <button
                key={b.bucket}
                className={`btn btn-sm ${active === b.bucket ? 'btn-primary' : ''}`}
                title={`${b.policy} · ${formatBytes(b.bytes)}`}
                onClick={() => setActive(b.bucket)}
              >
                {b.bucket} <span className="tabular" style={{ opacity: 0.75 }}>({b.files})</span>
              </button>
            ))}
          </div>
        )}
        {active && (
          <table className="table" style={{ width: '100%', fontSize: 12 }}>
            <thead>
              <tr>
                <th style={{ textAlign: 'left' }}>Name</th>
                <th style={{ textAlign: 'left' }}>Type</th>
                <th style={{ textAlign: 'right' }}>Size</th>
                <th style={{ textAlign: 'left' }}>Uploaded by</th>
                <th style={{ textAlign: 'left' }}>Date</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {files.map((f) => (
                <tr key={f.id} data-testid="visitor-file-row">
                  <td className="mono" style={{ wordBreak: 'break-all' }}>{f.name}</td>
                  <td>{f.content_type}</td>
                  <td className="tabular" style={{ textAlign: 'right' }}>{formatBytes(f.size)}</td>
                  <td>{f.created_by_name || '—'}</td>
                  <td>{new Date(f.created_at).toLocaleString('en-US')}</td>
                  <td style={{ whiteSpace: 'nowrap' }}>
                    {onDownload ? (
                      <button className="btn btn-sm" aria-label={`Download ${f.name}`} onClick={() => onDownload(f)}>
                        <Download size={13} />
                      </button>
                    ) : null}
                    {canEdit && (
                      <button
                        className="btn btn-sm"
                        data-testid="visitor-file-delete"
                        aria-label={`Delete ${f.name}`}
                        onClick={() => void remove(f)}
                      >
                        <Trash2 size={13} />
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
        {active && files.length < total && (
          <button className="btn btn-sm" onClick={() => void loadMore()}>
            Load more ({total - files.length})
          </button>
        )}
        {!onDownload && buckets.length > 0 && (
          <span className="subtle" style={{ fontSize: 12 }}>Switch to the Split or Preview layout to download files through the artefact.</span>
        )}
      </div>
    </div>
  );
}
