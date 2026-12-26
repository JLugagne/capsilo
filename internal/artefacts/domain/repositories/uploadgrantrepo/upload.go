// Package uploadgrantrepo declares the outbound persistence port for presigned upload grants.
package uploadgrantrepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

// UploadGrantRepository persists single-use upload grants keyed by token hash.
type UploadGrantRepository interface {
	// Create stores a new grant (and may purge long-expired ones).
	Create(ctx context.Context, g *domain.UploadGrant) error
	// FindActive returns an unused, unexpired grant WITHOUT consuming it,
	// or domain.ErrUploadGrantNotFound.
	FindActive(ctx context.Context, tokenHash string, now time.Time) (*domain.UploadGrant, error)
	// Consume atomically marks an unused, unexpired grant as used and returns it,
	// or domain.ErrUploadGrantNotFound. At most one concurrent caller succeeds.
	Consume(ctx context.Context, tokenHash string, now time.Time) (*domain.UploadGrant, error)
}
