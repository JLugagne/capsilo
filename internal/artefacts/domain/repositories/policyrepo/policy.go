// Package policyrepo declares the persistence port of the instance public access
// policy (a single row, administrators only; the renderer role reads the mode only).
package policyrepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

type PolicyRepository interface {
	// Get returns the stored policy, mode off (public links closed) when none is stored, matching the enforcement.
	Get(ctx context.Context) (domain.PublicAccessPolicy, error)
	Set(ctx context.Context, p domain.PublicAccessPolicy, now time.Time) error
	// CountPublicLinks counts non-trashed artefacts per configured public level whose
	// link has not expired at now, whatever the current mode.
	CountPublicLinks(ctx context.Context, now time.Time) (map[domain.AccessLevel]int64, error)
}
