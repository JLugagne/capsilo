// Package eventrepotest provides a function-field mock of eventrepo.EventRepository.
package eventrepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/eventrepo"
)

type MockEventRepository struct {
	RecordFn func(ctx context.Context, ev domain.Event) error
	ListFn   func(ctx context.Context, artefactID domain.ArtefactID, before *domain.EventID, limit int) ([]domain.Event, error)
	PurgeFn  func(ctx context.Context, before time.Time) (int64, error)
}

var _ eventrepo.EventRepository = (*MockEventRepository)(nil)

func (m *MockEventRepository) Record(ctx context.Context, ev domain.Event) error {
	if m.RecordFn == nil {
		panic("MockEventRepository.RecordFn not set")
	}
	return m.RecordFn(ctx, ev)
}

func (m *MockEventRepository) List(ctx context.Context, artefactID domain.ArtefactID, before *domain.EventID, limit int) ([]domain.Event, error) {
	if m.ListFn == nil {
		panic("MockEventRepository.ListFn not set")
	}
	return m.ListFn(ctx, artefactID, before, limit)
}

func (m *MockEventRepository) Purge(ctx context.Context, before time.Time) (int64, error) {
	if m.PurgeFn == nil {
		panic("MockEventRepository.PurgeFn not set")
	}
	return m.PurgeFn(ctx, before)
}
