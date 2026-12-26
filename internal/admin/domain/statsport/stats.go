// Package statsport declares the outbound ports reading aggregates from the other
// bounded contexts. Implementations return counts and sizes only.
package statsport

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/admin/domain"
)

type Users interface {
	UserStats(ctx context.Context, activeSince time.Time) (domain.UserStats, error)
	// SecurityEventCounts counts user security events per action since the given time.
	SecurityEventCounts(ctx context.Context, since time.Time) (map[string]int64, error)
}

type Artefacts interface {
	ArtefactAggregates(ctx context.Context) (domain.ArtefactAggregates, error)
}

type DocDBs interface {
	DocDBStats(ctx context.Context) (domain.DocDBStats, error)
}
