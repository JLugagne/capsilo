// Package eventrepo declares the persistence port of the artefact event log (backend
// pod only: the renderer role has no access to the table).
package eventrepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

type EventRepository interface {
	Record(ctx context.Context, ev domain.Event) error
	// List returns the artefact's events newest first; with before set, only events
	// older than that event.
	List(ctx context.Context, artefactID domain.ArtefactID, before *domain.EventID, limit int) ([]domain.Event, error)
	// Purge deletes events created before the given time and reports how many went.
	Purge(ctx context.Context, before time.Time) (int64, error)
}
