// Package viewrepo declares the persistence port of anonymous-free daily view counts.
// The renderer role may only upsert rows (Increment); listing runs on the backend pod.
package viewrepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

type ViewRepository interface {
	// Increment adds one view to the artefact's counter for the UTC day of at.
	Increment(ctx context.Context, artefactID domain.ArtefactID, at time.Time) error
	// List returns the non-empty daily counters between from and to (UTC days, inclusive).
	List(ctx context.Context, artefactID domain.ArtefactID, from, to time.Time) ([]domain.DailyViews, error)
}
