// Package sharerepo declares the outbound persistence port for artefact shares.
package sharerepo

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

// ShareRepository persists per-user and per-group artefact shares.
type ShareRepository interface {
	Upsert(ctx context.Context, s *domain.Share) error
	Delete(ctx context.Context, artefactID domain.ArtefactID, principalType domain.PrincipalType, principalID string) error
	ListByArtefact(ctx context.Context, artefactID domain.ArtefactID) ([]*domain.Share, error)
}
