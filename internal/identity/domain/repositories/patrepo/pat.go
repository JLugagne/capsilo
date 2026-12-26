// Package patrepo declares the outbound persistence port for Personal Access Tokens.
package patrepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
)

// PATRepository persists Personal Access Tokens.
// FindByTokenHash returns domain.ErrPATNotFound when absent.
type PATRepository interface {
	Create(ctx context.Context, pat *domain.PersonalAccessToken) error
	ListByUser(ctx context.Context, userID domain.UserID) ([]*domain.PersonalAccessToken, error)
	FindByTokenHash(ctx context.Context, tokenHash string) (*domain.PersonalAccessToken, error)
	TouchLastUsed(ctx context.Context, id domain.PATID, at time.Time) error
	Revoke(ctx context.Context, id domain.PATID, userID domain.UserID, at time.Time) error
}
