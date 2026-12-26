import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Activity,
  ArrowLeft,
  Bell,
  BellOff,
  Crosshair,
  Download,
  Edit3,
  FilePlus2,
  GitFork,
  History,
  Lock,
  LogIn,
  MapPin,
  MessageSquare,
  MoreHorizontal,
  Quote,
  RefreshCw,
  Share2,
  ShieldCheck,
  X,
} from 'lucide-react';
import { api, ArtefactDetail, ArtefactSummary, CommentAnchor, CommentItem, ExportFormat, Page, Share, User, Version } from '../api';
import { CapsiloLogo } from './CapsiloLogo';
import { CommentsPanel } from './CommentsPanel';
import { ExportState, SandboxedArtefactFrame } from './SandboxedArtefactFrame';
import { ExportMenu } from './ExportMenu';
import { HeaderMenu } from './HeaderMenu';
import { SharingPanel } from './SharingPanel';
import { PresenceAvatars } from './PresenceAvatars';
import { PresencePeer } from '../utils/presence';
import { isPreviewOf } from '../preview';
import { VersionsPanel } from './VersionsPanel';
import { TemplateUpdateBanner } from './TemplateUpdateBanner';
import { ActivityPanel } from './ActivityPanel';
import { PageTabs } from './PageTabs';
import { AddPageModal } from './PagesPanel';
import { commentPageSlug, commentsOfPage, defaultPage, isPageSlug, usablePages } from '../utils/pages';
import { useDocumentTitle } from '../utils/useDocumentTitle';
import '../styles/viewer.css';

interface ArtefactViewerProps {
  artefactId: string;
  /** Version pinned by the link (`/a/<id>?v=<n>`): rendered read-only. */
  pinnedVersion?: number;
  currentUser: User | null;
  /** Page slug from the route (`/a/<id>/p/<slug>`); undefined: the default page. */
  page?: string;
  /**
   * Shows another page: undefined is the default page (root, or the first page). replace:
   * the frame already shows it (in-artefact link), so only the URL is replaced.
   */
  onNavigatePage?: (slug: string | undefined, replace?: boolean) => void;
  onNavigateDashboard: () => void;
  onNavigateEdit: (id: string, page?: string) => void;
  /** Opens a pinned version, or the live artefact when version is undefined. */
  onNavigateVersion: (version?: number) => void;
  onRequestLogin: () => void;
  notify: (msg: string, kind?: 'ok' | 'error') => void;
}

/**
 * Full-screen same-domain Artefact Viewer rendered at `/a/<uuid>`.
 *
 * Works both for authenticated SSO users AND anonymous visitors on public artefacts,
 * while strictly isolating untrusted artefact execution inside `<SandboxedArtefactFrame>`
 * on the artefact's dedicated cross-site origin.
 */
export function ArtefactViewer({
  artefactId,
  pinnedVersion,
  page,
  onNavigatePage,
  currentUser,
  onNavigateDashboard,
  onNavigateEdit,
  onNavigateVersion,
  onRequestLogin,
  notify,
}: ArtefactViewerProps) {
  const [summary, setSummary] = useState<ArtefactSummary | null>(null);
  const [comments, setComments] = useState<CommentItem[]>([]);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [annotateMode, setAnnotateMode] = useState<'off' | 'pin' | 'text' | 'element'>('off');
  const [draftAnchor, setDraftAnchor] = useState<CommentAnchor | null>(null);
  const [activeCommentId, setActiveCommentId] = useState<string | null>(null);
  const [focusComment, setFocusComment] = useState<{ id: string; tick: number } | null>(null);
  const [reloadTick, setReloadTick] = useState(0);
  const [authError, setAuthError] = useState<{ status: number; message: string } | null>(null);
  const [shareOpen, setShareOpen] = useState(false);
  const [shares, setShares] = useState<Share[]>([]);

  const canEdit = summary?.role === 'editor' || summary?.role === 'owner';
  const canFork = !!currentUser && !!summary && (canEdit || summary.allow_remix);
  const [forking, setForking] = useState(false);
  const [peers, setPeers] = useState<PresencePeer[]>([]);
  const [watching, setWatching] = useState<boolean | null>(null);
  const [versionsOpen, setVersionsOpen] = useState(false);
  const [activityOpen, setActivityOpen] = useState(false);
  const [pinnedInfo, setPinnedInfo] = useState<Version | null>(null);
  const [ownPages, setOwnPages] = useState<Page[]>([]);
  const [sessionPages, setSessionPages] = useState<Page[]>([]);
  const [sessionTitle, setSessionTitle] = useState('');
  const displayTitle = summary?.title || sessionTitle || 'Artefact';
  // The control-plane list when the caller may read it, else the render session's list.
  const pages = ownPages.length > 0 ? ownPages : sessionPages;
  const [addingPage, setAddingPage] = useState(false);
  // Exports: signed-in sessions only (the Host Shell refuses anonymous ones too).
  const [signedInSession, setSignedInSession] = useState(false);
  const [deckSlides, setDeckSlides] = useState(0);
  const [exportRequest, setExportRequest] = useState<{ format: ExportFormat; tick: number } | null>(null);
  const [exporting, setExporting] = useState<ExportFormat | null>(null);
  const pinned = pinnedVersion && pinnedVersion > 0 ? pinnedVersion : undefined;

  const routePage = isPageSlug(page) ? page : undefined;
  const fallbackPage = defaultPage(pages);
  const currentPage = pages.find((p) => p.slug === routePage) ?? fallbackPage;
  // Without the page list (anonymous visitors), a valid route slug still names pages/<slug>.
  // The bundle root always serves the default page: request it as "".
  const frameDir = (p: Page) => (p.slug === fallbackPage?.slug ? '' : p.dir);
  const pageDir = currentPage ? frameDir(currentPage) : routePage ? `pages/${routePage}` : '';
  const currentSlug = currentPage?.slug ?? '';
  const multiPage = pages.length > 1;
  const pageComments = useMemo(() => commentsOfPage(comments, pages, currentSlug), [comments, pages, currentSlug]);
  const pageKind = currentPage?.kind ?? summary?.kind;
  const canExport = Boolean(currentUser) && signedInSession;
  const unresolvedComments = pageComments.filter((c) => !c.parent_id && !c.resolved).length;
  const canAddPage = canEdit && !pinned && !multiPage && pages.length > 0;
  const hasHistoryItems = canAddPage || Boolean(currentUser && summary);
  const hasWatchItem = Boolean(currentUser && watching !== null);
  const hasZipItem = Boolean(canEdit && summary);

  useDocumentTitle(summary?.title || sessionTitle || null);

  const toggleVersions = () => {
    setVersionsOpen((open) => !open);
    setActivityOpen(false);
    setDrawerOpen(false);
    setAnnotateMode('off');
  };

  const toggleActivity = () => {
    setActivityOpen((open) => !open);
    setVersionsOpen(false);
    setDrawerOpen(false);
    setAnnotateMode('off');
  };

  const toggleComments = () => {
    setVersionsOpen(false);
    setActivityOpen(false);
    setDrawerOpen((open) => {
      const next = !open;
      if (next && annotateMode === 'off') setAnnotateMode('pin');
      if (!next) setAnnotateMode('off');
      return next;
    });
  };

  const toggleAnnotate = (mode: 'pin' | 'text' | 'element') => {
    const next = annotateMode === mode ? 'off' : mode;
    setAnnotateMode(next);
    if (next !== 'off') {
      setVersionsOpen(false);
      setActivityOpen(false);
      setDrawerOpen(true);
    }
  };

  const onExportState = useCallback(
    (state: ExportState) => {
      if (state.phase === 'running') {
        setExporting(state.format);
        return;
      }
      setExporting(null);
      if (state.phase === 'done') notify(`Exported ${state.filename || state.format.toUpperCase()}`, 'ok');
      else notify(`Export failed: ${state.message || state.code || 'unknown error'}`, 'error');
    },
    [notify],
  );

  const selectPage = useCallback(
    (slug: string) => {
      onNavigatePage?.(slug === fallbackPage?.slug ? undefined : slug);
      setDraftAnchor(null);
      setActiveCommentId(null);
    },
    [onNavigatePage, fallbackPage],
  );

  const applyDetail = useCallback((d: ArtefactDetail) => {
    setSummary(d.artefact);
    setOwnPages(usablePages(d.pages));
  }, []);

  const onPageLoaded = (slug: string): string | null => {
    const target = slug === '' ? fallbackPage : pages.find((p) => p.slug === slug);
    if (!target) return pages.length === 0 && slug === '' ? '' : null;
    if (target.slug !== currentSlug) {
      onNavigatePage?.(target.slug === fallbackPage?.slug ? undefined : target.slug, true);
      setDraftAnchor(null);
      setActiveCommentId(null);
    }
    return frameDir(target);
  };

  useEffect(() => {
    setPinnedInfo(null);
    if (!pinned || !currentUser) return;
    api
      .listVersions(artefactId)
      .then((list) => setPinnedInfo(list.find((v) => v.version === pinned) ?? null))
      .catch(() => setPinnedInfo(null));
  }, [artefactId, pinned, currentUser]);

  const fork = async () => {
    setForking(true);
    try {
      const created = await api.forkArtefact(artefactId);
      notify('Fork created in your root folder', 'ok');
      onNavigateEdit(created.artefact.id);
    } catch (e) {
      notify((e as Error).message, 'error');
    } finally {
      setForking(false);
    }
  };

  const reloadShares = useCallback(async () => {
    try {
      setShares(await api.listShares(artefactId));
    } catch (ex) {
      notify((ex as Error).message, 'error');
    }
  }, [artefactId, notify]);

  const reloadSummary = useCallback(async () => {
    try {
      applyDetail(await api.getArtefact(artefactId, pinned));
    } catch (ex) {
      notify((ex as Error).message, 'error');
    }
  }, [artefactId, pinned, notify, applyDetail]);

  // Load shares when the sharing modal opens; Escape closes it.
  useEffect(() => {
    if (!shareOpen) return;
    void reloadShares();
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setShareOpen(false);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [shareOpen, reloadShares]);

  const loadComments = useCallback(async () => {
    if (!currentUser) return;
    try {
      setComments(await api.listComments(artefactId));
    } catch {
      // ignore if user has no control-plane access (e.g. anonymous)
    }
  }, [artefactId, currentUser]);

  useEffect(() => {
    setAuthError(null);
    setSummary(null);
    setOwnPages([]);
    setSessionPages([]);
    setComments([]);
    setSignedInSession(false);
    setDeckSlides(0);
    setExporting(null);
    if (!currentUser) return;
    api
      .getArtefact(artefactId, pinned)
      .then(applyDetail)
      .catch(() => {
        // Might still be accessible via public link even if control-plane detail fails
      });
    void loadComments();
  }, [artefactId, pinned, currentUser, loadComments, applyDetail]);

  useEffect(() => {
    setWatching(null);
    if (!currentUser) return;
    api
      .getWatch(artefactId)
      .then((w) => setWatching(w.watching))
      .catch(() => setWatching(null));
  }, [artefactId, currentUser]);

  const toggleWatch = async () => {
    if (watching === null) return;
    try {
      const res = await api.setWatch(artefactId, !watching);
      setWatching(res.watching);
      notify(res.watching ? 'You will be notified of new versions and comments' : 'Notifications muted for this artefact', 'ok');
    } catch (ex) {
      notify((ex as Error).message, 'error');
    }
  };

  // Preview link: chromeless, the artefact fills the viewport (for headless screenshots).
  if (isPreviewOf(artefactId)) {
    return (
      <div style={{ position: 'fixed', inset: 0, background: '#fff' }}>
        {authError ? (
          <div className="login-shell">
            <p className="subtle" style={{ margin: 0 }}>{authError.message}</p>
          </div>
        ) : (
          <SandboxedArtefactFrame
            artefactId={artefactId}
            title="Artefact preview"
            authenticated={false}
            reloadTick={reloadTick}
            comments={[]}
            activeCommentId={null}
            hasDraftAnchor={false}
            annotateMode="off"
            focusComment={null}
            onDraftAnchor={() => {}}
            onSelectComment={() => {}}
            onSessionError={(status, message) => setAuthError({ status, message })}
            style={{ width: '100%', height: '100%', border: 0, background: '#fff', display: 'block' }}
          />
        )}
      </div>
    );
  }

  if (authError && !currentUser) {
    return (
      <div className="login-shell">
        <div className="login-card col" style={{ maxWidth: 420, width: '100%', padding: 28, gap: 16, textAlign: 'center' }}>
          <div className="row" style={{ justifyContent: 'center', gap: 8 }}>
            <Lock size={20} color="var(--accent)" />
            <h2 style={{ margin: 0, fontSize: 18 }}>Private artefact</h2>
          </div>
          <p className="subtle" style={{ margin: 0 }}>
            {authError.message || 'Sign in to view this secure artefact.'}
          </p>
          <button className="btn btn-primary" style={{ width: '100%', justifyContent: 'center' }} onClick={onRequestLogin}>
            <LogIn size={15} /> Sign in
          </button>
        </div>
      </div>
    );
  }

  return (
    <div className="viewer-root">
      <header className="viewer-header">
        <div className="viewer-header-left">
          {currentUser ? (
            <button className="btn btn-ghost btn-sm" onClick={onNavigateDashboard} title="Back to dashboard">
              <ArrowLeft size={14} /> Dashboard
            </button>
          ) : (
            <div className="viewer-brand">
              <CapsiloLogo size={22} />
              <strong>Capsilo</strong>
            </div>
          )}
          <span className="viewer-header-sep" aria-hidden="true" />
          <strong className="viewer-header-title" title={displayTitle}>
            {displayTitle}
          </strong>
          {summary && <span className="pill tabular mono">v{pinned ?? summary.current_version}</span>}
          <span
            className="pill viewer-sandbox-pill"
            style={{ fontSize: 11, color: 'var(--emerald)' }}
            title="Isolated execution on a dedicated cross-site origin"
          >
            <ShieldCheck size={11} /> Isolated sandbox
          </span>
        </div>

        <div className="viewer-header-actions">
          <PresenceAvatars peers={peers} />

          {currentUser && summary && !pinned && (
            <>
              <button
                type="button"
                className={`btn btn-sm ${drawerOpen ? 'btn-primary' : 'btn-ghost'}`}
                data-testid="comments-toggle"
                aria-pressed={drawerOpen}
                title="Show or hide comments"
                onClick={toggleComments}
              >
                <MessageSquare size={12} /> Comments
                {unresolvedComments > 0 && <span className="viewer-count">{unresolvedComments}</span>}
              </button>
              <HeaderMenu
                trigger={
                  <>
                    <Crosshair size={12} /> Annotate
                  </>
                }
                title="Add a comment by pinning the page, selecting text or picking an HTML tag"
                testId="viewer-annotate-button"
                active={annotateMode !== 'off'}
              >
                {(close) => (
                  <>
                    <button
                      type="button"
                      role="menuitemradio"
                      aria-checked={annotateMode === 'pin'}
                      className={`header-menu-item${annotateMode === 'pin' ? ' is-active' : ''}`}
                      data-testid="annotate-pin"
                      title="Click anywhere on the page to pin a comment"
                      onClick={() => {
                        close();
                        toggleAnnotate('pin');
                      }}
                    >
                      <MapPin size={13} /> Pin to page
                    </button>
                    <button
                      type="button"
                      role="menuitemradio"
                      aria-checked={annotateMode === 'text'}
                      className={`header-menu-item${annotateMode === 'text' ? ' is-active' : ''}`}
                      data-testid="annotate-text"
                      title="Select a word or phrase on the page to comment on it"
                      onClick={() => {
                        close();
                        toggleAnnotate('text');
                      }}
                    >
                      <Quote size={13} /> Select text
                    </button>
                    <button
                      type="button"
                      role="menuitemradio"
                      aria-checked={annotateMode === 'element'}
                      className={`header-menu-item${annotateMode === 'element' ? ' is-active' : ''}`}
                      data-testid="annotate-element"
                      title="Point and click any HTML tag to comment on it"
                      onClick={() => {
                        close();
                        toggleAnnotate('element');
                      }}
                    >
                      <Crosshair size={13} /> Pick HTML tag
                    </button>
                  </>
                )}
              </HeaderMenu>
            </>
          )}

          {currentUser && summary?.role === 'owner' && (
            <button
              type="button"
              className="btn btn-sm btn-ghost"
              onClick={() => setShareOpen(true)}
              title="Manage sharing"
              data-testid="viewer-share-button"
            >
              <Share2 size={12} /> Share
            </button>
          )}

          {canExport && (
            <ExportMenu
              canPPTX={pageKind === 'presentation' || deckSlides > 0}
              busy={exporting}
              onExport={(format) => setExportRequest((r) => ({ format, tick: (r?.tick ?? 0) + 1 }))}
            />
          )}

          <HeaderMenu
            trigger={<MoreHorizontal size={15} />}
            ariaLabel="More actions"
            title="More actions"
            testId="viewer-more-button"
            active={versionsOpen || activityOpen}
            hideChevron
            iconOnly
          >
            {(close) => (
              <>
                {canAddPage && (
                  <button
                    type="button"
                    role="menuitem"
                    className="header-menu-item"
                    data-testid="viewer-add-page"
                    title="Add a page: the artefact becomes multi-page"
                    onClick={() => {
                      close();
                      setAddingPage(true);
                    }}
                  >
                    <FilePlus2 size={13} /> Add page
                  </button>
                )}
                {currentUser && summary && (
                  <button
                    type="button"
                    role="menuitem"
                    className={`header-menu-item${versionsOpen ? ' is-active' : ''}`}
                    data-testid="versions-toggle"
                    title="Version history: compare, restore, pinned links"
                    onClick={() => {
                      close();
                      toggleVersions();
                    }}
                  >
                    <History size={13} /> Versions
                    {versionsOpen && <span className="header-menu-hint">Open</span>}
                  </button>
                )}
                {currentUser && summary?.role === 'owner' && (
                  <button
                    type="button"
                    role="menuitem"
                    className={`header-menu-item${activityOpen ? ' is-active' : ''}`}
                    data-testid="activity-toggle"
                    title="Activity: who changed sharing, access and versions (owner only)"
                    onClick={() => {
                      close();
                      toggleActivity();
                    }}
                  >
                    <Activity size={13} /> Activity
                    {activityOpen && <span className="header-menu-hint">Open</span>}
                  </button>
                )}
                {hasHistoryItems && <div className="header-menu-sep" role="separator" />}
                {hasWatchItem && (
                  <button
                    type="button"
                    role="menuitem"
                    className="header-menu-item"
                    data-testid="watch-toggle"
                    aria-pressed={watching === true}
                    title={watching ? 'Stop watching (no more notifications)' : 'Watch: get notified of new versions and comments'}
                    onClick={() => {
                      close();
                      void toggleWatch();
                    }}
                  >
                    {watching ? <Bell size={13} /> : <BellOff size={13} />} {watching ? 'Watching' : 'Watch'}
                  </button>
                )}
                <button
                  type="button"
                  role="menuitem"
                  className="header-menu-item"
                  data-testid="viewer-reload-button"
                  title="Reload artefact"
                  onClick={() => {
                    close();
                    setReloadTick((n) => n + 1);
                  }}
                >
                  <RefreshCw size={13} /> Reload preview
                </button>
                {hasZipItem && (
                  <a
                    role="menuitem"
                    className="header-menu-item"
                    href={api.exportURL(artefactId, pinned ?? summary!.current_version)}
                    download
                    title={pinned ? `Download v${pinned} as a zip` : 'Download the current version as a zip'}
                    onClick={close}
                  >
                    <Download size={13} /> Download ZIP
                  </a>
                )}
                {canFork && (
                  <button
                    type="button"
                    role="menuitem"
                    className="header-menu-item"
                    onClick={() => {
                      close();
                      void fork();
                    }}
                    disabled={forking}
                    title="Copy the current version into your own artefacts"
                    data-testid="viewer-fork-button"
                  >
                    <GitFork size={13} /> Fork
                  </button>
                )}
              </>
            )}
          </HeaderMenu>

          {currentUser && (canEdit || summary) && (
            <button
              type="button"
              className="btn btn-primary btn-sm"
              onClick={() => onNavigateEdit(artefactId, currentSlug && currentSlug !== fallbackPage?.slug ? currentSlug : undefined)}
              title="Open in the editing studio"
            >
              <Edit3 size={12} /> {canEdit ? 'Edit' : 'Studio'}
            </button>
          )}
          {!currentUser && (
            <button type="button" className="btn btn-ghost btn-sm" onClick={onRequestLogin}>
              <LogIn size={12} /> Sign in
            </button>
          )}
        </div>
      </header>

      {pinned && (
        <div className="viewer-pinned-banner" role="status" data-testid="pinned-banner">
          <span>
            Read-only view of <strong className="mono">v{pinned}</strong>
            {summary && pinned !== summary.current_version ? ` (current is v${summary.current_version})` : ''}
          </span>
          {pinnedInfo?.label && <span className="versions-label">{pinnedInfo.label}</span>}
          <button type="button" className="btn btn-ghost btn-sm" onClick={() => onNavigateVersion(undefined)} data-testid="pinned-open-latest">
            Open latest
          </button>
        </div>
      )}

      {currentUser && summary && !pinned && (
        <TemplateUpdateBanner
          artefactId={artefactId}
          version={summary.current_version}
          canEdit={canEdit}
          onApplied={reloadSummary}
          notify={notify}
        />
      )}

      {multiPage && (
        <PageTabs
          pages={pages}
          current={currentSlug}
          onSelect={selectPage}
          onAdd={canEdit && !pinned ? () => setAddingPage(true) : undefined}
          label={`Pages of ${displayTitle === 'Artefact' ? 'the artefact' : displayTitle}`}
        />
      )}

      <div style={{ display: 'flex', flex: 1, minHeight: 0, overflow: 'hidden' }}>
        <div style={{ flex: 1, display: 'flex', minWidth: 0, minHeight: 0 }} role={multiPage ? 'tabpanel' : undefined} aria-label={multiPage ? currentPage?.title : undefined}>
          <SandboxedArtefactFrame
            artefactId={artefactId}
            title={multiPage && currentPage ? `${displayTitle} · ${currentPage.title}` : displayTitle}
            authenticated={Boolean(currentUser)}
            reloadTick={reloadTick}
            pinnedVersion={pinned}
            pageDir={pageDir}
            onSessionReady={(info) => {
              setSessionPages(info.pages);
              setSessionTitle(info.title);
              setSignedInSession(!info.anonymous);
            }}
            pageKind={pageKind}
            exportRequest={exportRequest}
            onExportState={onExportState}
            onExportInfo={(info) => setDeckSlides(info.slides)}
            onPageLoaded={onPageLoaded}
            comments={pageComments}
            activeCommentId={activeCommentId}
            hasDraftAnchor={Boolean(draftAnchor)}
            annotateMode={annotateMode}
            focusComment={focusComment}
            onPeersChange={setPeers}
            onDraftAnchor={(a) => {
              setDraftAnchor(a);
              setDrawerOpen(true);
              if (annotateMode === 'element' || annotateMode === 'pin') setAnnotateMode('off');
            }}
            onSelectComment={(id) => {
              setActiveCommentId(id);
              setDrawerOpen(true);
            }}
            onSessionError={(status, message) => {
              setAuthError({ status, message });
            }}
            style={{ width: '100%', height: '100%', border: 0, background: '#fff' }}
          />
        </div>

        {versionsOpen && currentUser && summary && (
          <aside data-testid="versions-drawer" style={{ width: 380, borderLeft: '1px solid var(--border)', padding: 12, overflowY: 'auto', background: 'var(--bg)' }}>
            <VersionsPanel
              artefactId={artefactId}
              role={summary.role}
              currentVersion={summary.current_version}
              pinnedVersion={pinned}
              notify={notify}
              onOpenVersion={(v) => onNavigateVersion(v === summary.current_version ? undefined : v)}
              onRestored={async () => {
                await reloadSummary();
                if (pinned) onNavigateVersion(undefined);
              }}
            />
          </aside>
        )}

        {activityOpen && currentUser && summary?.role === 'owner' && (
          <aside data-testid="activity-drawer" style={{ width: 380, borderLeft: '1px solid var(--border)', padding: 12, overflowY: 'auto', background: 'var(--bg)' }}>
            <ActivityPanel artefactId={artefactId} notify={notify} />
          </aside>
        )}

        {drawerOpen && !pinned && currentUser && summary && (
          <aside data-testid="comments-drawer" style={{ width: 340, borderLeft: '1px solid var(--border)', padding: 12, overflowY: 'auto', background: 'var(--bg)' }}>
            <CommentsPanel
              compact
              artefactId={artefactId}
              currentUser={currentUser}
              role={summary.role}
              currentVersion={summary.current_version}
              comments={comments}
              activeCommentId={activeCommentId}
              draftAnchor={draftAnchor}
              onClearDraftAnchor={() => setDraftAnchor(null)}
              onFocusComment={(c) => {
                const target = commentPageSlug(c, pages);
                if (multiPage && target && target !== currentSlug) {
                  selectPage(target);
                  setActiveCommentId(c.id);
                  return;
                }
                setActiveCommentId(c.id);
                if (c.anchor_data) {
                  setFocusComment({ id: c.id, tick: Date.now() });
                }
              }}
              suggestedAnchor="page"
              onChanged={loadComments}
              notify={notify}
              pages={pages}
              currentPage={currentSlug}
            />
          </aside>
        )}
      </div>

      {addingPage && canEdit && (
        <AddPageModal
          artefactId={artefactId}
          notify={notify}
          onClose={() => setAddingPage(false)}
          onAdded={(d, slug) => {
            setAddingPage(false);
            applyDetail(d);
            setReloadTick((n) => n + 1);
            if (slug) onNavigatePage?.(slug === defaultPage(usablePages(d.pages))?.slug ? undefined : slug);
          }}
        />
      )}

      {shareOpen && summary && (
        <div className="modal-backdrop" onClick={() => setShareOpen(false)}>
          <div
            className="modal col"
            style={{ gap: 16, maxWidth: 760, maxHeight: '85vh', overflowY: 'auto' }}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="row between">
              <h3 style={{ fontSize: 16, margin: 0 }}>Sharing</h3>
              <button type="button" className="btn btn-ghost btn-icon" onClick={() => setShareOpen(false)}>
                <X size={15} />
              </button>
            </div>
            <SharingPanel
              artefact={summary}
              shares={shares}
              myGroups={currentUser?.groups ?? []}
              onChanged={reloadShares}
              onAccessChanged={reloadSummary}
              notify={notify}
            />
          </div>
        </div>
      )}
    </div>
  );
}
