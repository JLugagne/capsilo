// Package artefactrepotest provides function-based test doubles for artefactrepo.
package artefactrepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo"
)

type MockArtefactRepository struct {
	CreateFn          func(ctx context.Context, a *domain.Artefact) error
	UpdateFn          func(ctx context.Context, a *domain.Artefact) error
	DeleteFn          func(ctx context.Context, id domain.ArtefactID) error
	FindByIDFn        func(ctx context.Context, id domain.ArtefactID) (*domain.Artefact, error)
	ListOwnedFn       func(ctx context.Context, ownerID domain.UserID, folderID *domain.FolderID, rootOnly bool) ([]*domain.Artefact, error)
	ListPublicOwnedFn func(ctx context.Context, ownerID domain.UserID) ([]*domain.Artefact, error)
	ListSharedWithFn  func(ctx context.Context, userID domain.UserID, groups []string) ([]artefactrepo.SharedItem, error)
	DetachFolderFn    func(ctx context.Context, folderID domain.FolderID, ownerID domain.UserID) error
	CreateVersionFn   func(ctx context.Context, v *domain.ArtefactVersion) error
	FindVersionFn     func(ctx context.Context, artefactID domain.ArtefactID, versionNum int) (*domain.ArtefactVersion, error)
	ListVersionsFn    func(ctx context.Context, artefactID domain.ArtefactID) ([]*domain.ArtefactVersion, error)
	SetVersionLabelFn func(ctx context.Context, artefactID domain.ArtefactID, versionNum int, label string) (*domain.ArtefactVersion, error)

	TrashFn                   func(ctx context.Context, id domain.ArtefactID, at time.Time) error
	RestoreFn                 func(ctx context.Context, id domain.ArtefactID, ownerID domain.UserID, notBefore, now time.Time) error
	FindTrashedFn             func(ctx context.Context, id domain.ArtefactID, ownerID domain.UserID, notBefore time.Time) (*domain.Artefact, error)
	ListTrashedFn             func(ctx context.Context, ownerID domain.UserID, notBefore time.Time) ([]*domain.Artefact, error)
	ListTrashedBeforeFn       func(ctx context.Context, before time.Time, limit int) ([]*domain.Artefact, error)
	ListPublicWriteExpiringFn func(ctx context.Context, from, to time.Time, limit int) ([]*domain.Artefact, error)
	SetPublicPasswordFn       func(ctx context.Context, id domain.ArtefactID, hash string) error
	SetFileRulesFn            func(ctx context.Context, id domain.ArtefactID, rules domain.FileRules) error
	FindPublicPasswordFn      func(ctx context.Context, id domain.ArtefactID) (string, error)
	SetSlugFn                 func(ctx context.Context, id domain.ArtefactID, slug string) error
	FindBySlugFn              func(ctx context.Context, slug string) (*domain.Artefact, error)
}

func (m *MockArtefactRepository) SetSlug(ctx context.Context, id domain.ArtefactID, slug string) error {
	if m.SetSlugFn == nil {
		panic("MockArtefactRepository.SetSlugFn not set")
	}
	return m.SetSlugFn(ctx, id, slug)
}

func (m *MockArtefactRepository) FindBySlug(ctx context.Context, slug string) (*domain.Artefact, error) {
	if m.FindBySlugFn == nil {
		panic("MockArtefactRepository.FindBySlugFn not set")
	}
	return m.FindBySlugFn(ctx, slug)
}

func (m *MockArtefactRepository) SetFileRules(ctx context.Context, id domain.ArtefactID, rules domain.FileRules) error {
	if m.SetFileRulesFn == nil {
		panic("MockArtefactRepository.SetFileRulesFn not set")
	}
	return m.SetFileRulesFn(ctx, id, rules)
}

func (m *MockArtefactRepository) SetPublicPassword(ctx context.Context, id domain.ArtefactID, hash string) error {
	if m.SetPublicPasswordFn == nil {
		panic("MockArtefactRepository.SetPublicPasswordFn not set")
	}
	return m.SetPublicPasswordFn(ctx, id, hash)
}

func (m *MockArtefactRepository) FindPublicPassword(ctx context.Context, id domain.ArtefactID) (string, error) {
	if m.FindPublicPasswordFn == nil {
		panic("MockArtefactRepository.FindPublicPasswordFn not set")
	}
	return m.FindPublicPasswordFn(ctx, id)
}

func (m *MockArtefactRepository) ListPublicWriteExpiring(ctx context.Context, from, to time.Time, limit int) ([]*domain.Artefact, error) {
	if m.ListPublicWriteExpiringFn == nil {
		panic("MockArtefactRepository.ListPublicWriteExpiringFn not set")
	}
	return m.ListPublicWriteExpiringFn(ctx, from, to, limit)
}

var _ artefactrepo.ArtefactRepository = (*MockArtefactRepository)(nil)

func (m *MockArtefactRepository) Create(ctx context.Context, a *domain.Artefact) error {
	if m.CreateFn == nil {
		panic("MockArtefactRepository.CreateFn not set")
	}
	return m.CreateFn(ctx, a)
}

func (m *MockArtefactRepository) Update(ctx context.Context, a *domain.Artefact) error {
	if m.UpdateFn == nil {
		panic("MockArtefactRepository.UpdateFn not set")
	}
	return m.UpdateFn(ctx, a)
}

func (m *MockArtefactRepository) Delete(ctx context.Context, id domain.ArtefactID) error {
	if m.DeleteFn == nil {
		panic("MockArtefactRepository.DeleteFn not set")
	}
	return m.DeleteFn(ctx, id)
}

func (m *MockArtefactRepository) FindByID(ctx context.Context, id domain.ArtefactID) (*domain.Artefact, error) {
	if m.FindByIDFn == nil {
		panic("MockArtefactRepository.FindByIDFn not set")
	}
	return m.FindByIDFn(ctx, id)
}

func (m *MockArtefactRepository) ListOwned(ctx context.Context, ownerID domain.UserID, folderID *domain.FolderID, rootOnly bool) ([]*domain.Artefact, error) {
	if m.ListOwnedFn == nil {
		panic("MockArtefactRepository.ListOwnedFn not set")
	}
	return m.ListOwnedFn(ctx, ownerID, folderID, rootOnly)
}

func (m *MockArtefactRepository) ListPublicOwned(ctx context.Context, ownerID domain.UserID) ([]*domain.Artefact, error) {
	if m.ListPublicOwnedFn == nil {
		panic("MockArtefactRepository.ListPublicOwnedFn not set")
	}
	return m.ListPublicOwnedFn(ctx, ownerID)
}

func (m *MockArtefactRepository) ListSharedWith(ctx context.Context, userID domain.UserID, groups []string) ([]artefactrepo.SharedItem, error) {
	if m.ListSharedWithFn == nil {
		panic("MockArtefactRepository.ListSharedWithFn not set")
	}
	return m.ListSharedWithFn(ctx, userID, groups)
}

func (m *MockArtefactRepository) DetachFolder(ctx context.Context, folderID domain.FolderID, ownerID domain.UserID) error {
	if m.DetachFolderFn == nil {
		panic("MockArtefactRepository.DetachFolderFn not set")
	}
	return m.DetachFolderFn(ctx, folderID, ownerID)
}

func (m *MockArtefactRepository) CreateVersion(ctx context.Context, v *domain.ArtefactVersion) error {
	if m.CreateVersionFn == nil {
		panic("MockArtefactRepository.CreateVersionFn not set")
	}
	return m.CreateVersionFn(ctx, v)
}

func (m *MockArtefactRepository) FindVersion(ctx context.Context, artefactID domain.ArtefactID, versionNum int) (*domain.ArtefactVersion, error) {
	if m.FindVersionFn == nil {
		panic("MockArtefactRepository.FindVersionFn not set")
	}
	return m.FindVersionFn(ctx, artefactID, versionNum)
}

func (m *MockArtefactRepository) ListVersions(ctx context.Context, artefactID domain.ArtefactID) ([]*domain.ArtefactVersion, error) {
	if m.ListVersionsFn == nil {
		panic("MockArtefactRepository.ListVersionsFn not set")
	}
	return m.ListVersionsFn(ctx, artefactID)
}

func (m *MockArtefactRepository) SetVersionLabel(ctx context.Context, artefactID domain.ArtefactID, versionNum int, label string) (*domain.ArtefactVersion, error) {
	if m.SetVersionLabelFn == nil {
		panic("MockArtefactRepository.SetVersionLabelFn not set")
	}
	return m.SetVersionLabelFn(ctx, artefactID, versionNum, label)
}

func (m *MockArtefactRepository) Trash(ctx context.Context, id domain.ArtefactID, at time.Time) error {
	if m.TrashFn == nil {
		panic("MockArtefactRepository.TrashFn not set")
	}
	return m.TrashFn(ctx, id, at)
}

func (m *MockArtefactRepository) Restore(ctx context.Context, id domain.ArtefactID, ownerID domain.UserID, notBefore, now time.Time) error {
	if m.RestoreFn == nil {
		panic("MockArtefactRepository.RestoreFn not set")
	}
	return m.RestoreFn(ctx, id, ownerID, notBefore, now)
}

func (m *MockArtefactRepository) FindTrashed(ctx context.Context, id domain.ArtefactID, ownerID domain.UserID, notBefore time.Time) (*domain.Artefact, error) {
	if m.FindTrashedFn == nil {
		panic("MockArtefactRepository.FindTrashedFn not set")
	}
	return m.FindTrashedFn(ctx, id, ownerID, notBefore)
}

func (m *MockArtefactRepository) ListTrashed(ctx context.Context, ownerID domain.UserID, notBefore time.Time) ([]*domain.Artefact, error) {
	if m.ListTrashedFn == nil {
		panic("MockArtefactRepository.ListTrashedFn not set")
	}
	return m.ListTrashedFn(ctx, ownerID, notBefore)
}

func (m *MockArtefactRepository) ListTrashedBefore(ctx context.Context, before time.Time, limit int) ([]*domain.Artefact, error) {
	if m.ListTrashedBeforeFn == nil {
		panic("MockArtefactRepository.ListTrashedBeforeFn not set")
	}
	return m.ListTrashedBeforeFn(ctx, before, limit)
}
