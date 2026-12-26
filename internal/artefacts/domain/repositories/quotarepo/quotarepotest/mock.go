// Package quotarepotest provides a function-field mock of quotarepo.QuotaRepository.
package quotarepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/quotarepo"
)

type MockQuotaRepository struct {
	LockOwnerFn        func(ctx context.Context, owner domain.UserID) error
	FileBytesFn        func(ctx context.Context, owners []domain.UserID) (map[domain.UserID]int64, error)
	VisitorFileBytesFn func(ctx context.Context, owners []domain.UserID) (map[domain.UserID]int64, error)
	DocDBArtefactsFn   func(ctx context.Context, owners []domain.UserID) (map[domain.UserID][]domain.ArtefactID, error)
	OverridesFn        func(ctx context.Context, users []domain.UserID) (map[domain.UserID]int64, error)
	SetOverrideFn      func(ctx context.Context, user domain.UserID, maxBytes int64, now time.Time) error
	DeleteOverrideFn   func(ctx context.Context, user domain.UserID) error
}

var _ quotarepo.QuotaRepository = (*MockQuotaRepository)(nil)

func (m *MockQuotaRepository) LockOwner(ctx context.Context, owner domain.UserID) error {
	if m.LockOwnerFn == nil {
		panic("MockQuotaRepository.LockOwnerFn not set")
	}
	return m.LockOwnerFn(ctx, owner)
}

func (m *MockQuotaRepository) FileBytes(ctx context.Context, owners []domain.UserID) (map[domain.UserID]int64, error) {
	if m.FileBytesFn == nil {
		panic("MockQuotaRepository.FileBytesFn not set")
	}
	return m.FileBytesFn(ctx, owners)
}

func (m *MockQuotaRepository) VisitorFileBytes(ctx context.Context, owners []domain.UserID) (map[domain.UserID]int64, error) {
	if m.VisitorFileBytesFn == nil {
		panic("MockQuotaRepository.VisitorFileBytesFn not set")
	}
	return m.VisitorFileBytesFn(ctx, owners)
}

func (m *MockQuotaRepository) DocDBArtefacts(ctx context.Context, owners []domain.UserID) (map[domain.UserID][]domain.ArtefactID, error) {
	if m.DocDBArtefactsFn == nil {
		panic("MockQuotaRepository.DocDBArtefactsFn not set")
	}
	return m.DocDBArtefactsFn(ctx, owners)
}

func (m *MockQuotaRepository) Overrides(ctx context.Context, users []domain.UserID) (map[domain.UserID]int64, error) {
	if m.OverridesFn == nil {
		panic("MockQuotaRepository.OverridesFn not set")
	}
	return m.OverridesFn(ctx, users)
}

func (m *MockQuotaRepository) SetOverride(ctx context.Context, user domain.UserID, maxBytes int64, now time.Time) error {
	if m.SetOverrideFn == nil {
		panic("MockQuotaRepository.SetOverrideFn not set")
	}
	return m.SetOverrideFn(ctx, user, maxBytes, now)
}

func (m *MockQuotaRepository) DeleteOverride(ctx context.Context, user domain.UserID) error {
	if m.DeleteOverrideFn == nil {
		panic("MockQuotaRepository.DeleteOverrideFn not set")
	}
	return m.DeleteOverrideFn(ctx, user)
}
