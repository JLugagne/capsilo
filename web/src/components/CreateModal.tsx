import React, { useEffect, useState } from 'react';
import {
  Archive,
  ArrowDown,
  ArrowUp,
  Database,
  FileCode2,
  FileText,
  Film,
  Files,
  Package,
  PenTool,
  Presentation,
  Sparkles,
  Trash2,
  X,
} from 'lucide-react';
import { api, ArtefactDetail, ArtefactTemplate, FileItem, Folder } from '../api';
import { filesFromZip } from '../utils/zipImport';
import '../styles/pages.css';

interface PagePick {
  id: number;
  key: string;
  title: string;
}

const MAX_CREATE_PAGES = 50;

function templateIcon(key: string) {
  switch (key) {
    case 'whiteboard':
      return <PenTool size={14} color="var(--amber)" />;
    case 'presentation':
      return <Presentation size={14} color="var(--rose)" />;
    case 'document':
      return <FileText size={14} color="var(--accent)" />;
    case 'motion':
      return <Film size={14} color="var(--org)" />;
    case 'app-db':
      return <Database size={14} color="var(--emerald)" />;
    default:
      return <FileCode2 size={14} color="var(--text-muted)" />;
  }
}

export function CreateModal({
  folders,
  defaultFolder,
  onClose,
  onCreated,
}: {
  folders: Folder[];
  defaultFolder: string | null;
  onClose: () => void;
  onCreated: (d: ArtefactDetail) => void;
}) {
  const [templates, setTemplates] = useState<ArtefactTemplate[] | null>(null);
  const [tpl, setTpl] = useState<string>('');
  const [title, setTitle] = useState('');
  const [desc, setDesc] = useState('');
  const [folderId, setFolderId] = useState(defaultFolder || '');
  const [dbEnabled, setDbEnabled] = useState(false);
  const [quotaMB, setQuotaMB] = useState('10');
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [zipFiles, setZipFiles] = useState<{ name: string; files: FileItem[] } | null>(null);
  const [multi, setMulti] = useState(false);
  const [picks, setPicks] = useState<PagePick[]>([]);
  const [nextPickId, setNextPickId] = useState(1);
  const [project, setProject] = useState('');

  const pickZip = async (f: File | undefined) => {
    setErr(null);
    if (!f) {
      setZipFiles(null);
      return;
    }
    try {
      const files = await filesFromZip(f);
      setZipFiles({ name: f.name, files });
      if (!title.trim()) setTitle(f.name.replace(/\.zip$/i, ''));
    } catch (ex) {
      setZipFiles(null);
      setErr((ex as Error).message);
    }
  };

  useEffect(() => {
    let alive = true;
    api
      .listTemplates()
      .then((list) => {
        if (!alive) return;
        setTemplates(list);
        if (list.length > 0) {
          setTpl(list[0].key);
          setDbEnabled(list[0].db_enabled);
        }
      })
      .catch((e) => alive && setErr((e as Error).message));
    return () => {
      alive = false;
    };
  }, []);

  const activeTemplate = templates?.find((t) => t.key === tpl);

  const selectTemplate = (t: ArtefactTemplate) => {
    if (multi) {
      if (picks.length >= MAX_CREATE_PAGES) return;
      const same = picks.filter((p) => p.key === t.key).length;
      setPicks((prev) => [...prev, { id: nextPickId, key: t.key, title: same > 0 ? `${t.label} ${same + 1}` : t.label }]);
      setNextPickId((n) => n + 1);
      if (t.db_enabled) setDbEnabled(true);
      return;
    }
    setTpl(t.key);
    setDbEnabled(t.db_enabled);
  };

  const movePick = (i: number, to: number) => {
    if (to < 0 || to >= picks.length) return;
    setPicks((prev) => {
      const next = [...prev];
      const [it] = next.splice(i, 1);
      next.splice(to, 0, it);
      return next;
    });
  };

  const canSubmit = multi ? picks.length > 0 && picks.every((p) => p.title.trim()) : Boolean(zipFiles || activeTemplate);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setErr(null);
    try {
      if (multi && picks.length === 0) throw new Error('Pick at least one template: each one becomes a page');
      if (!multi && !zipFiles && !activeTemplate) throw new Error('Pick a template or import a zip');
      const source = multi
        ? {
            ...(zipFiles ? { kind: 'code' as const, files: zipFiles.files } : {}),
            pages: picks.map((p) => ({ title: p.title.trim(), template: p.key })),
          }
        : zipFiles
          ? { kind: 'code' as const, files: zipFiles.files }
          : { template: activeTemplate!.key };
      const res = await api.createArtefact({
        ...source,
        ...(project.trim() ? { project: project.trim() } : {}),
        title: title.trim(),
        description: desc.trim(),
        folder_id: folderId || null,
        db_enabled: dbEnabled,
        db_max_size_bytes: dbEnabled ? Math.round(parseFloat(quotaMB || '10') * 1024 * 1024) : undefined,
      });
      onCreated(res);
    } catch (ex) {
      setErr((ex as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <form className="modal col" style={{ gap: 16, maxWidth: 620 }} onSubmit={submit} onClick={(e) => e.stopPropagation()}>
        <div className="row between">
          <div className="row">
            <Sparkles size={17} color="var(--accent)" />
            <h3 style={{ fontSize: 16 }}>New interactive artefact</h3>
          </div>
          <button type="button" className="btn btn-ghost btn-icon" onClick={onClose}>
            <X size={15} />
          </button>
        </div>

        {err && <div className="toast toast-error" style={{ maxWidth: 'none', boxShadow: 'none' }}>{err}</div>}

        <div className="col" style={{ gap: 6 }}>
          <div className="row between" style={{ gap: 8 }}>
            <span className="subtle">
              {multi ? 'Click templates to add pages (in order)' : 'Starting template (100% customizable HTML / CSS / JS code)'}
            </span>
            <label className="row" style={{ gap: 6, fontSize: 12.5, cursor: 'pointer', flex: 'none' }}>
              <input
                type="checkbox"
                checked={multi}
                onChange={(e) => setMulti(e.target.checked)}
                data-testid="create-multi-page"
              />
              <Files size={13} /> Several pages
            </label>
          </div>
          <div className="template-grid" style={{ gridTemplateColumns: 'repeat(2, minmax(0, 1fr))' }}>
            {templates === null && <span className="subtle">Loading templates…</span>}
            {templates?.map((item) => (
              <button
                key={item.key}
                type="button"
                className={`template-card ${(multi ? picks.some((p) => p.key === item.key) : tpl === item.key) ? 'selected' : ''}`}
                onClick={() => selectTemplate(item)}
                data-testid="template-card"
                data-key={item.key}
                title={item.scope === 'org' || item.scope === 'group' ? 'Published by a user of your organisation' : undefined}
              >
                <div className="row between" style={{ gap: 6, width: '100%' }}>
                  <div className="row" style={{ gap: 6, fontWeight: 600, fontSize: 13, minWidth: 0 }}>
                    {templateIcon(item.key)}
                    <span data-testid="template-card-label">{item.label}</span>
                  </div>
                  {multi && picks.some((p) => p.key === item.key) && (
                    <span className="template-card-order tabular" aria-label="Pages from this template">
                      {picks.filter((p) => p.key === item.key).length}
                    </span>
                  )}
                  {(item.scope === 'org' || item.scope === 'group') && (
                    <span className="pill pill-org" style={{ fontSize: 10.5 }} data-testid="template-card-scope">
                      {item.scope === 'group' ? `Group: ${item.group_name ?? ''}` : 'Organisation'}
                    </span>
                  )}
                </div>
                <span className="subtle" style={{ fontSize: 11.5 }}>{item.description}</span>
              </button>
            ))}
          </div>
        </div>

        {multi && (
          <div className="create-pages" data-testid="create-pages">
            {picks.length === 0 ? (
              <span className="subtle" style={{ fontSize: 12 }}>No page yet: click a template above to add one.</span>
            ) : (
              picks.map((p, i) => {
                const t = templates?.find((x) => x.key === p.key);
                return (
                  <div key={p.id} className="create-page-row">
                    <span className="create-page-num tabular">{i + 1}</span>
                    {templateIcon(p.key)}
                    <input
                      className="input"
                      value={p.title}
                      maxLength={120}
                      aria-label={`Title of page ${i + 1} (${t?.label ?? p.key})`}
                      onChange={(e) => setPicks((prev) => prev.map((x) => (x.id === p.id ? { ...x, title: e.target.value } : x)))}
                      data-testid="create-page-title"
                      required
                    />
                    <button type="button" className="btn btn-ghost btn-icon" onClick={() => movePick(i, i - 1)} disabled={i === 0} aria-label="Move up">
                      <ArrowUp size={13} />
                    </button>
                    <button type="button" className="btn btn-ghost btn-icon" onClick={() => movePick(i, i + 1)} disabled={i === picks.length - 1} aria-label="Move down">
                      <ArrowDown size={13} />
                    </button>
                    <button type="button" className="btn btn-ghost btn-icon" onClick={() => setPicks((prev) => prev.filter((x) => x.id !== p.id))} aria-label="Remove page">
                      <Trash2 size={13} />
                    </button>
                  </div>
                );
              })
            )}
          </div>
        )}

        <label className="row between panel" style={{ padding: '10px 14px', cursor: 'pointer', gap: 10 }}>
          <div className="row">
            <Archive size={15} color="var(--accent)" />
            <div>
              <div style={{ fontWeight: 500, fontSize: 13 }}>Import zip</div>
              <div className="subtle">
                {zipFiles
                  ? `${zipFiles.files.length} files from ${zipFiles.name} (${multi ? 'the root page, before the template pages' : 'replaces the template'})`
                  : multi
                    ? 'Optional: an archive served as the root page, next to the template pages'
                    : 'Start from an exported or hand-made archive instead of a template'}
              </div>
            </div>
          </div>
          <input type="file" accept=".zip,application/zip" onChange={(e) => void pickZip(e.target.files?.[0])} />
        </label>

        <label className="col" style={{ gap: 5 }}>
          <span className="subtle">Title</span>
          <input
            className="input"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder={activeTemplate?.placeholder}
            required
            autoFocus
          />
        </label>

        <label className="col" style={{ gap: 5 }}>
          <span className="subtle">Description</span>
          <input className="input" value={desc} onChange={(e) => setDesc(e.target.value)} placeholder="Optional" />
        </label>

        <label className="col" style={{ gap: 5 }}>
          <span className="subtle row" style={{ gap: 5 }}>
            <Package size={12} /> Project
          </span>
          <input
            className="input"
            value={project}
            maxLength={100}
            onChange={(e) => setProject(e.target.value)}
            placeholder="Project name, e.g. shop-redesign"
            data-testid="create-project"
          />
        </label>

        <label className="col" style={{ gap: 5 }}>
          <span className="subtle">Folder</span>
          <select className="select" value={folderId} onChange={(e) => setFolderId(e.target.value)}>
            <option value="">Root</option>
            {folders.map((f) => <option key={f.id} value={f.id}>{f.name}</option>)}
          </select>
        </label>

        <div className="panel" style={{ padding: '12px 14px', display: 'flex', flexDirection: 'column', gap: 10 }}>
          <label className="row between" style={{ cursor: 'pointer' }}>
            <div className="row">
              <Database size={15} color="var(--accent)" />
              <div>
                <div style={{ fontWeight: 500, fontSize: 13 }}>Isolated PostgreSQL DocumentDB</div>
                <div className="subtle">Provisions a dedicated PostgreSQL schema &amp; role with a quota</div>
              </div>
            </div>
            <input type="checkbox" checked={dbEnabled} onChange={(e) => setDbEnabled(e.target.checked)} />
          </label>
          {dbEnabled && (
            <div className="row between" style={{ paddingTop: 8, borderTop: '1px solid var(--border)' }}>
              <span className="subtle">Maximum size (MB)</span>
              <input className="input tabular" type="number" min={1} max={100} value={quotaMB} onChange={(e) => setQuotaMB(e.target.value)} style={{ width: 92 }} />
            </div>
          )}
        </div>

        <div className="row" style={{ justifyContent: 'flex-end', marginTop: 4 }}>
          <button type="button" className="btn btn-ghost" onClick={onClose}>Cancel</button>
          <button type="submit" className="btn btn-primary" disabled={busy || !canSubmit}>
            {busy ? 'Creating…' : multi && picks.length > 0 ? `Create artefact (${picks.length + (zipFiles ? 1 : 0)} pages)` : 'Create artefact'}
          </button>
        </div>
      </form>
    </div>
  );
}
