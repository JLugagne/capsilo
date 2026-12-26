// Package auditrepotest provides a function-field mock of auditrepo.AuditRepository.
package auditrepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/admin/domain"
	"github.com/JLugagne/capsilo/internal/admin/domain/repositories/auditrepo"
)

type MockAuditRepository struct {
	RecordFn func(ctx context.Context, e domain.AuditEntry) error
	ListFn   func(ctx context.Context, before *time.Time, limit int) ([]domain.AuditEntry, error)
}

var _ auditrepo.AuditRepository = (*MockAuditRepository)(nil)

func (m *MockAuditRepository) Record(ctx context.Context, e domain.AuditEntry) error {
	if m.RecordFn == nil {
		panic("MockAuditRepository.RecordFn not set")
	}
	return m.RecordFn(ctx, e)
}

func (m *MockAuditRepository) List(ctx context.Context, before *time.Time, limit int) ([]domain.AuditEntry, error) {
	if m.ListFn == nil {
		panic("MockAuditRepository.ListFn not set")
	}
	return m.ListFn(ctx, before, limit)
}
