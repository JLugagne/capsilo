// Package engine declares the outbound ports for PostgreSQL schema provisioning
// (backend admin only) and isolated per-artefact document operations (via per-schema role).
package engine

import (
	"context"
	"encoding/json"

	"github.com/JLugagne/capsilo/internal/docdb/domain"
)

// ListOptions filters documents within a collection.
type ListOptions struct {
	Filter json.RawMessage // optional JSONB containment (@>) filter
	Limit  int
	Offset int
}

// AdminEngine provisions and tears down isolated PostgreSQL schemas and roles.
// Only wired on the backend pod (never on the limited-privilege frontend pod).
type AdminEngine interface {
	ProvisionSchema(ctx context.Context, schemaName, roleName, password string, maxSizeBytes int64) error
	UpdateQuota(ctx context.Context, schemaName string, maxSizeBytes int64) error
	DropSchema(ctx context.Context, schemaName, roleName string) error
}

// Credentials holds decrypted per-artefact PostgreSQL role credentials.
type Credentials struct {
	ArtefactID string
	SchemaName string
	RoleName   string
	Password   string
}

// DocumentEngine executes JSONB document queries strictly as the artefact's isolated role.
// Every read and write enforces the given domain.Access inside its SQL statement, so a
// concurrent change of authorship can never bypass it. Writes return
// domain.ErrPolicyDenied when the access forbids them. Every committed Put and Delete
// publishes a domain.Change on domain.ChangeChannel in the same transaction.
type DocumentEngine interface {
	Stats(ctx context.Context, creds Credentials) (domain.Stats, error)
	List(ctx context.Context, creds Credentials, collection string, opts ListOptions, access domain.Access) ([]domain.Document, error)
	Query(ctx context.Context, creds Credentials, collection string, spec domain.QuerySpec, access domain.Access) (domain.QueryResult, error)
	Get(ctx context.Context, creds Credentials, collection, id string, access domain.Access) (domain.Document, error)
	Put(ctx context.Context, creds Credentials, collection, id string, data json.RawMessage, expectedVersion *int, access domain.Access) (domain.Document, error)
	Delete(ctx context.Context, creds Credentials, collection, id string, access domain.Access) error
	EvictPool(artefactID string)
}
