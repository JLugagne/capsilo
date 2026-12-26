// Package artefactport declares the renderer's anti-corruption port to artefacts & docdb.
package artefactport

import (
	"context"
	"encoding/json"
	"time"
)

type File struct {
	Path       string
	MIMEType   string
	Content    []byte
	SHA256     string
	VersionNum int
	Title      string
	// PageSlug, PageDir and DataPrefix describe the page serving the file: PageDir
	// ("pages/<slug>", empty for the root page) is the document base, DataPrefix is
	// prepended by the runtime to DocumentDB collections and shared documents.
	PageSlug   string
	PageDir    string
	DataPrefix string
}

// Page is the public description of an artefact page: what a viewer needs to list
// and open it, nothing about its files or template.
type Page struct {
	Slug  string
	Title string
	Dir   string
}

type CollectionStat struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

type DocDBStats struct {
	ArtefactID   string           `json:"artefact_id"`
	SchemaName   string           `json:"schema_name,omitempty"`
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
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

type ListOptions struct {
	Filter json.RawMessage
	Limit  int
	Offset int
}

type SortField struct {
	Field string `json:"field"`
	Dir   string `json:"dir,omitempty"`
	Type  string `json:"type,omitempty"`
}

type QuerySpec struct {
	Where  json.RawMessage `json:"where,omitempty"`
	Sort   []SortField     `json:"sort,omitempty"`
	Limit  int             `json:"limit,omitempty"`
	Offset int             `json:"offset,omitempty"`
}

type QueryResult struct {
	Items []Document `json:"items"`
	Total int64      `json:"total"`
}

// Caller is the verified identity of a DocumentDB request: the session (or public)
// role and the principal (user ID, "anon:" pseudonym, or empty).
type Caller struct {
	Role      string
	Principal string
}

// Change is a committed DocumentDB write resolved once for every subscriber of a
// replica. Document is nil for deletes or when the document is already gone; CreatedBy
// is its author principal, never sent to clients.
type Change struct {
	ReadOwn   bool
	Document  *Document
	CreatedBy string
}

// CRDTUpdate is one opaque shared document update.
type CRDTUpdate struct {
	Seq    int64  `json:"seq"`
	Update []byte `json:"update"`
}

// CRDTState rebuilds a shared document: Snapshot (omitted when the caller is past it)
// then Updates in order. Compact asks a writer to upload a merged snapshot.
type CRDTState struct {
	Snapshot    []byte       `json:"snapshot,omitempty"`
	SnapshotSeq int64        `json:"snapshot_seq"`
	HeadSeq     int64        `json:"head_seq"`
	Updates     []CRDTUpdate `json:"updates"`
	Compact     bool         `json:"compact"`
}

// CRDTAppend is the log position of an appended update.
type CRDTAppend struct {
	Seq     int64 `json:"seq"`
	Compact bool  `json:"compact"`
}

// PublicGate is the public access in force ("none", "read" or "contribute"), whether
// or not a password protects it, and the binding of the current password (empty when
// the link has none). ExpiresAt is when the public link lapses (zero: never).
type PublicGate struct {
	Level     string
	Binding   string
	ExpiresAt time.Time
}

// FileCaller is the verified identity of a visitor file request: the session (or
// public) role and the signed-in user, empty for anonymous visitors.
type FileCaller struct {
	Role        string
	UserID      string
	DisplayName string
}

// VisitorFile is visitor file metadata as the caller may see it (CreatedByName only for
// editors and owners). Content is set only when serving the bytes.
type VisitorFile struct {
	ID            string    `json:"id"`
	Bucket        string    `json:"bucket"`
	Page          string    `json:"page"`
	Name          string    `json:"name"`
	ContentType   string    `json:"content_type"`
	Size          int64     `json:"size"`
	SHA256        string    `json:"sha256"`
	Mine          bool      `json:"mine"`
	CreatedByName string    `json:"created_by_name,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	Content       []byte    `json:"-"`
}

// FileListOptions selects a page of a bucket; Mine keeps the caller's own files.
type FileListOptions struct {
	Mine   bool
	Limit  int
	Offset int
}

type FileList struct {
	Items []VisitorFile `json:"items"`
	Total int64         `json:"total"`
}

// VisitorFiles is the renderer's port to visitor file storage; every call re-applies
// the bucket rules for the caller and answers domain.ErrFileNotFound for hidden files.
type VisitorFiles interface {
	UploadVisitorFile(ctx context.Context, artefactID string, caller FileCaller, bucket, name string, data []byte) (VisitorFile, error)
	ListVisitorFiles(ctx context.Context, artefactID string, caller FileCaller, bucket string, opts FileListOptions) (FileList, error)
	GetVisitorFile(ctx context.Context, artefactID string, caller FileCaller, bucket, fileID string) (VisitorFile, error)
	DeleteVisitorFile(ctx context.Context, artefactID string, caller FileCaller, bucket, fileID string) error
	OpenVisitorFile(ctx context.Context, artefactID string, caller FileCaller, fileID string) (VisitorFile, error)
	StatVisitorFile(ctx context.Context, artefactID string, caller FileCaller, fileID string) (VisitorFile, error)
	OpenVisitorFileRange(ctx context.Context, artefactID string, caller FileCaller, fileID string, start, length int64) (VisitorFile, error)
}

type Artefacts interface {
	VisitorFiles
	// GetPublicAccess is the public access open WITHOUT a password: "none" when the
	// link is password protected, so tabless anonymous requests never get in.
	GetPublicAccess(ctx context.Context, artefactID string) (string, error)
	// PublicGate returns the public access and password binding of an artefact.
	PublicGate(ctx context.Context, artefactID string) (PublicGate, error)
	// VerifyPublicPassword admits an anonymous visitor (see domain.ErrPasswordRequired,
	// domain.ErrPasswordInvalid); unknown or non-public artefacts give domain.ErrNotFound.
	VerifyPublicPassword(ctx context.Context, artefactID, password string) (PublicGate, error)
	// RecordView counts one successful render exchange, storing nothing about the viewer.
	RecordView(ctx context.Context, artefactID string) error
	// GetFile serves a file of versionNum, 0 meaning the current version.
	GetFile(ctx context.Context, artefactID, filePath string, versionNum int) (File, error)
	// GetPages lists the pages of versionNum, 0 meaning the current version.
	GetPages(ctx context.Context, artefactID string, versionNum int) ([]Page, error)
	// GetTitle returns the artefact title for versionNum, 0 meaning the current version.
	GetTitle(ctx context.Context, artefactID string, versionNum int) (string, error)
	DocDBStats(ctx context.Context, artefactID string) (DocDBStats, error)
	ListDocuments(ctx context.Context, artefactID string, caller Caller, collection string, opts ListOptions) ([]Document, error)
	QueryDocuments(ctx context.Context, artefactID string, caller Caller, collection string, spec QuerySpec) (QueryResult, error)
	GetDocument(ctx context.Context, artefactID string, caller Caller, collection, docID string) (Document, error)
	PutDocument(ctx context.Context, artefactID string, caller Caller, collection, docID string, data json.RawMessage, expectedVersion *int) (Document, error)
	DeleteDocument(ctx context.Context, artefactID string, caller Caller, collection, docID string) error
	// DocumentChange returns domain.ErrNotFound when the artefact is gone, trashed or has
	// no DocumentDB.
	DocumentChange(ctx context.Context, artefactID, collection, docID string, withDocument bool) (Change, error)
	LoadCRDT(ctx context.Context, artefactID, name string, since int64) (CRDTState, error)
	AppendCRDT(ctx context.Context, artefactID string, caller Caller, name string, update []byte) (CRDTAppend, error)
	CompactCRDT(ctx context.Context, artefactID string, caller Caller, name string, snapshot []byte, uptoSeq int64) error
	// CRDTUpdate returns domain.ErrNotFound once the update was compacted away.
	CRDTUpdate(ctx context.Context, artefactID, name string, seq int64) ([]byte, error)
}
