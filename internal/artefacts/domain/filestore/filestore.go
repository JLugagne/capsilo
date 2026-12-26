// Package filestore declares the outbound storage port for versioned artefact files
// (default implementation stores in PostgreSQL; swappable for S3/MinIO).
package filestore

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

// FileStore saves and reads artefact version files. Contents are stored once per
// SHA-256 and shared between versions and artefacts.
type FileStore interface {
	PutVersionFiles(ctx context.Context, versionID domain.VersionID, files []domain.ArtefactFile) error
	ListVersionFiles(ctx context.Context, versionID domain.VersionID) ([]domain.ArtefactFile, error)
	GetVersionFile(ctx context.Context, versionID domain.VersionID, filePath string) (domain.ArtefactFile, error)
	// DeleteVersionFiles drops the file references of the given versions and the
	// contents no other version references. Run it in the transaction that deletes
	// the versions so a concurrent publish cannot reference a purged content.
	DeleteVersionFiles(ctx context.Context, versionIDs []domain.VersionID) error
}
