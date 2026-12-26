// Package docdbuc declares inbound use-case ports for per-artefact DocumentDBs.
package docdbuc

import (
	"context"
	"encoding/json"

	"github.com/JLugagne/capsilo/internal/docdb/domain"
	"github.com/JLugagne/capsilo/internal/docdb/domain/engine"
)

// SchemaCommands manage per-artefact schema lifecycle (backend only).
type SchemaCommands interface {
	Provision(ctx context.Context, artefactID string, maxSizeBytes *int64) (*domain.SchemaInfo, error)
	UpdateQuota(ctx context.Context, artefactID string, maxSizeBytes int64) (*domain.SchemaInfo, error)
	Drop(ctx context.Context, artefactID string) error
	// SetRules replaces the collection access rules (domain.ErrInvalidRules when invalid).
	SetRules(ctx context.Context, artefactID string, rules domain.Rules) (*domain.SchemaInfo, error)
	// UsedBytes returns the current on-disk size of the databases of artefactIDs, for
	// the per-user storage quota; artefacts without a database are absent.
	UsedBytes(ctx context.Context, artefactIDs []string) (map[string]int64, error)
}

// InstanceStatsQueries serves DocumentDB aggregates to the admin context (backend
// only); the result never identifies a database.
type InstanceStatsQueries interface {
	InstanceStats(ctx context.Context) (domain.InstanceStats, error)
}

// DocumentCommands mutate JSONB documents inside an artefact's isolated schema,
// enforcing the collection rules for the caller: domain.ErrReadOnly when the caller
// cannot write at all, domain.ErrPolicyDenied when the collection rule forbids it.
type DocumentCommands interface {
	PutDocument(ctx context.Context, artefactID, collection, id string, data json.RawMessage, expectedVersion *int, caller domain.Caller) (domain.Document, error)
	DeleteDocument(ctx context.Context, artefactID, collection, id string, caller domain.Caller) error
}

// DocumentQueries inspect stats and read documents inside an artefact's isolated schema;
// read_own collections only return the caller's own documents to non-privileged callers.
type DocumentQueries interface {
	GetSchemaInfo(ctx context.Context, artefactID string) (*domain.SchemaInfo, error)
	Stats(ctx context.Context, artefactID string) (domain.Stats, error)
	ListDocuments(ctx context.Context, artefactID, collection string, opts engine.ListOptions, caller domain.Caller) ([]domain.Document, error)
	QueryDocuments(ctx context.Context, artefactID, collection string, spec domain.QuerySpec, caller domain.Caller) (domain.QueryResult, error)
	GetDocument(ctx context.Context, artefactID, collection, id string, caller domain.Caller) (domain.Document, error)
}
