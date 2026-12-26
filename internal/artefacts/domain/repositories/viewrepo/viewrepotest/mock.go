// Package viewrepotest provides a function-field mock of viewrepo.ViewRepository.
package viewrepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/viewrepo"
)

type MockViewRepository struct {
	IncrementFn func(ctx context.Context, artefactID domain.ArtefactID, at time.Time) error
	ListFn      func(ctx context.Context, artefactID domain.ArtefactID, from, to time.Time) ([]domain.DailyViews, error)
}

var _ viewrepo.ViewRepository = (*MockViewRepository)(nil)

func (m *MockViewRepository) Increment(ctx context.Context, artefactID domain.ArtefactID, at time.Time) error {
	if m.IncrementFn == nil {
		panic("MockViewRepository.IncrementFn not set")
	}
	return m.IncrementFn(ctx, artefactID, at)
}

func (m *MockViewRepository) List(ctx context.Context, artefactID domain.ArtefactID, from, to time.Time) ([]domain.DailyViews, error) {
	if m.ListFn == nil {
		panic("MockViewRepository.ListFn not set")
	}
	return m.ListFn(ctx, artefactID, from, to)
}
