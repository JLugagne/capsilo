// Package controlport declares the bridges the admin context uses to manage the public
// link policy, the per-user storage quotas and to list users. Errors are admin domain
// errors carrying the other contexts' error codes.
package controlport

import (
	"context"

	"github.com/JLugagne/capsilo/internal/admin/domain"
)

type Policy interface {
	Get(ctx context.Context) (domain.PublicAccessPolicy, error)
	Set(ctx context.Context, p domain.PublicAccessPolicy) (domain.PublicAccessPolicy, error)
	// Impact answers an error wrapping domain.ErrValidation for an unknown mode.
	Impact(ctx context.Context, mode string) (domain.PublicAccessImpact, error)
}

type Quotas interface {
	// DefaultQuota is the instance default (0: unlimited).
	DefaultQuota() int64
	// Storage returns the figures of every user in ids.
	Storage(ctx context.Context, ids []string) (map[string]domain.StorageFigures, error)
	// Set answers an error wrapping domain.ErrValidation for a negative limit.
	Set(ctx context.Context, userID string, maxBytes int64) error
	Delete(ctx context.Context, userID string) error
}

type Directory interface {
	// List pages users matching query by email; cursor is the previous page's next
	// cursor (empty for the first page).
	List(ctx context.Context, query, cursor string, limit int) ([]domain.DirectoryUser, string, error)
	// Find answers domain.ErrUserNotFound for an unknown or malformed id.
	Find(ctx context.Context, id string) (domain.DirectoryUser, error)
}
