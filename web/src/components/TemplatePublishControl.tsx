import React, { useCallback, useEffect, useRef, useState } from 'react';
import { LayoutTemplate, TriangleAlert } from 'lucide-react';
import { api, ArtefactSummary, PublishedTemplate } from '../api';

const MAX_LABEL = 80;
const MAX_DESCRIPTION = 300;

function truncate(s: string, n: number): string {
  const chars = Array.from(s.trim());
  return chars.length <= n ? chars.join('') : chars.slice(0, n).join('').trim();
}

/** Human name of a template audience; group names are untrusted and only ever rendered as text. */
export function audienceName(scope: string, group?: string): string {
  return scope === 'group' ? `the group ${group ?? ''}` : 'the whole organisation';
}

/**
 * Owner control publishing a snapshot of the current version to the template gallery,
 * for the whole organisation or one of the owner's groups, with no administrator
 * approval. Publishing makes the sources readable by that audience, so the owner must
 * confirm it explicitly. Labels, descriptions and group names are rendered as text.
 */
export function TemplatePublishControl({
  artefact,
  myGroups,
  notify,
}: {
  artefact: ArtefactSummary;
  myGroups: string[];
  notify: (m: string, k?: 'ok' | 'error') => void;
}) {
  const [items, setItems] = useState<PublishedTemplate[] | null>(null);
  const [draft, setDraft] = useState<{ audience: string; label: string; description: string } | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [updating, setUpdating] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const notifyRef = useRef(notify);
  notifyRef.current = notify;

  const load = useCallback(async () => {
    try {
      setItems(await api.listPublishedTemplates(artefact.id));
    } catch (ex) {
      notifyRef.current((ex as Error).message, 'error');
    }
  }, [artefact.id]);

  useEffect(() => {
    void load();
  }, [load]);

  const startDraft = () => {
    setConfirming(false);
    setDraft({
      audience: 'org',
      label: truncate(artefact.title, MAX_LABEL),
      description: truncate(artefact.description || '', MAX_DESCRIPTION),
    });
  };

  const draftGroup = draft && draft.audience.startsWith('group:') ? draft.audience.slice('group:'.length) : undefined;
  const draftAudience = draft ? audienceName(draftGroup ? 'group' : 'org', draftGroup) : '';
  const labelProblem = draft && (draft.label.trim() === '' || Array.from(draft.label.trim()).length > MAX_LABEL)
    ? `The label must be 1 to ${MAX_LABEL} characters`
    : null;

  const publish = async () => {
    if (!draft || labelProblem) return;
    setBusy(true);
    try {
      await api.publishTemplate(artefact.id, {
        scope: draftGroup ? 'group' : 'org',
        group_name: draftGroup,
        label: draft.label.trim(),
        description: draft.description.trim() || undefined,
      });
      setDraft(null);
      setConfirming(false);
      await load();
      notify('Template published', 'ok');
    } catch (ex) {
      notify((ex as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  const updatePublication = async (t: PublishedTemplate) => {
    setBusy(true);
    try {
      await api.updatePublishedTemplate(artefact.id, t.key);
      setUpdating(null);
      await load();
      notify(`Template updated to v${artefact.current_version}: copies are offered the update`, 'ok');
    } catch (ex) {
      notify((ex as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  const unpublish = async (t: PublishedTemplate) => {
    setBusy(true);
    try {
      await api.unpublishTemplate(artefact.id, t.key);
      await load();
      notify('Template unpublished', 'ok');
    } catch (ex) {
      notify((ex as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="panel col" style={{ gap: 10 }} data-testid="template-publish">
      <div className="row between" style={{ flexWrap: 'wrap', gap: 8 }}>
        <div className="row" style={{ gap: 8 }}>
          <LayoutTemplate size={16} className={items && items.length > 0 ? 'studio-ic-emerald' : 'studio-ic-muted'} />
          <strong>Template gallery</strong>
          <span className="pill" data-testid="template-publish-count">{items ? items.length : '…'} published</span>
        </div>
        {draft === null && (
          <button type="button" className="btn btn-sm" disabled={busy} onClick={startDraft} data-testid="template-publish-start">
            Publish as template
          </button>
        )}
      </div>
      <div className="subtle">
        Offer a snapshot of the current version (v{artefact.current_version}) as a starting point to the whole organisation
        or to one of your groups. Later versions are not shared until you update the publication.
      </div>

      {draft !== null && !confirming && (
        <form
          className="col"
          style={{ gap: 8 }}
          onSubmit={(e) => {
            e.preventDefault();
            if (!labelProblem) setConfirming(true);
          }}
        >
          <label className="col" style={{ gap: 4 }}>
            <span className="subtle">Audience</span>
            <select
              className="select"
              value={draft.audience}
              onChange={(e) => setDraft({ ...draft, audience: e.target.value })}
              data-testid="template-publish-audience"
            >
              <option value="org">Whole organisation</option>
              {myGroups.map((g) => (
                <option key={g} value={`group:${g}`}>
                  Group: {g}
                </option>
              ))}
            </select>
          </label>
          <label className="col" style={{ gap: 4 }}>
            <span className="subtle">Label</span>
            <input
              className="input"
              type="text"
              value={draft.label}
              maxLength={MAX_LABEL}
              onChange={(e) => setDraft({ ...draft, label: e.target.value })}
              data-testid="template-publish-label"
            />
          </label>
          <label className="col" style={{ gap: 4 }}>
            <span className="subtle">Description</span>
            <input
              className="input"
              type="text"
              value={draft.description}
              maxLength={MAX_DESCRIPTION}
              placeholder="Optional"
              onChange={(e) => setDraft({ ...draft, description: e.target.value })}
              data-testid="template-publish-description"
            />
          </label>
          {labelProblem && <div className="access-warning">{labelProblem}</div>}
          <div className="row" style={{ gap: 6 }}>
            <button type="submit" className="btn btn-primary btn-sm" disabled={busy || Boolean(labelProblem)} data-testid="template-publish-next">
              Continue
            </button>
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => setDraft(null)}>
              Cancel
            </button>
          </div>
        </form>
      )}

      {draft !== null && confirming && (
        <div className="col" style={{ gap: 8 }} role="alertdialog" aria-label="Confirm template publication" data-testid="template-publish-confirm">
          <div className="access-warning row" style={{ gap: 8, alignItems: 'flex-start' }}>
            <TriangleAlert size={15} style={{ flexShrink: 0, marginTop: 2 }} />
            <span data-testid="template-publish-warning">
              The source files of version {artefact.current_version} become readable by everyone in {draftAudience}, who can
              create their own copies from it. Nobody gets access to this artefact itself. You can unpublish at any time;
              copies already made are kept.
            </span>
          </div>
          <div className="row" style={{ gap: 6 }}>
            <button type="button" className="btn btn-primary btn-sm" disabled={busy} onClick={() => void publish()} data-testid="template-publish-confirm-button">
              Publish for {draftAudience}
            </button>
            <button type="button" className="btn btn-ghost btn-sm" disabled={busy} onClick={() => setConfirming(false)}>
              Back
            </button>
          </div>
        </div>
      )}

      {items && items.length > 0 && (
        <ul className="col" style={{ gap: 6, listStyle: 'none', margin: 0, padding: 0 }} data-testid="template-publish-list">
          {items.map((t) => (
            <li key={t.key} className="row between" style={{ gap: 8, flexWrap: 'wrap' }} data-testid="template-publish-item" data-key={t.key}>
              <div className="col" style={{ gap: 2, minWidth: 0 }}>
                <div className="row" style={{ gap: 6, flexWrap: 'wrap' }}>
                  <span style={{ fontWeight: 500 }} data-testid="template-publish-item-label">{t.label}</span>
                  <span className="pill pill-org">{t.scope === 'group' ? `Group: ${t.group_name ?? ''}` : 'Organisation'}</span>
                  {!t.enabled && <span className="pill pill-contribute">Disabled by an administrator</span>}
                </div>
                <span className="subtle mono" style={{ fontSize: 11.5 }}>
                  {t.key} · {t.files.length} files · published {new Date(t.published_at).toLocaleDateString('en-US')}
                  {t.updated_at && <span data-testid="template-publish-item-updated"> · updated {new Date(t.updated_at).toLocaleDateString('en-US')}</span>}
                </span>
              </div>
              <div className="row" style={{ gap: 6 }}>
                <button
                  type="button"
                  className="btn btn-sm"
                  disabled={busy}
                  onClick={() => setUpdating(updating === t.key ? null : t.key)}
                  aria-expanded={updating === t.key}
                  data-testid="template-update-publication"
                >
                  Update publication
                </button>
                <button
                  type="button"
                  className="btn btn-sm btn-danger"
                  disabled={busy}
                  onClick={() => void unpublish(t)}
                  data-testid="template-unpublish"
                >
                  Unpublish
                </button>
              </div>
              {updating === t.key && (
                <div className="col" style={{ gap: 8, flexBasis: '100%' }} role="alertdialog" aria-label="Confirm the template update" data-testid="template-update-publication-confirm">
                  <div className="access-warning row" style={{ gap: 8, alignItems: 'flex-start' }}>
                    <TriangleAlert size={15} style={{ flexShrink: 0, marginTop: 2 }} />
                    <span>
                      The source files of version {artefact.current_version} replace this template and become readable by everyone in{' '}
                      {audienceName(t.scope, t.group_name)}. Artefacts created from it are offered the update; nothing changes in
                      them until their editors apply it.
                    </span>
                  </div>
                  <div className="row" style={{ gap: 6 }}>
                    <button
                      type="button"
                      className="btn btn-primary btn-sm"
                      disabled={busy}
                      onClick={() => void updatePublication(t)}
                      data-testid="template-update-publication-confirm-button"
                    >
                      Update to v{artefact.current_version}
                    </button>
                    <button type="button" className="btn btn-ghost btn-sm" disabled={busy} onClick={() => setUpdating(null)}>
                      Cancel
                    </button>
                  </div>
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
