import '../styles/studio.css';
import '../styles/views.css';
import React, { useEffect, useRef, useState } from 'react';
import {
  Building2,
  Check,
  Copy,
  ExternalLink,
  Globe,
  KeyRound,
  Plus,
  RefreshCw,
  ShieldCheck,
  TriangleAlert,
} from 'lucide-react';
import { AccessLevel, api, ArtefactSummary, MyPublicAccess, Share, ShareCandidate } from '../api';
import { SlugControl } from './SlugControl';
import { TemplatePublishControl } from './TemplatePublishControl';
import { generatePassword, MAX_PASSWORD_LENGTH, passwordProblem } from '../utils/password';

/**
 * Owner control of the public link password. A strong password is generated
 * (crypto.getRandomValues) and prefilled, the owner may edit it, and once saved it is
 * shown ONCE with a copy button: the server keeps only an argon2id hash.
 */
function PublicPasswordControl({
  artefact,
  onChanged,
  notify,
}: {
  artefact: ArtefactSummary;
  onChanged: () => Promise<void>;
  notify: (m: string, k?: 'ok' | 'error') => void;
}) {
  const [draft, setDraft] = useState<string | null>(null);
  const [revealed, setRevealed] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [copied, setCopied] = useState(false);
  const problem = draft === null ? null : passwordProblem(draft);

  const save = async () => {
    if (draft === null || problem) return;
    setBusy(true);
    try {
      await api.setPublicPassword(artefact.id, draft);
      setRevealed(draft);
      setDraft(null);
      setCopied(false);
      await onChanged();
      notify('Link password saved', 'ok');
    } catch (ex) {
      notify((ex as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  const remove = async () => {
    setBusy(true);
    try {
      await api.removePublicPassword(artefact.id);
      setRevealed(null);
      setDraft(null);
      await onChanged();
      notify('Link password removed', 'ok');
    } catch (ex) {
      notify((ex as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  const copy = async () => {
    if (!revealed) return;
    try {
      await navigator.clipboard.writeText(revealed);
      setCopied(true);
      notify('Password copied to clipboard', 'ok');
    } catch {
      notify('Could not copy automatically: select the password and copy it', 'error');
    }
  };

  return (
    <div className="pw-box" data-testid="public-password">
      <div className="row between" style={{ flexWrap: 'wrap', gap: 8 }}>
        <div className="row" style={{ gap: 8 }}>
          <KeyRound size={14} className={artefact.public_password ? 'studio-ic-emerald' : 'studio-ic-muted'} />
          <strong style={{ fontSize: 13 }}>Link password</strong>
          {artefact.public_password ? (
            <span className="pill pill-public" data-testid="public-password-status">password required</span>
          ) : (
            <span className="pill" data-testid="public-password-status">no password</span>
          )}
        </div>
        {draft === null && (
          <div className="row" style={{ gap: 6 }}>
            <button
              type="button"
              className="btn btn-sm"
              disabled={busy}
              onClick={() => {
                setRevealed(null);
                setDraft(generatePassword());
              }}
              data-testid="public-password-edit"
            >
              {artefact.public_password ? 'Change password' : 'Require a password'}
            </button>
            {artefact.public_password && (
              <button type="button" className="btn btn-sm btn-danger" disabled={busy} onClick={() => void remove()} data-testid="public-password-remove">
                Remove
              </button>
            )}
          </div>
        )}
      </div>
      <div className="subtle">
        Anonymous visitors and signed-in users without their own access must enter it. People you shared the artefact with
        never need it.
      </div>
      {draft !== null && (
        <form
          className="col"
          style={{ gap: 6 }}
          onSubmit={(e) => {
            e.preventDefault();
            void save();
          }}
        >
          <div className="pw-row">
            <input
              className="input"
              type="text"
              value={draft}
              maxLength={MAX_PASSWORD_LENGTH * 2}
              autoComplete="new-password"
              spellCheck={false}
              aria-label="Link password"
              onChange={(e) => setDraft(e.target.value)}
              data-testid="public-password-input"
            />
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => setDraft(generatePassword())} title="Generate another strong password">
              <RefreshCw size={12} /> Generate
            </button>
          </div>
          {problem && <div className="access-warning">{problem}</div>}
          <div className="row" style={{ gap: 6 }}>
            <button type="submit" className="btn btn-primary btn-sm" disabled={busy || Boolean(problem)} data-testid="public-password-save">
              Save password
            </button>
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => setDraft(null)}>
              Cancel
            </button>
          </div>
        </form>
      )}
      {revealed !== null && (
        <div className="col" style={{ gap: 6 }} data-testid="public-password-revealed">
          <div className="subtle">Copy it now: it is shown only once and cannot be displayed again.</div>
          <div className="access-link-bar">
            <code className="pw-reveal" data-testid="public-password-value">{revealed}</code>
            <button type="button" className="btn btn-sm" style={{ height: 26, padding: '0 8px' }} onClick={() => void copy()} data-testid="public-password-copy">
              {copied ? <Check size={12} className="studio-ic-emerald" /> : <Copy size={12} />}
              {copied ? 'Copied' : 'Copy'}
            </button>
            <button type="button" className="btn btn-ghost btn-sm" style={{ height: 26, padding: '0 8px' }} onClick={() => setRevealed(null)}>
              Done
            </button>
          </div>
        </div>
      )}
    </div>
  );
}

function PrincipalAutocomplete({
  artefactId,
  shares,
  myGroups,
  pType,
  value,
  placeholder,
  onChange,
  onPick,
}: {
  artefactId: string;
  shares: Share[];
  myGroups: string[];
  pType: 'user' | 'group';
  value: string;
  placeholder: string;
  onChange: (value: string) => void;
  onPick: (candidate: ShareCandidate) => void;
}) {
  const [candidates, setCandidates] = useState<ShareCandidate[]>([]);
  const [open, setOpen] = useState(false);
  const [highlight, setHighlight] = useState(0);
  const seqRef = useRef(0);
  const listId = 'share-candidate-list';

  const alreadyShared = (c: ShareCandidate) =>
    shares.some((s) =>
      c.principal_type === 'group'
        ? s.principal_type === 'group' && s.principal_id === c.principal
        : s.principal_type === 'user' && s.principal_label.toLowerCase() === c.principal.toLowerCase(),
    );

  // The viewer's own groups are offered as quick suggestions (filtered client-side),
  // shown even on an empty/1-char input. Server results for groups mirror this list,
  // so the two sources are merged and deduplicated by principal below.
  const q = value.trim().toLowerCase();
  const localGroups: ShareCandidate[] =
    pType === 'group'
      ? myGroups
          .filter((g) => g.toLowerCase().includes(q))
          .map((g) => ({ principal_type: 'group', principal: g, label: g, detail: '' }))
      : [];

  const merged: ShareCandidate[] = [];
  const seen = new Set<string>();
  const typed = value.trim().toLowerCase();
  for (const c of [...localGroups, ...candidates]) {
    if (alreadyShared(c)) continue;
    // The input already holds this exact principal: nothing left to pick, keep the form clear.
    if (c.principal.toLowerCase() === typed) continue;
    const key = `${c.principal_type}:${c.principal}`;
    if (seen.has(key)) continue;
    seen.add(key);
    merged.push(c);
  }
  const active = Math.min(highlight, Math.max(merged.length - 1, 0));

  // Debounced candidate lookup. Stale responses are ignored via a request counter.
  useEffect(() => {
    const query = value.trim();
    if (query.length < 2) {
      setCandidates([]);
      return;
    }
    const seq = ++seqRef.current;
    const timer = setTimeout(async () => {
      try {
        const res = await api.shareCandidates(artefactId, query);
        if (seq !== seqRef.current) return;
        setCandidates(res);
        setHighlight(0);
      } catch {
        if (seq === seqRef.current) setCandidates([]);
      }
    }, 200);
    return () => clearTimeout(timer);
  }, [value, artefactId]);

  const showList = open && merged.length > 0;

  const pick = (candidate: ShareCandidate) => {
    onPick(candidate);
    setOpen(false);
  };

  const onKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      if (!showList) {
        setOpen(true);
        setHighlight(0);
        return;
      }
      setHighlight(Math.min(active + 1, merged.length - 1));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      if (!showList) {
        setOpen(true);
        setHighlight(0);
        return;
      }
      setHighlight(Math.max(active - 1, 0));
    } else if (e.key === 'Enter') {
      if (showList && merged[active]) {
        e.preventDefault();
        pick(merged[active]);
      }
    } else if (e.key === 'Escape') {
      if (showList) {
        e.preventDefault();
        setOpen(false);
      }
    }
  };

  return (
    <div className="ac-wrap">
      <input
        className="input"
        style={{ width: '100%' }}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onFocus={() => setOpen(true)}
        onBlur={() => setOpen(false)}
        onKeyDown={onKeyDown}
        placeholder={placeholder}
        required
        role="combobox"
        aria-expanded={showList}
        aria-controls={listId}
        aria-activedescendant={showList ? `share-candidate-${active}` : undefined}
        aria-autocomplete="list"
        data-testid="share-principal-input"
      />
      {showList && (
        <div className="ac-list" id={listId} role="listbox">
          {merged.map((c, i) => (
            <div
              key={`${c.principal_type}:${c.principal}`}
              id={`share-candidate-${i}`}
              role="option"
              aria-selected={i === active}
              className={`ac-item ${i === active ? 'active' : ''}`}
              onMouseDown={(e) => {
                e.preventDefault();
                pick(c);
              }}
              onMouseMove={() => setHighlight(i)}
              data-testid="share-candidate"
            >
              <span className="pill ac-pill">{c.principal_type === 'group' ? 'Group' : 'User'}</span>
              <span className="ac-label">
                <strong>{c.label}</strong>
                {c.detail && c.detail !== c.label && <span className="ac-detail">{c.detail}</span>}
              </span>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

const LEVEL_RANK: Record<AccessLevel, number> = { none: 0, read: 1, contribute: 2 };
const LEVEL_LABEL: Record<AccessLevel, string> = { none: 'Disabled', read: 'Read', contribute: 'Contribute' };

export function SharingPanel({
  artefact,
  shares,
  myGroups,
  onChanged,
  onAccessChanged,
  notify,
}: {
  artefact: ArtefactSummary;
  shares: Share[];
  myGroups: string[];
  onChanged: () => Promise<void>;
  onAccessChanged: () => Promise<void>;
  notify: (m: string, k?: 'ok' | 'error') => void;
}) {
  const artefactId = artefact.id;
  const [pType, setPType] = useState<'user' | 'group'>(myGroups.length > 0 ? 'group' : 'user');
  const [principal, setPrincipal] = useState('');
  const [role, setRole] = useState('read');
  const [savingAccess, setSavingAccess] = useState(false);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  // Public "contribute" (anonymous writes) is never applied straight from the select:
  // it needs an explicit acknowledgement and a duration (24h by default).
  const [confirmContribute, setConfirmContribute] = useState(false);
  const [contributeAck, setContributeAck] = useState(false);
  const [contributeHours, setContributeHours] = useState(24);

  const [policy, setPolicy] = useState<MyPublicAccess | null>(null);
  useEffect(() => {
    let live = true;
    api
      .myPublicAccess()
      .then((p) => {
        if (live) setPolicy(p);
      })
      .catch(() => {
        if (live) setPolicy(null);
      });
    return () => {
      live = false;
    };
  }, [artefactId]);

  // The select shows (and re-sends) the level the owner set: re-sending it keeps a link
  // capped by the administrator intact, while picking the capped level stores it.
  const configuredPublic: AccessLevel = artefact.public_access_configured ?? artefact.public_access;
  const publicCapped = configuredPublic !== artefact.public_access;

  const publicLevelDisabled = (level: AccessLevel): boolean => {
    if (!policy || level === configuredPublic) return false;
    if (LEVEL_RANK[level] > LEVEL_RANK[policy.max_level]) return true;
    return !policy.may_grant && LEVEL_RANK[level] > LEVEL_RANK[configuredPublic];
  };

  const orgDirectUrl = `${window.location.origin}/a/${artefact.id}`;

  const copyLink = async (key: string, url: string) => {
    try {
      await navigator.clipboard.writeText(url);
      setCopiedKey(key);
      notify('Link copied to clipboard', 'ok');
      setTimeout(() => setCopiedKey((prev) => (prev === key ? null : prev)), 2000);
    } catch {
      notify('Could not copy automatically', 'error');
    }
  };

  const updateBroadAccess = async (
    nextPub: AccessLevel,
    nextOrg: AccessLevel,
    opts: { public_access_expires_at?: string; confirm_anonymous_write?: boolean } = {},
  ) => {
    setSavingAccess(true);
    try {
      const res = await api.setPublicAccess(artefactId, nextPub, nextOrg, opts);
      await onAccessChanged();
      notify('Public / organization access updated', 'ok');
      for (const w of res.warnings || []) notify(w, 'error');
    } catch (ex) {
      notify((ex as Error).message, 'error');
    } finally {
      setSavingAccess(false);
    }
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    // A member may only share with groups they belong to.
    if (pType === 'group' && !myGroups.includes(principal.trim())) {
      notify('You can only share with groups you belong to', 'error');
      return;
    }
    try {
      await api.setShare(artefactId, pType, principal.trim(), role);
      setPrincipal('');
      await onChanged();
      notify('Share saved', 'ok');
    } catch (ex) {
      notify((ex as Error).message, 'error');
    }
  };

  return (
    <div className="col" style={{ gap: 16 }}>
      <div>
        <h3 style={{ fontSize: 17 }}>Access control &amp; Sharing</h3>
        <p className="subtle" style={{ margin: '4px 0 0' }}>
          Unauthorized access always returns <code>404 Not Found</code> (anti-IDOR).
        </p>
      </div>

      <SlugControl artefact={artefact} onChanged={onAccessChanged} notify={notify} />

      {artefact.role === 'owner' && <TemplatePublishControl artefact={artefact} myGroups={myGroups} notify={notify} />}

      {/* Broad access: Public anonymous link + Organization-wide SSO */}
      <div className="panel col" style={{ gap: 12 }}>
        <div className="row between" style={{ flexWrap: 'wrap', gap: 8 }}>
          <div className="row" style={{ gap: 8 }}>
            <Globe size={16} className="studio-ic-emerald" />
            <strong>Public links &amp; Organization</strong>
          </div>
          <span className="pill" style={{ fontSize: 11 }}>
            <ShieldCheck size={11} className="studio-ic-emerald" /> Code editing not allowed (read / contribute max)
          </span>
        </div>

        {/* 1. Anonymous Public Link */}
        <div className="access-row">
          <div style={{ flex: 1, minWidth: 240 }}>
            <div className="row" style={{ gap: 8 }}>
              <Globe size={14} className={artefact.public_access !== 'none' ? 'studio-ic-emerald' : 'studio-ic-muted'} />
              <strong style={{ fontSize: 13.5 }}>Public link (anonymous, no sign-in)</strong>
              {artefact.public_access !== 'none' && (
                <span className={`pill ${artefact.public_access === 'contribute' ? 'pill-public-contribute' : 'pill-public'}`}>
                  {artefact.public_access}
                </span>
              )}
            </div>
            <div className="subtle" style={{ marginTop: 4 }}>
              Anyone with the direct link can open the isolated artefact without an SSO account.
            </div>
          </div>
          <select
            className="select"
            disabled={savingAccess}
            value={configuredPublic}
            onChange={(e) => {
              const next = e.target.value as AccessLevel;
              if (next === 'contribute') {
                setContributeAck(false);
                setContributeHours(24);
                setConfirmContribute(true);
                return;
              }
              setConfirmContribute(false);
              void updateBroadAccess(next, artefact.org_access);
            }}
          >
            <option value="none">Disabled (private)</option>
            <option value="read" disabled={publicLevelDisabled('read')}>Read-only (read)</option>
            <option value="contribute" disabled={publicLevelDisabled('contribute')}>DocumentDB contributor (contribute)…</option>
          </select>
          {publicCapped && (
            <div className="access-warning" style={{ width: '100%' }} data-testid="public-access-capped">
              <TriangleAlert size={13} /> Set to {LEVEL_LABEL[configuredPublic]}, limited to {LEVEL_LABEL[artefact.public_access]} by
              your administrator.
              {artefact.public_access !== 'none' ? ` Choose ${LEVEL_LABEL[artefact.public_access]} to keep only that level.` : ''}
            </div>
          )}
          {policy && policy.mode === 'off' && (
            <div className="access-warning" style={{ width: '100%' }} data-testid="public-policy-off">
              <TriangleAlert size={13} /> The administrator turned public links off: no public link works right now, and
              your setting is kept for when they are allowed again.
            </div>
          )}
          {policy && policy.mode === 'read_only' && (
            <div className="subtle" style={{ width: '100%' }} data-testid="public-policy-read-only">
              The administrator restricted public links to read-only: anonymous writes are not available.
            </div>
          )}
          {policy && !policy.may_grant && (
            <div className="subtle" style={{ width: '100%' }} data-testid="public-policy-groups">
              Only members of allowed groups can create public links. You can still lower or remove existing ones.
            </div>
          )}
          {confirmContribute && (
            <div className="access-confirm" role="group" aria-label="Confirm anonymous contribute">
              <div className="row" style={{ gap: 8, alignItems: 'flex-start' }}>
                <TriangleAlert size={16} style={{ flexShrink: 0, marginTop: 2 }} />
                <div>
                  <strong>Anyone with the link will be able to write without signing in.</strong>
                  <div style={{ marginTop: 4 }}>
                    Writes to this artefact&apos;s DocumentDB are anonymous (no author), rate-limited, and anyone with the link
                    can also read all of its data. Expect spam or vandalism while it is open.
                  </div>
                </div>
              </div>
              <label className="row" style={{ gap: 8, cursor: 'pointer' }}>
                <input
                  type="checkbox"
                  checked={contributeAck}
                  onChange={(e) => setContributeAck(e.target.checked)}
                  data-testid="confirm-anonymous-write"
                />
                I understand and want to allow anonymous writes
              </label>
              <label className="row" style={{ gap: 8 }}>
                Close anonymous access after
                <select
                  className="select"
                  value={contributeHours}
                  onChange={(e) => setContributeHours(Number(e.target.value))}
                  data-testid="contribute-duration"
                >
                  <option value={1}>1 hour</option>
                  <option value={24}>24 hours</option>
                  <option value={72}>3 days</option>
                  <option value={168}>7 days</option>
                  <option value={720}>30 days</option>
                </select>
              </label>
              <div className="row" style={{ gap: 8 }}>
                <button
                  type="button"
                  className="btn btn-primary btn-sm"
                  disabled={!contributeAck || savingAccess}
                  onClick={async () => {
                    const expires = new Date(Date.now() + contributeHours * 3600_000).toISOString();
                    await updateBroadAccess('contribute', artefact.org_access, {
                      confirm_anonymous_write: true,
                      public_access_expires_at: expires,
                    });
                    setConfirmContribute(false);
                  }}
                >
                  Allow anonymous contribute
                </button>
                <button type="button" className="btn btn-ghost btn-sm" onClick={() => setConfirmContribute(false)}>
                  Cancel
                </button>
              </div>
            </div>
          )}
          {configuredPublic !== 'none' && artefact.public_access_expires_at && (
            <div className="subtle" style={{ width: '100%' }} data-testid="public-access-expiry">
              Public access ends {new Date(artefact.public_access_expires_at).toLocaleString()}.
            </div>
          )}
          {artefact.public_access !== 'none' && artefact.db_enabled && (
            <div className="access-warning" style={{ width: '100%' }}>
              <TriangleAlert size={13} /> Anyone with the link can read this artefact&apos;s whole DocumentDB
              {artefact.public_access === 'contribute' ? ' and write to it without signing in' : ''}.
            </div>
          )}
          <PublicPasswordControl artefact={artefact} onChanged={onAccessChanged} notify={notify} />
          {artefact.public_access !== 'none' && (
            <div className="access-link-bar">
              <code>{artefact.render_url}</code>
              <button
                type="button"
                className="btn btn-sm"
                style={{ height: 26, padding: '0 8px' }}
                onClick={() => copyLink('public', artefact.render_url)}
              >
                {copiedKey === 'public' ? <Check size={12} className="studio-ic-emerald" /> : <Copy size={12} />}
                {copiedKey === 'public' ? 'Copied' : 'Copy'}
              </button>
              <a
                href={artefact.render_url}
                target="_blank"
                rel="noopener noreferrer"
                className="btn btn-ghost btn-sm"
                style={{ height: 26, padding: '0 8px', textDecoration: 'none' }}
              >
                <ExternalLink size={12} /> Open
              </a>
            </div>
          )}
        </div>

        {/* 2. Organization-wide SSO Access */}
        <div className="access-row">
          <div style={{ flex: 1, minWidth: 240 }}>
            <div className="row" style={{ gap: 8 }}>
              <Building2 size={14} className={artefact.org_access !== 'none' ? 'studio-ic-org' : 'studio-ic-muted'} />
              <strong style={{ fontSize: 13.5 }}>Whole organization (signed-in SSO users)</strong>
              {artefact.org_access !== 'none' && (
                <span className="pill pill-org">{artefact.org_access}</span>
              )}
            </div>
            <div className="subtle" style={{ marginTop: 4 }}>
              Accessible to any SSO-authenticated member with the direct link (does not appear in “Shared with me”).
            </div>
          </div>
          <select
            className="select"
            disabled={savingAccess}
            value={artefact.org_access}
            onChange={(e) => updateBroadAccess(configuredPublic, e.target.value as AccessLevel)}
          >
            <option value="none">Disabled (private)</option>
            <option value="read">Read-only (read)</option>
            <option value="contribute">DocumentDB contributor (contribute)</option>
          </select>
          {artefact.org_access !== 'none' && (
            <div className="access-link-bar">
              <code>{orgDirectUrl}</code>
              <button
                type="button"
                className="btn btn-sm"
                style={{ height: 26, padding: '0 8px' }}
                onClick={() => copyLink('org', orgDirectUrl)}
              >
                {copiedKey === 'org' ? <Check size={12} className="studio-ic-emerald" /> : <Copy size={12} />}
                {copiedKey === 'org' ? 'Copied' : 'Copy'}
              </button>
            </div>
          )}
        </div>
      </div>

      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(130px, 1fr))', gap: 10 }}>
        {[
          { r: 'read', d: 'View the artefact & read the DocumentDB' },
          { r: 'contribute', d: 'Read + write to the DocumentDB' },
          { r: 'editor', d: 'Contribute + edit code & versions' },
          { r: 'owner', d: 'All rights + sharing, quota & deletion' },
        ].map((item) => (
          <div key={item.r} className="panel" style={{ padding: 12 }}>
            <span className={`pill pill-${item.r}`}>{item.r}</span>
            <div className="subtle" style={{ marginTop: 6 }}>{item.d}</div>
          </div>
        ))}
      </div>

      <form className="panel row" onSubmit={submit} style={{ flexWrap: 'wrap', gap: 10 }}>
        <select className="select" value={pType} onChange={(e) => setPType(e.target.value as 'user' | 'group')}>
          <option value="group" disabled={myGroups.length === 0} title={myGroups.length === 0 ? 'You do not belong to any group' : undefined}>
            SSO / SAML group
          </option>
          <option value="user">User (email)</option>
        </select>
        <PrincipalAutocomplete
          artefactId={artefactId}
          shares={shares}
          myGroups={myGroups}
          pType={pType}
          value={principal}
          placeholder={pType === 'group' ? 'ex: engineering' : 'ex: bob@corp.io'}
          onChange={(v) => {
            setPrincipal(v);
            if (v.includes('@')) setPType('user');
          }}
          onPick={(c) => {
            setPType(c.principal_type);
            setPrincipal(c.principal);
          }}
        />
        <select className="select" value={role} onChange={(e) => setRole(e.target.value)}>
          <option value="read">read</option>
          <option value="contribute">contribute</option>
          <option value="editor">editor</option>
          <option value="owner">owner</option>
        </select>
        <button className="btn btn-primary" type="submit"><Plus size={14} /> Grant access</button>
      </form>

      <div className="panel col" style={{ gap: 10 }}>
        <strong>Active access ({shares.length})</strong>
        {shares.length === 0 ? (
          <span className="subtle">No shares configured — this artefact is strictly private.</span>
        ) : (
          shares.map((s) => (
            <div key={s.id} className="row between" style={{ paddingTop: 10, borderTop: '1px solid var(--border)' }}>
              <div className="row" style={{ gap: 10 }}>
                <span className="pill">{s.principal_type === 'group' ? 'Group' : 'User'}</span>
                <strong>{s.principal_label}</strong>
              </div>
              <div className="row">
                <select
                  className="select"
                  style={{ padding: '4px 8px', fontSize: 12 }}
                  value={s.role}
                  disabled={s.principal_type === 'group' && !myGroups.includes(s.principal_id)}
                  title={s.principal_type === 'group' && !myGroups.includes(s.principal_id) ? 'You are not a member of this group' : undefined}
                  onChange={async (e) => {
                    try {
                      await api.setShare(artefactId, s.principal_type, s.principal_id, e.target.value);
                      await onChanged();
                      notify('Role updated', 'ok');
                    } catch (ex) {
                      notify((ex as Error).message, 'error');
                    }
                  }}
                >
                  <option value="read">read</option>
                  <option value="contribute">contribute</option>
                  <option value="editor">editor</option>
                  <option value="owner">owner</option>
                </select>
                <button
                  className="btn btn-sm btn-danger"
                  onClick={async () => {
                    try {
                      await api.removeShare(artefactId, s.principal_type, s.principal_id);
                      await onChanged();
                      notify('Access revoked', 'ok');
                    } catch (ex) {
                      notify((ex as Error).message, 'error');
                    }
                  }}
                >
                  Revoke
                </button>
              </div>
            </div>
          ))
        )}
      </div>
    </div>
  );
}
