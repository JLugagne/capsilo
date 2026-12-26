import React, { useEffect, useRef, useState } from 'react';
import {
  CheckCircle2,
  Circle,
  Code2,
  Crosshair,
  MapPin,
  MessageSquare,
  PenLine,
  Quote,
  Reply,
  Send,
  ShieldCheck,
  Trash2,
  X,
} from 'lucide-react';
import { api, AssigneeCandidate, CommentAnchor, CommentItem, Mention, Page, Reaction, RequestStatus, User } from '../api';
import { commentPageSlug } from '../utils/pages';
import '../styles/pages.css';
import { MentionInput, mentionIds } from './MentionInput';
import { ReactionsBar } from './ReactionsBar';
import { pinnedPath } from './VersionsPanel';

interface CommentsPanelProps {
  artefactId: string;
  currentUser: User;
  role: 'read' | 'contribute' | 'editor' | 'owner';
  comments: CommentItem[];
  suggestedAnchor?: string;
  compact?: boolean;
  activeCommentId?: string | null;
  draftAnchor?: CommentAnchor | null;
  onClearDraftAnchor?: () => void;
  onFocusComment?: (c: CommentItem) => void;
  onChanged: () => Promise<void>;
  notify: (msg: string, kind?: 'ok' | 'error') => void;
  /** Pages of a multi-page artefact: threads are shown and posted per page. */
  pages?: Page[];
  /** Slug of the page on screen. */
  currentPage?: string;
  /** Latest version number: the default when completing a change request. */
  currentVersion?: number;
}

const STATUS_LABEL: Record<RequestStatus, string> = {
  open: 'Open',
  in_progress: 'In progress',
  done: 'Done',
  declined: 'Declined',
};

type RequestFilter = 'all' | RequestStatus;

function formatDate(iso: string): string {
  return new Date(iso).toLocaleString('en-US', {
    day: '2-digit',
    month: 'short',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function initials(name: string): string {
  return (
    name
      .split(/\s+/)
      .filter(Boolean)
      .slice(0, 2)
      .map((p) => p[0]?.toUpperCase() || '')
      .join('') || '?'
  );
}

function CommentBody({ c }: { c: CommentItem }) {
  const names = (c.mentions ?? []).map((m) => `@${m.display_name}`).filter((n) => n.length > 1);
  if (names.length === 0) return <div className="studio-c-text">{c.body}</div>;
  const escaped = names.sort((a, b) => b.length - a.length).map((n) => n.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'));
  const parts = c.body.split(new RegExp(`(${escaped.join('|')})`, 'g'));
  return (
    <div className="studio-c-text">
      {parts.map((p, i) => (names.includes(p) ? <span key={i} className="mention">{p}</span> : p))}
    </div>
  );
}

function formatAnchorSummary(a: CommentAnchor): string {
  const parts: string[] = [];
  if (a.kind === 'point' && typeof a.x_pct === 'number' && typeof a.y_pct === 'number') {
    parts.push(`Position (${Math.round(a.x_pct)}%, ${Math.round(a.y_pct)}%)`);
  }
  if (a.kind === 'slide' && typeof a.slide_index === 'number') {
    parts.push(`Slide ${a.slide_index + 1}`);
  }
  if (a.quote) {
    const q = a.quote.length > 60 ? `${a.quote.slice(0, 59)}…` : a.quote;
    parts.push(`“${q}”`);
  }
  if (a.tag) {
    parts.push(`<${a.tag}>`);
  } else if (a.selector && parts.length === 0) {
    parts.push(a.selector);
  }
  return parts.join(' · ') || 'Position on page';
}

export function CommentsPanel({
  artefactId,
  currentUser,
  role,
  comments,
  suggestedAnchor,
  compact,
  activeCommentId,
  draftAnchor,
  onClearDraftAnchor,
  onFocusComment,
  onChanged,
  notify,
  pages = [],
  currentPage = '',
  currentVersion,
}: CommentsPanelProps) {
  const [body, setBody] = useState('');
  const [anchor, setAnchor] = useState(suggestedAnchor || '');
  const [filter, setFilter] = useState<'all' | 'open' | 'resolved' | 'requests'>('open');
  const [submitting, setSubmitting] = useState(false);
  const [replyTo, setReplyTo] = useState<string | null>(null);
  const [replyBody, setReplyBody] = useState('');
  const [picked, setPicked] = useState<Mention[]>([]);
  const [replyPicked, setReplyPicked] = useState<Mention[]>([]);
  const [reactionsById, setReactionsById] = useState<Record<string, Reaction[]>>({});
  const [allPages, setAllPages] = useState(false);
  const [composeKind, setComposeKind] = useState<'comment' | 'request'>('comment');
  const [assignee, setAssignee] = useState('any_agent');
  const [assigneeOptions, setAssigneeOptions] = useState<AssigneeCandidate[]>([]);
  const [requestFilter, setRequestFilter] = useState<RequestFilter>('all');
  const [completeFor, setCompleteFor] = useState<string | null>(null);
  const [versionInput, setVersionInput] = useState('');
  const [declineFor, setDeclineFor] = useState<string | null>(null);
  const [reasonInput, setReasonInput] = useState('');
  const multiPage = pages.length > 1 && pages.some((p) => p.slug === currentPage);
  const pageTitle = (slug: string) => pages.find((p) => p.slug === slug)?.title || slug;
  const textareaRef = useRef<HTMLTextAreaElement | HTMLInputElement | null>(null);

  useEffect(() => setReactionsById({}), [comments]);

  useEffect(() => {
    if (draftAnchor && textareaRef.current) {
      textareaRef.current.focus();
    }
  }, [draftAnchor]);

  const canResolveAny = role === 'editor' || role === 'owner';
  const canAssign = canResolveAny;

  useEffect(() => {
    if (!canAssign || composeKind !== 'request') return;
    let cancelled = false;
    api
      .assigneeCandidates(artefactId, '')
      .then((list) => {
        if (!cancelled) setAssigneeOptions(list);
      })
      .catch(() => {
        if (!cancelled) setAssigneeOptions([]);
      });
    return () => {
      cancelled = true;
    };
  }, [artefactId, canAssign, composeKind]);
  const isOwner = role === 'owner';

  const allRoots = comments.filter((c) => !c.parent_id);
  const pageRoots = multiPage ? allRoots.filter((c) => commentPageSlug(c, pages) === currentPage) : allRoots;
  const roots = multiPage && allPages ? allRoots : pageRoots;
  const repliesByRoot = new Map<string, CommentItem[]>();
  for (const c of comments) {
    if (!c.parent_id) continue;
    repliesByRoot.set(c.parent_id, [...(repliesByRoot.get(c.parent_id) ?? []), c]);
  }

  // Stable 1-based numbering matching pins rendered on the current page (thread roots only)
  const indexById = new Map<string, number>();
  pageRoots.forEach((c, idx) => indexById.set(c.id, idx + 1));

  const visible = roots.filter((c) => {
    if (c.id === activeCommentId) return true;
    if (filter === 'requests') return c.request ? requestFilter === 'all' || c.request.status === requestFilter : false;
    if (filter === 'open') return !c.resolved;
    if (filter === 'resolved') return c.resolved;
    return true;
  });
  const requestRoots = roots.filter((c) => c.request);

  const openCount = roots.filter((c) => !c.resolved).length;

  const submitReply = async (rootId: string) => {
    if (!replyBody.trim()) return;
    setSubmitting(true);
    try {
      await api.replyComment(artefactId, rootId, replyBody.trim(), mentionIds(replyBody, replyPicked));
      setReplyBody('');
      setReplyPicked([]);
      setReplyTo(null);
      await onChanged();
    } catch (ex) {
      notify((ex as Error).message, 'error');
    } finally {
      setSubmitting(false);
    }
  };

  const runRequestAction = async (
    c: CommentItem,
    action: 'claim' | 'complete' | 'decline' | 'reopen' | 'withdraw',
    payload?: { resolved_version?: number; reason?: string },
  ) => {
    setSubmitting(true);
    try {
      await api.requestAction(artefactId, c.id, action, payload);
      setCompleteFor(null);
      setDeclineFor(null);
      await onChanged();
      notify('Change request updated', 'ok');
    } catch (ex) {
      notify((ex as Error).message, 'error');
    } finally {
      setSubmitting(false);
    }
  };

  const changeAssignee = async (c: CommentItem, next: string) => {
    try {
      await api.assignRequest(artefactId, c.id, next);
      await onChanged();
    } catch (ex) {
      const e = ex as Error & { code?: string };
      notify(e.code === 'INVALID_ASSIGNEE' ? 'That user cannot edit this artefact.' : e.message, 'error');
    }
  };

  const deleteComment = async (id: string) => {
    try {
      await api.deleteComment(artefactId, id);
      await onChanged();
      notify('Comment deleted', 'ok');
    } catch (ex) {
      notify((ex as Error).message, 'error');
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!body.trim()) return;
    setSubmitting(true);
    try {
      const label = anchor.trim() || (draftAnchor ? formatAnchorSummary(draftAnchor) : undefined);
      const postPage = multiPage && pages.find((p) => p.slug === currentPage)?.dir !== '' ? currentPage : undefined;
      if (composeKind === 'request') {
        await api.addChangeRequest(artefactId, body.trim(), {
          anchor: label,
          anchor_data: draftAnchor,
          mentions: mentionIds(body, picked),
          page: postPage,
          assignee: canAssign && assignee !== 'any_agent' ? assignee : undefined,
        });
      } else {
        await api.addComment(artefactId, body.trim(), label, draftAnchor || undefined, mentionIds(body, picked), postPage);
      }
      setBody('');
      setPicked([]);
      setAnchor('');
      setAssignee('any_agent');
      onClearDraftAnchor?.();
      await onChanged();
      notify(composeKind === 'request' ? 'Change request filed' : 'Comment added', 'ok');
    } catch (ex) {
      const e = ex as Error & { code?: string };
      notify(e.code === 'INVALID_ASSIGNEE' ? 'That user cannot edit this artefact.' : e.message, 'error');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className={`studio-c ${compact ? 'is-compact' : ''}`}>
      <div className="studio-c-top">
        <h3 className="studio-c-title">
          <MessageSquare size={compact ? 14 : 17} className="studio-ic-accent" /> Comments ({roots.length})
        </h3>
        {!compact && (
          <p className="studio-c-hint">
            Authenticated SSO users only · anchor to a word, phrase, HTML tag or slide · readable via MCP.
          </p>
        )}

        <div className="studio-filter" role="group" aria-label="Filter">
          <button type="button" className={`studio-filter-btn ${filter === 'open' ? 'active' : ''}`} onClick={() => setFilter('open')}>
            Open ({openCount})
          </button>
          <button type="button" className={`studio-filter-btn ${filter === 'all' ? 'active' : ''}`} onClick={() => setFilter('all')}>
            All ({roots.length})
          </button>
          <button type="button" className={`studio-filter-btn ${filter === 'resolved' ? 'active' : ''}`} onClick={() => setFilter('resolved')}>
            Resolved ({roots.length - openCount})
          </button>
          <button
            type="button"
            className={`studio-filter-btn ${filter === 'requests' ? 'active' : ''}`}
            onClick={() => setFilter('requests')}
            data-testid="comments-filter-requests"
          >
            Requests ({requestRoots.length})
          </button>
        </div>
        {filter === 'requests' && (
          <div className="studio-filter" role="group" aria-label="Request status" data-testid="request-status-filter">
            {(['all', 'open', 'in_progress', 'done'] as RequestFilter[]).map((s) => (
              <button
                key={s}
                type="button"
                className={`studio-filter-btn ${requestFilter === s ? 'active' : ''}`}
                aria-pressed={requestFilter === s}
                onClick={() => setRequestFilter(s)}
              >
                {s === 'all' ? 'Any status' : STATUS_LABEL[s]}
              </button>
            ))}
          </div>
        )}
        {multiPage && (
          <div className="studio-filter" role="group" aria-label="Pages">
            <button
              type="button"
              className={`studio-filter-btn ${!allPages ? 'active' : ''}`}
              aria-pressed={!allPages}
              onClick={() => setAllPages(false)}
              title={`Threads of “${pageTitle(currentPage)}”`}
              data-testid="comments-this-page"
            >
              This page ({pageRoots.length})
            </button>
            <button
              type="button"
              className={`studio-filter-btn ${allPages ? 'active' : ''}`}
              aria-pressed={allPages}
              onClick={() => setAllPages(true)}
              data-testid="comments-all-pages"
            >
              All pages ({allRoots.length})
            </button>
          </div>
        )}
      </div>

      <form className="studio-c-form" onSubmit={handleSubmit}>
        {!compact && (
          <div className="studio-c-identity">
            <div className="avatar studio-c-avatar">
              {initials(currentUser.display_name || currentUser.email)}
            </div>
            <span className="studio-c-name">{currentUser.display_name}</span>
            <span className="studio-c-email">{currentUser.email}</span>
            <span className="studio-c-sso">
              <ShieldCheck size={11} className="studio-ic-emerald" /> SSO identity verified
            </span>
          </div>
        )}

        {draftAnchor && (
          <div className="studio-c-draft">
            <div className="studio-c-draft-main">
              <div className="studio-c-draft-kind">
                {draftAnchor.kind === 'element' ? <Code2 size={12} /> : draftAnchor.kind === 'point' || draftAnchor.kind === 'slide' ? <MapPin size={12} /> : <Quote size={12} />}
                <span>
                  {draftAnchor.kind === 'point'
                    ? `Pin on the page (${Math.round(draftAnchor.x_pct ?? 0)}%, ${Math.round(draftAnchor.y_pct ?? 0)}%)`
                    : draftAnchor.kind === 'element'
                      ? `Tag <${draftAnchor.tag || 'element'}>`
                      : draftAnchor.kind === 'slide'
                        ? `Slide ${(draftAnchor.slide_index ?? 0) + 1}`
                        : 'Selected text'}
                </span>
              </div>
              {draftAnchor.quote && <div className="studio-c-draft-quote">“{draftAnchor.quote}”</div>}
              {draftAnchor.selector && <code className="studio-c-draft-sel mono">{draftAnchor.selector}</code>}
            </div>
            {onClearDraftAnchor && (
              <button type="button" className="studio-c-iconbtn" onClick={onClearDraftAnchor} title="Remove anchor" aria-label="Remove anchor">
                <X size={13} />
              </button>
            )}
          </div>
        )}

        <div className="studio-filter" role="group" aria-label="Kind of comment" data-testid="composer-kind">
          <button
            type="button"
            className={`studio-filter-btn ${composeKind === 'comment' ? 'active' : ''}`}
            aria-pressed={composeKind === 'comment'}
            onClick={() => setComposeKind('comment')}
          >
            Comment
          </button>
          <button
            type="button"
            className={`studio-filter-btn ${composeKind === 'request' ? 'active' : ''}`}
            aria-pressed={composeKind === 'request'}
            onClick={() => setComposeKind('request')}
            data-testid="composer-kind-request"
          >
            Request a change
          </button>
        </div>
        {composeKind === 'request' && canAssign && (
          <label className="studio-c-hint" style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
            Assign to
            <select
              className="input"
              value={assignee}
              onChange={(e) => setAssignee(e.target.value)}
              data-testid="request-assignee"
            >
              <option value="any_agent">Any agent</option>
              {assigneeOptions.map((m) => (
                <option key={m.user_id} value={m.user_id}>
                  {m.display_name} ({m.email})
                </option>
              ))}
            </select>
          </label>
        )}

        <MentionInput
          ref={textareaRef}
          multiline
          artefactId={artefactId}
          className="textarea studio-c-textarea"
          value={body}
          onChange={setBody}
          picked={picked}
          onPick={(m) => setPicked((p) => [...p, m])}
          placeholder={
            composeKind === 'request'
              ? 'Describe the change you want, for an editor or an agent to apply…'
              : draftAnchor
                ? 'Write your comment on this element… (@ to mention)'
                : 'Add a comment, @ to mention someone (or select text / an element on the page)…'
          }
          required
        />

        <div className="studio-c-actions">
          {!draftAnchor && (
            <input
              className="input studio-c-anchor-input"
              value={anchor}
              onChange={(e) => setAnchor(e.target.value)}
              placeholder={suggestedAnchor ? `Context (e.g. ${suggestedAnchor})` : 'Optional free-form anchor'}
            />
          )}
          <button className="studio-c-submit" type="submit" disabled={submitting || !body.trim()}>
            <Send size={12} /> {submitting ? 'Sending…' : composeKind === 'request' ? 'Request change' : 'Post'}
          </button>
        </div>
      </form>

      <div className="studio-c-list">
        {visible.length === 0 ? (
          <div className="studio-c-empty">No comments in this view.</div>
        ) : (
          visible.map((c) => {
            const isAuthor = c.author_id === currentUser.id;
            const isRequest = Boolean(c.request);
            const canResolve = !isRequest && (isAuthor || canResolveAny);
            const canDelete = isAuthor || isOwner;
            const isActive = c.id === activeCommentId;
            const num = indexById.get(c.id);
            const hasLocation = Boolean(c.anchor_data);
            const commentPage = multiPage ? commentPageSlug(c, pages) : '';
            const otherPage = multiPage && commentPage !== currentPage;
            const replies = repliesByRoot.get(c.id) ?? [];
            return (
              <article
                key={c.id}
                data-testid={isRequest ? 'change-request' : undefined}
                className={`studio-c-card ${isActive ? 'is-active' : ''} ${c.resolved ? 'is-resolved' : ''} ${onFocusComment ? 'is-clickable' : ''}`}
                onClick={() => onFocusComment?.(c)}
              >
                <div className="studio-c-head">
                  <div className="studio-c-who">
                    {hasLocation && num && <span className="studio-c-pin">{num}</span>}
                    {multiPage && allPages && (
                      <span className="comment-page-chip" title={`Page: ${pageTitle(commentPage)}`} data-testid="comment-page">
                        {pageTitle(commentPage)}
                      </span>
                    )}
                    {!compact && (
                      <div className="avatar studio-c-avatar">
                        {initials(c.author_name || c.author_email)}
                      </div>
                    )}
                    <strong className="studio-c-name">{c.author_name || c.author_email}</strong>
                    {!compact && <span className="studio-c-email">{c.author_email}</span>}
                    <span className="studio-c-date tabular">{formatDate(c.created_at)}</span>
                  </div>

                  <div className="studio-c-tools" onClick={(e) => e.stopPropagation()}>
                    {hasLocation && onFocusComment && (
                      <button
                        type="button"
                        className="studio-c-iconbtn"
                        title={otherPage ? `Open “${pageTitle(commentPage)}” and locate` : 'Locate on page'}
                        aria-label="Locate on page"
                        onClick={() => onFocusComment(c)}
                      >
                        <Crosshair size={13} className="studio-ic-accent" />
                      </button>
                    )}
                    {canResolve && (
                      <button
                        type="button"
                        className="studio-c-iconbtn"
                        title={c.resolved ? 'Reopen' : 'Mark as resolved'}
                        onClick={async () => {
                          try {
                            await api.resolveComment(artefactId, c.id, !c.resolved);
                            await onChanged();
                            notify(c.resolved ? 'Thread reopened' : 'Thread resolved', 'ok');
                          } catch (ex) {
                            notify((ex as Error).message, 'error');
                          }
                        }}
                      >
                        {c.resolved ? <Circle size={13} /> : <CheckCircle2 size={13} className="studio-ic-emerald" />}
                        {!compact && (c.resolved ? 'Reopen' : 'Resolve')}
                      </button>
                    )}
                    <button
                      type="button"
                      className="studio-c-iconbtn"
                      title="Reply"
                      aria-label="Reply"
                      onClick={() => {
                        setReplyTo(replyTo === c.id ? null : c.id);
                        setReplyBody('');
                        setReplyPicked([]);
                      }}
                    >
                      <Reply size={13} />
                    </button>
                    {canDelete && (
                      <button
                        type="button"
                        className="studio-c-iconbtn"
                        title={replies.length > 0 ? 'Delete thread' : 'Delete comment'}
                        aria-label="Delete comment"
                        onClick={() => deleteComment(c.id)}
                      >
                        <Trash2 size={13} className="studio-ic-rose" />
                      </button>
                    )}
                  </div>
                </div>

                {(c.anchor_data || c.anchor) && (
                  <div className="studio-c-anchors">
                    {c.anchor_data?.quote && (
                      <span className="studio-c-chip studio-c-chip-quote" title={c.anchor_data.quote}>
                        <Quote size={10} /> “{c.anchor_data.quote}”
                      </span>
                    )}
                    {c.anchor_data?.tag && (
                      <span className="studio-c-chip studio-c-chip-tag mono" title={c.anchor_data.selector || undefined}>
                        &lt;{c.anchor_data.tag}&gt;
                      </span>
                    )}
                    {c.anchor_data?.kind === 'slide' && typeof c.anchor_data.slide_index === 'number' && (
                      <span className="studio-c-chip">
                        <MapPin size={10} /> Slide {c.anchor_data.slide_index + 1}
                      </span>
                    )}
                    {!c.anchor_data && c.anchor && <span className="studio-c-chip">{c.anchor}</span>}
                    {c.resolved && (
                      <span className="studio-c-chip studio-c-chip-resolved">
                        <CheckCircle2 size={10} /> Resolved
                      </span>
                    )}
                  </div>
                )}

                {c.request && (
                  <div className="studio-c-anchors" onClick={(e) => e.stopPropagation()} data-testid="request-state">
                    <span className={`studio-c-chip ${c.request.status === 'done' ? 'studio-c-chip-resolved' : ''}`} data-testid="request-status">
                      <PenLine size={10} /> Change request · {STATUS_LABEL[c.request.status] ?? c.request.status}
                    </span>
                    <span className="studio-c-chip" data-testid="request-assignee-label">
                      {c.request.assignee === 'any_agent' ? 'Any agent' : `Assigned to ${c.request.assignee_name || 'a user'}`}
                    </span>
                    {c.request.claimed_by && c.request.status === 'in_progress' && (
                      <span className="studio-c-chip">Claimed by {c.request.claimed_by_name || 'an editor'}</span>
                    )}
                    {c.request.status === 'done' && c.request.resolved_version ? (
                      <a className="studio-c-chip" href={pinnedPath(artefactId, c.request.resolved_version)} data-testid="request-version-link">
                        Done in version {c.request.resolved_version}
                      </a>
                    ) : null}
                    {c.request.status === 'declined' && c.request.status_reason && (
                      <span className="studio-c-chip">{c.request.status_reason}</span>
                    )}
                  </div>
                )}

                <CommentBody c={c} />
                {c.request && (
                  <div className="studio-c-actions" style={{ marginTop: 6, flexWrap: 'wrap' }} onClick={(e) => e.stopPropagation()}>
                    {canResolveAny && c.request.status === 'open' && (
                      <button type="button" className="studio-c-iconbtn" disabled={submitting} onClick={() => void runRequestAction(c, 'claim')} data-testid="request-claim">
                        Claim
                      </button>
                    )}
                    {canResolveAny && (c.request.status === 'open' || c.request.status === 'in_progress') && (
                      <>
                        <button
                          type="button"
                          className="studio-c-iconbtn"
                          onClick={() => {
                            setCompleteFor(completeFor === c.id ? null : c.id);
                            setDeclineFor(null);
                            setVersionInput(currentVersion ? String(currentVersion) : '');
                          }}
                          data-testid="request-complete"
                        >
                          Complete
                        </button>
                        <button
                          type="button"
                          className="studio-c-iconbtn"
                          onClick={() => {
                            setDeclineFor(declineFor === c.id ? null : c.id);
                            setCompleteFor(null);
                            setReasonInput('');
                          }}
                          data-testid="request-decline"
                        >
                          Decline
                        </button>
                      </>
                    )}
                    {canResolveAny && c.request.status !== 'open' && (
                      <button type="button" className="studio-c-iconbtn" disabled={submitting} onClick={() => void runRequestAction(c, 'reopen')} data-testid="request-reopen">
                        Reopen
                      </button>
                    )}
                    {isAuthor && (c.request.status === 'open' || c.request.status === 'in_progress') && (
                      <button type="button" className="studio-c-iconbtn" disabled={submitting} onClick={() => void runRequestAction(c, 'withdraw')} data-testid="request-withdraw">
                        Withdraw
                      </button>
                    )}
                    {canAssign && (c.request.status === 'open' || c.request.status === 'in_progress') && (
                      <label className="studio-c-hint">
                        Assignee{' '}
                        <select
                          className="input"
                          value={c.request.assignee}
                          onFocus={() => {
                            if (assigneeOptions.length === 0) {
                              api.assigneeCandidates(artefactId, '').then((l) => setAssigneeOptions(l)).catch(() => undefined);
                            }
                          }}
                          onChange={(e) => void changeAssignee(c, e.target.value)}
                        >
                          <option value="any_agent">Any agent</option>
                          {c.request.assignee !== 'any_agent' && !assigneeOptions.some((m) => m.user_id === c.request?.assignee) && (
                            <option value={c.request.assignee}>{c.request.assignee_name || 'Assigned user'}</option>
                          )}
                          {assigneeOptions.map((m) => (
                            <option key={m.user_id} value={m.user_id}>
                              {m.display_name} ({m.email})
                            </option>
                          ))}
                        </select>
                      </label>
                    )}
                  </div>
                )}
                {completeFor === c.id && (
                  <form
                    className="studio-c-actions"
                    style={{ marginTop: 6 }}
                    onClick={(e) => e.stopPropagation()}
                    onSubmit={(e) => {
                      e.preventDefault();
                      const v = Number.parseInt(versionInput, 10);
                      if (Number.isInteger(v) && v > 0) void runRequestAction(c, 'complete', { resolved_version: v });
                    }}
                  >
                    <input
                      className="input studio-c-anchor-input"
                      type="number"
                      min={1}
                      value={versionInput}
                      onChange={(e) => setVersionInput(e.target.value)}
                      placeholder="Version that fulfils the request"
                      aria-label="Resolved version"
                      data-testid="request-version-input"
                    />
                    <button className="studio-c-submit" type="submit" disabled={submitting || !versionInput.trim()} data-testid="request-complete-submit">
                      Mark done
                    </button>
                  </form>
                )}
                {declineFor === c.id && (
                  <form
                    className="studio-c-actions"
                    style={{ marginTop: 6 }}
                    onClick={(e) => e.stopPropagation()}
                    onSubmit={(e) => {
                      e.preventDefault();
                      if (reasonInput.trim()) void runRequestAction(c, 'decline', { reason: reasonInput.trim() });
                    }}
                  >
                    <input
                      className="input studio-c-anchor-input"
                      maxLength={500}
                      value={reasonInput}
                      onChange={(e) => setReasonInput(e.target.value)}
                      placeholder="Reason (required)"
                      aria-label="Decline reason"
                      data-testid="request-reason-input"
                    />
                    <button className="studio-c-submit" type="submit" disabled={submitting || !reasonInput.trim()} data-testid="request-decline-submit">
                      Decline
                    </button>
                  </form>
                )}
                <ReactionsBar
                  artefactId={artefactId}
                  commentId={c.id}
                  reactions={reactionsById[c.id] ?? c.reactions ?? []}
                  onChanged={(r) => setReactionsById((m) => ({ ...m, [c.id]: r }))}
                  notify={notify}
                />

                {replies.length > 0 && (
                  <div className="studio-c-replies" style={{ marginTop: 8, paddingLeft: 12, borderLeft: '2px solid var(--border)', display: 'flex', flexDirection: 'column', gap: 6 }}>
                    {replies.map((r) => (
                      <div key={r.id} className="studio-c-reply">
                        <div className="studio-c-who" style={{ justifyContent: 'space-between' }}>
                          <span>
                            <strong className="studio-c-name">{r.author_name || r.author_email}</strong>{' '}
                            <span className="studio-c-date tabular">{formatDate(r.created_at)}</span>
                          </span>
                          {(r.author_id === currentUser.id || isOwner) && (
                            <button
                              type="button"
                              className="studio-c-iconbtn"
                              title="Delete reply"
                              aria-label="Delete reply"
                              onClick={(e) => {
                                e.stopPropagation();
                                void deleteComment(r.id);
                              }}
                            >
                              <Trash2 size={12} className="studio-ic-rose" />
                            </button>
                          )}
                        </div>
                        <CommentBody c={r} />
                        <ReactionsBar
                          artefactId={artefactId}
                          commentId={r.id}
                          reactions={reactionsById[r.id] ?? r.reactions ?? []}
                          onChanged={(list) => setReactionsById((m) => ({ ...m, [r.id]: list }))}
                          notify={notify}
                        />
                      </div>
                    ))}
                  </div>
                )}

                {replyTo === c.id && (
                  <form
                    className="studio-c-actions"
                    style={{ marginTop: 8 }}
                    onClick={(e) => e.stopPropagation()}
                    onSubmit={(e) => {
                      e.preventDefault();
                      void submitReply(c.id);
                    }}
                  >
                    <MentionInput
                      artefactId={artefactId}
                      className="input studio-c-anchor-input"
                      autoFocus
                      value={replyBody}
                      onChange={setReplyBody}
                      picked={replyPicked}
                      onPick={(m) => setReplyPicked((p) => [...p, m])}
                      placeholder="Reply to this thread… (@ to mention)"
                    />
                    <button className="studio-c-submit" type="submit" disabled={submitting || !replyBody.trim()}>
                      <Send size={12} /> Reply
                    </button>
                  </form>
                )}
              </article>
            );
          })
        )}
      </div>
    </div>
  );
}
