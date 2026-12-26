import React, { useCallback, useEffect, useState } from 'react';
import { BarChart3, FileUp, Globe, LayoutTemplate, Users, RefreshCw, ScrollText, SlidersHorizontal, Trash2 } from 'lucide-react';
import { AdminPublicAccessImpact, AdminSetting, AdminStats, AdminTemplate, AdminUser, api, PublicAccessMode, ArtefactKind, AuditEntry, CreateTemplateInput } from '../api';
import { toBase64 } from '../utils/zipImport';
import { actionLabel } from '../utils/events';

type Tab = 'stats' | 'templates' | 'public' | 'users' | 'config' | 'audit';

const TABS: { key: Tab; label: string; icon: typeof ScrollText }[] = [
  { key: 'stats', label: 'Statistics', icon: BarChart3 },
  { key: 'templates', label: 'Templates', icon: LayoutTemplate },
  { key: 'public', label: 'Public links', icon: Globe },
  { key: 'users', label: 'Users & quotas', icon: Users },
  { key: 'config', label: 'Configuration', icon: SlidersHorizontal },
  { key: 'audit', label: 'Audit trail', icon: ScrollText },
];

function bytes(n: number): string {
  if (n < 1024) return `${n} B`;
  const units = ['KiB', 'MiB', 'GiB', 'TiB'];
  let v = n / 1024;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(v < 10 ? 1 : 0)} ${units[i]}`;
}

const num = (n: number) => n.toLocaleString('en-US');

function Tile({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <div className="admin-tile" data-testid="admin-tile">
      <span className="admin-tile-label">{label}</span>
      <span className="admin-tile-value tabular">{value}</span>
      {hint && <span className="admin-tile-hint">{hint}</span>}
    </div>
  );
}

function Group({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="col" style={{ gap: 8 }}>
      <h2 className="admin-group-title">{title}</h2>
      <div className="admin-tiles">{children}</div>
    </section>
  );
}

function StatsTab({ notify }: { notify: (msg: string, kind?: 'ok' | 'error') => void }) {
  const [stats, setStats] = useState<AdminStats | null>(null);
  const load = useCallback(() => {
    api
      .adminStats()
      .then(setStats)
      .catch((e) => notify((e as Error).message, 'error'));
  }, [notify]);
  useEffect(() => {
    load();
  }, [load]);
  if (!stats) return <p className="subtle">Loading…</p>;
  const a = stats.artefacts;
  const d = stats.docdb;
  const kinds = Object.entries(a.by_kind)
    .map(([k, v]) => `${num(v)} ${k}`)
    .join(' · ');
  const dedup = a.logical_bytes > 0 ? Math.round((1 - a.stored_bytes / a.logical_bytes) * 100) : 0;
  return (
    <div className="col" style={{ gap: 20 }} data-testid="admin-stats">
      <div className="row between">
        <span className="subtle" style={{ fontSize: 12 }}>
          Aggregates only: no artefact names, ids or content. Generated {new Date(stats.generated_at).toLocaleString('en-US')}.
        </span>
        <button className="btn btn-sm btn-ghost" onClick={load} title="Refresh">
          <RefreshCw size={13} /> Refresh
        </button>
      </div>
      <Group title="Users">
        <Tile label="Users" value={num(stats.users.total)} />
        <Tile label="Active (30 days)" value={num(stats.users.active_30d)} />
      </Group>
      <Group title="Artefacts">
        <Tile label="Artefacts" value={num(a.total)} hint={kinds || undefined} />
        <Tile label="In trash" value={num(a.trashed)} />
        <Tile label="Versions" value={num(a.versions)} />
        <Tile label="File storage" value={bytes(a.stored_bytes)} hint={`${num(a.stored_blobs)} blobs · ${bytes(a.logical_bytes)} before dedup (${dedup}% saved)`} />
        <Tile label="Shares" value={num(a.shares)} />
        <Tile label="Comments" value={num(a.comments)} />
        <Tile label="Visitor files" value={num(a.visitor_files ?? 0)} hint={bytes(a.visitor_file_bytes ?? 0)} />
      </Group>
      <Group title="Exposure">
        <Tile label="Public link (read)" value={num(stats.exposure.public_read)} />
        <Tile label="Public link (anonymous write)" value={num(stats.exposure.public_write)} />
        <Tile label="Whole organisation" value={num(stats.exposure.org)} />
      </Group>
      <Group title="DocumentDB">
        <Tile label="Databases" value={num(d.databases)} hint={`${num(a.db_enabled)} artefacts with a database enabled`} />
        <Tile label="Used" value={bytes(d.used_bytes)} hint={`of ${bytes(d.quota_bytes)} allotted`} />
        <Tile
          label="Quota usage"
          value={`${Math.round(d.max_usage_percent)}% max`}
          hint={`<50%: ${d.usage_buckets[0]} · 50–80%: ${d.usage_buckets[1]} · 80–95%: ${d.usage_buckets[2]} · ≥95%: ${d.usage_buckets[3]}`}
        />
      </Group>
      <Group title="Real-time & notifications">
        <Tile label="Shared documents (Yjs)" value={num(stats.realtime.crdt_docs)} hint={bytes(stats.realtime.crdt_bytes)} />
        <Tile label="Inbox entries" value={num(a.notifications)} />
        <Tile label="Personal webhooks" value={num(a.webhooks)} />
      </Group>
      <EventCounts title={`Artefact activity (${stats.events?.window_days ?? 30} days)`} counts={stats.events?.artefacts} />
      <EventCounts title={`Account security (${stats.events?.window_days ?? 30} days)`} counts={stats.events?.security} />
    </div>
  );
}

/** Per-action counts only: the server never sends ids, titles or actors here. */
function EventCounts({ title, counts }: { title: string; counts?: Record<string, number> }) {
  const entries = Object.entries(counts ?? {}).sort(([a], [b]) => a.localeCompare(b));
  return (
    <Group title={title}>
      {entries.length === 0 ? (
        <span className="subtle" style={{ fontSize: 12 }}>No events in this period.</span>
      ) : (
        entries.map(([action, n]) => <Tile key={action} label={actionLabel(action)} value={num(n)} hint={action} />)
      )}
    </Group>
  );
}

type Source = 'archive' | 'artefact';

function NewTemplateForm({ onCreated, notify }: { onCreated: () => void; notify: (msg: string, kind?: 'ok' | 'error') => void }) {
  const [source, setSource] = useState<Source>('archive');
  const [key, setKey] = useState('');
  const [label, setLabel] = useState('');
  const [description, setDescription] = useState('');
  const [kind, setKind] = useState<ArtefactKind>('code');
  const [entry, setEntry] = useState('index.html');
  const [dbEnabled, setDbEnabled] = useState(false);
  const [file, setFile] = useState<File | null>(null);
  const [artefactId, setArtefactId] = useState('');
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const input: CreateTemplateInput = { key: key.trim(), label: label.trim(), description: description.trim() || undefined };
      if (source === 'archive') {
        if (!file) throw new Error('Choose a .zip bundle');
        Object.assign(input, { archive: toBase64(new Uint8Array(await file.arrayBuffer())), kind, entry_file: entry.trim(), db_enabled: dbEnabled });
      } else {
        input.artefact_id = artefactId.trim();
      }
      await api.adminCreateTemplate(input);
      notify(`Template ${input.key} added`, 'ok');
      setKey('');
      setLabel('');
      setDescription('');
      setFile(null);
      setArtefactId('');
      onCreated();
    } catch (ex) {
      notify((ex as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <form className="panel col" style={{ gap: 12 }} onSubmit={(e) => void submit(e)} data-testid="admin-template-form">
      <div className="row between">
        <h2 className="admin-group-title" style={{ margin: 0 }}>Add a template</h2>
        <div className="dash-chips" role="radiogroup" aria-label="Template source">
          <button type="button" className="dash-chip" aria-pressed={source === 'archive'} onClick={() => setSource('archive')}>
            From a .zip
          </button>
          <button type="button" className="dash-chip" aria-pressed={source === 'artefact'} onClick={() => setSource('artefact')}>
            From an artefact
          </button>
        </div>
      </div>
      <div className="admin-form-grid">
        <label className="col" style={{ gap: 4 }}>
          <span className="subtle">Key</span>
          <input className="input mono" value={key} onChange={(e) => setKey(e.target.value)} placeholder="kanban" pattern="[a-z0-9][a-z0-9\-]{0,63}" required />
        </label>
        <label className="col" style={{ gap: 4 }}>
          <span className="subtle">Label</span>
          <input className="input" value={label} onChange={(e) => setLabel(e.target.value)} maxLength={80} required />
        </label>
        <label className="col" style={{ gap: 4, gridColumn: '1 / -1' }}>
          <span className="subtle">Description</span>
          <input className="input" value={description} onChange={(e) => setDescription(e.target.value)} maxLength={300} />
        </label>
        {source === 'archive' ? (
          <>
            <label className="col" style={{ gap: 4 }}>
              <span className="subtle">Kind</span>
              <select className="select" value={kind} onChange={(e) => setKind(e.target.value as ArtefactKind)}>
                <option value="code">Code</option>
                <option value="document">Document</option>
                <option value="presentation">Presentation</option>
              </select>
            </label>
            <label className="col" style={{ gap: 4 }}>
              <span className="subtle">Entry file</span>
              <input className="input mono" value={entry} onChange={(e) => setEntry(e.target.value)} required />
            </label>
            <label className="col" style={{ gap: 4 }}>
              <span className="subtle">Bundle</span>
              <input type="file" accept=".zip,application/zip" onChange={(e) => setFile(e.target.files?.[0] ?? null)} data-testid="admin-template-zip" />
            </label>
            <label className="row" style={{ gap: 8, alignSelf: 'end' }}>
              <input type="checkbox" checked={dbEnabled} onChange={(e) => setDbEnabled(e.target.checked)} />
              <span>DocumentDB on by default</span>
            </label>
          </>
        ) : (
          <label className="col" style={{ gap: 4, gridColumn: '1 / -1' }}>
            <span className="subtle">Artefact id</span>
            <input className="input mono" value={artefactId} onChange={(e) => setArtefactId(e.target.value)} placeholder="0190…" required />
            <span className="subtle" style={{ fontSize: 12 }}>
              Copies the current version of an artefact you can edit. Being an administrator does not give access to
              other artefacts.
            </span>
          </label>
        )}
      </div>
      <p className="subtle" style={{ margin: 0, fontSize: 12 }}>
        <span className="mono">{'{{title}}'}</span> and <span className="mono">{'{{title_json}}'}</span> in text files are replaced by the
        new artefact&apos;s title.
      </p>
      <button className="btn btn-sm btn-primary" style={{ alignSelf: 'flex-start' }} disabled={busy}>
        Add template
      </button>
    </form>
  );
}

function ReplaceTemplateFilesForm({
  template,
  onDone,
  onCancel,
  notify,
}: {
  template: AdminTemplate;
  onDone: () => void;
  onCancel: () => void;
  notify: (msg: string, kind?: 'ok' | 'error') => void;
}) {
  const [source, setSource] = useState<Source>('archive');
  const [file, setFile] = useState<File | null>(null);
  const [artefactId, setArtefactId] = useState('');
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      if (source === 'archive') {
        if (!file) throw new Error('Choose a .zip bundle');
        await api.adminReplaceTemplateFiles(template.key, { archive: toBase64(new Uint8Array(await file.arrayBuffer())) });
      } else {
        await api.adminReplaceTemplateFiles(template.key, { artefact_id: artefactId.trim() });
      }
      notify(`Files of ${template.key} replaced: artefacts created from it are offered the update`, 'ok');
      onDone();
    } catch (ex) {
      notify((ex as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <form className="col" style={{ gap: 10 }} onSubmit={(e) => void submit(e)} data-testid="admin-template-replace-form">
      <div className="row between">
        <strong style={{ fontSize: 13 }}>Replace the files of {template.label}</strong>
        <div className="dash-chips" role="radiogroup" aria-label="Replacement source">
          <button type="button" className="dash-chip" aria-pressed={source === 'archive'} onClick={() => setSource('archive')}>
            From a .zip
          </button>
          <button type="button" className="dash-chip" aria-pressed={source === 'artefact'} onClick={() => setSource('artefact')}>
            From an artefact
          </button>
        </div>
      </div>
      {source === 'archive' ? (
        <input type="file" accept=".zip,application/zip" onChange={(e) => setFile(e.target.files?.[0] ?? null)} data-testid="admin-template-replace-zip" />
      ) : (
        <input
          className="input mono"
          value={artefactId}
          onChange={(e) => setArtefactId(e.target.value)}
          placeholder="Artefact id (one you can edit)"
          required
          data-testid="admin-template-replace-artefact"
        />
      )}
      <p className="subtle" style={{ margin: 0, fontSize: 12 }}>
        The key, label and description are kept. Editors of artefacts created from this template see a &quot;Template update
        available&quot; banner and choose what to merge.
      </p>
      <div className="row" style={{ gap: 8 }}>
        <button className="btn btn-sm btn-primary" disabled={busy} data-testid="admin-template-replace-submit">
          Replace files
        </button>
        <button type="button" className="btn btn-sm btn-ghost" onClick={onCancel}>
          Cancel
        </button>
      </div>
    </form>
  );
}

function templateOrigin(t: AdminTemplate): string {
  const created = t.created_at ? ` · ${new Date(t.created_at).toLocaleDateString('en-US')}` : '';
  const date = t.updated_at ? `${created} · updated ${new Date(t.updated_at).toLocaleDateString('en-US')}` : created;
  switch (t.scope) {
    case 'builtin':
      return 'Built-in';
    case 'org':
      return `Published by a user for the organisation${date}`;
    case 'group':
      return `Published by a user for the group ${t.group_name ?? ''}${date}`;
    default:
      return `Custom${date}`;
  }
}

function TemplatesTab({ notify }: { notify: (msg: string, kind?: 'ok' | 'error') => void }) {
  const [items, setItems] = useState<AdminTemplate[] | null>(null);
  const [replacing, setReplacing] = useState<string | null>(null);
  const load = useCallback(() => {
    api
      .adminTemplates()
      .then((r) => setItems(r.items))
      .catch((e) => notify((e as Error).message, 'error'));
  }, [notify]);
  useEffect(() => {
    load();
  }, [load]);

  const toggle = async (t: AdminTemplate) => {
    try {
      await api.adminSetTemplateEnabled(t.key, !t.enabled);
      load();
    } catch (ex) {
      notify((ex as Error).message, 'error');
    }
  };
  const remove = async (t: AdminTemplate) => {
    if (!window.confirm(`Delete the template ${t.key}? Artefacts already created from it are not affected.`)) return;
    try {
      await api.adminDeleteTemplate(t.key);
      load();
    } catch (ex) {
      notify((ex as Error).message, 'error');
    }
  };

  if (!items) return <p className="subtle">Loading…</p>;
  return (
    <div className="col" style={{ gap: 16 }}>
      <div className="panel" style={{ padding: 0, overflowX: 'auto' }}>
        <table className="admin-table" data-testid="admin-templates">
          <thead>
            <tr>
              <th>Template</th>
              <th>Kind</th>
              <th>Files</th>
              <th>Origin</th>
              <th>Enabled</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {items.map((t) => (
              <React.Fragment key={t.key}>
              <tr data-testid="admin-template-row" data-key={t.key}>
                <td>
                  {t.scope === 'group' ? (
                    <div className="subtle" data-testid="admin-template-redacted">Content hidden (group template)</div>
                  ) : (
                    <div>{t.label}</div>
                  )}
                  <div className="mono subtle" style={{ fontSize: 12 }}>{t.key}</div>
                </td>
                <td>{t.scope === 'group' ? '—' : t.kind}</td>
                <td className="tabular" title={t.files.join('\n')}>
                  {t.scope === 'group' ? bytes(t.size_bytes) : `${t.files.length} · ${bytes(t.size_bytes)}`}
                </td>
                <td className="subtle" data-testid="admin-template-origin">{templateOrigin(t)}</td>
                <td>
                  <input
                    type="checkbox"
                    role="switch"
                    aria-label={`Enable ${t.key}`}
                    checked={t.enabled}
                    onChange={() => void toggle(t)}
                  />
                </td>
                <td>
                  {t.scope === 'admin' && (
                    <span className="row" style={{ gap: 4 }}>
                      <button
                        className="studio-c-iconbtn"
                        aria-label={`Replace the files of ${t.key}`}
                        title="Replace files"
                        aria-expanded={replacing === t.key}
                        onClick={() => setReplacing(replacing === t.key ? null : t.key)}
                        data-testid="admin-template-replace"
                      >
                        <FileUp size={13} />
                      </button>
                      <button className="studio-c-iconbtn" aria-label={`Delete ${t.key}`} title="Delete" onClick={() => void remove(t)}>
                        <Trash2 size={13} />
                      </button>
                    </span>
                  )}
                </td>
              </tr>
              {replacing === t.key && (
                <tr>
                  <td colSpan={6}>
                    <ReplaceTemplateFilesForm
                      template={t}
                      onDone={() => {
                        setReplacing(null);
                        load();
                      }}
                      onCancel={() => setReplacing(null)}
                      notify={notify}
                    />
                  </td>
                </tr>
              )}
              </React.Fragment>
            ))}
          </tbody>
        </table>
      </div>
      <NewTemplateForm onCreated={load} notify={notify} />
    </div>
  );
}

function ConfigTab({ notify }: { notify: (msg: string, kind?: 'ok' | 'error') => void }) {
  const [data, setData] = useState<{ version: string; settings: AdminSetting[] } | null>(null);
  useEffect(() => {
    api
      .adminConfig()
      .then(setData)
      .catch((e) => notify((e as Error).message, 'error'));
  }, [notify]);
  if (!data) return <p className="subtle">Loading…</p>;
  return (
    <div className="col" style={{ gap: 10 }}>
      <p className="subtle" style={{ margin: 0, fontSize: 12 }}>
        Version <span className="mono">{data.version}</span> · read-only · secrets (DSNs, master key, client secrets, key paths) are never shown.
        Change values through the environment variables below and restart.
      </p>
      <div className="panel" style={{ padding: 0, overflowX: 'auto' }}>
        <table className="admin-table" data-testid="admin-config">
          <thead>
            <tr>
              <th>Setting</th>
              <th>Value</th>
              <th>Environment variable</th>
            </tr>
          </thead>
          <tbody>
            {data.settings.map((s) => (
              <tr key={s.env}>
                <td className="mono">{`${s.section}.${s.key}`}</td>
                <td className="mono">{s.value === '' ? <span className="subtle">(empty)</span> : s.value}</td>
                <td className="mono subtle">{s.env}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

function AuditTab({ notify }: { notify: (msg: string, kind?: 'ok' | 'error') => void }) {
  const [items, setItems] = useState<AuditEntry[] | null>(null);
  const [more, setMore] = useState(false);

  const load = useCallback(
    async (before?: string) => {
      try {
        const page = await api.adminAudit(before);
        setItems((prev) => (before && prev ? [...prev, ...page.items] : page.items));
        setMore(page.items.length === 50);
      } catch (e) {
        notify((e as Error).message, 'error');
      }
    },
    [notify],
  );

  useEffect(() => {
    void load();
  }, [load]);

  if (items === null) return <p className="subtle">Loading…</p>;
  if (items.length === 0) {
    return (
      <div className="panel">
        <p className="subtle" style={{ margin: 0 }}>No admin action recorded yet.</p>
      </div>
    );
  }
  return (
    <div className="col" style={{ gap: 12 }}>
      <div className="panel" style={{ padding: 0, overflowX: 'auto' }}>
        <table className="admin-table" data-testid="admin-audit">
          <thead>
            <tr>
              <th>When</th>
              <th>Who</th>
              <th>Action</th>
              <th>Target</th>
              <th>Details</th>
            </tr>
          </thead>
          <tbody>
            {items.map((e) => (
              <tr key={e.id}>
                <td className="tabular">{new Date(e.created_at).toLocaleString('en-US')}</td>
                <td>{e.actor_name}</td>
                <td className="mono">{e.action}</td>
                <td className="mono">{e.target}</td>
                <td className="subtle">
                  {Object.entries(e.details)
                    .map(([k, v]) => `${k}: ${v}`)
                    .join(' · ')}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {more && (
        <button className="btn btn-sm" style={{ alignSelf: 'flex-start' }} onClick={() => void load(items[items.length - 1].created_at)}>
          Load older entries
        </button>
      )}
    </div>
  );
}

const MODE_RANK: Record<PublicAccessMode, number> = { off: 0, read_only: 1, all: 2 };

const MODES: { value: PublicAccessMode; label: string; help: string }[] = [
  { value: 'all', label: 'All', help: 'Owners may give public read and public contribute links.' },
  { value: 'read_only', label: 'Read only', help: 'Public links are capped at read; anonymous DocumentDB writes are refused.' },
  { value: 'off', label: 'Off', help: 'Every public link stops working. Owners’ settings are kept and return when the mode is raised.' },
];

function impactText(i: AdminPublicAccessImpact): string {
  const links = (n: number) => `${n} public link${n === 1 ? '' : 's'}`;
  if (i.cut === 0 && i.capped === 0) return 'No live public link is affected.';
  const parts: string[] = [];
  if (i.cut > 0) parts.push(`${links(i.cut)} will stop working`);
  if (i.capped > 0) parts.push(`${links(i.capped)} will be limited to read-only`);
  return `${parts.join(' and ')}.`;
}

function PublicLinksTab({ notify }: { notify: (msg: string, kind?: 'ok' | 'error') => void }) {
  const [saved, setSaved] = useState<PublicAccessMode | null>(null);
  const [mode, setMode] = useState<PublicAccessMode>('all');
  const [groups, setGroups] = useState<string[]>([]);
  const [groupDraft, setGroupDraft] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [impact, setImpact] = useState<AdminPublicAccessImpact | null>(null);
  const lowering = saved !== null && MODE_RANK[mode] < MODE_RANK[saved];

  useEffect(() => {
    if (!lowering) {
      setImpact(null);
      return;
    }
    let live = true;
    api
      .adminPublicAccessImpact(mode)
      .then((r) => {
        if (live) setImpact(r);
      })
      .catch(() => {
        if (live) setImpact(null);
      });
    return () => {
      live = false;
    };
  }, [mode, lowering]);

  useEffect(() => {
    api
      .adminGetPublicAccess()
      .then((r) => {
        setSaved(r.mode);
        setMode(r.mode);
        setGroups(r.groups ?? []);
      })
      .catch((e) => notify((e as Error).message, 'error'));
  }, [notify]);

  const addGroup = () => {
    const g = groupDraft.trim();
    if (g && !groups.includes(g)) setGroups([...groups, g]);
    setGroupDraft('');
  };

  const save = async () => {
    if (lowering) {
      let fresh: AdminPublicAccessImpact | null = null;
      try {
        fresh = await api.adminPublicAccessImpact(mode);
        setImpact(fresh);
      } catch {
        fresh = null;
      }
      const ok = window.confirm(
        `${fresh ? impactText(fresh) : 'Lowering the public link mode changes existing public links.'} ` +
          'This applies immediately for every visitor; owners are not notified and their settings return when the mode is raised. Continue?',
      );
      if (!ok) return;
    }
    const pending = groupDraft.trim();
    const nextGroups = pending && !groups.includes(pending) ? [...groups, pending] : groups;
    setBusy(true);
    setError('');
    try {
      const r = await api.adminSetPublicAccess({ mode, groups: nextGroups });
      setSaved(r.mode);
      setMode(r.mode);
      setGroups(r.groups ?? []);
      setGroupDraft('');
      notify('Public link settings saved', 'ok');
    } catch (ex) {
      setError((ex as Error).message);
      notify((ex as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  if (saved === null) return <p className="subtle">Loading…</p>;
  return (
    <form
      className="panel col"
      style={{ gap: 16 }}
      onSubmit={(e) => {
        e.preventDefault();
        void save();
      }}
      data-testid="admin-public-links"
    >
      <fieldset className="col" style={{ gap: 8, border: 0, padding: 0, margin: 0 }}>
        <legend className="admin-group-title">Public link mode</legend>
        {MODES.map((m) => (
          <label key={m.value} className="row" style={{ gap: 8, alignItems: 'flex-start' }}>
            <input type="radio" name="public-mode" value={m.value} checked={mode === m.value} onChange={() => setMode(m.value)} />
            <span>
              <strong>{m.label}</strong>
              <span className="subtle" style={{ display: 'block', fontSize: 12 }}>{m.help}</span>
            </span>
          </label>
        ))}
      </fieldset>
      {lowering && (
        <div className="access-warning" role="alert" data-testid="public-mode-impact">
          {impact ? impactText(impact) : 'Counting the public links this affects…'} Saving applies it immediately for every
          visitor.
        </div>
      )}
      <div className="col" style={{ gap: 8 }}>
        <h2 className="admin-group-title" style={{ margin: 0 }}>Groups allowed to create public links</h2>
        <p className="subtle" style={{ margin: 0, fontSize: 12 }}>
          SSO group names. Leave empty to let every user create or raise public links. Existing links are not affected.
        </p>
        <div className="row" style={{ gap: 6, flexWrap: 'wrap' }} aria-label="Allowed groups">
          {groups.map((g) => (
            <span key={g} className="pill">
              {g}
              <button
                type="button"
                className="studio-c-iconbtn"
                aria-label={`Remove group ${g}`}
                onClick={() => setGroups(groups.filter((x) => x !== g))}
              >
                <Trash2 size={11} />
              </button>
            </span>
          ))}
          {groups.length === 0 && <span className="subtle" style={{ fontSize: 12 }}>Every user may create public links.</span>}
        </div>
        <div className="row" style={{ gap: 6 }}>
          <input
            className="input"
            value={groupDraft}
            onChange={(e) => setGroupDraft(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault();
                addGroup();
              }
            }}
            placeholder="group name"
            aria-label="Group name"
          />
          <button type="button" className="btn btn-sm" onClick={addGroup} disabled={!groupDraft.trim()}>
            Add group
          </button>
        </div>
      </div>
      {error && <div className="access-warning" role="alert">{error}</div>}
      <button className="btn btn-sm btn-primary" style={{ alignSelf: 'flex-start' }} disabled={busy}>
        Save
      </button>
    </form>
  );
}

const MB = 1024 * 1024;
const GB = 1024 * MB;

function quotaText(n: number): string {
  return n === 0 ? 'Unlimited' : bytes(n);
}

function UserRow({ user, onUpdated, notify }: { user: AdminUser; onUpdated: (u: AdminUser) => void; notify: (msg: string, kind?: 'ok' | 'error') => void }) {
  const [amount, setAmount] = useState('');
  const [unit, setUnit] = useState<'MB' | 'GB'>('GB');
  const [busy, setBusy] = useState(false);

  const set = async () => {
    const value = Number(amount);
    if (amount.trim() === '' || !Number.isFinite(value) || value < 0) {
      notify('Enter a quota of 0 (unlimited) or more', 'error');
      return;
    }
    setBusy(true);
    try {
      const u = await api.adminSetUserQuota(user.id, Math.round(value * (unit === 'GB' ? GB : MB)));
      onUpdated(u);
      setAmount('');
      notify('Quota override saved', 'ok');
    } catch (ex) {
      notify((ex as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  const clear = async () => {
    setBusy(true);
    try {
      onUpdated(await api.adminClearUserQuota(user.id));
      notify('Quota override cleared', 'ok');
    } catch (ex) {
      notify((ex as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <tr data-testid="admin-user-row">
      <td>{user.email}</td>
      <td>{user.display_name}</td>
      <td className="tabular">{bytes(user.usage_bytes)}</td>
      <td className="tabular">{quotaText(user.quota_bytes)}</td>
      <td className="tabular">{user.override === null ? <span className="subtle">default</span> : quotaText(user.override)}</td>
      <td>
        <div className="row" style={{ gap: 4 }}>
          <input
            className="input"
            style={{ width: 80 }}
            type="number"
            min={0}
            step="any"
            value={amount}
            onChange={(e) => setAmount(e.target.value)}
            placeholder="0 = ∞"
            aria-label={`Quota override for ${user.email}`}
          />
          <select className="select" value={unit} onChange={(e) => setUnit(e.target.value as 'MB' | 'GB')} aria-label="Unit">
            <option value="MB">MB</option>
            <option value="GB">GB</option>
          </select>
          <button className="btn btn-sm" disabled={busy} onClick={() => void set()}>Set</button>
          <button className="btn btn-sm btn-ghost" disabled={busy || user.override === null} onClick={() => void clear()}>
            Clear override
          </button>
        </div>
      </td>
    </tr>
  );
}

function UsersTab({ notify }: { notify: (msg: string, kind?: 'ok' | 'error') => void }) {
  const [items, setItems] = useState<AdminUser[] | null>(null);
  const [cursor, setCursor] = useState('');
  const [defaultQuota, setDefaultQuota] = useState<number | null>(null);
  const [query, setQuery] = useState('');
  const [applied, setApplied] = useState('');

  const load = useCallback(
    async (q: string, after?: string) => {
      try {
        const page = await api.adminListUsers({ q, cursor: after });
        setItems((prev) => (after && prev ? [...prev, ...page.items] : page.items));
        setCursor(page.next_cursor);
        setDefaultQuota(page.default_quota_bytes);
      } catch (e) {
        notify((e as Error).message, 'error');
      }
    },
    [notify],
  );

  useEffect(() => {
    void load(applied);
  }, [load, applied]);

  const replace = (u: AdminUser) => setItems((prev) => (prev ? prev.map((x) => (x.id === u.id ? u : x)) : prev));

  return (
    <div className="col" style={{ gap: 12 }} data-testid="admin-users">
      <p className="subtle" style={{ margin: 0, fontSize: 12 }}>
        Administrators see email, name and storage usage only, never artefact content.
        {defaultQuota !== null && <> Default quota per user: <strong>{quotaText(defaultQuota)}</strong>.</>}
      </p>
      <form
        className="row"
        style={{ gap: 6 }}
        onSubmit={(e) => {
          e.preventDefault();
          setApplied(query.trim());
        }}
      >
        <input className="input" value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Search by email or name" aria-label="Search users" />
        <button className="btn btn-sm">Search</button>
      </form>
      {items === null ? (
        <p className="subtle">Loading…</p>
      ) : items.length === 0 ? (
        <div className="panel"><p className="subtle" style={{ margin: 0 }}>No users found.</p></div>
      ) : (
        <div className="panel" style={{ padding: 0, overflowX: 'auto' }}>
          <table className="admin-table">
            <thead>
              <tr>
                <th>Email</th>
                <th>Name</th>
                <th>Usage</th>
                <th>Quota</th>
                <th>Override</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {items.map((u) => (
                <UserRow key={u.id} user={u} onUpdated={replace} notify={notify} />
              ))}
            </tbody>
          </table>
        </div>
      )}
      {cursor && (
        <button className="btn btn-sm" style={{ alignSelf: 'flex-start' }} onClick={() => void load(applied, cursor)}>
          Load more
        </button>
      )}
    </div>
  );
}

export function AdminView({ notify }: { notify: (msg: string, kind?: 'ok' | 'error') => void }) {
  const [tab, setTab] = useState<Tab>('stats');
  return (
    <div className="page-body">
      <div className="col" style={{ maxWidth: 1080, gap: 18 }}>
        <div>
          <h1 className="dash-title">Administration</h1>
          <p className="muted" style={{ margin: '4px 0 0' }}>
            Instance-level aggregates and settings. Being an administrator gives no access to artefacts, databases or
            comments you were not granted.
          </p>
        </div>
        <div className="dash-chips" role="tablist" aria-label="Administration sections">
          {TABS.map(({ key, label, icon: Icon }) => (
            <button key={key} role="tab" className="dash-chip" aria-pressed={tab === key} aria-selected={tab === key} onClick={() => setTab(key)}>
              <Icon size={13} /> {label}
            </button>
          ))}
        </div>
        {tab === 'stats' && <StatsTab notify={notify} />}
        {tab === 'templates' && <TemplatesTab notify={notify} />}
        {tab === 'public' && <PublicLinksTab notify={notify} />}
        {tab === 'users' && <UsersTab notify={notify} />}
        {tab === 'config' && <ConfigTab notify={notify} />}
        {tab === 'audit' && <AuditTab notify={notify} />}
      </div>
    </div>
  );
}
