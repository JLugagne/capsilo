// Package v1 defines the public HTTP v1 JSON contracts for the artefacts context.
package v1

import (
	"encoding/json"
	"time"
)

type Folder struct {
	ID        string  `json:"id"`
	ParentID  *string `json:"parent_id,omitempty"`
	Name      string  `json:"name"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
}

type CreateFolderRequest struct {
	ParentID *string `json:"parent_id,omitempty"`
	Name     string  `json:"name"`
}

type UpdateFolderRequest struct {
	Name       string  `json:"name,omitempty"`
	ParentID   *string `json:"parent_id,omitempty"`
	MoveParent bool    `json:"move_parent,omitempty"`
}

type FileInput struct {
	Path          string `json:"path"`
	MIMEType      string `json:"mime_type,omitempty"`
	Content       string `json:"content,omitempty"`
	ContentBase64 string `json:"content_base64,omitempty"`
}

type FileOutput struct {
	Path          string `json:"path"`
	MIMEType      string `json:"mime_type"`
	SizeBytes     int64  `json:"size_bytes"`
	SHA256        string `json:"sha256"`
	IsBinary      bool   `json:"is_binary"`
	Content       string `json:"content,omitempty"`
	ContentBase64 string `json:"content_base64,omitempty"`
	// GeneratedFrom is set on files derived by the publish-time TSX/JSX/TS build: the
	// source path. Such files are read-only and rebuilt on every publish.
	GeneratedFrom string `json:"generated_from,omitempty"`
}

type ArtefactSummary struct {
	ID             string  `json:"id"`
	OwnerID        string  `json:"owner_id"`
	FolderID       *string `json:"folder_id,omitempty"`
	Kind           string  `json:"kind"` // "code", "document", "presentation"
	Title          string  `json:"title"`
	Description    string  `json:"description"`
	EntryFile      string  `json:"entry_file"`
	CurrentVersion int     `json:"current_version"`
	DBEnabled      bool    `json:"db_enabled"`
	DBMaxSizeBytes int64   `json:"db_max_size_bytes"`
	// UploadsEnabled lets signed-in contributors upload visitor files (/_r/{id}/_files/*).
	UploadsEnabled bool   `json:"uploads_enabled"`
	PublicAccess   string `json:"public_access"` // "none", "read", "contribute" (in force now: "none" once expired)
	// PublicAccessConfigured is the level the owner set (owners only, omitted otherwise).
	// It differs from PublicAccess when an administrator caps or turns off public links.
	PublicAccessConfigured string `json:"public_access_configured,omitempty"`
	// PublicAccessExpiresAt is when anonymous access lapses (RFC 3339), omitted when it never does.
	PublicAccessExpiresAt *string `json:"public_access_expires_at,omitempty"`
	OrgAccess             string  `json:"org_access"` // "none", "read", "contribute"
	// PublicPassword reports whether anonymous visitors must enter the link password.
	// The password and its hash are never returned.
	PublicPassword bool `json:"public_password"`
	// Slug is the vanity name (/a/<slug> in the app), omitted when none is set.
	Slug string `json:"slug,omitempty"`
	// AllowRemix lets readers fork the artefact (editors and owners always can).
	AllowRemix bool `json:"allow_remix"`
	// ForkedFrom is the source artefact ID, omitted for originals.
	ForkedFrom *string `json:"forked_from,omitempty"`
	Role       string  `json:"role"`
	RenderURL  string  `json:"render_url"`
	CreatedAt  string  `json:"created_at"`
	UpdatedAt  string  `json:"updated_at"`
	// Origin is only sent to owners and editors, when one is recorded.
	Origin *Origin `json:"origin,omitempty"`
}

// Origin says where an artefact or version came from. Source (web, mcp, upload,
// example) is set by the server; the other fields are declared by the client.
type Origin struct {
	Source     string `json:"source,omitempty"`
	Project    string `json:"project,omitempty"`
	Repository string `json:"repository,omitempty"`
	Branch     string `json:"branch,omitempty"`
	Commit     string `json:"commit,omitempty"`
	Request    string `json:"request,omitempty"`
	LocalPath  string `json:"local_path,omitempty"`
}

// Page is one page of an artefact version. Dir is empty for the root page and
// pages/<slug> otherwise; the page renders from <render_url>/<dir>/.
type Page struct {
	Slug      string `json:"slug"`
	Title     string `json:"title"`
	Kind      string `json:"kind"`
	Dir       string `json:"dir"`
	EntryFile string `json:"entry_file"`
	Template  string `json:"template,omitempty"`
}

// PageInput adds a page from a template, or from Files (paths relative to the page
// directory). An empty Slug is derived from Title.
type PageInput struct {
	Slug      string      `json:"slug,omitempty"`
	Title     string      `json:"title"`
	Kind      string      `json:"kind,omitempty"`
	EntryFile string      `json:"entry_file,omitempty"`
	Template  string      `json:"template,omitempty"`
	Files     []FileInput `json:"files,omitempty"`
}

type AddPageRequest struct {
	PageInput
	Message string `json:"message,omitempty"`
}

// UpdatePageRequest changes a page; omitted fields keep their value.
type UpdatePageRequest struct {
	Title     *string `json:"title,omitempty"`
	Kind      *string `json:"kind,omitempty"`
	EntryFile *string `json:"entry_file,omitempty"`
	Message   string  `json:"message,omitempty"`
}

type ReorderPagesRequest struct {
	Slugs   []string `json:"slugs"`
	Message string   `json:"message,omitempty"`
}

type Project struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type ProjectList struct {
	Projects []Project `json:"projects"`
}

// SnippetSegment is a piece of a search snippet: plain text to render as text (never
// as HTML), Match marking the words that matched the query.
type SnippetSegment struct {
	Text  string `json:"text"`
	Match bool   `json:"match,omitempty"`
}

// SearchResult is an artefact matching a full-text search, best rank first.
type SearchResult struct {
	Artefact ArtefactSummary  `json:"artefact"`
	Rank     float64          `json:"rank"`
	Snippet  []SnippetSegment `json:"snippet"`
}

// SearchResults is one page of GET /api/v1/search; pass NextCursor as cursor for
// the next page (omitted on the last one).
type SearchResults struct {
	Results    []SearchResult `json:"results"`
	NextCursor string         `json:"next_cursor,omitempty"`
}

// TrashItem is an artefact in its owner's trash; it is deleted for good at PurgeAt (RFC 3339).
type TrashItem struct {
	Artefact  ArtefactSummary `json:"artefact"`
	DeletedAt string          `json:"deleted_at"`
	PurgeAt   string          `json:"purge_at"`
}

// EmptyTrashResponse reports how many artefacts DELETE /api/v1/trash purged for good.
type EmptyTrashResponse struct {
	Purged int `json:"purged"`
}

type Version struct {
	ID             string `json:"id"`
	VersionNum     int    `json:"version"`
	Message        string `json:"message"`
	CreatedBy      string `json:"created_by"`
	TotalSizeBytes int64  `json:"total_size_bytes"`
	FileCount      int    `json:"file_count"`
	Label          string `json:"label"`
	CreatedAt      string `json:"created_at"`
	// Origin is only sent to owners and editors, when one is recorded.
	Origin *Origin `json:"origin,omitempty"`
}

// LabelVersionRequest names a version; an empty label clears it (at most 80 characters).
type LabelVersionRequest struct {
	Label *string `json:"label"`
}

// DiffLine is one line of a hunk. Kind is context, add or delete; Text is raw file
// content that clients must render as text.
type DiffLine struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

type DiffHunk struct {
	FromLine  int        `json:"from_line"`
	FromCount int        `json:"from_count"`
	ToLine    int        `json:"to_line"`
	ToCount   int        `json:"to_count"`
	Lines     []DiffLine `json:"lines"`
}

// FileDiff lists one changed file. Status is added, removed, modified or binary_changed.
type FileDiff struct {
	Path      string     `json:"path"`
	Status    string     `json:"status"`
	Binary    bool       `json:"binary"`
	TooLarge  bool       `json:"too_large"`
	Additions int        `json:"additions"`
	Deletions int        `json:"deletions"`
	Truncated bool       `json:"truncated"`
	Hunks     []DiffHunk `json:"hunks"`
}

// VersionDiff is the response of GET /artefacts/{id}/versions/{from}/diff/{to}.
// Truncated is set when the size or line caps were hit.
type VersionDiff struct {
	From      int        `json:"from"`
	To        int        `json:"to"`
	Files     []FileDiff `json:"files"`
	Unchanged int        `json:"unchanged"`
	Truncated bool       `json:"truncated"`
}

// TemplateConflict is a file the artefact and its template both changed. Kind is
// both_changed, deleted_locally, added_both, removed_in_template or entry_file_removed;
// Diff goes from the artefact file to the template rendering, as text. Resolvable is
// false for entry_file_removed: the entry file is always kept and a "template"
// resolution is refused.
type TemplateConflict struct {
	Path       string   `json:"path"`
	Kind       string   `json:"kind"`
	Resolvable bool     `json:"resolvable"`
	Diff       FileDiff `json:"diff"`
}

// TemplateDefaultRule reports a template whose default DocumentDB policy differs from
// the artefact's; an upgrade never changes it.
type TemplateDefaultRule struct {
	Current  string `json:"current"`
	Template string `json:"template"`
}

// TemplatePageUpdate reports one page created from a template. Page is "" for the root
// page; Status is up_to_date, update_available or template_unavailable. Paths are
// bundle paths; rules_added are DocumentDB collections (page prefix included).
// default_rule and db_expected are information only: an upgrade never changes the
// default policy nor enables the DocumentDB.
type TemplatePageUpdate struct {
	Page          string               `json:"page"`
	TemplateKey   string               `json:"template_key"`
	TemplateLabel string               `json:"template_label"`
	Status        string               `json:"status"`
	Added         []string             `json:"added"`
	Replaced      []string             `json:"replaced"`
	Removed       []string             `json:"removed"`
	RulesAdded    []string             `json:"rules_added"`
	Conflicts     []TemplateConflict   `json:"conflicts"`
	DefaultRule   *TemplateDefaultRule `json:"default_rule,omitempty"`
	DBExpected    bool                 `json:"db_expected"`
}

// TemplateUpdate is the response of GET /artefacts/{id}/template-update. Version is the
// version the report was computed on: send it back as expected_version.
type TemplateUpdate struct {
	Available bool                 `json:"available"`
	Version   int                  `json:"version"`
	Pages     []TemplatePageUpdate `json:"pages"`
	Truncated bool                 `json:"truncated"`
}

// ApplyTemplateUpdateRequest maps a page ("" = root) to its conflicting bundle paths,
// each "mine" (the default) or "template".
type ApplyTemplateUpdateRequest struct {
	ExpectedVersion int                          `json:"expected_version"`
	Resolutions     map[string]map[string]string `json:"resolutions,omitempty"`
}

type ArtefactDetail struct {
	Artefact ArtefactSummary `json:"artefact"`
	Version  Version         `json:"version"`
	Files    []FileOutput    `json:"files"`
	Pages    []Page          `json:"pages"`
	Warnings []FileWarning   `json:"warnings,omitempty"`
}

// FileWarning is a non-blocking problem found in a bundle on write: ABSOLUTE_PATH,
// MISSING_FILE, EXTERNAL_RESOURCE or FRAME_BLOCKED.
type FileWarning struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Ref     string `json:"ref"`
	Message string `json:"message"`
}

type CreateArtefactRequest struct {
	Kind           string      `json:"kind,omitempty"` // "code" (default), "document", "presentation"
	Title          string      `json:"title"`
	Description    string      `json:"description,omitempty"`
	FolderID       *string     `json:"folder_id,omitempty"`
	EntryFile      string      `json:"entry_file,omitempty"`
	DBEnabled      bool        `json:"db_enabled,omitempty"`
	DBMaxSizeBytes *int64      `json:"db_max_size_bytes,omitempty"`
	Message        string      `json:"message,omitempty"`
	Files          []FileInput `json:"files"`
	// Template creates the artefact from a catalogue template (GET /api/v1/templates)
	// instead of Files, which must then be empty; Kind and EntryFile come from the
	// template and DBEnabled is applied as sent.
	Template string `json:"template,omitempty"`
	// Pages adds pages under pages/<slug>/; with no Files the artefact has no root page.
	Pages []PageInput `json:"pages,omitempty"`
	// Project labels the artefact origin.
	Project string `json:"project,omitempty"`
}

// Template describes a starter template of the catalogue.
type Template struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Badge       string   `json:"badge,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Kind        string   `json:"kind"`
	EntryFile   string   `json:"entry_file"`
	DBEnabled   bool     `json:"db_enabled"`
	Files       []string `json:"files"`
	// Scope is "builtin", "admin", "org" (published by a user for the organisation) or
	// "group" (published by a user for GroupName).
	Scope     string `json:"scope"`
	GroupName string `json:"group_name,omitempty"`
}

// ExamplesResponse is returned by POST /api/v1/examples/ensure and POST
// /api/v1/examples. Seeded is set by ensure only, when this call performed the
// once-only automatic seeding. FolderID is empty when nothing was added. Restored
// counts the examples moved from the root back into the folder (add only). Failed
// lists the template keys whose example could not be created.
type ExamplesResponse struct {
	Seeded   bool     `json:"seeded"`
	FolderID string   `json:"folder_id,omitempty"`
	Added    int      `json:"added"`
	Restored int      `json:"restored"`
	Failed   []string `json:"failed"`
}

// PublishTemplateRequest publishes the current version of an artefact as a template
// for the organisation (scope "org") or one of the caller's groups (scope "group" with
// group_name). Empty label and description default to the artefact's.
type PublishTemplateRequest struct {
	Scope       string `json:"scope"`
	GroupName   string `json:"group_name,omitempty"`
	Label       string `json:"label,omitempty"`
	Description string `json:"description,omitempty"`
}

// PublishedTemplate is a template published from an artefact, as its owner sees it.
type PublishedTemplate struct {
	Key         string   `json:"key"`
	Scope       string   `json:"scope"`
	GroupName   string   `json:"group_name,omitempty"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Enabled     bool     `json:"enabled"`
	Files       []string `json:"files"`
	SizeBytes   int64    `json:"size_bytes"`
	PublishedAt string   `json:"published_at"`
	// UpdatedAt is the last "Update publication", absent when never updated.
	UpdatedAt string `json:"updated_at,omitempty"`
}

type UpdateMetadataRequest struct {
	Title          string  `json:"title,omitempty"`
	Description    string  `json:"description,omitempty"`
	FolderID       *string `json:"folder_id,omitempty"`
	EntryFile      string  `json:"entry_file,omitempty"`
	DBMaxSizeBytes *int64  `json:"db_max_size_bytes,omitempty"`
	AllowRemix     *bool   `json:"allow_remix,omitempty"`
	// Project replaces the project label of the origin; "" clears it.
	Project *string `json:"project,omitempty"`
}

// ForkRequest creates a copy of the artefact in the caller's root folder.
type ForkRequest struct {
	Title string `json:"title,omitempty"`
}

type PublishVersionRequest struct {
	Mode        string      `json:"mode,omitempty"` // "replace" or "patch"
	Message     string      `json:"message,omitempty"`
	Files       []FileInput `json:"files"`
	DeletePaths []string    `json:"delete_paths,omitempty"`
	// ExpectedVersion, when positive, must be the current version (409 STALE_VERSION).
	ExpectedVersion int `json:"expected_version,omitempty"`
}

type RollbackVersionRequest struct {
	TargetVersion int    `json:"target_version"`
	Message       string `json:"message,omitempty"`
}

// RenderTicketResponse carries a single-use render ticket. Version is set for a ticket
// pinned to one version (always role read).
type RenderTicketResponse struct {
	Ticket      string `json:"ticket"`
	CallbackURL string `json:"callback_url"`
	RenderURL   string `json:"render_url"`
	Role        string `json:"role"`
	Version     int    `json:"version,omitempty"`
	ExpiresAt   string `json:"expires_at"`
}

type Share struct {
	ID             string `json:"id"`
	ArtefactID     string `json:"artefact_id"`
	PrincipalType  string `json:"principal_type"`
	PrincipalID    string `json:"principal_id"`
	PrincipalLabel string `json:"principal_label"`
	Role           string `json:"role"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
}

// ShareCandidate is an autocomplete suggestion for the share dialog.
type ShareCandidate struct {
	PrincipalType string `json:"principal_type"` // "user" or "group"
	Principal     string `json:"principal"`      // value to send as `principal` to PUT /shares
	Label         string `json:"label"`          // display name
	Detail        string `json:"detail"`         // secondary text, may be empty
}

type SetShareRequest struct {
	PrincipalType string `json:"principal_type"` // "user" or "group"
	Principal     string `json:"principal"`      // user email/UUID or SSO/SAML group name
	Role          string `json:"role"`           // "read", "contribute", "editor", "owner"
}

// SetPublicPasswordRequest sets the public link password (10 to 128 characters). Only
// its argon2id hash is stored.
type SetPublicPasswordRequest struct {
	Password string `json:"password"`
}

// SetSlugRequest sets the vanity slug of an artefact: 3 to 64 lowercase letters, digits
// or '-', not shaped like a UUID and not reserved.
type SetSlugRequest struct {
	Slug string `json:"slug"`
}

// SlugResolution is the artefact a slug resolves to for the caller.
type SlugResolution struct {
	ID string `json:"id"`
}

// DailyViews is the number of successful render exchanges on one UTC day (YYYY-MM-DD).
type DailyViews struct {
	Day   string `json:"day"`
	Views int64  `json:"views"`
}

// ViewStats is an owner-only daily view series, oldest day first. No viewer data exists.
type ViewStats struct {
	Days  []DailyViews `json:"days"`
	Total int64        `json:"total"`
}

type SetPublicAccessRequest struct {
	PublicAccess string `json:"public_access"` // "none", "read", "contribute" (anonymous link)
	OrgAccess    string `json:"org_access"`    // "none", "read", "contribute" (all SSO users)
	// PublicAccessExpiresAt optionally ends anonymous access. Public contribute defaults to
	// 24h and allows at most 30 days; public read never expires unless set (max 365 days).
	PublicAccessExpiresAt *time.Time `json:"public_access_expires_at,omitempty"`
	// ConfirmAnonymousWrite must be true to set public_access=contribute: anyone with the
	// link could then write to the artefact's DocumentDB without signing in.
	ConfirmAnonymousWrite bool `json:"confirm_anonymous_write,omitempty"`
}

// SetPublicAccessResponse is the updated artefact plus what it now exposes publicly.
type SetPublicAccessResponse struct {
	ArtefactSummary
	Warnings []string `json:"warnings,omitempty"`
}

type EnableDocDBRequest struct {
	MaxSizeBytes *int64 `json:"max_size_bytes,omitempty"`
}

type CollectionStat struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

type DocDBStats struct {
	ArtefactID   string           `json:"artefact_id"`
	SchemaName   string           `json:"schema_name"`
	UsedBytes    int64            `json:"used_bytes"`
	MaxSizeBytes int64            `json:"max_size_bytes"`
	Collections  []CollectionStat `json:"collections"`
}

type Document struct {
	Collection string          `json:"collection"`
	ID         string          `json:"id"`
	Data       json.RawMessage `json:"data"`
	Version    int             `json:"version"`
	Mine       bool            `json:"mine"`
	CreatedBy  string          `json:"created_by,omitempty"`
	CreatedAt  string          `json:"created_at"`
	UpdatedAt  string          `json:"updated_at"`
}

// DocDBRules maps collections to access policies: open, owner_write, append_only,
// read_own or editor_only. Default applies to collections without an entry.
type DocDBRules struct {
	Default     string            `json:"default"`
	Collections map[string]string `json:"collections"`
}

type PutDocumentRequest struct {
	Data            json.RawMessage `json:"data"`
	ExpectedVersion *int            `json:"expected_version,omitempty"`
}

type QuerySortField struct {
	Field string `json:"field"`
	Dir   string `json:"dir,omitempty"`  // "asc" | "desc"
	Type  string `json:"type,omitempty"` // "text" | "number" | "boolean" | "date"
}

type QueryDocumentsRequest struct {
	Where  json.RawMessage  `json:"where,omitempty"`
	Sort   []QuerySortField `json:"sort,omitempty"`
	Limit  int              `json:"limit,omitempty"`
	Offset int              `json:"offset,omitempty"`
}

type QueryDocumentsResponse struct {
	Items []Document `json:"items"`
	Total int64      `json:"total"`
}

type CommentAnchor struct {
	Kind       string   `json:"kind"`                  // "text" | "element" | "slide"
	Quote      string   `json:"quote,omitempty"`       // selected word or sentence
	Prefix     string   `json:"prefix,omitempty"`      // surrounding text before quote
	Suffix     string   `json:"suffix,omitempty"`      // surrounding text after quote
	Selector   string   `json:"selector,omitempty"`    // CSS selector for targeted HTML element
	Tag        string   `json:"tag,omitempty"`         // HTML tag name
	XPct       *float64 `json:"x_pct,omitempty"`       // relative X % (0..100)
	YPct       *float64 `json:"y_pct,omitempty"`       // relative Y % (0..100)
	SlideID    string   `json:"slide_id,omitempty"`    // presentation slide ID
	SlideIndex *int     `json:"slide_index,omitempty"` // 0-based slide index
}

type Comment struct {
	ID         string `json:"id"`
	ArtefactID string `json:"artefact_id"`
	AuthorID   string `json:"author_id"`
	// ParentID is the thread root of a reply, omitted on thread roots.
	ParentID    *string        `json:"parent_id,omitempty"`
	AuthorEmail string         `json:"author_email"`
	AuthorName  string         `json:"author_name"`
	Body        string         `json:"body"`
	Anchor      string         `json:"anchor,omitempty"`
	AnchorData  *CommentAnchor `json:"anchor_data,omitempty"`
	Resolved    bool           `json:"resolved"`
	ResolvedBy  *string        `json:"resolved_by,omitempty"`
	ResolvedAt  *string        `json:"resolved_at,omitempty"`
	CreatedAt   string         `json:"created_at"`
	UpdatedAt   string         `json:"updated_at"`
	// Page is the slug of the page the comment is about; empty for the root page.
	Page string `json:"page,omitempty"`
	// Mentions are the users notified by the comment (display names only).
	Mentions  []Mention  `json:"mentions"`
	Reactions []Reaction `json:"reactions"`
	// Kind is "comment" or "request"; only thread roots can be requests.
	Kind string `json:"kind"`
	// Request is set when Kind is "request".
	Request *ChangeRequest `json:"request,omitempty"`
}

// ChangeRequest is the state of a change request thread root. Status is open, in_progress,
// done or declined; a request withdrawn by its author is declined with the reason
// "Withdrawn by the author". Assignee is "any_agent" or a user ID. Claims never expire.
// Every string is plain text that clients must render as text.
type ChangeRequest struct {
	Status          string  `json:"status"`
	Assignee        string  `json:"assignee"`
	AssigneeName    string  `json:"assignee_name,omitempty"`
	ClaimedBy       *string `json:"claimed_by,omitempty"`
	ClaimedByName   string  `json:"claimed_by_name,omitempty"`
	ClaimedAt       *string `json:"claimed_at,omitempty"`
	ResolvedVersion *int    `json:"resolved_version,omitempty"`
	StatusReason    string  `json:"status_reason,omitempty"`
}

// CompleteRequestRequest closes a change request as done in an existing version.
type CompleteRequestRequest struct {
	ResolvedVersion int `json:"resolved_version"`
}

// DeclineRequestRequest closes a change request as declined; Reason is required.
type DeclineRequestRequest struct {
	Reason string `json:"reason"`
}

// AssignRequestRequest sets the assignee: "any_agent", a user ID or an email of a user
// who can edit the artefact (else 400 INVALID_ASSIGNEE).
type AssignRequestRequest struct {
	Assignee string `json:"assignee"`
}

type Mention struct {
	UserID      string `json:"user_id"`
	DisplayName string `json:"display_name"`
}

// Reaction aggregates one emoji on a comment; Mine is true when the caller reacted.
type Reaction struct {
	Emoji string `json:"emoji"`
	Count int    `json:"count"`
	Mine  bool   `json:"mine"`
}

// SetReactionRequest adds (active) or removes one of 👍 ❤️ 🎉 😄 😕 👀.
type SetReactionRequest struct {
	Emoji  string `json:"emoji"`
	Active bool   `json:"active"`
}

type ReactionsResponse struct {
	Reactions []Reaction `json:"reactions"`
}

// MentionCandidate is a user who can read the artefact; emails are never returned.
type MentionCandidate struct {
	UserID      string `json:"user_id"`
	DisplayName string `json:"display_name"`
}

// AssigneeCandidate is a user who can edit the artefact, offered to editors for
// assigning a change request. Only editors and owners can list them.
type AssigneeCandidate struct {
	UserID      string `json:"user_id"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
}

// Notification is an inbox entry. Count merges events of the same kind on the same
// artefact that happened less than a minute apart.
type Notification struct {
	ID            string  `json:"id"`
	ArtefactID    string  `json:"artefact_id"`
	ArtefactTitle string  `json:"artefact_title"`
	Kind          string  `json:"kind"`
	ActorName     string  `json:"actor_name,omitempty"`
	Excerpt       string  `json:"excerpt,omitempty"`
	CommentID     *string `json:"comment_id,omitempty"`
	Version       int     `json:"version,omitempty"`
	Count         int     `json:"count"`
	Summary       string  `json:"summary"`
	CreatedAt     string  `json:"created_at"`
	UpdatedAt     string  `json:"updated_at"`
	Read          bool    `json:"read"`
}

// Event is one entry of an artefact's owner-only event log. Every string is plain text
// that clients must render as text, never as HTML. ActorID is empty for anonymous actors.
type Event struct {
	ID        string            `json:"id"`
	Action    string            `json:"action"`
	ActorID   string            `json:"actor_id,omitempty"`
	ActorName string            `json:"actor_name"`
	Details   map[string]string `json:"details"`
	CreatedAt string            `json:"created_at"`
}

// EventPage lists events newest first; pass NextBefore as ?before= for the next page.
type EventPage struct {
	Items      []Event `json:"items"`
	NextBefore string  `json:"next_before,omitempty"`
}

type NotificationInbox struct {
	Items  []Notification `json:"items"`
	Unread int            `json:"unread"`
}

// MarkNotificationsReadRequest marks ids, or every unread entry when ids is empty.
type MarkNotificationsReadRequest struct {
	IDs []string `json:"ids"`
}

type WatchState struct {
	Watching bool `json:"watching"`
}

type Webhook struct {
	URL            string  `json:"url"`
	LastError      string  `json:"last_error,omitempty"`
	LastDeliveryAt *string `json:"last_delivery_at,omitempty"`
}

// WebhookSettings: Enabled is false when the administrator allowed no webhook host.
type WebhookSettings struct {
	Enabled      bool     `json:"enabled"`
	AllowedHosts []string `json:"allowed_hosts"`
	Webhook      *Webhook `json:"webhook,omitempty"`
}

type SetWebhookRequest struct {
	URL string `json:"url"`
}

// ReplyCommentRequest answers a thread root; threads are one level deep.
type ReplyCommentRequest struct {
	Body string `json:"body"`
	// Mentions are user IDs or emails to notify; users without access are ignored.
	Mentions []string `json:"mentions,omitempty"`
}

type CreateCommentRequest struct {
	Body       string         `json:"body"`
	Anchor     string         `json:"anchor,omitempty"`
	AnchorData *CommentAnchor `json:"anchor_data,omitempty"`
	// Page is the slug of the page the comment is about; empty for the root page.
	Page string `json:"page,omitempty"`
	// Mentions are user IDs or emails to notify; users without access are ignored.
	Mentions []string `json:"mentions,omitempty"`
	// Kind is "comment" (default) or "request" (a change request, anonymous visitors excluded).
	Kind string `json:"kind,omitempty"`
	// Assignee is for requests only: "any_agent" (default), a user ID or an email of a user
	// who can edit the artefact. Setting a user requires editor+.
	Assignee string `json:"assignee,omitempty"`
}

type ResolveCommentRequest struct {
	Resolved bool `json:"resolved"`
}

// UploadedFile describes one file of a version published through a presigned upload
// URL. Contents are never echoed back.
type UploadedFile struct {
	Path      string `json:"path"`
	MIMEType  string `json:"mime_type"`
	SizeBytes int64  `json:"size_bytes"`
	SHA256    string `json:"sha256"`
}

// UploadResponse is returned by POST /api/v1/uploads/{token}.
type UploadResponse struct {
	ArtefactID string         `json:"artefact_id"`
	Version    int            `json:"version"`
	Message    string         `json:"message,omitempty"`
	RenderURL  string         `json:"render_url"`
	AppURL     string         `json:"app_url"`
	Files      []UploadedFile `json:"files"`
	Warnings   []FileWarning  `json:"warnings,omitempty"`
}

// StorageUsage is returned by GET /api/v1/me/usage: the caller's storage usage in
// bytes against their effective quota (0: unlimited).
type StorageUsage struct {
	UsageBytes int64 `json:"usage_bytes"`
	FilesBytes int64 `json:"files_bytes"`
	DocDBBytes int64 `json:"docdb_bytes"`
	// VisitorFilesBytes counts the files visitors uploaded to the caller's artefacts; they
	// count toward UsageBytes but never block uploads.
	VisitorFilesBytes int64 `json:"visitor_files_bytes"`
	QuotaBytes        int64 `json:"quota_bytes"`
}

// SetVisitorUploadsRequest is the body of PUT /api/v1/artefacts/{id}/visitor-uploads.
type SetVisitorUploadsRequest struct {
	Enabled bool `json:"enabled"`
}

// SetDataQuotaRequest is the body of PUT /api/v1/artefacts/{id}/data-quota (owner only):
// the quota in bytes shared by the DocumentDB and the visitor files, DocumentDB on or off.
type SetDataQuotaRequest struct {
	MaxSizeBytes int64 `json:"max_size_bytes"`
}

type DataQuota struct {
	DBMaxSizeBytes int64 `json:"db_max_size_bytes"`
}

type VisitorUploads struct {
	UploadsEnabled bool `json:"uploads_enabled"`
}

// FileRules maps visitor file buckets to access policies: open, owner_write,
// append_only, read_own or editor_only. Default applies to buckets without an entry.
type FileRules struct {
	Default string            `json:"default"`
	Buckets map[string]string `json:"buckets"`
}

// VisitorFile is visitor file metadata; the bytes are only ever served from the
// artefact's own origin at <render_origin>/t/<token>/_files/<id>. CreatedBy and
// CreatedByName are sent to editors and owners only.
type VisitorFile struct {
	ID            string `json:"id"`
	Bucket        string `json:"bucket"`
	Page          string `json:"page"`
	Name          string `json:"name"`
	ContentType   string `json:"content_type"`
	Size          int64  `json:"size"`
	SHA256        string `json:"sha256"`
	Mine          bool   `json:"mine"`
	CreatedBy     string `json:"created_by,omitempty"`
	CreatedByName string `json:"created_by_name,omitempty"`
	CreatedAt     string `json:"created_at"`
}

type VisitorFileList struct {
	Items []VisitorFile `json:"items"`
	Total int64         `json:"total"`
}

type VisitorFileBucket struct {
	Bucket string `json:"bucket"`
	Policy string `json:"policy"`
	Files  int64  `json:"files"`
	Bytes  int64  `json:"bytes"`
}

// PublicAccessGrant is returned by GET /api/v1/me/public-access. MaxLevel is the
// highest public level the instance allows now; MayGrant is false when the caller may
// keep, lower or remove public links but not create or raise one.
type PublicAccessGrant struct {
	Mode     string `json:"mode"`
	MaxLevel string `json:"max_level"`
	MayGrant bool   `json:"may_grant"`
}

// RecordExportRequest is the body of POST /api/v1/artefacts/{id}/exports (read access or
// more), sent before the browser builds a PDF or PPTX export: format is "pdf" or "pptx",
// page a page slug ("" for the default page) and version a version number (0 or omitted
// for the current one).
type RecordExportRequest struct {
	Format  string `json:"format"`
	Page    string `json:"page,omitempty"`
	Version int    `json:"version,omitempty"`
}

// ExportRecord is a recorded export; filename is the download name to use.
type ExportRecord struct {
	Format   string `json:"format"`
	Page     string `json:"page"`
	Version  int    `json:"version"`
	Filename string `json:"filename"`
}
