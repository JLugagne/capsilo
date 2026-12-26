// Package sharerepotest provides function-based test doubles for sharerepo.
package sharerepotest

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo"
)

type MockShareRepository struct {
	UpsertFn         func(ctx context.Context, s *domain.Share) error
	DeleteFn         func(ctx context.Context, artefactID domain.ArtefactID, principalType domain.PrincipalType, principalID string) error
	ListByArtefactFn func(ctx context.Context, artefactID domain.ArtefactID) ([]*domain.Share, error)
}

var _ sharerepo.ShareRepository = (*MockShareRepository)(nil)

func (m *MockShareRepository) Upsert(ctx context.Context, s *domain.Share) error {
	if m.UpsertFn == nil {
		panic("MockShareRepository.UpsertFn not set")
	}
	return m.UpsertFn(ctx, s)
}

func (m *MockShareRepository) Delete(ctx context.Context, artefactID domain.ArtefactID, principalType domain.PrincipalType, principalID string) error {
	if m.DeleteFn == nil {
		panic("MockShareRepository.DeleteFn not set")
	}
	return m.DeleteFn(ctx, artefactID, principalType, principalID)
}

func (m *MockShareRepository) ListByArtefact(ctx context.Context, artefactID domain.ArtefactID) ([]*domain.Share, error) {
	if m.ListByArtefactFn == nil {
		panic("MockShareRepository.ListByArtefactFn not set")
	}
	return m.ListByArtefactFn(ctx, artefactID)
}
