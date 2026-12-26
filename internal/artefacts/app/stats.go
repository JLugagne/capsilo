package app

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

var errStatsUnavailable = domain.Wrap(domain.ErrNotFound, "STATS_UNAVAILABLE", "instance statistics are not available on this pod")

func (a *App) InstanceStats(ctx context.Context) (domain.InstanceStats, error) {
	if a.stats == nil {
		return domain.InstanceStats{}, errStatsUnavailable
	}
	return a.stats.InstanceStats(ctx, a.now())
}
