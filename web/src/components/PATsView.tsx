import React, { useEffect, useRef, useState } from 'react';
import { Check, Copy, Download, KeyRound, Plus, Shield, Sparkles, Terminal, Trash2 } from 'lucide-react';
import { api, PAT, SkillInfo } from '../api';
import { SecurityActivity } from './ActivityPanel';
import { mcpClients } from '../mcpClients';

export function PATsView({ notify }: { notify: (msg: string, kind?: 'ok' | 'error') => void }) {
  const [pats, setPats] = useState<PAT[]>([]);
  const [name, setName] = useState('');
  const [days, setDays] = useState('90');
  const [newToken, setNewToken] = useState<string | null>(null);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const copiedTimerRef = useRef<number | null>(null);
  const [skill, setSkill] = useState<SkillInfo | null>(null);
  const [clientKey, setClientKey] = useState('claude-code');

  const load = () => api.listPATs().then(setPats).catch((e) => notify((e as Error).message, 'error'));
  useEffect(() => { load(); }, []);
  useEffect(() => { api.getSkill().then(setSkill).catch(() => setSkill(null)); }, []);
  useEffect(() => () => {
    if (copiedTimerRef.current !== null) window.clearTimeout(copiedTimerRef.current);
  }, []);

  const mcpURL = `${window.location.origin}/mcp`;

  const copy = async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedKey(key);
      notify('Copied to clipboard', 'ok');
      if (copiedTimerRef.current !== null) window.clearTimeout(copiedTimerRef.current);
      copiedTimerRef.current = window.setTimeout(() => {
        copiedTimerRef.current = null;
        setCopiedKey(null);
      }, 1800);
    } catch {
      notify('Could not copy automatically', 'error');
    }
  };

  const clients = mcpClients(mcpURL, newToken);
  const client = clients.find((c) => c.key === clientKey) ?? clients[0];

  const create = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      const exp = days === '0' ? undefined : parseInt(days, 10);
      const res = await api.createPAT(name.trim(), exp);
      setNewToken(res.token);
      setName('');
      notify('Personal Access Token generated', 'ok');
      load();
    } catch (ex) {
      notify((ex as Error).message, 'error');
    }
  };

  return (
    <div className="page-body">
      <div className="col" style={{ maxWidth: 860, gap: 18 }}>
        <div>
          <h2 style={{ fontSize: 28, fontWeight: 600, letterSpacing: '-0.025em' }}>MCP Server &amp; API Keys</h2>
          <p className="muted" style={{ margin: '4px 0 0' }}>
            Connect Claude Code, Codex, OpenCode, Antigravity, Cursor, VS Code or Claude Desktop to the MCP Streamable HTTP server (OAuth 2.1 + PKCE or PAT).
          </p>
        </div>

        <div className="panel col" style={{ gap: 14 }}>
          <div className="row between">
            <div className="row">
              <Terminal size={16} color="var(--accent)" />
              <strong>Endpoint MCP Streamable HTTP</strong>
            </div>
            <span className="pill pill-owner"><Shield size={11} /> Co-located on the backend pod</span>
          </div>

          <div className="row" style={{ background: 'var(--bg)', border: '1px solid var(--border)', borderRadius: 8, padding: '8px 12px', justifyContent: 'space-between' }}>
            <code style={{ fontSize: 12.5, color: 'var(--accent-bright)' }}>{mcpURL}</code>
            <button className="btn btn-sm btn-ghost" onClick={() => copy('url', mcpURL)}>
              {copiedKey === 'url' ? <Check size={13} color="var(--emerald)" /> : <Copy size={13} />} Copy
            </button>
          </div>

          <div className="segmented" role="tablist" aria-label="MCP client" style={{ flexWrap: 'wrap', alignSelf: 'flex-start' }}>
            {clients.map((c) => (
              <button
                key={c.key}
                type="button"
                role="tab"
                aria-selected={c.key === client.key}
                className={`seg-btn${c.key === client.key ? ' active' : ''}`}
                onClick={() => setClientKey(c.key)}
              >
                {c.name}
              </button>
            ))}
          </div>

          {client.note && <p className="muted" style={{ margin: 0 }}>{client.note}</p>}

          {client.snippets.map((s, i) => {
            const key = `${client.key}-${i}`;
            return (
              <div key={key} className="col" style={{ gap: 6 }}>
                <div className="row between">
                  <span className="subtle mono">{s.label}</span>
                  <button className="btn btn-sm btn-ghost" onClick={() => copy(key, s.text)}>
                    {copiedKey === key ? <Check size={13} color="var(--emerald)" /> : <Copy size={13} />} Copy
                  </button>
                </div>
                <pre className="mono" style={{ margin: 0, padding: 12, background: 'var(--surface-2)', border: '1px solid var(--border)', borderRadius: 8, overflowX: 'auto', fontSize: 12, color: 'var(--text)' }}>
                  {s.text}
                </pre>
              </div>
            );
          })}
        </div>

        <div className="panel col" style={{ gap: 12 }}>
          <div className="row between" style={{ flexWrap: 'wrap', gap: 10 }}>
            <div className="row">
              <Sparkles size={16} color="var(--accent)" />
              <strong>Claude skill</strong>
              {skill && <code className="mono subtle">{skill.name}</code>}
              {skill && <span className="pill pill-owner">v{skill.version}</span>}
            </div>
            {skill && (
              <a className="btn btn-sm btn-primary" href={skill.download_url} download>
                <Download size={13} /> Download skill (.zip)
              </a>
            )}
          </div>
          <p className="muted" style={{ margin: 0 }}>
            The skill teaches your agent how to build artefacts with this server. Its version always matches the server version.
          </p>
          <ul className="col subtle" style={{ margin: 0, paddingLeft: 18, gap: 4 }}>
            <li><strong>Claude Code:</strong> unzip into <code className="mono">~/.claude/skills/</code> or the project&apos;s <code className="mono">.claude/skills/</code>.</li>
            <li><strong>Claude.ai:</strong> upload the zip in Settings &gt; Capabilities &gt; Skills.</li>
            <li><strong>Any MCP agent:</strong> ask it to call the <code className="mono">get_skill</code> tool.</li>
          </ul>
        </div>

        <form className="panel row" onSubmit={create} style={{ flexWrap: 'wrap', gap: 10 }}>
          <KeyRound size={16} color="var(--accent)" />
          <input
            className="input"
            style={{ flex: 1, minWidth: 200 }}
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Token name (e.g. Claude Code Laptop)…"
            required
          />
          <select className="select" value={days} onChange={(e) => setDays(e.target.value)}>
            <option value="30">Expires in 30 days</option>
            <option value="90">Expires in 90 days</option>
            <option value="365">Expires in 1 year</option>
            <option value="0">No expiration</option>
          </select>
          <button className="btn btn-primary" type="submit"><Plus size={14} /> Generate PAT</button>
        </form>

        {newToken && (
          <div className="panel col" style={{ borderColor: 'var(--emerald)', background: 'var(--emerald-soft)' }}>
            <div className="row between">
              <strong style={{ color: 'var(--emerald)' }}>Copy this token now (shown only once)</strong>
              <button className="btn btn-sm btn-primary" onClick={() => copy('pat', newToken)}>
                {copiedKey === 'pat' ? <Check size={13} /> : <Copy size={13} />} Copy token
              </button>
            </div>
            <code className="mono" style={{ wordBreak: 'break-all', fontSize: 12.5, padding: '8px 10px', background: 'var(--surface)', border: '1px solid var(--border)', borderRadius: 7 }}>
              {newToken}
            </code>
          </div>
        )}

        <div className="panel col" style={{ gap: 12 }}>
          <strong>My access keys ({pats.length})</strong>
          {pats.length === 0 ? (
            <span className="subtle">No Personal Access Token generated.</span>
          ) : (
            <div className="col" style={{ gap: 8 }}>
              {pats.map((p) => (
                <div
                  key={p.id}
                  className="row between"
                  style={{
                    padding: '10px 12px',
                    border: '1px solid var(--border)',
                    borderRadius: 'var(--radius-sm)',
                    gap: 12,
                    flexWrap: 'wrap',
                  }}
                >
                  <div className="col" style={{ gap: 3 }}>
                    <div className="row" style={{ flexWrap: 'wrap' }}>
                      <strong>{p.name}</strong>
                      <code className="subtle mono">{p.prefix}••••••••</code>
                      {p.revoked_at ? <span className="pill" style={{ color: 'var(--rose)' }}>Revoked</span> : <span className="pill pill-owner">Active</span>}
                    </div>
                    <span className="subtle tabular">
                      Created on {new Date(p.created_at).toLocaleDateString('en-US')}
                      {p.last_used_at ? ` · Last used ${new Date(p.last_used_at).toLocaleString('en-US')}` : ' · Never used'}
                    </span>
                  </div>
                  {!p.revoked_at && (
                    <button
                      className="btn btn-sm btn-danger"
                      onClick={async () => {
                        try {
                          await api.revokePAT(p.id);
                          notify(`Key "${p.name}" revoked`, 'ok');
                          load();
                        } catch (ex) {
                          notify((ex as Error).message, 'error');
                        }
                      }}
                    >
                      <Trash2 size={13} /> Revoke
                    </button>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>

        <SecurityActivity notify={notify} />
      </div>
    </div>
  );
}
