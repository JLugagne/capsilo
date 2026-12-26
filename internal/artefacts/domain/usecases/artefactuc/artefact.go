// Package artefactuc declares the inbound use-case ports for the artefacts context.
package artefactuc

import (
	"context"
	"encoding/json"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport"
)

// ArtefactSummary pairs an artefact with the caller's effective role.
type ArtefactSummary struct {
	Artefact *domain.Artefact
	Role     domain.Role
	// Origin is set for owners and editors only, when one is recorded.
	Origin *domain.Origin
}

// ArtefactDetail includes the artefact, caller role, selected version, and its files.
type ArtefactDetail struct {
	Artefact *domain.Artefact
	Role     domain.Role
	Version  *domain.ArtefactVersion
	Files    []domain.ArtefactFile
	// Pages are the resolved pages of Version (at least one).
	Pages []domain.Page
	// Origin is the artefact origin, set for owners and editors only.
	Origin *domain.Origin
	// Warnings are non-blocking problems found in the bundle on write (create/publish).
	Warnings []domain.FileWarning
}

// PageInput describes a page to add. With Template, the template files are rendered
// with Title into pages/<slug>/ and its kind and entry file apply; otherwise Files
// (paths relative to the page directory) make the page. An empty Slug is derived from
// Title.
type PageInput struct {
	Slug      string
	Title     string
	Kind      domain.ArtefactKind
	EntryFile string
	Template  string
	Files     []domain.ArtefactFile
}

// CreateArtefactInput describes a new artefact and its initial files.
type CreateArtefactInput struct {
	Kind           domain.ArtefactKind
	Title          string
	Description    string
	FolderID       *domain.FolderID
	EntryFile      string
	DBEnabled      bool
	DBMaxSizeBytes *int64
	Message        string
	// Files are the root files. With Pages and no Files, the artefact has no root page.
	Files []domain.ArtefactFile
	// Pages are added after the root files, each under pages/<slug>/.
	Pages []PageInput
	// Origin is what the client declared; its Source is the channel (web, mcp...).
	Origin domain.Origin
}

// UpdateFilesInput publishes a new version using either "replace" or "patch" mode.
type UpdateFilesInput struct {
	Mode        string // "replace" (default) or "patch"
	Message     string
	Files       []domain.ArtefactFile
	DeletePaths []string
	// ExpectedVersion, when positive, must be the current version or the publish fails
	// with domain.ErrStaleVersion (optimistic concurrency).
	ExpectedVersion int
	// Origin is what the client declared; its Source is the channel (web, mcp...).
	Origin domain.Origin
}

// UpdateMetadataInput is a partial update of owner-editable metadata: empty Title and
// EntryFile, nil Description and a false MoveFolder keep the current values.
type UpdateMetadataInput struct {
	Title       string
	Description *string
	// FolderID is applied only with MoveFolder; nil then moves the artefact to the root.
	FolderID       *domain.FolderID
	MoveFolder     bool
	EntryFile      string
	DBMaxSizeBytes *int64
	// AllowRemix, when set, lets readers fork the artefact (owner only).
	AllowRemix *bool
	// Project, when set, replaces the project label (empty clears it).
	Project *string
}

// UpdatePageInput is a partial page update: nil fields keep their value. Kind and
// EntryFile of the root page change the artefact's own kind and entry file.
type UpdatePageInput struct {
	Title     *string
	Kind      *domain.ArtefactKind
	EntryFile *string
	Message   string
	Origin    domain.Origin
}

// PageCommands edit the pages of an artefact. Every change publishes a new version
// (editor+; domain.ErrArtefactNotFound without read access, domain.ErrForbidden below
// editor) and keeps every other page untouched.
type PageCommands interface {
	// AddPage appends a page. Errors: domain.ErrInvalidPage, domain.ErrPageExists,
	// domain.ErrTooManyPages, domain.ErrTemplateNotFound, domain.ErrDocDBRequired (a
	// DocumentDB template on an artefact without DocumentDB, for a non-owner).
	AddPage(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in PageInput, message string, origin domain.Origin) (*ArtefactDetail, error)
	// UpdatePage changes a page title, kind or entry file. domain.ErrPageNotFound.
	UpdatePage(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, slug string, in UpdatePageInput) (*ArtefactDetail, error)
	// ReorderPages sets the page order; slugs must list every page exactly once
	// (domain.ErrInvalidPageOrder).
	ReorderPages(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, slugs []string, message string, origin domain.Origin) (*ArtefactDetail, error)
	// DeletePage removes a page and its files (the root page owns every file outside
	// pages/). domain.ErrLastPage for the only page, domain.ErrPageNotFound.
	DeletePage(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, slug, message string, origin domain.Origin) (*ArtefactDetail, error)
}

// ProjectQueries group artefacts by the project label of their origin. Only artefacts
// the actor owns or can edit are considered: origins are never shown to readers.
type ProjectQueries interface {
	ListProjects(ctx context.Context, actor *domain.Actor) ([]domain.ProjectCount, error)
	// ListByProject returns the owned and editable artefacts labelled project, most
	// recently updated first.
	ListByProject(ctx context.Context, actor *domain.Actor, project string) ([]ArtefactSummary, error)
}

// ForkInput customizes a fork; an empty Title becomes "<source title> (fork)".
type ForkInput struct {
	Title  string
	Origin domain.Origin
}

// RenderTicketView holds the short-lived ticket and isolated render URL. Version is the
// pinned version, 0 for the current one.
type RenderTicketView struct {
	Ticket    string
	ExpiresAt time.Time
	Role      domain.Role
	Version   int
}

// PreviewCommands mint preview links: a single-use, read-only render ticket the
// Host Shell exchanges like any viewer ticket, so a headless browser can render the
// artefact exactly as viewers see it, without signing in.
type PreviewCommands interface {
	// IssuePreviewTicket requires read+ (404 otherwise, anti-IDOR); the ticket is always read-only.
	IssuePreviewTicket(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) (RenderTicketView, error)
}

// UploadGrantView is a freshly issued presigned upload capability. Token is the raw
// secret: it is returned exactly once and never stored.
type UploadGrantView struct {
	Token     string
	ExpiresAt time.Time
	Mode      string
}

// UploadCommands issue and redeem single-use presigned upload grants, letting a
// client publish one version via plain HTTP multipart without holding a PAT.
type UploadCommands interface {
	// IssueUploadGrant requires editor+ on the artefact (404 otherwise, anti-IDOR).
	IssueUploadGrant(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, mode, message string) (UploadGrantView, error)
	// IssueCreateUploadGrant issues a grant whose upload CREATES a new artefact owned by
	// the actor, with the uploaded files as version 1 (no placeholder version).
	IssueCreateUploadGrant(ctx context.Context, actor *domain.Actor, spec domain.UploadCreateSpec, message string) (UploadGrantView, error)
	// CheckUploadGrant reports domain.ErrUploadGrantNotFound unless rawToken is an
	// active grant; it does not consume the grant. Used before reading a request body.
	CheckUploadGrant(ctx context.Context, rawToken string) error
	// PublishWithUploadGrant validates files, consumes the grant, then publishes a
	// version as the issuing user (editor+ re-checked), or creates the artefact for a
	// creating grant.
	PublishWithUploadGrant(ctx context.Context, rawToken string, files []domain.ArtefactFile) (*ArtefactDetail, error)
}

// FolderCommands mutate user-owned folders.
type FolderCommands interface {
	CreateFolder(ctx context.Context, actor *domain.Actor, parentID *domain.FolderID, name string) (*domain.Folder, error)
	UpdateFolder(ctx context.Context, actor *domain.Actor, id domain.FolderID, name string, parentID *domain.FolderID, moveParent bool) (*domain.Folder, error)
	DeleteFolder(ctx context.Context, actor *domain.Actor, id domain.FolderID) error
	// DeleteFolderAndContents deletes the folder, its subfolders and every artefact the
	// actor owns in them (to the trash when it is enabled) and reports how many artefacts
	// went. An artefact that cannot be deleted stops the call before any folder is removed.
	DeleteFolderAndContents(ctx context.Context, actor *domain.Actor, id domain.FolderID) (int, error)
}

// FolderQueries read user-owned folders.
type FolderQueries interface {
	ListFolders(ctx context.Context, actor *domain.Actor) ([]*domain.Folder, error)
}

// ArtefactCommands mutate artefacts and versions (subject to RBAC & anti-IDOR).
type ArtefactCommands interface {
	CreateArtefact(ctx context.Context, actor *domain.Actor, in CreateArtefactInput) (*ArtefactDetail, error)
	UpdateArtefactMetadata(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in UpdateMetadataInput) (*domain.Artefact, error)
	PublishVersion(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in UpdateFilesInput) (*ArtefactDetail, error)
	// RollbackVersion restores targetVersion by publishing a NEW version with a copy of its
	// files (editor+); history is never rewritten. An empty message becomes
	// "Restored from v<n>". domain.ErrVersionNotFound for an unknown version.
	// The restored version also gets back the page manifest of targetVersion.
	RollbackVersion(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, targetVersion int, message string, origin domain.Origin) (*ArtefactDetail, error)
	DeleteArtefact(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) error
	// ForkArtefact copies the current version's files, kind, entry file and DocumentDB
	// rules into a new artefact owned by the actor, in their root folder, as version 1.
	// DocumentDB data, shares, comments and public access are never copied. Requires
	// editor+, or read+ when the source allows remix (domain.ErrForbidden otherwise,
	// domain.ErrArtefactNotFound without read access).
	ForkArtefact(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in ForkInput) (*ArtefactDetail, error)
	IssueRenderTicket(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) (RenderTicketView, error)
	// IssuePinnedRenderTicket mints a render ticket bound to one version for read+ callers:
	// the session it opens is always role read and serves only that version.
	// domain.ErrVersionNotFound for an unknown version, domain.ErrArtefactNotFound without access.
	IssuePinnedRenderTicket(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, versionNum int) (RenderTicketView, error)
	// LabelVersion names a version (editor+); an empty label clears it. Errors:
	// domain.ErrInvalidVersionLabel, domain.ErrVersionNotFound, domain.ErrForbidden.
	LabelVersion(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, versionNum int, label string) (*domain.ArtefactVersion, error)
}

// CreateFromTemplateInput creates an artefact from a catalogue template. A nil
// DBEnabled applies the template's default.
type CreateFromTemplateInput struct {
	Title          string
	Description    string
	FolderID       *domain.FolderID
	DBEnabled      *bool
	DBMaxSizeBytes *int64
	Message        string
	Origin         domain.Origin
}

// TemplateCommands create artefacts from the starter template catalogue.
type TemplateCommands interface {
	// CreateFromTemplate renders the template with the title and creates the artefact as
	// version 1, owned by the actor (domain.ErrTemplateNotFound for an unknown or
	// disabled key and for group templates of groups the actor is not a member of).
	CreateFromTemplate(ctx context.Context, actor *domain.Actor, key string, in CreateFromTemplateInput) (*ArtefactDetail, error)
}

// ExampleCommands give every user an "Examples" root folder holding one artefact per
// enabled built-in or administrator template, owned by the user and private like any
// other artefact. Examples are created through CreateFromTemplate (title: the label),
// newest first in reverse catalogue order so that recency sorts list them in catalogue
// order. A template that fails is logged by key and reported in Failed, leaves no
// artefact behind, and the others are still created; a template another pod created
// concurrently is skipped. Both run to completion even if ctx is cancelled.
// domain.ErrForbidden where examples are not wired (frontend pod).
type ExampleCommands interface {
	// EnsureExamples seeds the examples the first time it is called for a user and
	// never again, even after the folder or the examples were deleted: the per-user
	// marker and the folder are written in one transaction, and only the call that
	// inserted the marker seeds. Seeded is false otherwise, and also when another run
	// of the same user is in progress (the next call then decides).
	EnsureExamples(ctx context.Context, actor *domain.Actor) (domain.ExamplesResult, error)
	// AddExamples adds the examples of the templates without a live (not trashed)
	// example of the user, reusing the root folder named "Examples" or creating it
	// when something is missing, and moves back into it the live examples left at the
	// root (Restored), as happens when the folder was deleted.
	// domain.ErrExamplesInProgress while another run of the same user is in progress
	// on this pod.
	AddExamples(ctx context.Context, actor *domain.Actor) (domain.ExamplesResult, error)
}

// InstanceStatsQueries serves aggregates to the admin context only. It has no actor:
// the admin guard authorises the caller, and the result carries no content.
type InstanceStatsQueries interface {
	InstanceStats(ctx context.Context) (domain.InstanceStats, error)
}

// StorageQueries let signed-in users see their own storage usage and what the instance
// lets them do with public links. They never reveal other users or the allowed groups.
type StorageQueries interface {
	// MyStorage returns the actor's usage and effective quota; domain.ErrForbidden on a
	// pod without quota storage.
	MyStorage(ctx context.Context, actor *domain.Actor) (domain.UserStorage, error)
	MyPublicAccess(ctx context.Context, actor *domain.Actor) (domain.PublicAccessGrant, error)
}

// InstanceAdmin manages the public link policy and the per-user storage quotas for the
// admin context, which must authorise the caller first (backend pod only). It returns
// usage figures only, never artefact ids, titles or content.
type InstanceAdmin interface {
	PublicAccessPolicy(ctx context.Context) (domain.PublicAccessPolicy, error)
	// SetPublicAccessPolicy answers domain.ErrInvalidPublicAccessMode or
	// domain.ErrInvalidPublicAccessGroups. Lowering the mode cuts existing public links
	// at once; the levels owners configured are kept and return when it is raised.
	SetPublicAccessPolicy(ctx context.Context, mode string, groups []string) (domain.PublicAccessPolicy, error)
	// PublicAccessImpact counts the live public links mode would cut or cap, on the
	// levels owners configured (aggregates only); domain.ErrInvalidPublicAccessMode.
	PublicAccessImpact(ctx context.Context, mode string) (domain.PublicAccessImpact, error)
	// DefaultUserQuota is the configured quota of users without an override (0:
	// unlimited).
	DefaultUserQuota() int64
	UsersStorage(ctx context.Context, users []domain.UserID) (map[domain.UserID]domain.UserStorage, error)
	// SetUserQuota answers domain.ErrInvalidUserQuota for a negative limit; 0 means
	// unlimited for that user.
	SetUserQuota(ctx context.Context, user domain.UserID, maxBytes int64) error
	// DeleteUserQuota puts the user back on the default quota.
	DeleteUserQuota(ctx context.Context, user domain.UserID) error
}

// TemplateQueries list the starter template catalogue in display order.
type TemplateQueries interface {
	// ListTemplates returns the enabled templates the actor may use now: built-in,
	// administrator, organisation and the actor's groups, without file content for
	// custom ones.
	ListTemplates(ctx context.Context, actor *domain.Actor) ([]domain.Template, error)
}

// PublishTemplateInput publishes an artefact as a user template. Empty Label and
// Description default to the artefact's title and description, truncated.
type PublishTemplateInput struct {
	Scope       domain.TemplateScope
	GroupName   string
	Label       string
	Description string
}

// TemplatePublishing lets artefact owners share a snapshot of the current version as a
// template with the whole organisation or one of their groups, without administrator
// approval: its sources become readable by that audience. Every method requires the
// owner role: domain.ErrArtefactNotFound without read access, domain.ErrForbidden below
// owner.
type TemplatePublishing interface {
	// PublishTemplate copies the current version files under a generated "u-" key and
	// records template.publish. Errors: domain.ErrInvalidTemplateScope,
	// domain.ErrTemplateGroupNotMember (not a member of the group now),
	// domain.ErrInvalidTemplate, domain.ErrTooManyTemplates and the file limit errors.
	PublishTemplate(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in PublishTemplateInput) (domain.TemplateEntry, error)
	// UpdatePublishedTemplate re-publishes the current version over one template
	// published from the artefact, keeping its key, label, scope and enabled switch,
	// with the same checks as PublishTemplate, and records template.update; artefacts
	// created from it are then offered the change. domain.ErrTemplateNotFound for any
	// other key.
	UpdatePublishedTemplate(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, key string) (domain.TemplateEntry, error)
	// UnpublishTemplate deletes one template published from the artefact and records
	// template.unpublish; domain.ErrTemplateNotFound for any other key.
	UnpublishTemplate(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, key string) error
	// ListPublishedTemplates returns the templates published from the artefact, newest
	// first, disabled ones included, without file content.
	ListPublishedTemplates(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) ([]domain.TemplateEntry, error)
}

// TemplateUpgradeInput applies the template update of an artefact. Resolutions map an
// origin page ("" = the root page, else its slug) to the bundle paths of its conflicts
// and how to settle each one; unresolved conflicts keep the artefact file.
type TemplateUpgradeInput struct {
	ExpectedVersion int
	Resolutions     map[string]map[string]domain.TemplateResolution
	// Origin is what the client declared; its Source is always template-upgrade.
	Origin domain.Origin
}

// TemplateUpgrades merge later changes of the templates an artefact was created from.
// Both require editor+ (domain.ErrArtefactNotFound without read access,
// domain.ErrForbidden below editor). A template the actor can no longer use (deleted,
// disabled, group left) is reported template_unavailable and never offered.
type TemplateUpgrades interface {
	// CheckTemplateUpdate classifies the files of every page created from a template
	// against the template's current rendering, with a capped diff per conflict.
	CheckTemplateUpdate(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) (domain.TemplateUpdateReport, error)
	// ApplyTemplateUpdate publishes ONE new version through the regular publish path
	// (quota, build, search, DocumentDB rules of artefact.json) and moves every upgraded
	// page to the new template base, then records template.upgrade. When no file
	// changes, only the bases move and the current version is returned. Errors:
	// domain.ErrExpectedVersionRequired, domain.ErrStaleVersion,
	// domain.ErrInvalidTemplateResolution, domain.ErrNoTemplateUpdate and the publish
	// errors (domain.ErrQuotaExceeded...).
	ApplyTemplateUpdate(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in TemplateUpgradeInput) (*ArtefactDetail, error)
}

// TemplateMeta describes a custom template. Kind, EntryFile and DBEnabled are taken
// from the artefact when promoting one.
type TemplateMeta struct {
	Key         string
	Label       string
	Description string
	Badge       string
	Placeholder string
	Kind        domain.ArtefactKind
	EntryFile   string
	DBEnabled   bool
	Order       int
}

// TemplateAdmin manages the template catalogue for the admin context, which must
// authorise the caller first (backend pod only). It never bypasses artefact access
// checks: promoting an artefact requires the actor to be its editor or owner.
type TemplateAdmin interface {
	// CatalogueEntries lists every template, disabled ones included. Group templates
	// carry only their key, scope, group name, size, state and date: administrators
	// are not a content role.
	CatalogueEntries(ctx context.Context) ([]domain.TemplateEntry, error)
	// CreateTemplateFromArchive stores a custom template from a zip bundle checked
	// against the artefact file limits. Keys of built-in or existing templates answer
	// domain.ErrTemplateExists, "u-" keys domain.ErrReservedTemplateKey.
	CreateTemplateFromArchive(ctx context.Context, actor *domain.Actor, meta TemplateMeta, archive []byte) (domain.TemplateEntry, error)
	// CreateTemplateFromArtefact copies the current version files of an artefact the
	// actor can edit (domain.ErrArtefactNotFound otherwise).
	CreateTemplateFromArtefact(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, meta TemplateMeta) (domain.TemplateEntry, error)
	// ReplaceTemplateFilesFromArchive replaces the files of an administrator template,
	// keeping its key, metadata and enabled switch; artefacts created from it are then
	// offered the change. Errors: domain.ErrBuiltinTemplateFiles for built-ins,
	// domain.ErrUserTemplate for templates published by users,
	// domain.ErrTemplateNotFound, domain.ErrTemplateEntryMissing and the archive errors.
	ReplaceTemplateFilesFromArchive(ctx context.Context, actor *domain.Actor, key string, archive []byte) (domain.TemplateEntry, error)
	// ReplaceTemplateFilesFromArtefact is ReplaceTemplateFilesFromArchive with the current
	// version files, kind, entry file and DocumentDB default of an artefact the actor
	// can edit as a regular user (domain.ErrArtefactNotFound, domain.ErrForbidden).
	ReplaceTemplateFilesFromArtefact(ctx context.Context, actor *domain.Actor, key string, id domain.ArtefactID) (domain.TemplateEntry, error)
	// SetTemplateEnabled answers domain.ErrTemplateNotFound for an unknown key.
	SetTemplateEnabled(ctx context.Context, key string, enabled bool) error
	// DeleteCustomTemplate answers domain.ErrBuiltinTemplate for built-ins and
	// domain.ErrUserTemplate for templates published by users (disable them instead).
	DeleteCustomTemplate(ctx context.Context, key string) error
}

// TrashItem is an owner's trashed artefact and when the purge loop deletes it for good.
type TrashItem struct {
	Artefact *domain.Artefact
	PurgeAt  time.Time
}

// TrashCommands manage the owner's trash. Entries past the retention, other users'
// artefacts and live artefacts all answer domain.ErrArtefactNotFound.
type TrashCommands interface {
	// RestoreArtefact brings the artefact back with its shares; public access stays none.
	RestoreArtefact(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) (*domain.Artefact, error)
	// PurgeTrashedArtefact deletes a trashed artefact, its files and DocumentDB for good.
	PurgeTrashedArtefact(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) error
	// EmptyTrash purges every artefact in the actor's trash and reports how many went.
	// A failing artefact is skipped and reported in the joined error; it stays in the trash.
	EmptyTrash(ctx context.Context, actor *domain.Actor) (int, error)
}

// TrashQueries list the owner's trash, most recently deleted first.
type TrashQueries interface {
	ListTrash(ctx context.Context, actor *domain.Actor) ([]TrashItem, error)
}

// ArtefactQueries read artefacts and versions (subject to RBAC & anti-IDOR).
type ArtefactQueries interface {
	ListMyArtefacts(ctx context.Context, actor *domain.Actor, folderID *domain.FolderID, rootOnly bool) ([]ArtefactSummary, error)
	ListMyPublicArtefacts(ctx context.Context, actor *domain.Actor) ([]ArtefactSummary, error)
	ListSharedWithMe(ctx context.Context, actor *domain.Actor) ([]ArtefactSummary, error)
	GetArtefact(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, versionNum *int) (*ArtefactDetail, error)
	ListVersions(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) ([]*domain.ArtefactVersion, error)
	// ExportVersion returns a version and its files for a zip download. Requires editor+
	// (domain.ErrForbidden below, domain.ErrArtefactNotFound without access).
	ExportVersion(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, versionNum int) (*ArtefactDetail, error)
	// DiffVersions compares the files of two versions (read+, the same audience as the
	// rendered files). Errors: domain.ErrInvalidDiffRange, domain.ErrVersionNotFound,
	// domain.ErrArtefactNotFound without access.
	DiffVersions(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, from, to int) (domain.VersionDiff, error)
	// SearchArtefacts full-text searches the artefacts the actor can read through
	// ownership, a user or group share, or organization access (never trashed ones,
	// never ones only reachable by public link). Errors: domain.ErrInvalidSearchQuery,
	// domain.ErrInvalidSearchCursor.
	SearchArtefacts(ctx context.Context, actor *domain.Actor, in SearchInput) (SearchPage, error)
}

// SearchInput is one page request: Limit is clamped by domain.ClampSearchLimit and
// Cursor is a SearchPage.NextCursor (empty for the first page).
type SearchInput struct {
	Query  string
	Limit  int
	Cursor string
}

// SearchResult is a matching artefact with the caller's effective role.
type SearchResult struct {
	Artefact *domain.Artefact
	Role     domain.Role
	Rank     float64
	Snippet  []domain.SnippetSegment
}

// SearchPage holds ranked results; NextCursor is empty on the last page.
type SearchPage struct {
	Results    []SearchResult
	NextCursor string
}

// ShareCommands and ShareQueries manage artefact sharing (owner-only).
type ShareCommands interface {
	SetShare(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, principalType domain.PrincipalType, principalIdentifier string, role domain.Role) (*domain.Share, error)
	RemoveShare(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, principalType domain.PrincipalType, principalID string) error
	// SetPublicAccess requires owner. Public contribute must be confirmed and expires
	// (default 24h); see domain.Artefact.SetPublicAccess.
	SetPublicAccess(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, change domain.PublicAccessChange) (*domain.Artefact, error)
	// SetPublicPassword requires owner and stores only the argon2id hash of password
	// (domain.ErrInvalidPublicPassword outside 10 to 128 characters). From then on the
	// public link opens only through the renderer password exchange; signed-in users
	// with their own access never need it.
	SetPublicPassword(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, password string) (*domain.Artefact, error)
	// RemovePublicPassword requires owner; removing an absent password is a no-op.
	RemovePublicPassword(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID) (*domain.Artefact, error)
}

type SlugCommands interface {
	// SetSlug requires owner and replaces the artefact's vanity slug, normalized by
	// domain.NormalizeSlug (domain.ErrInvalidSlug, domain.ErrSlugReserved).
	// domain.ErrSlugTaken when another live artefact already uses it.
	SetSlug(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, slug string) (*domain.Artefact, error)
	// RemoveSlug requires owner; removing an absent slug is a no-op.
	RemoveSlug(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID) (*domain.Artefact, error)
}

type SlugQueries interface {
	// ResolveSlug returns the artefact behind slug for actor (nil for anonymous callers),
	// see domain.CanResolveSlug. Malformed, reserved, unknown, trashed and unreadable
	// slugs all give domain.ErrArtefactNotFound, so it is never an existence oracle.
	ResolveSlug(ctx context.Context, actor *domain.Actor, slug string) (domain.ArtefactID, error)
}

// ViewStats is a dense daily view-count series, oldest day first, and its total.
type ViewStats struct {
	Days  []domain.DailyViews
	Total int64
}

type ViewQueries interface {
	// ListViews returns the last days (clamped by domain.ClampViewDays) of view counts.
	// Errors: domain.ErrArtefactNotFound without read access, domain.ErrForbidden below owner.
	ListViews(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, days int) (ViewStats, error)
}

type ShareQueries interface {
	ListShares(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID) ([]*domain.Share, error)
	// SearchShareCandidates returns owner-only autocomplete suggestions for users and the
	// actor's own groups. Groups come from the actor's groups; users from the directory.
	SearchShareCandidates(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, query string) ([]domain.ShareCandidate, error)
}

// CommentCommands and CommentQueries manage authenticated user comments on artefacts.
type CommentCommands interface {
	// AddComment notifies mentions (user IDs or emails); users who cannot read the
	// artefact are dropped silently, so a mention never grants access or reveals it.
	// page is the slug of the page the comment is about (empty: root or only page;
	// domain.ErrPageNotFound for a page the current version lacks).
	AddComment(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, body, anchor string, anchorData *domain.CommentAnchor, page string, mentions []string) (*domain.Comment, error)
	// ReplyToComment answers a thread root (read+). Replying to a reply returns
	// domain.ErrInvalidComment: threads are one level deep.
	ReplyToComment(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, parentID domain.CommentID, body string, mentions []string) (*domain.Comment, error)
	// SetCommentReaction adds or removes one of domain.Reactions (read+) and returns the
	// comment's reactions.
	SetCommentReaction(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID, emoji string, on bool) ([]domain.ReactionSummary, error)
	// SetCommentResolved resolves or reopens a whole thread: a reply ID targets its root,
	// which is returned. Allowed for the root author or editor+.
	SetCommentResolved(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID, resolved bool) (*domain.Comment, error)
	DeleteComment(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID) error
	// AddChangeRequest files a change request (read+). A user assignee (ID or email)
	// requires editor+ and must be able to edit the artefact now, else
	// domain.ErrInvalidAssignee; the default and "any_agent" leave it to any editor or agent.
	AddChangeRequest(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, in ChangeRequestInput) (*domain.Comment, error)
	// ClaimChangeRequest moves an open request to in_progress (editor+). The claim never expires.
	ClaimChangeRequest(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID) (*domain.Comment, error)
	// CompleteChangeRequest closes a request as done (editor+): resolvedVersion must be an
	// existing version (domain.ErrInvalidResolvedVersion). It resolves the thread and posts a
	// system reply authored by the actor.
	CompleteChangeRequest(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID, resolvedVersion int) (*domain.Comment, error)
	// DeclineChangeRequest closes a request as declined (editor+) with a mandatory reason.
	DeclineChangeRequest(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID, reason string) (*domain.Comment, error)
	// ReopenChangeRequest sends an in_progress, done or declined request back to open (editor+).
	ReopenChangeRequest(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID) (*domain.Comment, error)
	// WithdrawChangeRequest lets the author decline their own open or in_progress request.
	WithdrawChangeRequest(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID) (*domain.Comment, error)
	// AssignChangeRequest changes the assignee of an open or in_progress request (editor+).
	AssignChangeRequest(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID, assignee string) (*domain.Comment, error)
}

// ChangeRequestInput is a new change request; Assignee is "", "any_agent", a user ID or an email.
type ChangeRequestInput struct {
	Body       string
	Anchor     string
	AnchorData *domain.CommentAnchor
	Page       string
	Mentions   []string
	Assignee   string
}

// Assignee filters of RequestsInput.
const (
	RequestAssigneeMe       = "me"
	RequestAssigneeAnyAgent = domain.AssigneeAnyAgent
)

// RequestsInput is one page request for ListChangeRequests. Statuses defaults to open and
// in_progress; Assignee is "", RequestAssigneeMe or RequestAssigneeAnyAgent.
type RequestsInput struct {
	ArtefactID *domain.ArtefactID
	Statuses   []domain.RequestStatus
	Assignee   string
	Limit      int
	Cursor     string
}

type CommentQueries interface {
	ListComments(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID) ([]*domain.Comment, error)
	CommentReactions(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID) (map[domain.CommentID][]domain.ReactionSummary, error)
	// ReadAllComments lists unresolved threads across the artefacts the actor can edit,
	// newest activity first. A filter on an artefact the actor cannot edit returns
	// domain.ErrArtefactNotFound; domain.ErrInvalidSearchCursor on a bad cursor.
	ReadAllComments(ctx context.Context, actor *domain.Actor, in ThreadsInput) (ThreadsPage, error)
	// ListChangeRequests lists change-request threads across the artefacts the actor can
	// edit (owned, or shared or group-shared at editor+, never read-only or public access),
	// newest first. An artefact filter the actor cannot edit returns domain.ErrArtefactNotFound.
	ListChangeRequests(ctx context.Context, actor *domain.Actor, in RequestsInput) (ThreadsPage, error)
	// AssigneeCandidates lists at most 10 users who can edit the artefact: the owner and
	// user shares when query is empty, matches of query in the directory otherwise
	// (members of group shares at editor+ included). Requires editor+
	// (domain.ErrForbidden below, 404 without read access).
	AssigneeCandidates(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, query string) ([]domain.AssigneeCandidate, error)
	// MentionCandidates lists at most 10 users who can read the artefact, by display
	// name only (never emails).
	MentionCandidates(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, query string) ([]domain.MentionCandidate, error)
}

// ArtefactDocDBCommands and ArtefactDocDBQueries expose RBAC-guarded DocumentDB operations.
// Document operations also enforce the collection rules for the actor.
type ArtefactDocDBCommands interface {
	EnableDocDB(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, maxSizeBytes *int64) (*domain.Artefact, error)
	// SetDocDBRules requires owner; domain.ErrValidation on invalid rules.
	SetDocDBRules(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, rules docdbport.Rules) (docdbport.Rules, error)
	PutDocument(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, collection, docID string, data json.RawMessage, expectedVersion *int) (docdbport.Document, error)
	DeleteDocument(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, collection, docID string) error
}

type ArtefactDocDBQueries interface {
	GetDocDBRules(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID) (docdbport.Rules, error)
	DocDBStats(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID) (docdbport.Stats, error)
	ListDocuments(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, collection string, opts docdbport.ListOptions) ([]docdbport.Document, error)
	QueryDocuments(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, collection string, spec docdbport.QuerySpec) (docdbport.QueryResult, error)
	GetDocument(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, collection, docID string) (docdbport.Document, error)
}

// RenderFile is a file served by the renderer. Page is the page owning it (nil for a
// file shared by every page of an artefact without root page): its directory becomes
// the document base and its data prefix scopes DocumentDB and shared documents.
type RenderFile struct {
	File       domain.ArtefactFile
	VersionNum int
	Title      string
	Page       *domain.Page
}

// RenderCaller is the verified identity of a renderer DocumentDB request: the role of
// its RenderSession (or the public access) and its principal (user ID, "anon:"
// pseudonym, or empty).
type RenderCaller struct {
	Role      domain.Role
	Principal string
}

// RenderChange resolves a committed DocumentDB write for the renderer change feed.
// Document is the current document with its author (nil for deletes, or when it is
// already gone); ReadOwn reports that only its author and editors may see it.
type RenderChange struct {
	ReadOwn  bool
	Document *docdbport.Document
}

// RenderQueries are used by the isolated renderer context (already authenticated
// via a RenderSession bound strictly to artefactID and role).
type RenderQueries interface {
	// GetPublicAccessForRender is the public access open without a password: AccessNone
	// for a password-protected link (see domain.Artefact.OpenPublicAccessAt).
	GetPublicAccessForRender(ctx context.Context, artefactID domain.ArtefactID) (domain.AccessLevel, error)
	// GetFileForRender returns a file of versionNum (0 for the current version) with
	// the page serving it. A pinned version that does not exist gives
	// domain.ErrVersionNotFound.
	GetFileForRender(ctx context.Context, artefactID domain.ArtefactID, filePath string, versionNum int) (RenderFile, error)
	// GetPagesForRender returns the resolved pages of versionNum (0 for the current
	// version), at least one. A pinned version that does not exist gives
	// domain.ErrVersionNotFound.
	GetPagesForRender(ctx context.Context, artefactID domain.ArtefactID, versionNum int) ([]domain.Page, error)
	// GetTitleForRender returns the artefact title for a verified render session of
	// versionNum (0 for the current version). A pinned version that does not exist gives
	// domain.ErrVersionNotFound.
	GetTitleForRender(ctx context.Context, artefactID domain.ArtefactID, versionNum int) (string, error)
	DocDBStatsForRender(ctx context.Context, artefactID domain.ArtefactID) (docdbport.Stats, error)
	ListDocumentsForRender(ctx context.Context, artefactID domain.ArtefactID, caller RenderCaller, collection string, opts docdbport.ListOptions) ([]docdbport.Document, error)
	QueryDocumentsForRender(ctx context.Context, artefactID domain.ArtefactID, caller RenderCaller, collection string, spec docdbport.QuerySpec) (docdbport.QueryResult, error)
	GetDocumentForRender(ctx context.Context, artefactID domain.ArtefactID, caller RenderCaller, collection, docID string) (docdbport.Document, error)
	PutDocumentForRender(ctx context.Context, artefactID domain.ArtefactID, caller RenderCaller, collection, docID string, data json.RawMessage, expectedVersion *int) (docdbport.Document, error)
	DeleteDocumentForRender(ctx context.Context, artefactID domain.ArtefactID, caller RenderCaller, collection, docID string) error
	// DocumentChangeForRender loads a change once for every subscriber of a renderer
	// replica. It returns domain.ErrArtefactNotFound for unknown or trashed artefacts and
	// domain.ErrDocDBNotEnabled when the artefact has no DocumentDB.
	DocumentChangeForRender(ctx context.Context, artefactID domain.ArtefactID, collection, docID string, withDocument bool) (RenderChange, error)
	// LoadCRDTForRender returns the state of a shared document after since (see
	// crdtrepo.CRDTRepository.Load); any role may read.
	LoadCRDTForRender(ctx context.Context, artefactID domain.ArtefactID, name string, since int64) (domain.CRDTState, error)
	// AppendCRDTForRender requires contribute+ and returns ErrCRDTCompaction once the log is full.
	AppendCRDTForRender(ctx context.Context, artefactID domain.ArtefactID, caller RenderCaller, name string, update []byte) (domain.CRDTAppend, error)
	// CompactCRDTForRender requires contribute+; snapshot must merge every update up to uptoSeq.
	CompactCRDTForRender(ctx context.Context, artefactID domain.ArtefactID, caller RenderCaller, name string, snapshot []byte, uptoSeq int64) error
	// CRDTUpdateForRender loads an appended update once per renderer replica.
	CRDTUpdateForRender(ctx context.Context, artefactID domain.ArtefactID, name string, seq int64) ([]byte, error)
	// PublicRenderGateForRender returns the public access in force, password or not, and
	// the binding of the current password (domain.ErrArtefactNotFound when unknown).
	PublicRenderGateForRender(ctx context.Context, artefactID domain.ArtefactID) (domain.PublicRenderGate, error)
	// VerifyPublicPasswordForRender admits an anonymous visitor: domain.ErrArtefactNotFound
	// for unknown, trashed or non-public artefacts whatever the password, then
	// domain.ErrPublicPasswordRequired or domain.ErrPublicPasswordInvalid for a protected link.
	VerifyPublicPasswordForRender(ctx context.Context, artefactID domain.ArtefactID, password string) (domain.PublicRenderGate, error)
	// RecordViewForRender counts one successful render exchange; nothing about the viewer is stored.
	RecordViewForRender(ctx context.Context, artefactID domain.ArtefactID) error
	VisitorFileRender
}

// EventPage is one page of an artefact's event log, newest first; NextBefore is the
// cursor of the next page, empty on the last one.
type EventPage struct {
	Events     []domain.Event
	NextBefore string
}

// EventQueries read an artefact's event log, which only its owner may see.
type EventQueries interface {
	// ListEvents returns events older than the before event id (newest when empty).
	// Errors: domain.ErrArtefactNotFound without read access, domain.ErrForbidden for
	// any role below owner, domain.ErrInvalidID for a malformed cursor.
	ListEvents(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, before string, limit int) (EventPage, error)
}

// Inbox is a page of notifications plus the total unread count.
type Inbox struct {
	Items  []domain.Notification
	Unread int
}

// WebhookSettings describes the caller's webhook; Enabled is false when the
// administrator allowed no host.
type WebhookSettings struct {
	Enabled      bool
	AllowedHosts []string
	Webhook      *domain.Webhook
}

// ThreadsInput is one page request for ReadAllComments; Since and ArtefactID are
// optional filters and Cursor is a ThreadsPage.NextCursor.
type ThreadsInput struct {
	Since      *time.Time
	ArtefactID *domain.ArtefactID
	Limit      int
	Cursor     string
}

// OpenThread is an unresolved comment thread: its root, replies in posting order and
// the time of the latest activity.
type OpenThread struct {
	Artefact     *domain.Artefact
	Root         *domain.Comment
	Replies      []*domain.Comment
	LastActivity time.Time
}

// ThreadsPage holds threads, newest activity first; NextCursor is empty on the last page.
type ThreadsPage struct {
	Threads    []OpenThread
	NextCursor string
}

// NotificationCommands manage the caller's inbox, watches and webhook.
type NotificationCommands interface {
	// MarkNotificationsRead marks ids, or every unread entry when ids is empty.
	MarkNotificationsRead(ctx context.Context, actor *domain.Actor, ids []domain.NotificationID) error
	// SetWatch overrides automatic watching (read+).
	SetWatch(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, watching bool) (bool, error)
	// SetWebhook returns domain.ErrWebhooksDisabled or domain.ErrInvalidWebhookURL for
	// URLs outside the administrator allowlist.
	SetWebhook(ctx context.Context, actor *domain.Actor, rawURL string) (WebhookSettings, error)
	DeleteWebhook(ctx context.Context, actor *domain.Actor) error
}

type NotificationQueries interface {
	// ListNotifications hides entries of artefacts the caller can no longer read.
	ListNotifications(ctx context.Context, actor *domain.Actor, unreadOnly bool, limit int) (Inbox, error)
	// GetWatch reports whether the caller is notified about the artefact (owners by default).
	GetWatch(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID) (bool, error)
	GetWebhook(ctx context.Context, actor *domain.Actor) (WebhookSettings, error)
}
