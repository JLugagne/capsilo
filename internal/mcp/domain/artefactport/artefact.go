// Package artefactport declares the MCP context's anti-corruption port to artefacts & docdb.
package artefactport

import (
	"context"
	"encoding/json"
	"time"

	"github.com/JLugagne/capsilo/internal/mcp/domain"
)

// FilePayload carries exactly one of Content (UTF-8 text) or ContentBase64 (binary).
type FilePayload struct {
	Path          string `json:"path"`
	MIMEType      string `json:"mime_type,omitempty"`
	Content       string `json:"content,omitempty"`
	ContentBase64 string `json:"content_base64,omitempty"`
}

// Origin is the provenance an agent declares for a write. It has no source on purpose:
// the channel is always set by the bridge (mcp), never by the caller.
// TemplateUpdateApply is the input of apply_template_update.
type TemplateUpdateApply struct {
	ArtefactID      string
	ExpectedVersion int
	Resolutions     map[string]map[string]string
	Origin          Origin
}

type Origin struct {
	Project    string `json:"project,omitempty"`
	Repository string `json:"repository,omitempty"`
	Branch     string `json:"branch,omitempty"`
	Commit     string `json:"commit,omitempty"`
	Request    string `json:"request,omitempty"`
	LocalPath  string `json:"local_path,omitempty"`
}

// PageInput adds a page from a Template key, or from Files whose paths are relative to
// the page directory pages/<slug>/. An empty Slug is derived from Title.
type PageInput struct {
	Slug      string        `json:"slug,omitempty"`
	Title     string        `json:"title"`
	Kind      string        `json:"kind,omitempty"`
	EntryFile string        `json:"entry_file,omitempty"`
	Template  string        `json:"template,omitempty"`
	Files     []FilePayload `json:"files,omitempty"`
}

// DocDBRules maps collections to access policies (open, owner_write, append_only,
// read_own, editor_only); an empty Default means owner_write.
type DocDBRules struct {
	Default     string            `json:"default,omitempty"`
	Collections map[string]string `json:"collections,omitempty"`
}

type DocDBSortField struct {
	Field string `json:"field"`
	Dir   string `json:"dir,omitempty"`
	Type  string `json:"type,omitempty"`
}

type DocDBQuery struct {
	Where  json.RawMessage  `json:"where,omitempty"`
	Sort   []DocDBSortField `json:"sort,omitempty"`
	Limit  int              `json:"limit,omitempty"`
	Offset int              `json:"offset,omitempty"`
}

// ChangeRequestQuery filters ListChangeRequests: Statuses are open and/or in_progress
// (empty: both) and Assignee is "", "me" or "any_agent".
type ChangeRequestQuery struct {
	ArtefactID string
	Statuses   []string
	Assignee   string
	Limit      int
	Cursor     string
}

type CommentAnchor struct {
	Kind       string   `json:"kind"`
	Quote      string   `json:"quote,omitempty"`
	Prefix     string   `json:"prefix,omitempty"`
	Suffix     string   `json:"suffix,omitempty"`
	Selector   string   `json:"selector,omitempty"`
	Tag        string   `json:"tag,omitempty"`
	XPct       *float64 `json:"x_pct,omitempty"`
	YPct       *float64 `json:"y_pct,omitempty"`
	SlideID    string   `json:"slide_id,omitempty"`
	SlideIndex *int     `json:"slide_index,omitempty"`
}

// MetadataUpdate is a partial metadata update: nil fields keep their current value.
// An empty FolderID moves the artefact to the root, an empty Project clears the label.
type MetadataUpdate struct {
	ArtefactID     string
	Title          *string
	Description    *string
	FolderID       *string
	EntryFile      *string
	DBMaxSizeBytes *int64
	AllowRemix     *bool
	Project        *string
}

// ArtefactCreate creates an artefact from root Files and/or Pages. With Pages and no
// Files the artefact has no root page: every page lives under pages/<slug>/.
type ArtefactCreate struct {
	Kind           string
	Title          string
	Description    string
	FolderID       *string
	EntryFile      string
	DBEnabled      bool
	DBMaxSizeBytes *int64
	Message        string
	Files          []FilePayload
	Pages          []PageInput
	Origin         Origin
}

// TemplateCreate creates an artefact from a catalogue template; a nil DBEnabled keeps
// the template's default. Extra Pages turn the template into the first page of a
// multi-page artefact.
type TemplateCreate struct {
	Template       string
	Title          string
	Description    string
	FolderID       *string
	DBEnabled      *bool
	DBMaxSizeBytes *int64
	Message        string
	Pages          []PageInput
	Origin         Origin
}

// FilesUpdate publishes a version. Mode is patch or replace; a positive
// ExpectedVersion must be the current version or the publish fails as stale.
type FilesUpdate struct {
	ArtefactID      string
	Mode            string
	Message         string
	Files           []FilePayload
	DeletePaths     []string
	ExpectedVersion int
	Origin          Origin
}

// FileEdit replaces OldString by NewString in one text file and publishes the result
// as a new version. Without ReplaceAll, OldString must occur exactly once.
// ExpectedSHA256 and a positive ExpectedVersion guard against editing stale content.
type FileEdit struct {
	ArtefactID      string
	Path            string
	OldString       string
	NewString       string
	ReplaceAll      bool
	ExpectedSHA256  string
	ExpectedVersion int
	Message         string
	Origin          Origin
}

// ArtefactRead selects what get_artefact returns: the file manifest always, file
// contents only for Paths, or for every file with IncludeContent, within an output cap.
type ArtefactRead struct {
	ArtefactID     string
	Version        *int
	IncludeContent bool
	Paths          []string
}

// FileRead reads one file by lines: Offset is the first line (1-based, 0 means 1) and
// Limit the line count (0 means the default).
type FileRead struct {
	ArtefactID string
	Path       string
	Version    *int
	Offset     int
	Limit      int
}

// ArtefactList lists artefacts. Project lists the owned and editable artefacts of a
// project and excludes FolderID and PublicOnly; FolderID disables the shared ones.
type ArtefactList struct {
	FolderID      *string
	IncludeShared bool
	PublicOnly    bool
	Project       string
	Limit         int
	Offset        int
}

type PageAdd struct {
	ArtefactID string
	Page       PageInput
	Message    string
	Origin     Origin
}

// PageUpdate changes a page; nil fields keep their value.
type PageUpdate struct {
	ArtefactID string
	Slug       string
	Title      *string
	Kind       *string
	EntryFile  *string
	Message    string
	Origin     Origin
}

type Workspace interface {
	ListFolders(ctx context.Context, actor domain.Actor) (any, error)
	CreateFolder(ctx context.Context, actor domain.Actor, parentID *string, name string) (any, error)
	// RenameFolder renames (empty name keeps it) and moves the folder when parentID is
	// set: an empty parentID moves it to the root.
	RenameFolder(ctx context.Context, actor domain.Actor, id, name string, parentID *string) (any, error)
	DeleteFolder(ctx context.Context, actor domain.Actor, id string) error

	ListArtefacts(ctx context.Context, actor domain.Actor, in ArtefactList) (any, error)
	ListProjects(ctx context.Context, actor domain.Actor) (any, error)
	// SearchArtefacts full-text searches the artefacts the actor can read; cursor is the
	// next_cursor of a previous page or empty.
	SearchArtefacts(ctx context.Context, actor domain.Actor, query string, limit int, cursor string) (any, error)
	GetArtefact(ctx context.Context, actor domain.Actor, in ArtefactRead) (any, error)
	ReadFile(ctx context.Context, actor domain.Actor, in FileRead) (any, error)
	CreateArtefact(ctx context.Context, actor domain.Actor, in ArtefactCreate) (any, error)
	UpdateArtefactFiles(ctx context.Context, actor domain.Actor, in FilesUpdate) (any, error)
	EditArtefactFile(ctx context.Context, actor domain.Actor, in FileEdit) (any, error)
	CreateUploadURL(ctx context.Context, actor domain.Actor, in UploadURLRequest) (any, error)
	CreatePreviewURL(ctx context.Context, actor domain.Actor, artefactRef string) (any, error)
	UpdateArtefactMetadata(ctx context.Context, actor domain.Actor, in MetadataUpdate) (any, error)
	ForkArtefact(ctx context.Context, actor domain.Actor, id, title string, origin Origin) (any, error)
	ListTemplates(ctx context.Context, actor domain.Actor) (any, error)
	CreateFromTemplate(ctx context.Context, actor domain.Actor, in TemplateCreate) (any, error)
	ListVersions(ctx context.Context, actor domain.Actor, id string) (any, error)
	RollbackVersion(ctx context.Context, actor domain.Actor, id string, targetVersion int, message string, origin Origin) (any, error)
	// DiffVersions returns the per-file unified diff between two versions (read+).
	DiffVersions(ctx context.Context, actor domain.Actor, id string, from, to int) (any, error)
	// CheckTemplateUpdate reports, per page created from a template, what the template
	// changed since and the conflicts with their diff (editor+).
	CheckTemplateUpdate(ctx context.Context, actor domain.Actor, id string) (any, error)
	// ApplyTemplateUpdate publishes one version merging the template changes;
	// resolutions maps a page ("" = root) to conflict paths and "mine" or "template".
	ApplyTemplateUpdate(ctx context.Context, actor domain.Actor, in TemplateUpdateApply) (any, error)
	// LabelVersion names a version (editor+); an empty label clears it.
	LabelVersion(ctx context.Context, actor domain.Actor, id string, version int, label string) (any, error)
	DeleteArtefact(ctx context.Context, actor domain.Actor, id string) error
	ListTrash(ctx context.Context, actor domain.Actor) (any, error)
	RestoreArtefact(ctx context.Context, actor domain.Actor, id string) (any, error)

	AddPage(ctx context.Context, actor domain.Actor, in PageAdd) (any, error)
	UpdatePage(ctx context.Context, actor domain.Actor, in PageUpdate) (any, error)
	ReorderPages(ctx context.Context, actor domain.Actor, id string, slugs []string, message string, origin Origin) (any, error)
	DeletePage(ctx context.Context, actor domain.Actor, id, slug, message string, origin Origin) (any, error)

	ListShares(ctx context.Context, actor domain.Actor, id string) (any, error)
	ShareArtefact(ctx context.Context, actor domain.Actor, id, principalType, principal, role string) (any, error)
	// UnshareArtefact revokes a share; principal is a user email or ID, or a group name.
	UnshareArtefact(ctx context.Context, actor domain.Actor, id, principalType, principal string) error
	SetPublicAccess(ctx context.Context, actor domain.Actor, in PublicAccessRequest) (any, error)

	ListComments(ctx context.Context, actor domain.Actor, id string) (any, error)
	// ReadAllComments lists unresolved threads (root plus replies) across the artefacts
	// the actor can edit, newest activity first. artefactID and since are optional.
	ReadAllComments(ctx context.Context, actor domain.Actor, artefactID string, since *time.Time, limit int, cursor string) (any, error)
	// WatchArtefact turns notifications for an artefact on or off for the actor (read+).
	WatchArtefact(ctx context.Context, actor domain.Actor, id string, watching bool) (any, error)
	// ListNotifications returns the actor's inbox; markRead marks the returned unread entries read.
	ListNotifications(ctx context.Context, actor domain.Actor, unreadOnly bool, limit int, markRead bool) (any, error)
	// AddComment posts a comment; page is the page slug (empty: root or only page).
	AddComment(ctx context.Context, actor domain.Actor, id, body, anchor string, anchorData *CommentAnchor, page string, mentions []string) (any, error)
	// AddChangeRequest files a change request (a comment of kind request); assignee is "",
	// "any_agent", a user ID or an email, and a user assignee requires editor+.
	AddChangeRequest(ctx context.Context, actor domain.Actor, id, body, anchor string, anchorData *CommentAnchor, page string, mentions []string, assignee string) (any, error)
	// ListChangeRequests lists request threads on the artefacts the actor can edit.
	ListChangeRequests(ctx context.Context, actor domain.Actor, q ChangeRequestQuery) (any, error)
	ClaimChangeRequest(ctx context.Context, actor domain.Actor, id, commentID string) (any, error)
	CompleteChangeRequest(ctx context.Context, actor domain.Actor, id, commentID string, resolvedVersion int) (any, error)
	DeclineChangeRequest(ctx context.Context, actor domain.Actor, id, commentID, reason string) (any, error)
	ReplyComment(ctx context.Context, actor domain.Actor, id, commentID, body string, mentions []string) (any, error)
	ResolveComment(ctx context.Context, actor domain.Actor, id, commentID string, resolved bool) (any, error)

	EnableDocDB(ctx context.Context, actor domain.Actor, id string, maxBytes *int64) (any, error)
	DocDBStats(ctx context.Context, actor domain.Actor, id string) (any, error)
	DocDBGetRules(ctx context.Context, actor domain.Actor, id string) (any, error)
	DocDBSetRules(ctx context.Context, actor domain.Actor, id string, rules DocDBRules) (any, error)
	DocDBList(ctx context.Context, actor domain.Actor, id, collection string, filter json.RawMessage, limit, offset int) (any, error)
	DocDBQuery(ctx context.Context, actor domain.Actor, id, collection string, q DocDBQuery) (any, error)
	DocDBGet(ctx context.Context, actor domain.Actor, id, collection, docID string) (any, error)
	DocDBPut(ctx context.Context, actor domain.Actor, id, collection, docID string, data json.RawMessage, expectedVersion *int) (any, error)
	DocDBDelete(ctx context.Context, actor domain.Actor, id, collection, docID string) error

	// SetDataQuota sets the artefact data quota shared by the DocumentDB and the visitor
	// files (owner only), DocumentDB on or off.
	SetDataQuota(ctx context.Context, actor domain.Actor, id string, maxBytes int64) (any, error)
	// SetVisitorUploads turns visitor uploads on or off (editor+).
	SetVisitorUploads(ctx context.Context, actor domain.Actor, id string, enabled bool) (any, error)
	// ListVisitorFiles lists one bucket (read+); without bucket it lists the buckets
	// holding files (editor+).
	ListVisitorFiles(ctx context.Context, actor domain.Actor, id, bucket string, mine bool, limit, offset int) (any, error)
	// ReadVisitorFile returns metadata and, for text files up to MaxVisitorFileReadBytes,
	// the content; binary files never are.
	ReadVisitorFile(ctx context.Context, actor domain.Actor, id, fileID string) (any, error)
	DeleteVisitorFile(ctx context.Context, actor domain.Actor, id, fileID string) error
	FilesGetRules(ctx context.Context, actor domain.Actor, id string) (any, error)
	FilesSetRules(ctx context.Context, actor domain.Actor, id string, rules FileRules) (any, error)
}

// MaxVisitorFileReadBytes caps the text read_visitor_file returns to the agent.
const MaxVisitorFileReadBytes = 64 << 10

// FileRules maps visitor file buckets to access policies (same names as DocDBRules);
// an empty Default means owner_write.
type FileRules struct {
	Default string            `json:"default,omitempty"`
	Buckets map[string]string `json:"buckets,omitempty"`
}

// UploadURLRequest asks for a presigned upload URL. With ArtefactID (an ID or any link
// to the artefact) the upload publishes a new version; without it, Title is required
// and the upload CREATES the artefact with the uploaded files as version 1.
type UploadURLRequest struct {
	ArtefactID  string
	Mode        string
	Message     string
	Kind        string
	Title       string
	Description string
	FolderID    *string
	EntryFile   string
	DBEnabled   bool
}

// PublicAccessRequest changes anonymous (public) and organization-wide access.
type PublicAccessRequest struct {
	ArtefactID            string
	PublicAccess          string
	OrgAccess             string
	ExpiresAt             string // optional RFC 3339
	ConfirmAnonymousWrite bool
}
