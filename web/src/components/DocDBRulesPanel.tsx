import React, { useEffect, useState } from 'react';
import { Plus, Save, ShieldCheck, Trash2 } from 'lucide-react';
import { api, DocDBPolicy, DocDBRules } from '../api';

const POLICIES: { value: DocDBPolicy; label: string; hint: string }[] = [
  { value: 'owner_write', label: 'Owner write', hint: 'Contributors create documents and only edit or delete their own.' },
  { value: 'open', label: 'Open', hint: 'Any contributor edits or deletes any document.' },
  { value: 'append_only', label: 'Append only', hint: 'Contributors can only create new documents.' },
  { value: 'read_own', label: 'Read own', hint: 'Owner write, and non-editors only see their own documents.' },
  { value: 'editor_only', label: 'Editors only', hint: 'Only editors and owners write.' },
];

const COLLECTION_RE = /^[a-zA-Z0-9][a-zA-Z0-9_-]{0,99}$/;

interface Row {
  collection: string;
  policy: DocDBPolicy;
}

export function DocDBRulesPanel({
  artefactId,
  isOwner,
  knownCollections,
  notify,
}: {
  artefactId: string;
  isOwner: boolean;
  knownCollections: string[];
  notify: (m: string, k?: 'ok' | 'error') => void;
}) {
  const [def, setDef] = useState<DocDBPolicy>('owner_write');
  const [rows, setRows] = useState<Row[]>([]);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    let cancelled = false;
    api
      .getDocDBRules(artefactId)
      .then((r) => {
        if (cancelled) return;
        setDef(r.default);
        setRows(Object.entries(r.collections).map(([collection, policy]) => ({ collection, policy })));
      })
      .catch((e) => notify((e as Error).message, 'error'));
    return () => {
      cancelled = true;
    };
  }, [artefactId, notify]);

  const save = async () => {
    const collections: DocDBRules['collections'] = {};
    for (const r of rows) {
      const name = r.collection.trim();
      if (!COLLECTION_RE.test(name)) {
        notify(`Invalid collection name: "${name}"`, 'error');
        return;
      }
      collections[name] = r.policy;
    }
    setSaving(true);
    try {
      const saved = await api.setDocDBRules(artefactId, { default: def, collections });
      setDef(saved.default);
      setRows(Object.entries(saved.collections).map(([collection, policy]) => ({ collection, policy })));
      notify('Access rules saved', 'ok');
    } catch (e) {
      notify((e as Error).message, 'error');
    } finally {
      setSaving(false);
    }
  };

  const hint = (p: DocDBPolicy) => POLICIES.find((x) => x.value === p)?.hint ?? '';
  const unused = knownCollections.filter((c) => !rows.some((r) => r.collection === c));

  return (
    <div className="panel col" style={{ gap: 10 }}>
      <div className="row between">
        <div className="row">
          <ShieldCheck size={16} className="studio-ic-accent" />
          <strong>Access rules</strong>
        </div>
        <span className="subtle" style={{ fontSize: 12 }}>Editors and owners bypass every rule</span>
      </div>
      <div className="row" style={{ gap: 8, alignItems: 'center' }}>
        <span style={{ width: 180 }}>Default (other collections)</span>
        <select className="input" value={def} disabled={!isOwner} onChange={(e) => setDef(e.target.value as DocDBPolicy)}>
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
            value={r.collection}
            disabled={!isOwner}
            placeholder="collection"
            list="oa-docdb-collections"
            onChange={(e) => setRows(rows.map((x, j) => (j === i ? { ...x, collection: e.target.value } : x)))}
          />
          <select
            className="input"
            value={r.policy}
            disabled={!isOwner}
            onChange={(e) => setRows(rows.map((x, j) => (j === i ? { ...x, policy: e.target.value as DocDBPolicy } : x)))}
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
      <datalist id="oa-docdb-collections">
        {unused.map((c) => (
          <option key={c} value={c} />
        ))}
      </datalist>
      {isOwner && (
        <div className="row" style={{ gap: 8 }}>
          <button className="btn btn-sm" onClick={() => setRows([...rows, { collection: unused[0] ?? '', policy: 'append_only' }])}>
            <Plus size={13} /> Collection rule
          </button>
          <button className="btn btn-sm btn-primary" disabled={saving} onClick={save}>
            <Save size={13} /> Save rules
          </button>
        </div>
      )}
    </div>
  );
}
