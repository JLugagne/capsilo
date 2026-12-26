// Package userrepotest provides function-based test doubles for userrepo.
package userrepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/userrepo"
)

type MockUserRepository struct {
	UpsertFn         func(ctx context.Context, u *domain.User) error
	FindByIDFn       func(ctx context.Context, id domain.UserID) (*domain.User, error)
	FindByEmailFn    func(ctx context.Context, email string) (*domain.User, error)
	FindByExternalFn func(ctx context.Context, provider, externalSub string) (*domain.User, error)
	SearchFn         func(ctx context.Context, query string, limit int) ([]*domain.User, error)
	CountFn          func(ctx context.Context, activeSince time.Time) (domain.UserCounts, error)
	ListPageFn       func(ctx context.Context, query, afterEmail string, afterID domain.UserID, limit int) ([]*domain.User, error)
}

func (m *MockUserRepository) ListPage(ctx context.Context, query, afterEmail string, afterID domain.UserID, limit int) ([]*domain.User, error) {
	if m.ListPageFn == nil {
		panic("MockUserRepository.ListPageFn not set")
	}
	return m.ListPageFn(ctx, query, afterEmail, afterID, limit)
}

func (m *MockUserRepository) Count(ctx context.Context, activeSince time.Time) (domain.UserCounts, error) {
	if m.CountFn == nil {
		panic("MockUserRepository.CountFn not set")
	}
	return m.CountFn(ctx, activeSince)
}

var _ userrepo.UserRepository = (*MockUserRepository)(nil)

func (m *MockUserRepository) Upsert(ctx context.Context, u *domain.User) error {
	if m.UpsertFn == nil {
		panic("MockUserRepository.UpsertFn not set")
	}
	return m.UpsertFn(ctx, u)
}

func (m *MockUserRepository) FindByID(ctx context.Context, id domain.UserID) (*domain.User, error) {
	if m.FindByIDFn == nil {
		panic("MockUserRepository.FindByIDFn not set")
	}
	return m.FindByIDFn(ctx, id)
}

func (m *MockUserRepository) FindByEmail(ctx context.Context, email string) (*domain.User, error) {
	if m.FindByEmailFn == nil {
		panic("MockUserRepository.FindByEmailFn not set")
	}
	return m.FindByEmailFn(ctx, email)
}

func (m *MockUserRepository) FindByExternal(ctx context.Context, provider, externalSub string) (*domain.User, error) {
	if m.FindByExternalFn == nil {
		panic("MockUserRepository.FindByExternalFn not set")
	}
	return m.FindByExternalFn(ctx, provider, externalSub)
}

func (m *MockUserRepository) Search(ctx context.Context, query string, limit int) ([]*domain.User, error) {
	if m.SearchFn == nil {
		panic("MockUserRepository.SearchFn not set")
	}
	return m.SearchFn(ctx, query, limit)
}
