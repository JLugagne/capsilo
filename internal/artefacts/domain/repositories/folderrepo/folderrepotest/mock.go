// Package folderrepotest provides function-based test doubles for folderrepo.
package folderrepotest

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/folderrepo"
)

type MockFolderRepository struct {
	CreateFn           func(ctx context.Context, f *domain.Folder) error
	UpdateFn           func(ctx context.Context, f *domain.Folder) error
	DeleteFn           func(ctx context.Context, id domain.FolderID, ownerID domain.UserID) error
	FindByIDForOwnerFn func(ctx context.Context, id domain.FolderID, ownerID domain.UserID) (*domain.Folder, error)
	ListByOwnerFn      func(ctx context.Context, ownerID domain.UserID) ([]*domain.Folder, error)
}

var _ folderrepo.FolderRepository = (*MockFolderRepository)(nil)

func (m *MockFolderRepository) Create(ctx context.Context, f *domain.Folder) error {
	if m.CreateFn == nil {
		panic("MockFolderRepository.CreateFn not set")
	}
	return m.CreateFn(ctx, f)
}

func (m *MockFolderRepository) Update(ctx context.Context, f *domain.Folder) error {
	if m.UpdateFn == nil {
		panic("MockFolderRepository.UpdateFn not set")
	}
	return m.UpdateFn(ctx, f)
}

func (m *MockFolderRepository) Delete(ctx context.Context, id domain.FolderID, ownerID domain.UserID) error {
	if m.DeleteFn == nil {
		panic("MockFolderRepository.DeleteFn not set")
	}
	return m.DeleteFn(ctx, id, ownerID)
}

func (m *MockFolderRepository) FindByIDForOwner(ctx context.Context, id domain.FolderID, ownerID domain.UserID) (*domain.Folder, error) {
	if m.FindByIDForOwnerFn == nil {
		panic("MockFolderRepository.FindByIDForOwnerFn not set")
	}
	return m.FindByIDForOwnerFn(ctx, id, ownerID)
}

func (m *MockFolderRepository) ListByOwner(ctx context.Context, ownerID domain.UserID) ([]*domain.Folder, error) {
	if m.ListByOwnerFn == nil {
		panic("MockFolderRepository.ListByOwnerFn not set")
	}
	return m.ListByOwnerFn(ctx, ownerID)
}
