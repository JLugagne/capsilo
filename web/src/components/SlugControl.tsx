import React, { useState } from 'react';
import { Check, Copy, ExternalLink, Link2 } from 'lucide-react';
import { api, ArtefactSummary } from '../api';
import { MAX_SLUG_LENGTH, normalizeSlug, slugProblem, suggestSlug } from '../utils/slug';

/**
 * Owner control of the vanity slug (`/a/<slug>`). The slug only names the artefact: it
 * opens for exactly the people who could already open `/a/<uuid>`, and the artefact
 * itself still renders on its own `<uuid>` origin. Every value is rendered as text.
 */
export function SlugControl({
  artefact,
  onChanged,
  notify,
}: {
  artefact: ArtefactSummary;
  onChanged: () => Promise<void>;
  notify: (m: string, k?: 'ok' | 'error') => void;
}) {
  const [draft, setDraft] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [copied, setCopied] = useState(false);
  const problem = draft === null ? null : slugProblem(draft);
  const current = artefact.slug || '';
  const vanityPath = current ? `/a/${encodeURIComponent(current)}` : '';
  const vanityUrl = current ? `${window.location.origin}${vanityPath}` : '';

  const save = async () => {
    if (draft === null || problem) return;
    setBusy(true);
    try {
      await api.setSlug(artefact.id, normalizeSlug(draft));
      setDraft(null);
      await onChanged();
      notify('Vanity link saved', 'ok');
    } catch (ex) {
      const err = ex as Error & { code?: string };
      notify(err.code === 'SLUG_TAKEN' ? 'This slug is already used by another artefact' : err.message, 'error');
    } finally {
      setBusy(false);
    }
  };

  const remove = async () => {
    setBusy(true);
    try {
      await api.removeSlug(artefact.id);
      setDraft(null);
      await onChanged();
      notify('Vanity link removed', 'ok');
    } catch (ex) {
      notify((ex as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(vanityUrl);
      setCopied(true);
      notify('Link copied to clipboard', 'ok');
      setTimeout(() => setCopied(false), 2000);
    } catch {
      notify('Could not copy automatically', 'error');
    }
  };

  return (
    <div className="panel col" style={{ gap: 10 }} data-testid="slug-control">
      <div className="row between" style={{ flexWrap: 'wrap', gap: 8 }}>
        <div className="row" style={{ gap: 8 }}>
          <Link2 size={16} className={current ? 'studio-ic-emerald' : 'studio-ic-muted'} />
          <strong>Vanity link</strong>
          {current ? (
            <span className="pill pill-public" data-testid="slug-status">{current}</span>
          ) : (
            <span className="pill" data-testid="slug-status">none</span>
          )}
        </div>
        {draft === null && (
          <div className="row" style={{ gap: 6 }}>
            <button
              type="button"
              className="btn btn-sm"
              disabled={busy}
              onClick={() => setDraft(current || suggestSlug(artefact.title))}
              data-testid="slug-edit"
            >
              {current ? 'Change' : 'Set a vanity link'}
            </button>
            {current && (
              <button type="button" className="btn btn-sm btn-danger" disabled={busy} onClick={() => void remove()} data-testid="slug-remove">
                Remove
              </button>
            )}
          </div>
        )}
      </div>
      <div className="subtle">
        A readable name for <code>/a/&lt;id&gt;</code>. It opens only for people who can already open the artefact
        (anonymous visitors only while its public link is active). Moving the artefact to the trash frees it.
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
            <span className="subtle">/a/</span>
            <input
              className="input"
              type="text"
              value={draft}
              maxLength={MAX_SLUG_LENGTH}
              autoComplete="off"
              spellCheck={false}
              aria-label="Vanity slug"
              placeholder="team-roadmap"
              onChange={(e) => setDraft(e.target.value)}
              data-testid="slug-input"
            />
          </div>
          {problem && <div className="access-warning" data-testid="slug-problem">{problem}</div>}
          <div className="row" style={{ gap: 6 }}>
            <button type="submit" className="btn btn-primary btn-sm" disabled={busy || Boolean(problem)} data-testid="slug-save">
              Save
            </button>
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => setDraft(null)}>
              Cancel
            </button>
          </div>
        </form>
      )}
      {current && draft === null && (
        <div className="access-link-bar">
          <code data-testid="slug-url">{vanityUrl}</code>
          <button type="button" className="btn btn-sm" style={{ height: 26, padding: '0 8px' }} onClick={() => void copy()} data-testid="slug-copy">
            {copied ? <Check size={12} className="studio-ic-emerald" /> : <Copy size={12} />}
            {copied ? 'Copied' : 'Copy'}
          </button>
          <a
            href={vanityPath}
            target="_blank"
            rel="noopener noreferrer"
            className="btn btn-ghost btn-sm"
            style={{ height: 26, padding: '0 8px', textDecoration: 'none' }}
            data-testid="slug-open"
          >
            <ExternalLink size={12} /> Open
          </a>
        </div>
      )}
    </div>
  );
}
