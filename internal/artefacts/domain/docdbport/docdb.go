// Package docdbport declares the anti-corruption port from artefacts to docdb.
package docdbport

import (
	"context"
	"encoding/json"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

type CollectionStat struct {
	Name  string
	Count int64
}

type Stats struct {
	ArtefactID   domain.ArtefactID
	SchemaName   string
	UsedBytes    int64
	MaxSizeBytes int64
	Collections  []CollectionStat
}

type Document struct {
	Collection string
	ID         string
	Data       json.RawMessage
	Version    int
	CreatedBy  string
	Mine       bool
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Caller identifies who performs a DocumentDB operation. Principal is the user ID,
// an "anon:" pseudonym for identified anonymous visitors, or empty.
type Caller struct {
	Principal  string
	CanWrite   bool
	Privileged bool
}

// CallerFor derives the DocumentDB permissions of a principal holding role:
// contribute+ writes, editor+ bypasses the collection rules.
func CallerFor(principal string, role domain.Role) Caller {
	return Caller{
		Principal:  principal,
		CanWrite:   role.AtLeast(domain.RoleContribute),
		Privileged: role.AtLeast(domain.RoleEditor),
	}
}

// Rules are the per-collection access policies (open, owner_write, append_only,
// read_own, editor_only). An empty Default means owner_write.
type Rules struct {
	Default     string            `json:"default,omitempty"`
	Collections map[string]string `json:"collections,omitempty"`
}

// PolicyReadOwn is the collection policy hiding other principals' documents from non-editors.
const PolicyReadOwn = "read_own"

// PolicyFor returns the policy applying to collection; owner_write when no rule matches.
func (r Rules) PolicyFor(collection string) string {
	if p, ok := r.Collections[collection]; ok {
		return p
	}
	if r.Default != "" {
		return r.Default
	}
	return "owner_write"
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
	Items []Document
	Total int64
}

// DocDB coordinates per-artefact PostgreSQL DocumentDB schemas and documents.
type DocDB interface {
	Provision(ctx context.Context, artefactID domain.ArtefactID, maxSizeBytes *int64) (int64, error)
	UpdateQuota(ctx context.Context, artefactID domain.ArtefactID, maxSizeBytes int64) (int64, error)
	Drop(ctx context.Context, artefactID domain.ArtefactID) error
	Stats(ctx context.Context, artefactID domain.ArtefactID) (Stats, error)
	// UsedBytes returns the current on-disk size of the provisioned DocumentDBs among
	// ids; artefacts without one are absent. Backend pod only.
	UsedBytes(ctx context.Context, ids []domain.ArtefactID) (map[domain.ArtefactID]int64, error)
	GetRules(ctx context.Context, artefactID domain.ArtefactID) (Rules, error)
	SetRules(ctx context.Context, artefactID domain.ArtefactID, rules Rules) (Rules, error)
	ListDocuments(ctx context.Context, artefactID domain.ArtefactID, collection string, opts ListOptions, caller Caller) ([]Document, error)
	QueryDocuments(ctx context.Context, artefactID domain.ArtefactID, collection string, spec QuerySpec, caller Caller) (QueryResult, error)
	GetDocument(ctx context.Context, artefactID domain.ArtefactID, collection, id string, caller Caller) (Document, error)
	PutDocument(ctx context.Context, artefactID domain.ArtefactID, collection, id string, data json.RawMessage, expectedVersion *int, caller Caller) (Document, error)
	DeleteDocument(ctx context.Context, artefactID domain.ArtefactID, collection, id string, caller Caller) error
}
