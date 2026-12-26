// Package patrepotest provides function-based test doubles for patrepo.
package patrepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/patrepo"
)

type MockPATRepository struct {
	CreateFn          func(ctx context.Context, pat *domain.PersonalAccessToken) error
	ListByUserFn      func(ctx context.Context, userID domain.UserID) ([]*domain.PersonalAccessToken, error)
	FindByTokenHashFn func(ctx context.Context, tokenHash string) (*domain.PersonalAccessToken, error)
	TouchLastUsedFn   func(ctx context.Context, id domain.PATID, at time.Time) error
	RevokeFn          func(ctx context.Context, id domain.PATID, userID domain.UserID, at time.Time) error
}

var _ patrepo.PATRepository = (*MockPATRepository)(nil)

func (m *MockPATRepository) Create(ctx context.Context, pat *domain.PersonalAccessToken) error {
	if m.CreateFn == nil {
		panic("MockPATRepository.CreateFn not set")
	}
	return m.CreateFn(ctx, pat)
}

func (m *MockPATRepository) ListByUser(ctx context.Context, userID domain.UserID) ([]*domain.PersonalAccessToken, error) {
	if m.ListByUserFn == nil {
		panic("MockPATRepository.ListByUserFn not set")
	}
	return m.ListByUserFn(ctx, userID)
}

func (m *MockPATRepository) FindByTokenHash(ctx context.Context, tokenHash string) (*domain.PersonalAccessToken, error) {
	if m.FindByTokenHashFn == nil {
		panic("MockPATRepository.FindByTokenHashFn not set")
	}
	return m.FindByTokenHashFn(ctx, tokenHash)
}

func (m *MockPATRepository) TouchLastUsed(ctx context.Context, id domain.PATID, at time.Time) error {
	if m.TouchLastUsedFn == nil {
		panic("MockPATRepository.TouchLastUsedFn not set")
	}
	return m.TouchLastUsedFn(ctx, id, at)
}

func (m *MockPATRepository) Revoke(ctx context.Context, id domain.PATID, userID domain.UserID, at time.Time) error {
	if m.RevokeFn == nil {
		panic("MockPATRepository.RevokeFn not set")
	}
	return m.RevokeFn(ctx, id, userID, at)
}
