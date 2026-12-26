// Package sessionrepotest provides function-based test doubles for sessionrepo.
package sessionrepotest

import (
	"context"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/sessionrepo"
)

type MockSessionRepository struct {
	CreateFn            func(ctx context.Context, s *domain.Session) error
	FindByTokenHashFn   func(ctx context.Context, tokenHash string) (*domain.Session, error)
	DeleteByTokenHashFn func(ctx context.Context, tokenHash string) error
}

var _ sessionrepo.SessionRepository = (*MockSessionRepository)(nil)

func (m *MockSessionRepository) Create(ctx context.Context, s *domain.Session) error {
	if m.CreateFn == nil {
		panic("MockSessionRepository.CreateFn not set")
	}
	return m.CreateFn(ctx, s)
}

func (m *MockSessionRepository) FindByTokenHash(ctx context.Context, tokenHash string) (*domain.Session, error) {
	if m.FindByTokenHashFn == nil {
		panic("MockSessionRepository.FindByTokenHashFn not set")
	}
	return m.FindByTokenHashFn(ctx, tokenHash)
}

func (m *MockSessionRepository) DeleteByTokenHash(ctx context.Context, tokenHash string) error {
	if m.DeleteByTokenHashFn == nil {
		panic("MockSessionRepository.DeleteByTokenHashFn not set")
	}
	return m.DeleteByTokenHashFn(ctx, tokenHash)
}
