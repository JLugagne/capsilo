// Package searchrepo declares the full-text search index port of the artefacts context.
package searchrepo

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

// Query searches the artefacts a user can read: owned, shared with the user or one of
// Groups, or open to the organization. Trashed artefacts never match.
type Query struct {
	Text   string
	UserID domain.UserID
	Groups []string
	Limit  int
	Offset int
	// HeadlineStart and HeadlineStop delimit the matched words in Hit.Headline. They
	// must be alphanumeric and unguessable by artefact authors.
	HeadlineStart string
	HeadlineStop  string
}

// Hit is a matching artefact with the caller's best share role (domain.RoleNone
// without share) and its highlighted description and content.
type Hit struct {
	Artefact  *domain.Artefact
	ShareRole domain.Role
	Rank      float64
	Headline  string
}

// Unindexed is an artefact, trashed or not, that has no search entry yet.
type Unindexed struct {
	ID             domain.ArtefactID
	CurrentVersion int
	EntryFile      string
}

// SearchRepository maintains one search entry per artefact: title and description
// (weight A, read from the artefact row) and the text of its current version
// (weight C). It is unavailable to the restricted renderer role.
type SearchRepository interface {
	// Index replaces the indexed content of an existing artefact and re-reads its
	// title and description; call it in the unit of work that publishes the version.
	Index(ctx context.Context, id domain.ArtefactID, content string) error
	// IndexMissing is Index for an artefact without entry; it never overwrites one.
	IndexMissing(ctx context.Context, id domain.ArtefactID, content string) error
	// RefreshMetadata re-reads the title and description, keeping the indexed content.
	RefreshMetadata(ctx context.Context, id domain.ArtefactID) error
	// ListUnindexed lists up to limit artefacts without entry, by id after the given one.
	ListUnindexed(ctx context.Context, after domain.ArtefactID, limit int) ([]Unindexed, error)
	// Search returns the hits ranked best first, then most recently updated.
	Search(ctx context.Context, q Query) ([]Hit, error)
}
