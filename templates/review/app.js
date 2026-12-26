import { h, user, canWrite, canEdit, act, confirm, displayName, formatDate, relativeTime, plural, deferWhileEditing, debounce } from 'oa-ui';

const KINDS = ['code', 'security'];
const KIND_LABEL = { code: 'Code review', security: 'Security review' };
const KIND_TONE = { code: 'oa-badge--accent', security: 'oa-badge--danger' };

const REVIEW_STATUS = ['draft', 'in_review', 'approved', 'changes_requested'];
const REVIEW_LABEL = { draft: 'Draft', in_review: 'In review', approved: 'Approved', changes_requested: 'Changes requested' };
const REVIEW_TONE = { draft: 'oa-badge--outline', in_review: 'oa-badge--accent', approved: 'oa-badge--ok', changes_requested: 'oa-badge--warn' };

const SEVERITIES = ['critical', 'high', 'medium', 'low'];
const SEV_RANK = { critical: 0, high: 1, medium: 2, low: 3 };
const SEV_LABEL = { critical: 'Critical', high: 'High', medium: 'Medium', low: 'Low' };
const SEV_TONE = { critical: 'oa-badge--danger', high: 'oa-badge--danger', medium: 'oa-badge--warn', low: 'oa-badge--outline' };

const FINDING_STATUS = ['open', 'confirmed', 'fixed', 'accepted_risk', 'dismissed'];
const FINDING_LABEL = { open: 'Open', confirmed: 'Confirmed', fixed: 'Fixed', accepted_risk: 'Accepted risk', dismissed: 'Dismissed' };
const FINDING_TONE = { open: 'oa-badge--outline', confirmed: 'oa-badge--danger', fixed: 'oa-badge--ok', accepted_risk: 'oa-badge--warn', dismissed: 'oa-badge--outline' };

const DECISION_STATUS = ['proposed', 'accepted', 'rejected', 'deferred'];
const DECISION_LABEL = { proposed: 'Proposed', accepted: 'Accepted', rejected: 'Rejected', deferred: 'Deferred' };
const DECISION_TONE = { proposed: 'oa-badge--accent', accepted: 'oa-badge--ok', rejected: 'oa-badge--danger', deferred: 'oa-badge--warn' };

const MAX_TEXT = 4000;
const MAX_CODE = 4000;
const MAX_EXCERPTS = 6;
const SAMPLE_STAMP = '2026-12-15T09:00:00Z';
const SAMPLE = {
  reviews: [{
    id: 'sample-review-1',
    data: {
      title: 'PR-482 — Session token refresh',
      kind: 'security',
      target: 'services/auth · internal/session + web/src/auth',
      summary: 'Review of the new refresh-token rotation flow before it is enabled for all users. The flow adds short-lived access tokens and a rotating refresh token stored by the SPA.',
      scope: 'Token storage, rotation, revocation and cookie flags. SSO callback changes are out of scope.',
      status: 'in_review',
      author: 'Maya Chen',
      created: SAMPLE_STAMP,
      updated: SAMPLE_STAMP,
    },
  }],
  findings: [
    {
      id: 'sample-finding-1',
      data: {
        review: 'sample-review-1',
        title: 'Revocation list is not checked on refresh',
        severity: 'critical',
        location: 'internal/auth/session.go:118',
        excerpts: [
          {
            id: 'sample-ex-1',
            label: 'internal/auth/session.go:118',
            code: `func (s *SessionService) Refresh(ctx context.Context, token string) (TokenPair, error) {
	claims, err := s.tokens.ParseRefresh(token)
	if err != nil {
		return TokenPair{}, err
	}
	// The session row is never loaded, so revoked_at is ignored.
	return s.tokens.IssuePair(claims.UserID)
}`,
          },
          {
            id: 'sample-ex-1b',
            label: 'internal/auth/session.go:74',
            code: `type Session struct {
	ID        string
	UserID    string
	RevokedAt time.Time
}`,
          },
        ],
        fix: `session, err := s.sessions.Get(ctx, claims.SessionID)
if err != nil || session.RevokedAt != nil {
	return TokenPair{}, ErrSessionRevoked
}`,
        detail: 'A revoked session can obtain a new access token until the refresh token expires. Load the session row and check revoked_at before issuing a new token pair.',
        status: 'open',
        author: 'Tomas Berg',
        created: '2026-12-15T09:20:00Z',
        updated: '2026-12-15T09:20:00Z',
      },
    },
    {
      id: 'sample-finding-2',
      data: {
        review: 'sample-review-1',
        title: 'Refresh token stored in localStorage',
        severity: 'high',
        location: 'web/src/auth/session.ts:42',
        excerpts: [{
          id: 'sample-ex-2',
          label: 'web/src/auth/session.ts:42',
          code: `const res = await client.refresh(refreshToken);
localStorage.setItem('oa.refresh', res.refreshToken);
accessToken = res.accessToken;
// Any script on the page can read the stored refresh token.
return res.accessToken;`,
        }],
        fix: `const res = await client.refresh(refreshToken, { credentials: 'include' });
accessToken = res.accessToken;
// The refresh token stays in the HttpOnly cookie set by the server.
return res.accessToken;`,
        detail: 'The refresh token is readable by any script on the page. Store it in an HttpOnly, Secure, SameSite cookie and keep only the short-lived access token in memory.',
        status: 'confirmed',
        author: 'Priya Nair',
        created: '2026-12-15T09:40:00Z',
        updated: '2026-12-15T09:40:00Z',
      },
    },
    {
      id: 'sample-finding-3',
      data: {
        review: 'sample-review-1',
        title: 'No rate limit on the refresh endpoint',
        severity: 'medium',
        location: 'internal/auth/router.go:64',
        excerpts: [{
          id: 'sample-ex-3',
          label: 'internal/auth/router.go:64',
          code: `r.Post("/auth/refresh", h.Refresh)
r.Post("/auth/logout", h.Logout)
// No rate limit middleware: a stolen refresh token can be retried at will.`,
        }],
        fix: `refreshLimiter := s.limiters.PerSession(10, time.Minute)
r.Post("/auth/refresh", refreshLimiter.Middleware(h.Refresh))`,
        detail: 'Add a per-session and per-client rate limit so a stolen refresh token cannot be hammered.',
        status: 'open',
        author: 'Tomas Berg',
        created: '2026-12-15T10:05:00Z',
        updated: '2026-12-15T10:05:00Z',
      },
    },
  ],
  comments: [
    {
      id: 'sample-comment-1',
      data: {
        target: 'finding:sample-finding-2',
        parent: '',
        body: 'Agreed. The access token TTL also needs to stay short so a leaked token is not useful for long.',
        author: 'Sam Rivera',
        created: '2026-12-15T10:15:00Z',
        resolved: false,
      },
    },
    {
      id: 'sample-comment-2',
      data: {
        target: 'finding:sample-finding-2',
        parent: 'sample-comment-1',
        body: 'TTL is already 15 minutes in config. I will document it in the flow.',
        author: 'Maya Chen',
        created: '2026-12-15T10:22:00Z',
        resolved: false,
      },
    },
    {
      id: 'sample-comment-6',
      data: {
        target: 'finding:sample-finding-2',
        parent: 'sample-comment-2',
        body: 'Please also note the cookie flags in the decision so the rollout checklist stays complete.',
        author: 'Sam Rivera',
        created: '2026-12-15T10:24:00Z',
        resolved: false,
      },
    },
    {
      id: 'sample-comment-3',
      data: {
        target: 'decision:sample-decision-1',
        parent: '',
        body: 'I support moving to cookies, but the gateway must still accept bearer tokens during the transition.',
        author: 'Priya Nair',
        created: '2026-12-15T11:00:00Z',
        resolved: false,
      },
    },
    {
      id: 'sample-comment-4',
      data: {
        target: 'excerpt:sample-finding-1:sample-ex-1:6',
        parent: '',
        body: 'This is the line: load the session with its owner scope and check revoked_at here.',
        author: 'Priya Nair',
        created: '2026-12-15T09:30:00Z',
        resolved: false,
      },
    },
    {
      id: 'sample-comment-5',
      data: {
        target: 'excerpt:sample-finding-1:sample-ex-1:6',
        parent: 'sample-comment-4',
        body: 'Agreed — the repository already has a scoped GetForUpdate we can reuse.',
        author: 'Tomas Berg',
        created: '2026-12-15T09:34:00Z',
        resolved: false,
      },
    },
    {
      id: 'sample-comment-7',
      data: {
        target: 'review:sample-review-1',
        parent: '',
        body: 'Should the redesign land before the SSO callback migration, or can we ship them independently?',
        author: 'Sam Rivera',
        created: '2026-12-15T11:20:00Z',
        resolved: false,
      },
    },
    {
      id: 'sample-comment-8',
      data: {
        target: 'review:sample-review-1',
        parent: 'sample-comment-7',
        body: 'Independent: the refresh endpoint has no SSO dependency, so we can ship it first.',
        author: 'Maya Chen',
        created: '2026-12-15T11:26:00Z',
        resolved: false,
      },
    },
  ],
  decisions: [
    {
      id: 'sample-decision-1',
      data: {
        review: 'sample-review-1',
        finding: 'sample-finding-2',
        title: 'Move refresh tokens to HttpOnly cookies',
        rationale: 'Removes the token from JavaScript reach and keeps the SPA flow unchanged behind the gateway.',
        status: 'proposed',
        author: 'Maya Chen',
        created: '2026-12-15T10:30:00Z',
        updated: '2026-12-15T10:30:00Z',
        decided_by: '',
        decided_at: '',
      },
    },
    {
      id: 'sample-decision-2',
      data: {
        review: 'sample-review-1',
        finding: '',
        title: 'Block the rollout until the revocation check ships',
        rationale: 'The refresh path must honor revoked sessions before the new rotation flow is enabled for all users.',
        status: 'accepted',
        author: 'Tomas Berg',
        created: '2026-12-15T10:45:00Z',
        updated: '2026-12-15T12:00:00Z',
        decided_by: 'Priya Nair',
        decided_at: '2026-12-15T12:00:00Z',
      },
    },
  ],
  votes: [
    { id: 'sample-vote-1', data: { decision: 'sample-decision-1', value: 'approve' } },
    { id: 'sample-vote-2', data: { decision: 'sample-decision-1', value: 'reject' } },
    { id: 'sample-vote-3', data: { decision: 'sample-decision-2', value: 'approve' } },
  ],
};

const detailEl = document.getElementById('rev-detail');
const listEl = document.getElementById('rev-list');
const filtersEl = document.getElementById('rev-filters');
const summaryEl = document.getElementById('summary');
const queryInput = document.getElementById('rev-query');
const newReviewBtn = document.getElementById('new-review');

let me = { authenticated: false, role: 'read' };
let write = false;
let editor = false;
let reviews = [];
let findings = [];
let comments = [];
let decisions = [];
let votes = [];
let sampleMode = false;
let selectedId = null;
let kindFilter = 'all';
let query = '';
let dialogSeq = 0;
let excerptSeq = 0;
let materializing = null;
const linePanelState = new Map();

me = await user();
write = canWrite(me);
editor = canEdit(me);

const str = (v, max) => String(v == null ? '' : v).slice(0, max || MAX_TEXT);
const oneOf = (v, list, fallback) => (list.includes(v) ? v : fallback);
const newId = (prefix) => prefix + '-' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6);
const isoNow = () => new Date().toISOString();
const excerptPart = (v) => String(v == null ? '' : v).replace(/[^a-zA-Z0-9_-]/g, '').slice(0, 40);
const excerptTarget = (findingId, excerptId, line) => 'excerpt:' + findingId + ':' + excerptId + (line ? ':' + line : '');

// Findings store an array of excerpts (id, label, code); older documents with a single
// snippet string are shown as one excerpt and upgraded the next time they are edited.
function findingExcerpts(f) {
  const data = f && f.data ? f.data : {};
  const used = new Set();
  if (Array.isArray(data.excerpts)) {
    return data.excerpts.map((raw, i) => {
      const item = raw && typeof raw === 'object' ? raw : { code: raw };
      const code = str(item.code, MAX_CODE);
      if (!code.trim()) return null;
      let id = excerptPart(item.id) || 'ex-' + (i + 1);
      while (used.has(id)) id = id + '-' + (i + 1);
      used.add(id);
      return { id, label: str(item.label, 200) || 'Excerpt ' + (i + 1), code };
    }).filter(Boolean);
  }
  const legacy = str(data.snippet, MAX_CODE);
  if (!legacy.trim()) return [];
  return [{ id: 'snippet', label: str(data.location, 200) || 'Code excerpt', code: legacy }];
}
const byCreated = (a, b) => {
  const x = new Date(a.data.created).getTime();
  const y = new Date(b.data.created).getTime();
  return (Number.isNaN(x) ? 0 : x) - (Number.isNaN(y) ? 0 : y) || String(a.id).localeCompare(String(b.id));
};
const authorName = () => {
  try { return (window.__artefact.presence.self() || {}).name || displayName(me) || ''; } catch (_) { return displayName(me) || ''; }
};
const kindOf = (r) => oneOf(r.data.kind, KINDS, 'code');
const reviewStatus = (r) => oneOf(r.data.status, REVIEW_STATUS, 'draft');
const findingSeverity = (f) => oneOf(f.data.severity, SEVERITIES, 'medium');
const findingStatus = (f) => oneOf(f.data.status, FINDING_STATUS, 'open');
const decisionStatus = (d) => oneOf(d.data.status, DECISION_STATUS, 'proposed');

function voterKey() {
  if (me.authenticated && me.id) return String(me.id).replace(/[^a-zA-Z0-9_-]/g, '').slice(0, 40);
  let k = null;
  try { k = localStorage.getItem('review-vid'); } catch (_) {}
  if (!k) {
    k = 'anon' + Math.random().toString(36).slice(2, 12);
    try { localStorage.setItem('review-vid', k); } catch (_) {}
  }
  return k;
}
const voteDocId = (decisionId) => 'v-' + decisionId + '-' + voterKey();

async function fetchAll(collection) {
  try {
    const res = await window.artefactDB.query(collection, { limit: 200 });
    return (res.items || []).filter((d) => d && d.data && typeof d.data === 'object');
  } catch (_) { return []; }
}

function sampleDocs(list) {
  return list.map((d) => ({ id: d.id, version: 0, mine: true, data: Object.assign({}, d.data) }));
}

function docsOf(collection) {
  if (collection === 'reviews') return reviews;
  if (collection === 'findings') return findings;
  if (collection === 'comments') return comments;
  if (collection === 'decisions') return decisions;
  return votes;
}

function setDocs(collection, list) {
  if (collection === 'reviews') reviews = list;
  else if (collection === 'findings') findings = list;
  else if (collection === 'comments') comments = list;
  else if (collection === 'decisions') decisions = list;
  else votes = list;
}

function findDoc(collection, id) {
  return docsOf(collection).find((d) => d.id === id) || null;
}

const canWriteNow = () => write && (!sampleMode || editor);

// The sample lives in memory until the first write by an editor: it is then saved
// as ordinary documents so comments, dismissals, edits and votes persist for everyone.
async function materializeSample(success) {
  if (!sampleMode) return true;
  if (!editor) return false;
  if (materializing) return materializing;
  materializing = (async () => {
    try {
      const saved = { reviews: [], findings: [], comments: [], decisions: [], votes: [] };
      const r = await act(async () => {
        for (const collection of Object.keys(saved)) {
          for (const d of SAMPLE[collection]) {
            saved[collection].push(await window.artefactDB.put(collection, d.id, d.data));
          }
        }
      }, { success, onConflict: load });
      if (!r.ok) return false;
      sampleMode = false;
      for (const collection of Object.keys(saved)) setDocs(collection, saved[collection]);
      return true;
    } finally {
      materializing = null;
    }
  })();
  return materializing;
}

async function load() {
  const [r, f, c, d, v] = await Promise.all([
    fetchAll('reviews'), fetchAll('findings'), fetchAll('comments'), fetchAll('decisions'), fetchAll('votes'),
  ]);
  sampleMode = r.length === 0 && f.length === 0 && c.length === 0 && d.length === 0 && v.length === 0;
  if (sampleMode) {
    reviews = sampleDocs(SAMPLE.reviews);
    findings = sampleDocs(SAMPLE.findings);
    comments = sampleDocs(SAMPLE.comments);
    decisions = sampleDocs(SAMPLE.decisions);
    votes = sampleDocs(SAMPLE.votes);
  } else {
    reviews = r;
    findings = f;
    comments = c;
    decisions = d;
    votes = v;
  }
  ensureSelection();
  request();
}

const visibleReviews = () => {
  const q = query.trim().toLowerCase();
  return reviews.slice().sort((a, b) => byCreated(b, a)).filter((r) => {
    if (kindFilter !== 'all' && kindOf(r) !== kindFilter) return false;
    if (!q) return true;
    return ['title', 'target', 'summary', 'scope', 'author'].some((k) => str(r.data[k], MAX_TEXT).toLowerCase().includes(q));
  });
};

function ensureSelection() {
  const list = visibleReviews();
  if (!list.some((r) => r.id === selectedId)) selectedId = list.length ? list[0].id : null;
}

const selectedReview = () => reviews.find((r) => r.id === selectedId) || null;
const findingsFor = (reviewId) => findings
  .filter((f) => f.data.review === reviewId)
  .sort((a, b) => SEV_RANK[findingSeverity(a)] - SEV_RANK[findingSeverity(b)] || byCreated(a, b));
const decisionsFor = (reviewId) => decisions
  .filter((d) => d.data.review === reviewId)
  .sort(byCreated);

function commentsFor(targetKey) {
  return comments.filter((c) => c.data.target === targetKey).sort(byCreated);
}

function commentsForFinding(findingId) {
  const own = 'finding:' + findingId;
  const excerptPrefix = 'excerpt:' + findingId + ':';
  return comments.filter((c) => {
    const target = str(c.data.target, 300);
    return target === own || target.startsWith(excerptPrefix);
  });
}

function commentsForReview(reviewId) {
  const findingIds = new Set(findings.filter((f) => f.data.review === reviewId).map((f) => f.id));
  const decisionIds = new Set(decisions.filter((d) => d.data.review === reviewId).map((d) => d.id));
  // findings and decisions may already be gone while their comments linger: match the id shape too.
  return comments.filter((c) => {
    const target = str(c.data.target, 300);
    if (target === 'review:' + reviewId) return true;
    if (target.startsWith('finding:')) return findingIds.has(target.slice(8));
    if (target.startsWith('excerpt:')) return findingIds.has(target.slice(8).split(':')[0]);
    if (target.startsWith('decision:')) return decisionIds.has(target.slice(9));
    return false;
  });
}

function badge(label, tone, extraClass) {
  return h('span', { class: ['oa-badge', tone, extraClass] }, h('span', { class: 'oa-dot', 'aria-hidden': 'true' }), label);
}

function kindBadge(r) {
  const k = kindOf(r);
  return badge(KIND_LABEL[k], KIND_TONE[k]);
}

async function afterWrite(r) {
  if (r.ok) await load();
  return r;
}

async function updateDoc(collection, doc, patch, success) {
  const fromSample = sampleMode;
  if (fromSample && !(await materializeSample())) return { ok: false };
  const target = fromSample ? (findDoc(collection, doc.id) || doc) : doc;
  return afterWrite(await act(
    () => window.artefactDB.put(collection, target.id, Object.assign({}, target.data, patch), target.version),
    { success, onConflict: load },
  ));
}

async function createDoc(collection, prefix, data, success) {
  if (sampleMode && !(await materializeSample())) return { ok: false };
  return afterWrite(await act(
    () => window.artefactDB.put(collection, newId(prefix), data),
    { success, onConflict: load },
  ));
}

async function deleteDoc(collection, id, success) {
  if (sampleMode && !(await materializeSample())) return { ok: false };
  return afterWrite(await act(
    () => window.artefactDB.delete(collection, id),
    { success, onConflict: load },
  ));
}

function field(id, label, control) {
  control.id = id;
  return h('div', { class: 'oa-field' }, h('label', { for: id }, label), control);
}

function formDialog({ title, submitLabel, fields, onSubmit, buildExtra }) {
  const formId = 'rev-form-' + (++dialogSeq);
  const form = h('form', { id: formId, class: 'rev-form' }, fields);
  const cancel = h('button', { type: 'button' }, 'Cancel');
  const submit = h('button', { type: 'submit', class: 'oa-btn--primary', form: formId }, submitLabel);
  const dlg = h('dialog', { class: 'oa-dialog rev-dialog', 'aria-label': title });
  const close = () => dlg.close();
  const extra = buildExtra ? buildExtra(close) : null;
  let busy = false;
  dlg.append(h('div', { class: 'oa-dialog__body' },
    h('h2', null, title),
    form,
    h('div', { class: 'oa-dialog__actions rev-dialog__actions' },
      extra || null, h('span', { class: 'oa-spacer' }), cancel, submit)));
  cancel.addEventListener('click', close);
  dlg.addEventListener('click', (e) => { if (e.target === dlg) close(); });
  dlg.addEventListener('close', () => dlg.remove());
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    if (busy || !form.reportValidity()) return;
    busy = true;
    submit.disabled = true;
    try {
      const r = await onSubmit();
      if (r && r.ok) close();
    } finally {
      busy = false;
      submit.disabled = false;
    }
  });
  document.body.append(dlg);
  dlg.showModal();
  const first = form.querySelector('input, textarea, select');
  if (first) first.focus();
  return dlg;
}

async function deleteReview(review) {
  const ok = await confirm({
    title: 'Delete this review?',
    message: 'Its findings, comments, decisions and votes will be removed for everyone.',
    confirmLabel: 'Delete',
    danger: true,
  });
  if (!ok) return false;
  if (sampleMode && !(await materializeSample())) return false;
  const relatedComments = commentsForReview(review.id);
  const relatedDecisions = decisions.filter((d) => d.data.review === review.id);
  const decisionIds = new Set(relatedDecisions.map((d) => d.id));
  const relatedVotes = votes.filter((v) => decisionIds.has(v.data.decision));
  const relatedFindings = findings.filter((f) => f.data.review === review.id);
  const r = await act(async () => {
    for (const c of relatedComments) await window.artefactDB.delete('comments', c.id);
    for (const v of relatedVotes) await window.artefactDB.delete('votes', v.id);
    for (const d of relatedDecisions) await window.artefactDB.delete('decisions', d.id);
    for (const f of relatedFindings) await window.artefactDB.delete('findings', f.id);
    await window.artefactDB.delete('reviews', review.id);
  }, { success: 'Review deleted', onConflict: load });
  if (r.ok) {
    if (selectedId === review.id) selectedId = null;
    await load();
    return true;
  }
  return false;
}

function openReviewDialog(existing) {
  const d = existing ? existing.data : {};
  const title = h('input', { value: str(d.title, 200), maxlength: '200', required: true });
  const kind = h('select', null, KINDS.map((k) => h('option', { value: k, selected: kindOf({ data: d }) === k }, KIND_LABEL[k])));
  const target = h('input', { value: str(d.target, 200), maxlength: '200', placeholder: 'PR, commit, service or document reference' });
  const summary = h('textarea', { rows: '3', maxlength: String(MAX_TEXT) }, str(d.summary, MAX_TEXT));
  const scope = h('textarea', { rows: '3', maxlength: String(MAX_TEXT) }, str(d.scope, MAX_TEXT));
  formDialog({
    title: existing ? 'Edit review' : 'New review',
    submitLabel: existing ? 'Save review' : 'Create review',
    fields: [
      field('rev-title', 'Title', title),
      h('div', { class: 'rev-row2' }, field('rev-kind', 'Kind', kind), field('rev-target', 'Target', target)),
      field('rev-summary', 'Summary', summary),
      field('rev-scope', 'Scope', scope),
    ],
    buildExtra: existing ? (close) => {
      const del = h('button', { type: 'button', class: 'oa-btn--danger' }, 'Delete review');
      del.addEventListener('click', async () => { if (await deleteReview(existing)) close(); });
      return del;
    } : null,
    onSubmit: async () => {
      const data = {
        title: title.value.trim(),
        kind: kind.value,
        target: target.value.trim(),
        summary: summary.value,
        scope: scope.value,
        updated: isoNow(),
      };
      if (existing) {
        return updateDoc('reviews', existing, data, 'Review saved');
      }
      const id = newId('rev');
      const r = await act(
        () => window.artefactDB.put('reviews', id, Object.assign({}, data, {
          status: 'draft',
          author: authorName(),
          created: isoNow(),
        })),
        { success: 'Review created', onConflict: load },
      );
      if (r.ok) {
        selectedId = id;
        await load();
      }
      return r;
    },
  });
}

function editFinding(f) {
  openFindingDialog(f);
}

function openFindingDialog(existing) {
  const d = existing ? existing.data : {};
  const title = h('input', { value: str(d.title, 200), maxlength: '200', required: true });
  const severity = h('select', null, SEVERITIES.map((s) => h('option', { value: s, selected: (existing ? findingSeverity(existing) : 'medium') === s }, SEV_LABEL[s])));
  const location = h('input', { value: str(d.location, 200), maxlength: '200', placeholder: 'file:line, endpoint or component' });
  const excerptRows = [];
  const excerptList = h('div', { class: 'rev-excerpts' });
  const addExcerptBtn = h('button', { type: 'button', class: 'oa-btn--sm', onclick: () => addExcerptRow(null) }, 'Add excerpt');
  function syncExcerptButton() {
    addExcerptBtn.disabled = excerptRows.length >= MAX_EXCERPTS;
  }
  function addExcerptRow(ex) {
    const id = excerptPart(ex && ex.id) || newId('excerpt');
    const n = ++excerptSeq;
    const labelId = 'rev-excerpt-label-' + n;
    const codeId = 'rev-excerpt-code-' + n;
    const label = h('input', {
      id: labelId, value: ex && ex.label ? str(ex.label, 200) : '', maxlength: '200',
      placeholder: 'file:line or short description',
    });
    const code = h('textarea', {
      id: codeId, rows: '4', maxlength: String(MAX_CODE), spellcheck: 'false', class: 'rev-code-input',
      placeholder: 'Paste the relevant lines or diff hunk',
    }, ex && ex.code ? str(ex.code, MAX_CODE) : '');
    const row = { id, label, code };
    const remove = h('button', {
      type: 'button', class: 'oa-btn--ghost oa-btn--sm oa-btn--danger', 'aria-label': 'Remove excerpt',
      onclick: () => {
        const i = excerptRows.indexOf(row);
        if (i >= 0) excerptRows.splice(i, 1);
        wrap.remove();
        syncExcerptButton();
      },
    }, 'Remove');
    const wrap = h('div', { class: 'rev-excerpt' },
      h('div', { class: 'rev-excerpt__head' },
        h('span', { class: 'oa-small oa-muted' }, 'Excerpt ' + (excerptRows.length + 1)),
        h('span', { class: 'oa-spacer' }), remove),
      h('div', { class: 'oa-field' }, h('label', { for: labelId }, 'Excerpt label'), label),
      h('div', { class: 'oa-field' }, h('label', { for: codeId }, 'Excerpt code'), code));
    excerptList.append(wrap);
    excerptRows.push(row);
    syncExcerptButton();
  }
  const initialExcerpts = findingExcerpts(existing || { data: {} });
  if (initialExcerpts.length) initialExcerpts.forEach((ex) => addExcerptRow(ex));
  else addExcerptRow(null);
  const fix = h('textarea', { rows: '4', maxlength: String(MAX_CODE), spellcheck: 'false', class: 'rev-code-input', placeholder: 'Optional replacement code' }, str(d.fix, MAX_CODE));
  const detail = h('textarea', { rows: '4', maxlength: String(MAX_TEXT), required: true }, str(d.detail, MAX_TEXT));
  formDialog({
    title: existing ? 'Edit finding' : 'New finding',
    submitLabel: existing ? 'Save finding' : 'Add finding',
    fields: [
      field('rev-finding-title', 'Title', title),
      h('div', { class: 'rev-row2' }, field('rev-finding-sev', 'Severity', severity), field('rev-finding-loc', 'Location', location)),
      h('fieldset', { class: 'oa-field rev-excerpts-field' },
        h('legend', null, 'Code excerpts'),
        h('div', { class: 'rev-excerpts__head' },
          h('span', { class: 'oa-small oa-muted' }, 'Comments can be anchored to any excerpt line.'),
          addExcerptBtn),
        excerptList),
      field('rev-finding-fix', 'Suggested fix', fix),
      field('rev-finding-detail', 'Details', detail),
    ],
    onSubmit: async () => {
      const excerpts = excerptRows.map((row) => ({
        id: row.id,
        label: row.label.value.trim(),
        code: row.code.value,
      })).filter((ex) => ex.code.trim());
      const data = {
        title: title.value.trim(),
        severity: severity.value,
        location: location.value.trim(),
        excerpts,
        fix: fix.value,
        detail: detail.value,
        updated: isoNow(),
      };
      if (existing) return updateDoc('findings', existing, data, 'Finding saved');
      return createDoc('findings', 'finding', Object.assign({}, data, {
        review: selectedId,
        status: 'open',
        author: authorName(),
        created: isoNow(),
      }), 'Finding added');
    },
  });
}

async function deleteFinding(f) {
  const ok = await confirm({ title: 'Delete this finding?', message: 'Its comments will be removed too.', confirmLabel: 'Delete', danger: true });
  if (!ok) return;
  if (sampleMode && !(await materializeSample())) return;
  const relatedComments = commentsForFinding(f.id);
  const r = await act(async () => {
    for (const c of relatedComments) await window.artefactDB.delete('comments', c.id);
    await window.artefactDB.delete('findings', f.id);
  }, { success: 'Finding deleted', onConflict: load });
  if (r.ok) await load();
}

function openDecisionDialog(review) {
  const reviewFindings = findingsFor(review.id);
  const title = h('input', { maxlength: '200', required: true });
  const rationale = h('textarea', { rows: '4', maxlength: String(MAX_TEXT), required: true });
  const linked = h('select', null,
    h('option', { value: '' }, 'No linked finding'),
    reviewFindings.map((f) => h('option', { value: f.id }, str(f.data.title, 120))));
  formDialog({
    title: 'New decision',
    submitLabel: 'Propose decision',
    fields: [
      field('rev-dec-title', 'Decision', title),
      field('rev-dec-finding', 'Linked finding', linked),
      field('rev-dec-rationale', 'Rationale', rationale),
    ],
    onSubmit: () => createDoc('decisions', 'decision', {
      review: review.id,
      finding: linked.value,
      title: title.value.trim(),
      rationale: rationale.value,
      status: 'proposed',
      author: authorName(),
      created: isoNow(),
      updated: isoNow(),
      decided_by: '',
      decided_at: '',
    }, 'Decision proposed'),
  });
}

async function deleteDecision(d) {
  const ok = await confirm({ title: 'Delete this decision?', message: 'Its votes and comments will be removed too.', confirmLabel: 'Delete', danger: true });
  if (!ok) return;
  if (sampleMode && !(await materializeSample())) return;
  const relatedComments = commentsFor('decision:' + d.id);
  const relatedVotes = votes.filter((v) => v.data.decision === d.id);
  const r = await act(async () => {
    for (const c of relatedComments) await window.artefactDB.delete('comments', c.id);
    for (const v of relatedVotes) await window.artefactDB.delete('votes', v.id);
    await window.artefactDB.delete('decisions', d.id);
  }, { success: 'Decision deleted', onConflict: load });
  if (r.ok) await load();
}

function setDecisionStatus(d, status) {
  const decided = status !== 'proposed';
  return updateDoc('decisions', d, {
    status,
    updated: isoNow(),
    decided_by: decided ? authorName() : '',
    decided_at: decided ? isoNow() : '',
  }, 'Decision updated');
}

async function toggleVote(d, value) {
  if (sampleMode && !(await materializeSample())) return;
  const id = voteDocId(d.id);
  const existing = votes.find((v) => v.id === id);
  if (existing && existing.data.value === value) {
    await deleteDoc('votes', id, 'Vote removed');
  } else if (existing) {
    await updateDoc('votes', existing, { decision: d.id, value }, 'Vote updated');
  } else {
    const r = await act(
      () => window.artefactDB.put('votes', id, { decision: d.id, value }),
      { onConflict: load },
    );
    if (r.ok) await load();
  }
}

function voteCounts(decisionId) {
  const list = votes.filter((v) => v.data.decision === decisionId);
  return {
    approve: list.filter((v) => v.data.value === 'approve').length,
    reject: list.filter((v) => v.data.value === 'reject').length,
    mine: votes.find((v) => v.id === voteDocId(decisionId)) || null,
  };
}

function toggleResolved(c) {
  return updateDoc('comments', c, { resolved: !c.data.resolved }, c.data.resolved ? 'Thread reopened' : 'Thread resolved');
}

async function postComment(targetKey, parentId, body, button, ta) {
  const text = body.trim();
  if (!text) return;
  button.disabled = true;
  if (sampleMode && !(await materializeSample())) {
    button.disabled = false;
    return;
  }
  const r = await act(
    () => window.artefactDB.put('comments', newId('comment'), {
      target: targetKey,
      parent: parentId || '',
      body: text,
      author: authorName(),
      created: isoNow(),
      resolved: false,
    }),
    { onConflict: load },
  );
  button.disabled = false;
  if (!r.ok) return;
  ta.value = '';
  await load();
}

function composer(targetKey, parentId, placeholder, submitLabel) {
  const ta = h('textarea', { rows: '2', maxlength: '2000', placeholder, 'aria-label': placeholder });
  const btn = h('button', { type: 'submit', class: 'oa-btn--primary oa-btn--sm' }, submitLabel || 'Post');
  const form = h('form', { class: ['composer', parentId && 'composer--reply'] }, ta, h('div', { class: 'composer__row' }, btn));
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    await postComment(targetKey, parentId, ta.value, btn, ta);
  });
  return form;
}

async function deleteComment(c, replies) {
  const ok = await confirm({ title: 'Delete this comment?', message: replies.length ? 'Its replies will be removed too.' : 'It will be removed for everyone.', confirmLabel: 'Delete', danger: true });
  if (!ok) return;
  if (sampleMode && !(await materializeSample())) return;
  const r = await act(async () => {
    for (const reply of replies) await window.artefactDB.delete('comments', reply.id);
    await window.artefactDB.delete('comments', c.id);
  }, { success: 'Comment deleted', onConflict: load });
  if (r.ok) await load();
}

function buildCommentTree(all) {
  const byId = new Map(all.map((c) => [c.id, c]));
  const kids = new Map();
  const roots = [];
  for (const c of all) {
    const parent = str(c.data.parent, 200);
    if (parent && parent !== c.id && byId.has(parent)) {
      if (!kids.has(parent)) kids.set(parent, []);
      kids.get(parent).push(c);
    } else {
      roots.push(c);
    }
  }
  // A malformed parent cycle should still render once, as a root.
  const reached = new Set();
  const walk = (c) => {
    if (reached.has(c.id)) return;
    reached.add(c.id);
    for (const child of kids.get(c.id) || []) walk(child);
  };
  roots.forEach(walk);
  for (const c of all) {
    if (reached.has(c.id)) continue;
    roots.push(c);
    walk(c);
  }
  return { roots, kids };
}

function childComments(kids, parentId, ancestors) {
  return (kids.get(parentId) || []).filter((c) => !ancestors.has(c.id));
}

function descendantComments(kids, parentId, ancestors) {
  const out = [];
  for (const child of childComments(kids, parentId, ancestors)) {
    out.push(child);
    const next = new Set(ancestors);
    next.add(child.id);
    out.push(...descendantComments(kids, child.id, next));
  }
  return out;
}

function commentNode(c, targetKey, kids, depth, ancestors) {
  const root = depth === 0;
  const path = new Set(ancestors);
  path.add(c.id);
  const replies = descendantComments(kids, c.id, new Set([c.id]));
  const children = childComments(kids, c.id, path);
  const canAct = canWriteNow();
  const canResolve = root && canAct && (editor || c.mine);
  const canDelete = canAct && (editor || (c.mine && replies.every((r) => r.mine)));
  const actions = [];
  if (canResolve) {
    actions.push(h('button', {
      type: 'button', class: 'oa-btn--ghost oa-btn--sm',
      'aria-label': c.data.resolved ? 'Reopen thread' : 'Resolve thread',
      onclick: () => toggleResolved(c),
    }, c.data.resolved ? 'Reopen' : 'Resolve'));
  }
  let replyBox = null;
  if (canAct) {
    actions.push(h('button', { type: 'button', class: 'oa-btn--ghost oa-btn--sm', 'aria-label': root ? 'Reply to comment' : 'Reply to reply', onclick: () => {
      if (!replyBox) return;
      replyBox.hidden = !replyBox.hidden;
      if (!replyBox.hidden) {
        const ta = replyBox.querySelector('textarea');
        if (ta) ta.focus();
      }
    } }, 'Reply'));
  }
  if (canDelete) {
    actions.push(h('button', {
      type: 'button', class: 'oa-btn--ghost oa-btn--sm oa-btn--danger',
      'aria-label': root ? 'Delete comment' : 'Delete reply',
      onclick: () => deleteComment(c, replies),
    }, 'Delete'));
  }
  if (canAct) {
    replyBox = composer(targetKey, c.id, 'Write a reply…', 'Reply');
    replyBox.hidden = true;
  }
  const bodyNode = h('article', { class: ['cmt', !root && 'cmt--reply', c.data.resolved && 'resolved'] },
    h('div', { class: 'cmt__meta' },
      h('span', { class: 'cmt__author' }, str(c.data.author, 80) || 'Anonymous'),
      h('span', null, c.data.created ? relativeTime(c.data.created) : ''),
      c.data.resolved ? badge('Resolved', 'oa-badge--ok') : null),
    h('p', { class: 'cmt__body' }, str(c.data.body, 2000)),
    actions.length ? h('div', { class: 'cmt__actions' }, actions) : null,
    replyBox);
  if (children.length) {
    return h('div', { class: ['cmt-thread', !root && 'cmt-thread--reply'] },
      bodyNode,
      h('div', { class: 'cmt-children' }, children.map((child) => commentNode(child, targetKey, kids, depth + 1, path))));
  }
  return bodyNode;
}

function threadBlock(targetKey) {
  const all = commentsFor(targetKey);
  const { roots, kids } = buildCommentTree(all);
  const nodes = roots.map((root) => commentNode(root, targetKey, kids, 0, new Set()));
  if (canWriteNow()) nodes.push(composer(targetKey, '', 'Add a comment…', 'Comment'));
  if (!nodes.length) nodes.push(h('p', { class: 'oa-muted oa-small' }, 'No comments yet.'));
  return h('div', { class: 'thread' }, nodes);
}

function sampleBanner() {
  return h('div', { class: 'oa-callout' },
    h('span', { class: 'oa-badge oa-badge--accent' }, 'Sample'),
    h('div', { class: 'oa-stack oa-stack--sm' },
      h('p', null, editor
        ? 'This is a sample code and security review. Comment on a finding, a code line or the review discussion, ignore or delete a finding, or vote on a decision: the sample is saved to this artefact with your first change.'
        : 'This is a sample code and security review. An editor can save it to this artefact so visitors can comment, add findings or vote.'),
      editor ? h('div', { class: 'oa-row' },
        h('button', { type: 'button', class: 'oa-btn--primary', onclick: keepSample }, 'Keep this sample'),
        h('button', { type: 'button', onclick: startFromScratch }, 'Start from scratch')) : null));
}

async function keepSample() {
  if (!(await materializeSample('Sample review saved'))) return;
  selectedId = SAMPLE.reviews[0].id;
  await load();
}

async function startFromScratch() {
  const id = newId('rev');
  const r = await act(() => window.artefactDB.put('reviews', id, {
    title: document.title || 'Untitled review',
    kind: 'code',
    target: '',
    summary: '',
    scope: '',
    status: 'draft',
    author: authorName(),
    created: isoNow(),
    updated: isoNow(),
  }), { success: 'Review created', onConflict: load });
  if (r.ok) {
    selectedId = id;
    await load();
  }
}

function docHeader(review) {
  const st = reviewStatus(review);
  const top = h('div', { class: 'rev-doc__top' },
    kindBadge(review),
    review.data.target ? h('span', { class: 'rev-doc__target' }, str(review.data.target, 200)) : null,
    h('span', { class: 'oa-spacer' }),
    !editor ? badge(REVIEW_LABEL[st], REVIEW_TONE[st]) : h('label', { class: 'rev-inline' },
      h('span', { class: 'oa-sr-only' }, 'Review status'),
      h('select', { 'aria-label': 'Review status', onchange: (e) => updateDoc('reviews', review, { status: e.target.value, updated: isoNow() }, 'Review status updated') },
        REVIEW_STATUS.map((s) => h('option', { value: s, selected: s === st }, REVIEW_LABEL[s])))),
    editor ? h('button', { type: 'button', class: 'oa-btn--sm', onclick: () => openReviewDialog(review) }, 'Edit review') : null);
  const meta = h('div', { class: 'rev-doc__meta oa-small oa-muted' },
    review.data.author ? h('span', null, str(review.data.author, 80)) : null,
    review.data.created ? h('span', null, formatDate(review.data.created, { time: true })) : null);
  return h('article', { class: 'rev-doc oa-card' },
    top,
    h('h2', { class: 'rev-doc__title' }, str(review.data.title, 200) || 'Untitled review'),
    meta,
    h('div', { class: 'rev-doc__sections' },
      h('section', { class: 'rev-doc__sec' }, h('h3', null, 'Summary'), h('p', { class: 'oa-prewrap' }, str(review.data.summary, MAX_TEXT) || 'No summary yet.')),
      h('section', { class: 'rev-doc__sec' }, h('h3', null, 'Scope'), h('p', { class: 'oa-prewrap' }, str(review.data.scope, MAX_TEXT) || 'No scope yet.'))));
}

function linePanelOpen(targetKey) {
  return linePanelState.has(targetKey) ? linePanelState.get(targetKey) : commentsFor(targetKey).length > 0;
}

function toggleLinePanel(targetKey) {
  linePanelState.set(targetKey, !linePanelOpen(targetKey));
  render();
}

function excerptBlock(f, ex) {
  const lines = ex.code.split('\n');
  const writer = canWriteNow();
  return h('div', { class: 'excerpt', 'data-excerpt': ex.id },
    h('div', { class: 'excerpt__head' },
      h('span', { class: 'finding__snippet-label' }, ex.label),
      h('span', { class: 'oa-xs oa-muted' }, plural(lines.length, 'line'))),
    h('ol', { class: 'excerpt__lines' }, lines.map((text, i) => {
      const lineNo = i + 1;
      const targetKey = excerptTarget(f.id, ex.id, lineNo);
      const count = commentsFor(targetKey).length;
      const open = writer ? linePanelOpen(targetKey) : count > 0;
      const countBadge = count ? h('span', { class: 'excerpt__count' }, String(count)) : null;
      const numControl = writer
        ? h('button', {
          type: 'button', class: 'excerpt__num',
          'aria-label': 'Comments on line ' + lineNo + ' of ' + ex.label,
          'aria-expanded': String(open),
          onclick: () => toggleLinePanel(targetKey),
        }, String(lineNo), countBadge)
        : h('span', { class: 'excerpt__num excerpt__num--static' }, String(lineNo), countBadge);
      return h('li', { class: ['excerpt__line', count > 0 && 'has-comments'] },
        h('div', { class: 'excerpt__row' },
          numControl,
          h('code', { class: 'excerpt__code' }, text || '\u00a0')),
        open ? h('div', { class: 'excerpt__thread' }, threadBlock(targetKey)) : null);
    })));
}

function findingCard(f, review) {
  const sev = findingSeverity(f);
  const st = findingStatus(f);
  const canManage = canWriteNow() && (editor || f.mine);
  const statusControl = canManage
    ? h('select', {
      'aria-label': 'Finding status: ' + str(f.data.title, 80),
      onchange: (e) => updateDoc('findings', f, { status: e.target.value, updated: isoNow() }, 'Finding status updated'),
    }, FINDING_STATUS.map((s) => h('option', { value: s, selected: s === st }, FINDING_LABEL[s])))
    : badge(FINDING_LABEL[st], FINDING_TONE[st]);
  const excerpts = findingExcerpts(f);
  const fix = str(f.data.fix, MAX_CODE);
  const actions = [];
  if (canManage) {
    if (st !== 'dismissed') {
      actions.push(h('button', {
        type: 'button', class: 'oa-btn--ghost oa-btn--sm',
        'aria-label': 'Ignore finding', title: 'Mark this finding as dismissed',
        onclick: () => updateDoc('findings', f, { status: 'dismissed', updated: isoNow() }, 'Finding ignored'),
      }, 'Ignore'));
    }
    actions.push(h('button', { type: 'button', class: 'oa-btn--ghost oa-btn--sm', onclick: () => editFinding(f) }, 'Edit'));
    actions.push(h('button', { type: 'button', class: 'oa-btn--ghost oa-btn--sm oa-btn--danger', 'aria-label': 'Delete finding', onclick: () => deleteFinding(f) }, 'Delete'));
  }
  return h('article', { class: 'finding', 'data-sev': sev, 'data-id': f.id },
    h('div', { class: 'finding__head' },
      badge(SEV_LABEL[sev], SEV_TONE[sev]),
      h('h3', { class: 'finding__title' }, str(f.data.title, 200) || 'Untitled finding'),
      statusControl),
    f.data.location ? h('div', { class: 'finding__meta' }, h('span', { class: 'finding__loc' }, str(f.data.location, 200))) : null,
    excerpts.length ? h('div', { class: 'finding__excerpts' }, excerpts.map((ex) => excerptBlock(f, ex))) : null,
    h('p', { class: 'finding__detail' }, str(f.data.detail, MAX_TEXT)),
    fix.trim() ? h('div', { class: 'finding__fix' },
      h('span', { class: 'finding__snippet-label' }, 'Suggested fix'),
      h('pre', { class: 'finding__code', tabindex: '0' }, h('code', null, fix))) : null,
    h('div', { class: 'finding__foot oa-small oa-muted' },
      f.data.author ? h('span', null, str(f.data.author, 80)) : null,
      f.data.created ? h('span', null, relativeTime(f.data.created)) : null,
      h('span', { class: 'oa-spacer' }),
      actions.length ? h('div', { class: 'oa-row' }, actions) : null),
    h('div', { class: 'finding__thread' }, threadBlock('finding:' + f.id)));
}

function findingsSection(review) {
  const list = findingsFor(review.id);
  return h('section', { class: 'rev-sec' },
    h('div', { class: 'rev-sec__head' },
      h('h2', null, 'Findings ', h('span', { class: 'oa-badge oa-num' }, String(list.length))),
      canWriteNow() ? h('button', { type: 'button', class: 'oa-btn--sm', onclick: () => openFindingDialog(null) }, 'Add finding') : null),
    list.length
      ? h('div', { class: 'rev-cards' }, list.map((f) => findingCard(f, review)))
      : h('div', { class: 'oa-empty' }, h('h3', null, 'No findings yet'), h('p', null, canWriteNow() ? 'Add the first finding to start the review.' : 'No findings have been recorded for this review.')));
}

function decisionCard(d, review) {
  const st = decisionStatus(d);
  const linkedFinding = d.data.finding ? findings.find((f) => f.id === d.data.finding) : null;
  const canStatus = editor;
  const counts = voteCounts(d.id);
  const mineValue = counts.mine ? counts.mine.data.value : '';
  const statusControl = canStatus
    ? h('select', {
      'aria-label': 'Decision status: ' + str(d.data.title, 80),
      onchange: (e) => setDecisionStatus(d, e.target.value),
    }, DECISION_STATUS.map((s) => h('option', { value: s, selected: s === st }, DECISION_LABEL[s])))
    : badge(DECISION_LABEL[st], DECISION_TONE[st]);
  const voteControls = canWriteNow()
    ? h('div', { class: 'votes', role: 'group', 'aria-label': 'Votes on ' + str(d.data.title, 80) },
      h('button', {
        type: 'button', class: 'oa-btn--sm vote-btn',
        'aria-label': 'Approve: ' + str(d.data.title, 80),
        'aria-pressed': String(mineValue === 'approve'),
        onclick: () => toggleVote(d, 'approve'),
      }, 'Approve ' + counts.approve),
      h('button', {
        type: 'button', class: 'oa-btn--sm vote-btn vote-btn--reject',
        'aria-label': 'Reject: ' + str(d.data.title, 80),
        'aria-pressed': String(mineValue === 'reject'),
        onclick: () => toggleVote(d, 'reject'),
      }, 'Reject ' + counts.reject))
    : h('div', { class: 'votes' },
      badge('Approve ' + counts.approve, mineValue === 'approve' ? 'oa-badge--ok' : 'oa-badge--outline'),
      badge('Reject ' + counts.reject, mineValue === 'reject' ? 'oa-badge--danger' : 'oa-badge--outline'));
  const canDelete = canWriteNow() && (editor || (d.mine && st === 'proposed'));
  return h('article', { class: 'decision', 'data-status': st, 'data-id': d.id },
    h('div', { class: 'decision__head' },
      h('h3', { class: 'decision__title' }, str(d.data.title, 200) || 'Untitled decision'),
      statusControl),
    linkedFinding
      ? h('div', { class: 'decision__linked oa-small oa-muted' }, 'Linked finding: ', h('strong', null, str(linkedFinding.data.title, 200)))
      : null,
    h('p', { class: 'decision__rationale' }, str(d.data.rationale, MAX_TEXT)),
    h('div', { class: 'decision__foot' },
      h('div', { class: 'oa-small oa-muted' },
        d.data.author ? h('span', null, str(d.data.author, 80)) : null,
        d.data.created ? h('span', null, ' · ' + relativeTime(d.data.created)) : null,
        d.data.decided_by ? h('span', null, ' · decided by ' + str(d.data.decided_by, 80)) : null,
        d.data.decided_at ? h('span', null, ' ' + formatDate(d.data.decided_at)) : null),
      h('span', { class: 'oa-spacer' }),
      voteControls,
      canDelete ? h('button', { type: 'button', class: 'oa-btn--ghost oa-btn--sm oa-btn--danger', 'aria-label': 'Delete decision', onclick: () => deleteDecision(d) }, 'Delete') : null),
    h('div', { class: 'decision__thread' }, threadBlock('decision:' + d.id)));
}

function decisionsSection(review) {
  const list = decisionsFor(review.id);
  return h('section', { class: 'rev-sec' },
    h('div', { class: 'rev-sec__head' },
      h('h2', null, 'Decisions ', h('span', { class: 'oa-badge oa-num' }, String(list.length))),
      canWriteNow() ? h('button', { type: 'button', class: 'oa-btn--sm', onclick: () => openDecisionDialog(review) }, 'New decision') : null),
    list.length
      ? h('div', { class: 'rev-cards' }, list.map((d) => decisionCard(d, review)))
      : h('div', { class: 'oa-empty' }, h('h3', null, 'No decisions yet'), h('p', null, canWriteNow() ? 'Propose a decision to settle a finding or accept a risk.' : 'No decisions have been recorded for this review.')));
}

function discussionSection(review) {
  return h('section', { class: 'rev-sec' },
    h('div', { class: 'rev-sec__head' }, h('h2', null, 'Discussion')),
    h('div', { class: 'rev-discussion' }, threadBlock('review:' + review.id)));
}

function emptyDetail() {
  return h('div', { class: 'oa-empty' },
    h('h3', null, 'No review documents yet'),
    h('p', null, editor ? 'Create a code or security review to get started.' : 'Editors have not published a review yet.'),
    editor ? h('button', { type: 'button', class: 'oa-btn--primary', onclick: () => openReviewDialog(null) }, 'New review') : null);
}

function renderDetail() {
  const review = selectedReview();
  if (!review) {
    detailEl.replaceChildren(emptyDetail());
    return;
  }
  const nodes = [];
  if (sampleMode) nodes.push(sampleBanner());
  nodes.push(docHeader(review), findingsSection(review), decisionsSection(review), discussionSection(review));
  detailEl.replaceChildren(...nodes);
}

function renderList() {
  const list = visibleReviews();
  if (!list.length) {
    listEl.replaceChildren(h('div', { class: 'oa-empty rev-list__empty' }, h('p', null, query.trim() || kindFilter !== 'all' ? 'No reviews match these filters.' : 'No reviews yet.')));
    return;
  }
  listEl.replaceChildren(...list.map((r) => {
    const count = findingsFor(r.id).length;
    return h('button', {
      type: 'button', class: 'rev-item', 'aria-current': String(r.id === selectedId),
      onclick: () => { selectedId = r.id; render(); },
    },
    h('span', { class: 'rev-item__top' }, kindBadge(r), badge(REVIEW_LABEL[reviewStatus(r)], REVIEW_TONE[reviewStatus(r)])),
    h('span', { class: 'rev-item__title' }, str(r.data.title, 200) || 'Untitled review'),
    r.data.target ? h('span', { class: 'rev-item__target' }, str(r.data.target, 200)) : null,
    h('span', { class: 'rev-item__meta oa-xs oa-muted' }, plural(count, 'finding')));
  }));
}

function renderFilters() {
  const options = [['all', 'All'], ...KINDS.map((k) => [k, KIND_LABEL[k]])];
  filtersEl.replaceChildren(...options.map(([id, label]) => {
    const count = reviews.filter((r) => id === 'all' || kindOf(r) === id).length;
    return h('button', {
      type: 'button', role: 'tab', 'aria-selected': String(kindFilter === id),
      onclick: () => { kindFilter = id; ensureSelection(); render(); },
    }, label + ' ' + count);
  }));
}

function renderSummary() {
  const openFindings = findings.filter((f) => ['open', 'confirmed'].includes(findingStatus(f))).length;
  const pendingDecisions = decisions.filter((d) => decisionStatus(d) === 'proposed').length;
  summaryEl.textContent = plural(reviews.length, 'review') + ' · ' + openFindings + ' open findings · ' + pendingDecisions + ' decisions to settle' + (sampleMode ? ' · Sample' : '');
}

function render() {
  ensureSelection();
  renderFilters();
  renderList();
  renderDetail();
  renderSummary();
}

const request = deferWhileEditing(render, detailEl);

queryInput.addEventListener('input', () => {
  query = queryInput.value;
  ensureSelection();
  renderFilters();
  renderList();
  renderDetail();
  renderSummary();
});

if (newReviewBtn) newReviewBtn.addEventListener('click', () => openReviewDialog(null));

const refresh = debounce(load, 150);
for (const c of ['reviews', 'findings', 'comments', 'decisions', 'votes']) window.artefactDB.subscribe(c, refresh);
await load();
