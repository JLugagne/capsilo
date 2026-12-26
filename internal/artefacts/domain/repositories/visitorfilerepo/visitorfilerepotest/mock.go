// Package visitorfilerepotest provides a function-based test double for visitorfilerepo.
package visitorfilerepotest

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/visitorfilerepo"
)

type MockVisitorFileRepository struct {
	CreateFn    func(ctx context.Context, f domain.VisitorFile, dataQuota int64) error
	FindFn      func(ctx context.Context, artefactID domain.ArtefactID, id string) (domain.VisitorFile, error)
	OpenFn      func(ctx context.Context, artefactID domain.ArtefactID, id string) (domain.VisitorFile, error)
	OpenRangeFn func(ctx context.Context, artefactID domain.ArtefactID, id string, start, length int64) (domain.VisitorFile, error)
	ListFn      func(ctx context.Context, artefactID domain.ArtefactID, filter visitorfilerepo.ListFilter) (visitorfilerepo.Page, error)
	DeleteFn    func(ctx context.Context, artefactID domain.ArtefactID, id string) error
	UsedBytesFn func(ctx context.Context, artefactID domain.ArtefactID) (int64, error)
	BucketsFn   func(ctx context.Context, artefactID domain.ArtefactID) ([]visitorfilerepo.BucketUsage, error)
}

var _ visitorfilerepo.VisitorFileRepository = (*MockVisitorFileRepository)(nil)

func (m *MockVisitorFileRepository) Create(ctx context.Context, f domain.VisitorFile, dataQuota int64) error {
	if m.CreateFn == nil {
		panic("MockVisitorFileRepository.CreateFn not set")
	}
	return m.CreateFn(ctx, f, dataQuota)
}

func (m *MockVisitorFileRepository) Find(ctx context.Context, artefactID domain.ArtefactID, id string) (domain.VisitorFile, error) {
	if m.FindFn == nil {
		panic("MockVisitorFileRepository.FindFn not set")
	}
	return m.FindFn(ctx, artefactID, id)
}

func (m *MockVisitorFileRepository) Open(ctx context.Context, artefactID domain.ArtefactID, id string) (domain.VisitorFile, error) {
	if m.OpenFn == nil {
		panic("MockVisitorFileRepository.OpenFn not set")
	}
	return m.OpenFn(ctx, artefactID, id)
}

func (m *MockVisitorFileRepository) OpenRange(ctx context.Context, artefactID domain.ArtefactID, id string, start, length int64) (domain.VisitorFile, error) {
	if m.OpenRangeFn == nil {
		panic("MockVisitorFileRepository.OpenRangeFn not set")
	}
	return m.OpenRangeFn(ctx, artefactID, id, start, length)
}

func (m *MockVisitorFileRepository) List(ctx context.Context, artefactID domain.ArtefactID, filter visitorfilerepo.ListFilter) (visitorfilerepo.Page, error) {
	if m.ListFn == nil {
		panic("MockVisitorFileRepository.ListFn not set")
	}
	return m.ListFn(ctx, artefactID, filter)
}

func (m *MockVisitorFileRepository) Delete(ctx context.Context, artefactID domain.ArtefactID, id string) error {
	if m.DeleteFn == nil {
		panic("MockVisitorFileRepository.DeleteFn not set")
	}
	return m.DeleteFn(ctx, artefactID, id)
}

func (m *MockVisitorFileRepository) UsedBytes(ctx context.Context, artefactID domain.ArtefactID) (int64, error) {
	if m.UsedBytesFn == nil {
		panic("MockVisitorFileRepository.UsedBytesFn not set")
	}
	return m.UsedBytesFn(ctx, artefactID)
}

func (m *MockVisitorFileRepository) Buckets(ctx context.Context, artefactID domain.ArtefactID) ([]visitorfilerepo.BucketUsage, error) {
	if m.BucketsFn == nil {
		panic("MockVisitorFileRepository.BucketsFn not set")
	}
	return m.BucketsFn(ctx, artefactID)
}
