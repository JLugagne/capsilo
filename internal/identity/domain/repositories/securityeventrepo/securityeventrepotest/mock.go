// Package securityeventrepotest provides a function-field mock of
// securityeventrepo.SecurityEventRepository.
package securityeventrepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/securityeventrepo"
)

type MockSecurityEventRepository struct {
	RecordFn        func(ctx context.Context, ev domain.SecurityEvent) error
	ListByUserFn    func(ctx context.Context, userID domain.UserID, before *domain.SecurityEventID, limit int) ([]domain.SecurityEvent, error)
	PurgeFn         func(ctx context.Context, before time.Time) (int64, error)
	CountByActionFn func(ctx context.Context, since time.Time) (map[domain.SecurityAction]int64, error)
}

var _ securityeventrepo.SecurityEventRepository = (*MockSecurityEventRepository)(nil)

func (m *MockSecurityEventRepository) Record(ctx context.Context, ev domain.SecurityEvent) error {
	if m.RecordFn == nil {
		panic("MockSecurityEventRepository.RecordFn not set")
	}
	return m.RecordFn(ctx, ev)
}

func (m *MockSecurityEventRepository) ListByUser(ctx context.Context, userID domain.UserID, before *domain.SecurityEventID, limit int) ([]domain.SecurityEvent, error) {
	if m.ListByUserFn == nil {
		panic("MockSecurityEventRepository.ListByUserFn not set")
	}
	return m.ListByUserFn(ctx, userID, before, limit)
}

func (m *MockSecurityEventRepository) Purge(ctx context.Context, before time.Time) (int64, error) {
	if m.PurgeFn == nil {
		panic("MockSecurityEventRepository.PurgeFn not set")
	}
	return m.PurgeFn(ctx, before)
}

func (m *MockSecurityEventRepository) CountByAction(ctx context.Context, since time.Time) (map[domain.SecurityAction]int64, error) {
	if m.CountByActionFn == nil {
		panic("MockSecurityEventRepository.CountByActionFn not set")
	}
	return m.CountByActionFn(ctx, since)
}
