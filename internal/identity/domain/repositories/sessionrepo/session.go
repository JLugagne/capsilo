// Package sessionrepo declares the outbound persistence port for browser sessions.
package sessionrepo

import (
	"context"

	"github.com/JLugagne/capsilo/internal/identity/domain"
)

// SessionRepository persists browser control-plane sessions.
// FindByTokenHash returns domain.ErrSessionNotFound when absent.
type SessionRepository interface {
	Create(ctx context.Context, s *domain.Session) error
	FindByTokenHash(ctx context.Context, tokenHash string) (*domain.Session, error)
	DeleteByTokenHash(ctx context.Context, tokenHash string) error
}
