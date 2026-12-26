package artefactuc

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/visitorfilerepo"
)

// VisitorFileView is a visitor file as one caller sees it: CreatedBy and CreatedByName
// are only kept for editors and owners; Mine tells the uploader their own files.
type VisitorFileView struct {
	File domain.VisitorFile
	Mine bool
}

// VisitorFileList is one page of a bucket and the total of the filter.
type VisitorFileList struct {
	Items []VisitorFileView
	Total int64
}

// VisitorFileListInput selects a page of a bucket; Mine keeps the caller's own files.
type VisitorFileListInput struct {
	Bucket string
	Mine   bool
	Limit  int
	Offset int
}

// VisitorFileCommands manage visitor uploads from the control plane (REST and MCP).
// Every call answers domain.ErrArtefactNotFound without read access, so a private
// artefact is never revealed, and domain.ErrForbidden below editor.
type VisitorFileCommands interface {
	// SetVisitorUploads turns visitor uploads on or off (editor+). Turning them on needs
	// the owner below their storage quota (domain.ErrStorageQuotaExceeded). Recorded as
	// uploads.enable / uploads.disable; existing files are kept when turned off.
	SetVisitorUploads(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, enabled bool) (*domain.Artefact, error)
	// SetFileRules replaces the bucket rules (owner only, like DocumentDB rules);
	// domain.ErrInvalidFileRules.
	SetFileRules(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, rules domain.FileRules) (domain.FileRules, error)
	// SetDataQuota sets the artefact data quota (owner only), shared by the DocumentDB and
	// the visitor files, whether or not the DocumentDB is on: domain.ErrInvalidDataQuota
	// outside 64 KiB..the hard maximum; raising it needs the owner below their storage
	// quota (domain.ErrStorageQuotaExceeded).
	SetDataQuota(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, maxBytes int64) (*domain.Artefact, error)
	// DeleteVisitorFile deletes any file of the artefact (editor+), uploads on or off.
	DeleteVisitorFile(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, fileID string) error
}

// VisitorFileQueries read visitor files with the caller's bucket rules: read_own
// buckets show non-editors their own files only, and a hidden file is not found.
type VisitorFileQueries interface {
	GetFileRules(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) (domain.FileRules, error)
	// VisitorFileBuckets lists the buckets holding files with their counts (editor+).
	VisitorFileBuckets(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) ([]visitorfilerepo.BucketUsage, error)
	ListVisitorFiles(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in VisitorFileListInput) (VisitorFileList, error)
	// GetVisitorFile returns metadata only.
	GetVisitorFile(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, fileID string) (VisitorFileView, error)
	// ReadVisitorFile returns the file with its Content.
	ReadVisitorFile(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, fileID string) (VisitorFileView, error)
}

// RenderFileCaller is the verified identity of a renderer visitor file request: the
// session (or public) role and the signed-in user, empty for anonymous visitors.
type RenderFileCaller struct {
	Role        domain.Role
	UserID      domain.UserID
	DisplayName string
}

// VisitorFileRender serves visitor files to the renderer, through the same session
// and public link gate as DocumentDB requests. Unknown, trashed and hidden files and
// artefacts answer domain.ErrNotFound (or a wrapped code).
type VisitorFileRender interface {
	// UploadVisitorFileForRender stores an upload. Errors, in order:
	// domain.ErrSignInRequired for anonymous callers, domain.ErrForbidden below
	// contribute, domain.ErrUploadsDisabled, domain.ErrInvalidBucket,
	// domain.ErrFilePolicyDenied, domain.ErrEmptyVisitorFile,
	// domain.ErrVisitorFileTooLarge, domain.ErrUnsupportedFileType, then
	// domain.ErrDataQuotaExceeded when DocumentDB plus files would exceed the artefact
	// data quota.
	UploadVisitorFileForRender(ctx context.Context, artefactID domain.ArtefactID, caller RenderFileCaller, bucket, name string, data []byte) (VisitorFileView, error)
	ListVisitorFilesForRender(ctx context.Context, artefactID domain.ArtefactID, caller RenderFileCaller, in VisitorFileListInput) (VisitorFileList, error)
	// GetVisitorFileForRender returns metadata of a file of bucket.
	GetVisitorFileForRender(ctx context.Context, artefactID domain.ArtefactID, caller RenderFileCaller, bucket, fileID string) (VisitorFileView, error)
	// DeleteVisitorFileForRender applies the bucket rule (domain.ErrFilePolicyDenied);
	// while uploads are off only editors and owners delete (domain.ErrUploadsDisabled).
	DeleteVisitorFileForRender(ctx context.Context, artefactID domain.ArtefactID, caller RenderFileCaller, bucket, fileID string) error
	// OpenVisitorFileForRender returns a file with its Content, for serving.
	OpenVisitorFileForRender(ctx context.Context, artefactID domain.ArtefactID, caller RenderFileCaller, fileID string) (VisitorFileView, error)
	// StatVisitorFileForRender returns metadata of a file without loading Content.
	StatVisitorFileForRender(ctx context.Context, artefactID domain.ArtefactID, caller RenderFileCaller, fileID string) (VisitorFileView, error)
	// OpenVisitorFileRangeForRender returns metadata and the byte slice [start, start+length) of a file.
	OpenVisitorFileRangeForRender(ctx context.Context, artefactID domain.ArtefactID, caller RenderFileCaller, fileID string, start, length int64) (VisitorFileView, error)
}
