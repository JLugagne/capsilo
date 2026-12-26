// Package userrepo declares the outbound persistence port for users.
package userrepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
)

// UserRepository persists users synced from SSO/SAML/dev providers.
// FindByID, FindByEmail, and FindByExternal return domain.ErrUserNotFound when absent.
type UserRepository interface {
	Upsert(ctx context.Context, u *domain.User) error
	FindByID(ctx context.Context, id domain.UserID) (*domain.User, error)
	FindByEmail(ctx context.Context, email string) (*domain.User, error)
	FindByExternal(ctx context.Context, provider, externalSub string) (*domain.User, error)
	// Search returns users whose email or display name contains query (case-insensitive),
	// ordered by email, at most limit rows.
	Search(ctx context.Context, query string, limit int) ([]*domain.User, error)
	Count(ctx context.Context, activeSince time.Time) (domain.UserCounts, error)
	// ListPage returns users whose email or display name contains query
	// (case-insensitive; empty matches everyone), ordered by email then id, strictly
	// after the (afterEmail, afterID) key when afterID is set, at most limit rows.
	ListPage(ctx context.Context, query, afterEmail string, afterID domain.UserID, limit int) ([]*domain.User, error)
}
