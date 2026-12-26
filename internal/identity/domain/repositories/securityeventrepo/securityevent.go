// Package securityeventrepo declares the persistence port of user security events
// (backend pod only: the renderer role has no access to the table).
package securityeventrepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
)

type SecurityEventRepository interface {
	Record(ctx context.Context, ev domain.SecurityEvent) error
	// ListByUser returns the user's events newest first; with before set, only events
	// older than that event.
	ListByUser(ctx context.Context, userID domain.UserID, before *domain.SecurityEventID, limit int) ([]domain.SecurityEvent, error)
	// Purge deletes events created before the given time and reports how many went.
	Purge(ctx context.Context, before time.Time) (int64, error)
	// CountByAction counts the events of every user per action since the given time.
	CountByAction(ctx context.Context, since time.Time) (map[domain.SecurityAction]int64, error)
}
