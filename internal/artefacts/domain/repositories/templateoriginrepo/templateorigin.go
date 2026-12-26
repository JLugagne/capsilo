// Package templateoriginrepo declares the persistence port of template origins: which
// template each page of an artefact was created from, and the base its upgrades merge
// from. Backend pod only: the renderer role has no access to the table.
package templateoriginrepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

// ExampleWithoutOrigin is an example artefact created before template origins existed.
type ExampleWithoutOrigin struct {
	ArtefactID  domain.ArtefactID
	TemplateKey string
}

type TemplateOriginRepository interface {
	// Put creates or replaces the origin of (o.ArtefactID, o.Page), keeping its CreatedAt
	// when it already exists.
	Put(ctx context.Context, o domain.TemplateOrigin) error
	// PutIfAbsent creates the origin unless one exists for (o.ArtefactID, o.Page) and
	// reports whether it did; concurrent callers never overwrite each other.
	PutIfAbsent(ctx context.Context, o domain.TemplateOrigin) (bool, error)
	// List returns the origins of an artefact ordered by page.
	List(ctx context.Context, id domain.ArtefactID) ([]domain.TemplateOrigin, error)
	// Delete forgets the origin of one page; absent origins are not an error.
	Delete(ctx context.Context, id domain.ArtefactID, page string) error
	// Copy duplicates every origin of from onto to (a fork), stamped at.
	Copy(ctx context.Context, from, to domain.ArtefactID, at time.Time) error
	// ListExamplesWithoutOrigin pages, by artefact id after after, the artefacts listed
	// in the examples table that have no origin at all.
	ListExamplesWithoutOrigin(ctx context.Context, after domain.ArtefactID, limit int) ([]ExampleWithoutOrigin, error)
}
