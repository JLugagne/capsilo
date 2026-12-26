export interface User {
  id: string;
  provider: string;
  email: string;
  display_name: string;
  groups: string[];
  created_at: string;
  /** Browser session of a member of the configured admin groups. */
  is_admin?: boolean;
}

export interface AdminStats {
  generated_at: string;
  users: { total: number; active_30d: number };
  artefacts: {
    total: number;
    trashed: number;
    by_kind: Record<string, number>;
    db_enabled: number;
    versions: number;
    logical_bytes: number;
    stored_blobs: number;
    stored_bytes: number;
    shares: number;
    comments: number;
    webhooks: number;
    notifications: number;
    visitor_files?: number;
    visitor_file_bytes?: number;
  };
  exposure: { public_read: number; public_write: number; org: number };
  /** usage_buckets: databases below 50 %, 50–80 %, 80–95 % and from 95 % of their quota. */
  docdb: { databases: number; used_bytes: number; quota_bytes: number; usage_buckets: [number, number, number, number]; max_usage_percent: number };
  realtime: { crdt_docs: number; crdt_bytes: number };
  /** Per-action event counts over the last window_days days: names and numbers only. */
  events: { window_days: number; artefacts: Record<string, number>; security: Record<string, number> };
}

/** Owner-only event log entry. Every string is untrusted plain text: render it as React text only. */
export interface ArtefactEvent {
  id: string;
  action: string;
  actor_id?: string;
  actor_name: string;
  details: Record<string, string>;
  created_at: string;
}

export interface EventPage {
  items: ArtefactEvent[];
  next_before?: string;
}

/** The caller's own security event. Details are untrusted plain text. */
export interface SecurityEvent {
  id: string;
  action: string;
  details: Record<string, string>;
  created_at: string;
}

export interface SecurityEventPage {
  items: SecurityEvent[];
  next_before?: string;
}

export interface AdminSetting {
  section: string;
  key: string;
  value: string;
  env: string;
}

export interface AuditEntry {
  id: string;
  actor_id: string;
  actor_name: string;
  action: string;
  target: string;
  details: Record<string, string>;
  created_at: string;
}

/** Catalogue entry as administrators see it: metadata and file paths, never content. */
export interface AdminTemplate {
  key: string;
  label: string;
  description: string;
  badge?: string;
  placeholder?: string;
  kind: ArtefactKind;
  entry_file: string;
  db_enabled: boolean;
  order: number;
  builtin: boolean;
  enabled: boolean;
  files: string[];
  size_bytes: number;
  created_at?: string;
  /** Last "Replace files" or gallery "Update publication"; absent when never replaced. */
  updated_at?: string;
  /** Group templates come with key, scope, group_name, enabled, size and dates only. */
  scope: TemplateScope;
  group_name?: string;
}

/** Exactly one source: archive (base64 zip) or artefact_id (an artefact you can edit). */
export interface CreateTemplateInput {
  key: string;
  label: string;
  description?: string;
  kind?: ArtefactKind;
  entry_file?: string;
  db_enabled?: boolean;
  order?: number;
  archive?: string;
  artefact_id?: string;
}

export interface AuthProviders {
  oidc: boolean;
  saml: boolean;
  dev_login: boolean;
}

export interface Folder {
  id: string;
  parent_id?: string | null;
  name: string;
  created_at: string;
  updated_at: string;
}

/**
 * Result of POST /api/v1/examples/ensure and POST /api/v1/examples. restored counts the
 * examples moved from the root back into the folder; failed holds template keys.
 */
export interface ExamplesResult {
  seeded: boolean;
  folder_id?: string;
  added: number;
  restored: number;
  failed: string[];
}

export interface FileItem {
  path: string;
  mime_type?: string;
  size_bytes?: number;
  is_binary?: boolean;
  content?: string;
  content_base64?: string;
  /** Source path of a file derived by the publish-time TSX/JSX/TS build (read-only, rebuilt on publish). */
  generated_from?: string;
}

export type AccessLevel = 'none' | 'read' | 'contribute';
export type ArtefactKind = 'code' | 'document' | 'presentation';

export interface DailyViews {
  /** UTC day, YYYY-MM-DD. */
  day: string;
  views: number;
}

export interface ViewStats {
  days: DailyViews[];
  total: number;
}

export interface ArtefactSummary {
  id: string;
  owner_id: string;
  folder_id?: string | null;
  kind: ArtefactKind;
  title: string;
  description: string;
  entry_file: string;
  current_version: number;
  db_enabled: boolean;
  db_max_size_bytes: number;
  /** Signed-in contributors may upload visitor files (window.artefactFiles). */
  uploads_enabled?: boolean;
  public_access: AccessLevel;
  /**
   * Owners only: the level the owner set. Differs from public_access (the level in force)
   * when an administrator caps or turns off public links.
   */
  public_access_configured?: AccessLevel;
  /** When anonymous access lapses (RFC 3339); absent when it never does. */
  public_access_expires_at?: string;
  /** Anonymous visitors must enter the link password (the password itself is never returned). */
  public_password?: boolean;
  /** Vanity slug (`/a/<slug>`); untrusted text, absent when none is set. */
  slug?: string;
  org_access: AccessLevel;
  /** Readers may fork the artefact (editors and owners always can). */
  allow_remix: boolean;
  /** Source artefact of a fork. */
  forked_from?: string;
  role: 'read' | 'contribute' | 'editor' | 'owner';
  render_url: string;
  created_at: string;
  updated_at: string;
  /** Provenance: only sent to owners and editors, when one is recorded. */
  origin?: Origin;
}

export type OriginSource = 'web' | 'mcp' | 'upload' | 'example' | 'template-upgrade';

/**
 * Where an artefact or version came from. source is set by the server; every other
 * field is declared by the client: untrusted plain text, rendered as React text only.
 */
export interface Origin {
  source?: OriginSource | string;
  project?: string;
  repository?: string;
  branch?: string;
  commit?: string;
  request?: string;
  local_path?: string;
}

/**
 * One page of an artefact version. dir is "" for the root page and pages/<slug>
 * otherwise; the page renders from <render origin>/t/<token>/<dir>/. Validate dir with
 * safePageDir (utils/pages) before putting it in a URL.
 */
export interface Page {
  slug: string;
  title: string;
  kind: ArtefactKind;
  dir: string;
  entry_file: string;
  template?: string;
}

/** A new page: from a template, or from files (paths relative to the page directory). */
export interface PageInput {
  slug?: string;
  title: string;
  kind?: ArtefactKind;
  entry_file?: string;
  template?: string;
  files?: FileItem[];
}

export interface UpdatePageInput {
  title?: string;
  kind?: ArtefactKind;
  entry_file?: string;
  message?: string;
}

export interface Project {
  name: string;
  count: number;
}

/** builtin and admin templates come from the instance; org and group ones were published by users. */
export type TemplateScope = 'builtin' | 'admin' | 'org' | 'group';

/** Template the caller may use (GET /api/v1/templates). Labels and descriptions are untrusted text. */
export interface ArtefactTemplate {
  key: string;
  label: string;
  description: string;
  badge?: string;
  placeholder?: string;
  kind: ArtefactKind;
  entry_file: string;
  db_enabled: boolean;
  files: string[];
  scope: TemplateScope;
  group_name?: string;
}

/** Template published from an artefact, as its owner sees it. */
export interface PublishedTemplate {
  key: string;
  scope: 'org' | 'group';
  group_name?: string;
  label: string;
  description: string;
  /** False when an administrator disabled it. */
  enabled: boolean;
  files: string[];
  size_bytes: number;
  /** First publication; updates never change it. */
  published_at: string;
  /** Last "Update publication"; absent when never updated. */
  updated_at?: string;
}

export interface PublishTemplateInput {
  scope: 'org' | 'group';
  group_name?: string;
  label?: string;
  description?: string;
}

export interface TrashItem {
  artefact: ArtefactSummary;
  deleted_at: string;
  /** When the purge loop deletes it for good (RFC 3339). */
  purge_at: string;
}

export interface Version {
  id: string;
  version: number;
  message: string;
  created_by: string;
  total_size_bytes: number;
  file_count: number;
  /** Optional name of the version (plain text, at most 80 characters). */
  label: string;
  created_at: string;
  /** Provenance of the version: only sent to owners and editors. */
  origin?: Origin;
}

export type DiffLineKind = 'context' | 'add' | 'delete';

/** One diff line: `text` is raw file content and MUST be rendered as React text. */
export interface DiffLine {
  kind: DiffLineKind;
  text: string;
}

export interface DiffHunk {
  from_line: number;
  from_count: number;
  to_line: number;
  to_count: number;
  lines: DiffLine[];
}

export interface FileDiff {
  path: string;
  status: 'added' | 'removed' | 'modified' | 'binary_changed';
  binary: boolean;
  too_large: boolean;
  additions: number;
  deletions: number;
  truncated: boolean;
  hunks: DiffHunk[];
}

export interface VersionDiff {
  from: number;
  to: number;
  files: FileDiff[];
  unchanged: number;
  truncated: boolean;
}

export type TemplateConflictKind = 'both_changed' | 'deleted_locally' | 'added_both' | 'removed_in_template' | 'entry_file_removed';
export type TemplateResolution = 'mine' | 'template';

/** A file changed on both sides: `diff` goes from the artefact's file to the template's (raw text, render as React text). */
export interface TemplateConflict {
  path: string;
  kind: TemplateConflictKind;
  /** False for entry_file_removed: the entry file is always kept and "template" is refused. */
  resolvable: boolean;
  diff: FileDiff;
}

/** The template's default DocumentDB policy differs from the artefact's; upgrades never change it. */
export interface TemplateDefaultRule {
  current: string;
  template: string;
}

/** One page created from a template; `page` is '' for the root page, paths are bundle paths. */
export interface TemplatePageUpdate {
  page: string;
  template_key: string;
  template_label: string;
  status: 'up_to_date' | 'update_available' | 'template_unavailable';
  added: string[];
  replaced: string[];
  removed: string[];
  rules_added: string[];
  conflicts: TemplateConflict[];
  default_rule?: TemplateDefaultRule;
  /** The template enables a DocumentDB by default and this artefact's is off; upgrades never enable it. */
  db_expected: boolean;
}

/** Editors and owners only; `version` is the version the report was computed on (send it back as expected_version). */
export interface TemplateUpdate {
  available: boolean;
  version: number;
  pages: TemplatePageUpdate[];
  truncated: boolean;
}

export interface ArtefactDetail {
  artefact: ArtefactSummary;
  version: Version;
  files: FileItem[];
  /** Pages of the version, in display order (always at least one). */
  pages: Page[];
}

export interface Share {
  id: string;
  artefact_id: string;
  principal_type: 'user' | 'group';
  principal_id: string;
  principal_label: string;
  role: 'read' | 'contribute' | 'editor' | 'owner';
  created_at: string;
  updated_at: string;
}

export interface ShareCandidate {
  principal_type: 'user' | 'group';
  principal: string;
  label: string;
  detail: string;
}

export interface CommentAnchor {
  kind: 'point' | 'text' | 'element' | 'slide';
  quote?: string;
  prefix?: string;
  suffix?: string;
  selector?: string;
  tag?: string;
  x_pct?: number;
  y_pct?: number;
  slide_id?: string;
  slide_index?: number;
}

export type CommentKind = 'comment' | 'request';
export type RequestStatus = 'open' | 'in_progress' | 'done' | 'declined';

/** State of a change request thread root. A withdrawn request is declined with the reason "Withdrawn by the author". */
export interface ChangeRequest {
  status: RequestStatus;
  /** "any_agent" or a user id. */
  assignee: string;
  assignee_name?: string;
  claimed_by?: string;
  claimed_by_name?: string;
  claimed_at?: string;
  resolved_version?: number;
  status_reason?: string;
}

export interface CommentItem {
  id: string;
  artefact_id: string;
  author_id: string;
  /** Thread root of a reply; absent on thread roots. */
  parent_id?: string | null;
  author_email: string;
  author_name: string;
  body: string;
  anchor?: string;
  anchor_data?: CommentAnchor | null;
  resolved: boolean;
  resolved_by?: string | null;
  resolved_at?: string | null;
  created_at: string;
  updated_at: string;
  /** Users notified by the comment (display names only, never emails). */
  mentions?: Mention[];
  reactions?: Reaction[];
  /** Slug of the page the thread is about; "" or absent: the root page, or the first page without one. */
  page?: string;
  kind?: CommentKind;
  /** Set on change requests (kind "request"). */
  request?: ChangeRequest | null;
}

export const REACTIONS = ['👍', '❤️', '🎉', '😄', '😕', '👀'] as const;

/** A user who can edit the artefact, offered to editors for assigning a change request. */
export interface AssigneeCandidate {
  user_id: string;
  display_name: string;
  email: string;
}

export interface Mention {
  user_id: string;
  display_name: string;
}

export interface Reaction {
  emoji: string;
  count: number;
  mine: boolean;
}

export type NotificationKind =
  | 'version'
  | 'comment'
  | 'mention'
  | 'share'
  | 'public_write_expiring'
  | 'change_request.created'
  | 'change_request.done'
  | 'change_request.declined'
  | 'change_request.claimed'
  | 'change_request.reopened'
  | 'change_request.withdrawn';

export interface NotificationItem {
  id: string;
  artefact_id: string;
  artefact_title: string;
  kind: NotificationKind;
  actor_name?: string;
  excerpt?: string;
  comment_id?: string;
  version?: number;
  /** Events of the same kind merged into this entry. */
  count: number;
  summary: string;
  created_at: string;
  updated_at: string;
  read: boolean;
}

export interface NotificationInbox {
  items: NotificationItem[];
  unread: number;
}

export interface WebhookSettings {
  /** False when the administrator allowed no webhook host. */
  enabled: boolean;
  allowed_hosts: string[];
  webhook?: { url: string; last_error?: string; last_delivery_at?: string };
}

export interface DocDBQuerySort {
  field: string;
  dir?: 'asc' | 'desc';
  type?: 'text' | 'number' | 'boolean' | 'date';
}

export interface DocDBQueryRequest {
  where?: Record<string, unknown>;
  sort?: DocDBQuerySort[];
  limit?: number;
  offset?: number;
}

export interface DocDBQueryResponse {
  items: DocumentItem[];
  total: number;
}

export interface PAT {
  id: string;
  name: string;
  prefix: string;
  scopes: string[];
  expires_at?: string | null;
  last_used_at?: string | null;
  revoked_at?: string | null;
  created_at: string;
}

export interface SkillInfo {
  name: string;
  version: string;
  download_url: string;
}

export interface DocDBStats {
  artefact_id: string;
  schema_name: string;
  used_bytes: number;
  max_size_bytes: number;
  collections: { name: string; count: number }[];
}

export type DocDBPolicy = 'open' | 'owner_write' | 'append_only' | 'read_own' | 'editor_only';

export interface DocDBRules {
  default: DocDBPolicy;
  collections: Record<string, DocDBPolicy>;
}

/** Same policy names as the DocumentDB collection rules, applied to visitor file buckets. */
export type FilePolicy = DocDBPolicy;

export interface FileRules {
  default: FilePolicy;
  buckets: Record<string, FilePolicy>;
}

export interface VisitorFileBucket {
  bucket: string;
  policy: FilePolicy;
  files: number;
  bytes: number;
}

/** Metadata only: the bytes are never fetched by the app, only by the artefact frame. */
export interface VisitorFile {
  id: string;
  bucket: string;
  page: string;
  name: string;
  content_type: string;
  size: number;
  sha256: string;
  mine: boolean;
  created_by?: string;
  created_by_name?: string;
  created_at: string;
}

export interface VisitorFileList {
  items: VisitorFile[];
  total: number;
}

export interface DocumentItem {
  collection: string;
  id: string;
  data: Record<string, unknown>;
  version: number;
  mine: boolean;
  created_by?: string;
  created_at: string;
  updated_at: string;
}

/** Plain text: always rendered as React text, matches wrapped in <mark>. */
export interface SnippetSegment {
  text: string;
  match?: boolean;
}

export interface SearchResult {
  artefact: ArtefactSummary;
  rank: number;
  snippet: SnippetSegment[];
}

export interface SearchResults {
  results: SearchResult[];
  next_cursor?: string;
}

/** Shortest query the server accepts; shorter ones are filtered client-side. */
export const SEARCH_MIN_CHARS = 2;

export interface RenderTicket {
  ticket: string;
  callback_url: string;
  render_url: string;
  role: string;
  /** Set for a ticket pinned to one version (always role read). */
  version?: number;
  expires_at: string;
}

/** Shown for every 409 QUOTA_EXCEEDED, whichever write triggered it. */
export const QUOTA_EXCEEDED_MESSAGE =
  'Storage quota exceeded: delete artefacts or versions, empty the trash, or ask an administrator for more space.';

export type PublicAccessMode = 'all' | 'read_only' | 'off';

/** Live public links a mode would cut (no access) or cap (lowered to read): counts only. */
export interface AdminPublicAccessImpact {
  cut: number;
  capped: number;
}

export interface AdminPublicAccess {
  mode: PublicAccessMode;
  groups: string[];
}

export interface AdminUser {
  id: string;
  email: string;
  display_name: string;
  usage_bytes: number;
  /** Effective quota; 0 means unlimited. */
  quota_bytes: number;
  /** Per-user override; 0 means unlimited for that user, null means the default applies. */
  override: number | null;
}

export interface AdminUserPage {
  items: AdminUser[];
  next_cursor: string;
  default_quota_bytes: number;
}

export interface MyUsage {
  usage_bytes: number;
  files_bytes: number;
  docdb_bytes: number;
  /** Files visitors uploaded to the caller's artefacts (counted, never blocking uploads). */
  visitor_files_bytes?: number;
  /** 0 means unlimited. */
  quota_bytes: number;
}

export interface MyPublicAccess {
  mode: PublicAccessMode;
  max_level: 'none' | 'read' | 'contribute';
  may_grant: boolean;
}

export type ExportFormat = 'pdf' | 'pptx';

export interface ExportRecord {
  format: ExportFormat;
  page: string;
  version: number;
  filename: string;
}

function attachmentName(disposition: string | null, fallback: string): string {
  if (!disposition) return fallback;
  const star = /filename\*\s*=\s*UTF-8''([^;]+)/i.exec(disposition);
  if (star) {
    try {
      return decodeURIComponent(star[1].trim());
    } catch {
      /* fall back to the plain parameter */
    }
  }
  const plain = /filename\s*=\s*"([^"]*)"/i.exec(disposition) || /filename\s*=\s*([^;]+)/i.exec(disposition);
  return plain ? plain[1].trim() || fallback : fallback;
}

async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: 'include',
    headers: {
      ...(init?.body ? { 'Content-Type': 'application/json' } : {}),
      ...(init?.headers || {}),
    },
    ...init,
  });
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const message = data.code === 'QUOTA_EXCEEDED' ? QUOTA_EXCEEDED_MESSAGE : data.message || `HTTP error ${res.status}`;
    throw Object.assign(new Error(message), { status: res.status, code: data.code });
  }
  return data as T;
}

export const api = {
  providers: () => req<AuthProviders>('/auth/providers'),
  devLogin: (email: string, display_name: string, groups: string[]) =>
    req<User>('/auth/dev/login', { method: 'POST', body: JSON.stringify({ email, display_name, groups }) }),
  logout: () => req<void>('/auth/logout', { method: 'POST' }),
  me: () => req<User>('/api/v1/me'),

  listPATs: () => req<PAT[]>('/api/v1/pats'),
  createPAT: (name: string, expires_in_days?: number) =>
    req<{ pat: PAT; token: string }>('/api/v1/pats', { method: 'POST', body: JSON.stringify({ name, expires_in_days }) }),
  getSkill: () => req<SkillInfo>('/api/v1/skills'),
  revokePAT: (id: string) => req<void>(`/api/v1/pats/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  listSecurityEvents: (before?: string) => {
    const q = new URLSearchParams({ limit: '20' });
    if (before) q.set('before', before);
    return req<SecurityEventPage>(`/api/v1/me/security-events?${q.toString()}`);
  },

  listFolders: () => req<Folder[]>('/api/v1/folders'),
  createFolder: (name: string, parent_id?: string | null) =>
    req<Folder>('/api/v1/folders', { method: 'POST', body: JSON.stringify({ name, parent_id }) }),
  deleteFolder: (id: string, withContents = false) =>
    req<void>(`/api/v1/folders/${encodeURIComponent(id)}${withContents ? '?contents=delete' : ''}`, { method: 'DELETE' }),
  /** Once-only automatic seeding of the "Examples" folder; later calls change nothing. */
  ensureExamples: () => req<ExamplesResult>('/api/v1/examples/ensure', { method: 'POST' }),
  /** Re-adds the examples of templates without a live example, into the "Examples" root folder. */
  addExamples: () => req<ExamplesResult>('/api/v1/examples', { method: 'POST' }),

  listMyArtefacts: (folderId?: string | null) =>
    req<ArtefactSummary[]>(folderId ? `/api/v1/artefacts?folder_id=${encodeURIComponent(folderId)}` : '/api/v1/artefacts'),
  listPublicArtefacts: () => req<ArtefactSummary[]>('/api/v1/artefacts/public'),
  listSharedWithMe: () => req<ArtefactSummary[]>('/api/v1/artefacts/shared'),
  searchArtefacts: (q: string, opts: { cursor?: string; limit?: number; signal?: AbortSignal } = {}) => {
    const params = new URLSearchParams({ q });
    if (opts.cursor) params.set('cursor', opts.cursor);
    if (opts.limit) params.set('limit', String(opts.limit));
    return req<SearchResults>(`/api/v1/search?${params.toString()}`, { signal: opts.signal });
  },
  getArtefact: (id: string, version?: number) =>
    req<ArtefactDetail>(
      version
        ? `/api/v1/artefacts/${encodeURIComponent(id)}?version=${encodeURIComponent(String(version))}`
        : `/api/v1/artefacts/${encodeURIComponent(id)}`,
    ),
  createArtefact: (payload: {
    kind?: ArtefactKind;
    title: string;
    description?: string;
    folder_id?: string | null;
    db_enabled?: boolean;
    db_max_size_bytes?: number;
    files?: FileItem[];
    /** Server template key; the server renders its files, so files must be omitted. */
    template?: string;
    /** Extra pages under pages/<slug>/; with a template, the template is the first page. */
    pages?: PageInput[];
    /** Project label of the artefact origin. */
    project?: string;
  }) => req<ArtefactDetail>('/api/v1/artefacts', { method: 'POST', body: JSON.stringify(payload) }),
  /** project is owner only; "" clears it. */
  updateMetadata: (id: string, payload: { title?: string; description?: string; folder_id?: string | null; db_max_size_bytes?: number; allow_remix?: boolean; project?: string }) =>
    req<ArtefactSummary>(`/api/v1/artefacts/${encodeURIComponent(id)}`, { method: 'PATCH', body: JSON.stringify(payload) }),
  /** Projects of the artefacts the caller owns or edits. */
  listProjects: () => req<{ projects: Project[] }>('/api/v1/projects'),
  /** Owned and editable artefacts labelled with project, across folders. */
  listArtefactsByProject: (project: string) =>
    req<ArtefactSummary[]>(`/api/v1/artefacts?project=${encodeURIComponent(project)}`),
  /** Editor+: each page call publishes a new version. */
  addPage: (id: string, input: PageInput & { message?: string }) =>
    req<ArtefactDetail>(`/api/v1/artefacts/${encodeURIComponent(id)}/pages`, { method: 'POST', body: JSON.stringify(input) }),
  updatePage: (id: string, slug: string, input: UpdatePageInput) =>
    req<ArtefactDetail>(`/api/v1/artefacts/${encodeURIComponent(id)}/pages/${encodeURIComponent(slug)}`, {
      method: 'PATCH',
      body: JSON.stringify(input),
    }),
  /** slugs must list every page exactly once. */
  reorderPages: (id: string, slugs: string[], message?: string) =>
    req<ArtefactDetail>(`/api/v1/artefacts/${encodeURIComponent(id)}/pages/order`, {
      method: 'PUT',
      body: JSON.stringify({ slugs, message }),
    }),
  /** 409 LAST_PAGE for the only page. */
  deletePage: (id: string, slug: string) =>
    req<ArtefactDetail>(`/api/v1/artefacts/${encodeURIComponent(id)}/pages/${encodeURIComponent(slug)}`, { method: 'DELETE' }),
  deleteArtefact: (id: string) => req<void>(`/api/v1/artefacts/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  forkArtefact: (id: string, title?: string) =>
    req<ArtefactDetail>(`/api/v1/artefacts/${encodeURIComponent(id)}/fork`, { method: 'POST', body: JSON.stringify(title ? { title } : {}) }),
  exportURL: (id: string, version: number) => `/api/v1/artefacts/${encodeURIComponent(id)}/versions/${encodeURIComponent(String(version))}/export.zip`,
  /** Records a PDF/PPTX export of a page before the artefact frame builds the file (read access). */
  recordExport: (id: string, input: { format: ExportFormat; page?: string; version?: number }) =>
    req<ExportRecord>(`/api/v1/artefacts/${encodeURIComponent(id)}/exports`, { method: 'POST', body: JSON.stringify(input) }),
  /**
   * Editable PowerPoint of a slides.json presentation page, built by the server. Throws with
   * code PPTX_UNAVAILABLE when the page is not such a deck.
   */
  downloadPresentationPPTX: async (id: string, page: string, version?: number): Promise<{ blob: Blob; filename: string }> => {
    const qs = new URLSearchParams();
    if (page) qs.set('page', page);
    if (version) qs.set('version', String(version));
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    const res = await fetch(`/api/v1/artefacts/${encodeURIComponent(id)}/export.pptx${suffix}`, { credentials: 'include' });
    if (!res.ok) {
      const data = await res.json().catch(() => ({}));
      throw Object.assign(new Error(data.message || `HTTP error ${res.status}`), { status: res.status, code: data.code });
    }
    return { blob: await res.blob(), filename: attachmentName(res.headers.get('Content-Disposition'), 'presentation.pptx') };
  },
  listTemplates: () => req<ArtefactTemplate[]>('/api/v1/templates'),
  listTrash: () => req<TrashItem[]>('/api/v1/trash'),
  restoreArtefact: (id: string) => req<ArtefactSummary>(`/api/v1/trash/${encodeURIComponent(id)}/restore`, { method: 'POST' }),
  purgeTrashedArtefact: (id: string) => req<void>(`/api/v1/trash/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  emptyTrash: () => req<{ purged: number }>('/api/v1/trash', { method: 'DELETE' }),
  publishVersion: (id: string, payload: { mode: 'replace' | 'patch'; message: string; files: FileItem[]; delete_paths?: string[] }) =>
    req<ArtefactDetail>(`/api/v1/artefacts/${encodeURIComponent(id)}/versions`, { method: 'POST', body: JSON.stringify(payload) }),
  listVersions: (id: string) => req<Version[]>(`/api/v1/artefacts/${encodeURIComponent(id)}/versions`),
  rollbackVersion: (id: string, target_version: number) =>
    req<ArtefactDetail>(`/api/v1/artefacts/${encodeURIComponent(id)}/rollback`, { method: 'POST', body: JSON.stringify({ target_version }) }),
  renderTicket: (id: string, version?: number) =>
    req<RenderTicket>(
      version
        ? `/api/v1/artefacts/${encodeURIComponent(id)}/render-ticket?version=${encodeURIComponent(String(version))}`
        : `/api/v1/artefacts/${encodeURIComponent(id)}/render-ticket`,
      { method: 'POST' },
    ),
  diffVersions: (id: string, from: number, to: number) =>
    req<VersionDiff>(`/api/v1/artefacts/${encodeURIComponent(id)}/versions/${encodeURIComponent(String(from))}/diff/${encodeURIComponent(String(to))}`),
  labelVersion: (id: string, version: number, label: string) =>
    req<Version>(`/api/v1/artefacts/${encodeURIComponent(id)}/versions/${encodeURIComponent(String(version))}`, { method: 'PATCH', body: JSON.stringify({ label }) }),

  listShares: (id: string) => req<Share[]>(`/api/v1/artefacts/${encodeURIComponent(id)}/shares`),
  shareCandidates: (id: string, q: string) =>
    req<ShareCandidate[]>(`/api/v1/artefacts/${encodeURIComponent(id)}/share-candidates?q=${encodeURIComponent(q)}`),
  setShare: (id: string, principal_type: 'user' | 'group', principal: string, role: string) =>
    req<Share>(`/api/v1/artefacts/${encodeURIComponent(id)}/shares`, { method: 'PUT', body: JSON.stringify({ principal_type, principal, role }) }),
  removeShare: (id: string, principal_type: string, principal_id: string) =>
    req<void>(`/api/v1/artefacts/${encodeURIComponent(id)}/shares/${encodeURIComponent(principal_type)}/${encodeURIComponent(principal_id)}`, { method: 'DELETE' }),
  setPublicAccess: (
    id: string,
    public_access: AccessLevel,
    org_access: AccessLevel,
    opts: { public_access_expires_at?: string; confirm_anonymous_write?: boolean } = {},
  ) =>
    req<ArtefactSummary & { warnings?: string[] }>(`/api/v1/artefacts/${encodeURIComponent(id)}/public-access`, {
      method: 'PUT',
      body: JSON.stringify({ public_access, org_access, ...opts }),
    }),

  /** Sets the public link password (10 to 128 characters); only its argon2id hash is stored. */
  setPublicPassword: (id: string, password: string) =>
    req<ArtefactSummary>(`/api/v1/artefacts/${encodeURIComponent(id)}/public-password`, {
      method: 'PUT',
      body: JSON.stringify({ password }),
    }),
  removePublicPassword: (id: string) =>
    req<ArtefactSummary>(`/api/v1/artefacts/${encodeURIComponent(id)}/public-password`, { method: 'DELETE' }),
  /** Owner only: sets the vanity slug. 409 SLUG_TAKEN when another artefact uses it. */
  setSlug: (id: string, slug: string) =>
    req<ArtefactSummary>(`/api/v1/artefacts/${encodeURIComponent(id)}/slug`, {
      method: 'PUT',
      body: JSON.stringify({ slug }),
    }),
  removeSlug: (id: string) => req<ArtefactSummary>(`/api/v1/artefacts/${encodeURIComponent(id)}/slug`, { method: 'DELETE' }),
  /** Owner only: templates published from the artefact, newest first. */
  listPublishedTemplates: (id: string) =>
    req<PublishedTemplate[]>(`/api/v1/artefacts/${encodeURIComponent(id)}/templates`),
  /** Owner only: snapshots the current version as a template for the organisation or one of the caller's groups. */
  publishTemplate: (id: string, input: PublishTemplateInput) =>
    req<PublishedTemplate>(`/api/v1/artefacts/${encodeURIComponent(id)}/templates`, {
      method: 'POST',
      body: JSON.stringify(input),
    }),
  /** Owner only: replaces the files of a published template with the current version, keeping its key, label and audience. */
  updatePublishedTemplate: (id: string, key: string) =>
    req<PublishedTemplate>(`/api/v1/artefacts/${encodeURIComponent(id)}/templates/${encodeURIComponent(key)}`, { method: 'PUT' }),
  /** Editors and owners: what upgrading the pages created from a template would change. */
  getTemplateUpdate: (id: string) => req<TemplateUpdate>(`/api/v1/artefacts/${encodeURIComponent(id)}/template-update`),
  /** Publishes one new version merging the template changes; resolutions map a page ('' = root) to conflicting paths. */
  applyTemplateUpdate: (id: string, expected_version: number, resolutions: Record<string, Record<string, TemplateResolution>>) =>
    req<ArtefactDetail>(`/api/v1/artefacts/${encodeURIComponent(id)}/template-update`, {
      method: 'POST',
      body: JSON.stringify({ expected_version, resolutions }),
    }),
  unpublishTemplate: (id: string, key: string) =>
    req<void>(`/api/v1/artefacts/${encodeURIComponent(id)}/templates/${encodeURIComponent(key)}`, { method: 'DELETE' }),
  /** Resolves a slug the caller may open (anonymous callers: active public links only); 404 otherwise. */
  resolveSlug: (slug: string) => req<{ id: string }>(`/api/v1/slugs/${encodeURIComponent(slug)}`),
  /** Owner-only daily view counts, oldest day first. */
  getViews: (id: string, days = 30) =>
    req<ViewStats>(`/api/v1/artefacts/${encodeURIComponent(id)}/views?days=${encodeURIComponent(String(days))}`),

  listComments: (id: string) => req<CommentItem[]>(`/api/v1/artefacts/${encodeURIComponent(id)}/comments`),
  addComment: (id: string, body: string, anchor?: string, anchor_data?: CommentAnchor | null, mentions?: string[], page?: string) =>
    req<CommentItem>(`/api/v1/artefacts/${encodeURIComponent(id)}/comments`, {
      method: 'POST',
      body: JSON.stringify({
        body,
        anchor,
        anchor_data: anchor_data || undefined,
        mentions: mentions?.length ? mentions : undefined,
        page: page || undefined,
      }),
    }),
  addChangeRequest: (
    id: string,
    body: string,
    opts: { anchor?: string; anchor_data?: CommentAnchor | null; mentions?: string[]; page?: string; assignee?: string } = {},
  ) =>
    req<CommentItem>(`/api/v1/artefacts/${encodeURIComponent(id)}/comments`, {
      method: 'POST',
      body: JSON.stringify({
        kind: 'request',
        body,
        anchor: opts.anchor,
        anchor_data: opts.anchor_data || undefined,
        mentions: opts.mentions?.length ? opts.mentions : undefined,
        page: opts.page || undefined,
        assignee: opts.assignee || undefined,
      }),
    }),
  requestAction: (
    id: string,
    commentId: string,
    action: 'claim' | 'complete' | 'decline' | 'reopen' | 'withdraw',
    payload?: { resolved_version?: number; reason?: string },
  ) =>
    req<CommentItem>(`/api/v1/artefacts/${encodeURIComponent(id)}/comments/${encodeURIComponent(commentId)}/request/${encodeURIComponent(action)}`, {
      method: 'POST',
      body: payload ? JSON.stringify(payload) : undefined,
    }),
  assignRequest: (id: string, commentId: string, assignee: string) =>
    req<CommentItem>(`/api/v1/artefacts/${encodeURIComponent(id)}/comments/${encodeURIComponent(commentId)}/request`, {
      method: 'PATCH',
      body: JSON.stringify({ assignee }),
    }),
  replyComment: (id: string, commentId: string, body: string, mentions?: string[]) =>
    req<CommentItem>(`/api/v1/artefacts/${encodeURIComponent(id)}/comments/${encodeURIComponent(commentId)}/replies`, {
      method: 'POST',
      body: JSON.stringify({ body, mentions: mentions?.length ? mentions : undefined }),
    }),
  setReaction: (id: string, commentId: string, emoji: string, active: boolean) =>
    req<{ reactions: Reaction[] }>(`/api/v1/artefacts/${encodeURIComponent(id)}/comments/${encodeURIComponent(commentId)}/reactions`, {
      method: 'PUT',
      body: JSON.stringify({ emoji, active }),
    }),
  assigneeCandidates: (id: string, q: string) =>
    req<AssigneeCandidate[]>(`/api/v1/artefacts/${encodeURIComponent(id)}/assignee-candidates?q=${encodeURIComponent(q)}`),
  mentionCandidates: (id: string, q: string) =>
    req<Mention[]>(`/api/v1/artefacts/${encodeURIComponent(id)}/mention-candidates?q=${encodeURIComponent(q)}`),
  listEvents: (id: string, before?: string) => {
    const q = new URLSearchParams({ limit: '50' });
    if (before) q.set('before', before);
    return req<EventPage>(`/api/v1/artefacts/${encodeURIComponent(id)}/events?${q.toString()}`);
  },
  getWatch: (id: string) => req<{ watching: boolean }>(`/api/v1/artefacts/${encodeURIComponent(id)}/watch`),
  setWatch: (id: string, watching: boolean) =>
    req<{ watching: boolean }>(`/api/v1/artefacts/${encodeURIComponent(id)}/watch`, { method: 'PUT', body: JSON.stringify({ watching }) }),

  adminStats: () => req<AdminStats>('/api/v1/admin/stats'),
  adminConfig: () => req<{ version: string; settings: AdminSetting[] }>('/api/v1/admin/config'),
  adminTemplates: () => req<{ items: AdminTemplate[] }>('/api/v1/admin/templates'),
  adminCreateTemplate: (input: CreateTemplateInput) =>
    req<AdminTemplate>('/api/v1/admin/templates', { method: 'POST', body: JSON.stringify(input) }),
  adminSetTemplateEnabled: (key: string, enabled: boolean) =>
    req<void>(`/api/v1/admin/templates/${encodeURIComponent(key)}`, { method: 'PATCH', body: JSON.stringify({ enabled }) }),
  /** Replaces the files of an administrator template from a base64 zip archive or an artefact the admin can edit. */
  adminReplaceTemplateFiles: (key: string, source: { archive: string } | { artefact_id: string }) =>
    req<AdminTemplate>(`/api/v1/admin/templates/${encodeURIComponent(key)}/files`, { method: 'PUT', body: JSON.stringify(source) }),
  adminDeleteTemplate: (key: string) => req<void>(`/api/v1/admin/templates/${encodeURIComponent(key)}`, { method: 'DELETE' }),
  adminGetPublicAccess: () => req<AdminPublicAccess>('/api/v1/admin/public-access'),
  adminPublicAccessImpact: (mode: PublicAccessMode) =>
    req<AdminPublicAccessImpact>(`/api/v1/admin/public-access/impact?mode=${encodeURIComponent(mode)}`),
  adminSetPublicAccess: (input: AdminPublicAccess) =>
    req<AdminPublicAccess>('/api/v1/admin/public-access', { method: 'PUT', body: JSON.stringify(input) }),
  adminListUsers: (opts: { q?: string; cursor?: string; limit?: number } = {}) => {
    const params = new URLSearchParams();
    if (opts.q) params.set('q', opts.q);
    if (opts.cursor) params.set('cursor', opts.cursor);
    if (opts.limit) params.set('limit', String(opts.limit));
    const qs = params.toString();
    return req<AdminUserPage>(`/api/v1/admin/users${qs ? `?${qs}` : ''}`);
  },
  adminSetUserQuota: (id: string, max_bytes: number) =>
    req<AdminUser>(`/api/v1/admin/users/${encodeURIComponent(id)}/quota`, { method: 'PUT', body: JSON.stringify({ max_bytes }) }),
  adminClearUserQuota: (id: string) =>
    req<AdminUser>(`/api/v1/admin/users/${encodeURIComponent(id)}/quota`, { method: 'DELETE' }),
  myUsage: () => req<MyUsage>('/api/v1/me/usage'),
  myPublicAccess: () => req<MyPublicAccess>('/api/v1/me/public-access'),
  adminAudit: (before?: string) =>
    req<{ items: AuditEntry[] }>(`/api/v1/admin/audit?limit=50${before ? `&before=${encodeURIComponent(before)}` : ''}`),

  listNotifications: (unreadOnly = false, limit?: number) => {
    const q = new URLSearchParams();
    if (unreadOnly) q.set('unread', 'true');
    if (limit) q.set('limit', String(limit));
    const qs = q.toString();
    return req<NotificationInbox>(`/api/v1/notifications${qs ? `?${qs}` : ''}`);
  },
  markNotificationsRead: (ids: string[] = []) =>
    req<void>('/api/v1/notifications/read', { method: 'POST', body: JSON.stringify({ ids }) }),
  getWebhook: () => req<WebhookSettings>('/api/v1/notifications/webhook'),
  setWebhook: (url: string) =>
    req<WebhookSettings>('/api/v1/notifications/webhook', { method: 'PUT', body: JSON.stringify({ url }) }),
  deleteWebhook: () => req<void>('/api/v1/notifications/webhook', { method: 'DELETE' }),
  resolveComment: (id: string, commentId: string, resolved: boolean) =>
    req<CommentItem>(`/api/v1/artefacts/${encodeURIComponent(id)}/comments/${encodeURIComponent(commentId)}`, {
      method: 'PATCH',
      body: JSON.stringify({ resolved }),
    }),
  deleteComment: (id: string, commentId: string) =>
    req<void>(`/api/v1/artefacts/${encodeURIComponent(id)}/comments/${encodeURIComponent(commentId)}`, { method: 'DELETE' }),

  enableDocDB: (id: string, max_size_bytes?: number) =>
    req<ArtefactSummary>(`/api/v1/artefacts/${encodeURIComponent(id)}/db/enable`, { method: 'POST', body: JSON.stringify({ max_size_bytes }) }),
  docDBStats: (id: string) => req<DocDBStats>(`/api/v1/artefacts/${encodeURIComponent(id)}/db/stats`),
  setVisitorUploads: (id: string, enabled: boolean) =>
    req<{ uploads_enabled: boolean }>(`/api/v1/artefacts/${encodeURIComponent(id)}/visitor-uploads`, {
      method: 'PUT',
      body: JSON.stringify({ enabled }),
    }),
  getFileRules: (id: string) => req<FileRules>(`/api/v1/artefacts/${encodeURIComponent(id)}/visitor-files/rules`),
  setFileRules: (id: string, rules: FileRules) =>
    req<FileRules>(`/api/v1/artefacts/${encodeURIComponent(id)}/visitor-files/rules`, { method: 'PUT', body: JSON.stringify(rules) }),
  visitorFileBuckets: (id: string) =>
    req<VisitorFileBucket[]>(`/api/v1/artefacts/${encodeURIComponent(id)}/visitor-files/buckets`),
  listVisitorFiles: (id: string, bucket: string, limit = 50, offset = 0) =>
    req<VisitorFileList>(
      `/api/v1/artefacts/${encodeURIComponent(id)}/visitor-files?${new URLSearchParams({ bucket, limit: String(limit), offset: String(offset) })}`,
    ),
  deleteVisitorFile: (id: string, fileId: string) =>
    req<void>(`/api/v1/artefacts/${encodeURIComponent(id)}/visitor-files/${encodeURIComponent(fileId)}`, { method: 'DELETE' }),
  getDocDBRules: (id: string) => req<DocDBRules>(`/api/v1/artefacts/${encodeURIComponent(id)}/db/rules`),
  setDocDBRules: (id: string, rules: DocDBRules) =>
    req<DocDBRules>(`/api/v1/artefacts/${encodeURIComponent(id)}/db/rules`, { method: 'PUT', body: JSON.stringify(rules) }),
  listDocs: (id: string, collection: string) =>
    req<DocumentItem[]>(`/api/v1/artefacts/${encodeURIComponent(id)}/db/collections/${encodeURIComponent(collection)}/documents`),
  queryDocs: (id: string, collection: string, spec: DocDBQueryRequest) =>
    req<DocDBQueryResponse>(`/api/v1/artefacts/${encodeURIComponent(id)}/db/collections/${encodeURIComponent(collection)}/query`, {
      method: 'POST',
      body: JSON.stringify(spec),
    }),
  putDoc: (id: string, collection: string, docId: string, data: Record<string, unknown>) =>
    req<DocumentItem>(`/api/v1/artefacts/${encodeURIComponent(id)}/db/collections/${encodeURIComponent(collection)}/documents/${encodeURIComponent(docId)}`, {
      method: 'PUT',
      body: JSON.stringify({ data }),
    }),
  deleteDoc: (id: string, collection: string, docId: string) =>
    req<void>(`/api/v1/artefacts/${encodeURIComponent(id)}/db/collections/${encodeURIComponent(collection)}/documents/${encodeURIComponent(docId)}`, {
      method: 'DELETE',
    }),
};
