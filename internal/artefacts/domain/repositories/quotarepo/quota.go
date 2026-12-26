// Package quotarepo declares the persistence port of per-user storage usage and the
// per-user quota overrides set by administrators (backend pod only).
package quotarepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

type QuotaRepository interface {
	// LockOwner serialises the quota-checked writes of owner until the surrounding
	// transaction ends, so concurrent writes cannot both pass the check. Only meaningful
	// on a transaction-bound repository.
	LockOwner(ctx context.Context, owner domain.UserID) error
	// FileBytes sums, per owner, the distinct blobs referenced by any version of any
	// artefact they own, trashed ones included. Owners without files are absent.
	FileBytes(ctx context.Context, owners []domain.UserID) (map[domain.UserID]int64, error)
	// VisitorFileBytes sums, per owner, the visitor files of every artefact they own,
	// trashed ones included. Owners without visitor files are absent.
	VisitorFileBytes(ctx context.Context, owners []domain.UserID) (map[domain.UserID]int64, error)
	// DocDBArtefacts lists, per owner, their artefacts with a DocumentDB, trashed ones
	// included.
	DocDBArtefacts(ctx context.Context, owners []domain.UserID) (map[domain.UserID][]domain.ArtefactID, error)
	// Overrides returns the per-user limits set by administrators; users without one
	// are absent.
	Overrides(ctx context.Context, users []domain.UserID) (map[domain.UserID]int64, error)
	SetOverride(ctx context.Context, user domain.UserID, maxBytes int64, now time.Time) error
	// DeleteOverride is a no-op when the user has no override.
	DeleteOverride(ctx context.Context, user domain.UserID) error
}
