// Package visitorfilerepo declares the storage port of the files visitors upload to an
// artefact. PostgreSQL implements it today; an object store can replace it later.
package visitorfilerepo

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

// ListFilter selects one page of a bucket, newest first. A non-empty CreatedBy keeps
// that uploader's files only.
type ListFilter struct {
	Bucket    string
	CreatedBy domain.UserID
	Limit     int
	Offset    int
}

// Page is one page of metadata (Content is never loaded) and the total of the filter.
type Page struct {
	Items []domain.VisitorFile
	Total int64
}

// BucketUsage counts the files and bytes of one bucket.
type BucketUsage struct {
	Bucket string
	Files  int64
	Bytes  int64
}

// VisitorFileRepository stores visitor files. Every lookup is scoped to artefactID:
// a file of another artefact answers domain.ErrFileNotFound.
type VisitorFileRepository interface {
	// Create stores f unless its artefact's visitor files plus DocumentDB would then take
	// more than dataQuota bytes (domain.ErrDataQuotaExceeded). It holds the artefact's
	// data quota lock, shared with DocumentDB writes, so concurrent uploads and document
	// writes cannot overshoot the quota together.
	Create(ctx context.Context, f domain.VisitorFile, dataQuota int64) error
	// Find returns the metadata of a file, without Content.
	Find(ctx context.Context, artefactID domain.ArtefactID, id string) (domain.VisitorFile, error)
	// Open returns a file with its Content.
	Open(ctx context.Context, artefactID domain.ArtefactID, id string) (domain.VisitorFile, error)
	// OpenRange returns metadata and the byte slice [start, start+length) of Content
	// (0-indexed start) without loading the whole BYTEA value.
	OpenRange(ctx context.Context, artefactID domain.ArtefactID, id string, start, length int64) (domain.VisitorFile, error)
	List(ctx context.Context, artefactID domain.ArtefactID, filter ListFilter) (Page, error)
	// Delete answers domain.ErrFileNotFound when the file is already gone.
	Delete(ctx context.Context, artefactID domain.ArtefactID, id string) error
	// UsedBytes sums the visitor files of an artefact.
	UsedBytes(ctx context.Context, artefactID domain.ArtefactID) (int64, error)
	// Buckets lists the buckets holding at least one file, by name.
	Buckets(ctx context.Context, artefactID domain.ArtefactID) ([]BucketUsage, error)
}
