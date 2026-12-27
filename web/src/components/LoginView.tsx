import React, { useState } from 'react';
import { ArrowRight, Bot, Database, KeyRound, ShieldCheck } from 'lucide-react';
import { api, AuthProviders, User } from '../api';
import { LoginShowcase } from './LoginShowcase';
import { CapsiloLogo } from './CapsiloLogo';

/** A same-origin app path: rejects protocol-relative (//host, /\\host) and absolute URLs. */
function isAppPath(p: string): boolean {
  return p.startsWith('/') && !p.startsWith('//') && !p.startsWith('/\\') && !/[\u0000-\u001F\\]/.test(p);
}

export function LoginView({
  providers,
  onLoggedIn,
}: {
  providers: AuthProviders | null;
  onLoggedIn: (u: User) => void;
}) {
  const [email, setEmail] = useState('alice@corp.local');
  const [name, setName] = useState('Alice');
  const [groups, setGroups] = useState('engineering,platform');
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const nextParam = new URLSearchParams(window.location.search).get('next') || '/';
  const safeNext = isAppPath(nextParam) ? nextParam : '/';

  const submitDev = async (e: React.FormEvent) => {
    e.preventDefault();
    setErr(null);
    setBusy(true);
    try {
      const u = await api.devLogin(
        email.trim(),
        name.trim(),
        groups.split(',').map((s) => s.trim()).filter(Boolean),
      );
      if (safeNext !== '/') {
        const target = new URL(safeNext, window.location.origin);
        if (target.origin === window.location.origin) {
          window.location.assign(target.pathname + target.search + target.hash);
          return;
        }
      }
      onLoggedIn(u);
    } catch (ex) {
      setErr((ex as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const hasProviders = Boolean(providers?.oidc || providers?.saml);

  return (
    <div className="login-split">
      <section className="login-pane">
        <div className="login-wordmark">
          <div className="login-wordmark-mark" aria-hidden="true">
            <CapsiloLogo size={32} />
          </div>
          <span className="login-wordmark-name">Capsilo</span>
        </div>

        <div className="login-form">
          <div className="login-intro">
            <span className="login-eyebrow">Self-hosted workspace</span>
            <h1 className="login-title">
              Interactive artefacts, <span className="login-title-accent">safely shared.</span>
            </h1>
            <p className="login-subtitle">
              Dashboards, documents, whiteboards and small apps, built by your team or its agents.
            </p>
            <ul className="login-features">
              <li>
                <span className="login-feature-icon login-feature-indigo"><ShieldCheck size={15} /></span>
                Every artefact runs on its own sandboxed origin
              </li>
              <li>
                <span className="login-feature-icon login-feature-emerald"><Database size={15} /></span>
                Live shared data with a per-artefact DocumentDB
              </li>
              <li>
                <span className="login-feature-icon login-feature-amber"><Bot size={15} /></span>
                Built for agents over MCP
              </li>
            </ul>
          </div>

          {err && (
            <div className="toast toast-error" style={{ maxWidth: 'none', boxShadow: 'none' }}>
              {err}
            </div>
          )}

          {hasProviders && (
            <div className="col" style={{ gap: 8 }}>
              {providers?.oidc && (
                <button
                  className="btn btn-primary login-provider"
                  onClick={() => {
                    window.location.href = `/auth/oidc/login?next=${encodeURIComponent(safeNext)}`;
                  }}
                >
                  <ShieldCheck size={16} /> Continue with SSO (OIDC)
                </button>
              )}
              {providers?.saml && (
                <button
                  className="btn login-provider"
                  onClick={() => {
                    window.location.href = `/auth/saml/login?next=${encodeURIComponent(safeNext)}`;
                  }}
                >
                  <KeyRound size={16} /> Continue with SAML 2.0
                </button>
              )}
            </div>
          )}

          {providers?.dev_login && (
            <form
              className="col"
              onSubmit={submitDev}
              style={{
                gap: 12,
                paddingTop: hasProviders ? 14 : 0,
                borderTop: hasProviders ? '1px solid var(--border)' : 'none',
              }}
            >
              <div className="subtle" style={{ textTransform: 'uppercase', letterSpacing: '0.06em', fontWeight: 600 }}>
                Local sign-in (development)
              </div>
              <label className="login-field">
                <span className="subtle">Email</span>
                <input className="input" type="email" value={email} onChange={(e) => setEmail(e.target.value)} required />
              </label>
              <label className="login-field">
                <span className="subtle">Display name</span>
                <input className="input" value={name} onChange={(e) => setName(e.target.value)} required />
              </label>
              <label className="login-field">
                <span className="subtle">Simulated SSO groups (comma-separated)</span>
                <input className="input mono" value={groups} onChange={(e) => setGroups(e.target.value)} />
              </label>
              <button className="btn btn-primary login-submit" type="submit" disabled={busy} style={{ marginTop: 4 }}>
                {busy ? 'Signing in…' : 'Enter workspace'} <ArrowRight size={14} />
              </button>
            </form>
          )}

          <p className="login-hint">Opening a shared link? You will land back on it after signing in.</p>
        </div>

        <p className="login-footnote">
          Self-hosted · every artefact runs in its own sandbox with its own database schema.
        </p>
      </section>

      <LoginShowcase />
    </div>
  );
}
