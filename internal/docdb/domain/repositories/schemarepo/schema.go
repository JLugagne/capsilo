// Package schemarepo declares the outbound persistence port for artefact DocumentDB schema metadata.
package schemarepo

import (
	"context"

	"github.com/JLugagne/capsilo/internal/docdb/domain"
)

// EncryptedPasswordRow holds an artefact's encrypted DocumentDB role password for key rotation.
type EncryptedPasswordRow struct {
	ArtefactID        string
	EncryptedPassword string
}

// SchemaRepository persists docdb_schemas metadata.
// FindByArtefactID returns domain.ErrSchemaNotFound when no schema is provisioned.
type SchemaRepository interface {
	Create(ctx context.Context, info *domain.SchemaInfo) error
	FindByArtefactID(ctx context.Context, artefactID string) (*domain.SchemaInfo, error)
	UpdateQuota(ctx context.Context, info *domain.SchemaInfo) error
	UpdateRules(ctx context.Context, info *domain.SchemaInfo) error
	Delete(ctx context.Context, artefactID string) error
	// ListEncryptedPasswordsForUpdate returns all docdb_schemas rows locked FOR UPDATE
	// in deterministic artefact_id order. Call inside a transaction.
	ListEncryptedPasswordsForUpdate(ctx context.Context) ([]EncryptedPasswordRow, error)
	// UpdateEncryptedPassword replaces encrypted_password for artefactID, returning
	// domain.ErrSchemaNotFound when no row matches.
	UpdateEncryptedPassword(ctx context.Context, artefactID, encryptedPassword string) error
	// Usage returns the size and quota of every provisioned database.
	Usage(ctx context.Context) ([]domain.SchemaUsage, error)
	// UsedBytes returns the current on-disk size of the databases of artefactIDs;
	// artefacts without a database are absent.
	UsedBytes(ctx context.Context, artefactIDs []string) (map[string]int64, error)
}
