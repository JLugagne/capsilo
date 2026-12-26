// Package auditrepo declares the persistence port of the admin audit trail.
package auditrepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/admin/domain"
)

type AuditRepository interface {
	Record(ctx context.Context, e domain.AuditEntry) error
	// List returns entries newest first, created strictly before before when it is set.
	List(ctx context.Context, before *time.Time, limit int) ([]domain.AuditEntry, error)
}
