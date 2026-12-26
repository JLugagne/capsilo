// Package statsrepotest provides a function-field mock of statsrepo.StatsRepository.
package statsrepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/statsrepo"
)

type MockStatsRepository struct {
	InstanceStatsFn func(ctx context.Context, now time.Time) (domain.InstanceStats, error)
}

var _ statsrepo.StatsRepository = (*MockStatsRepository)(nil)

func (m *MockStatsRepository) InstanceStats(ctx context.Context, now time.Time) (domain.InstanceStats, error) {
	if m.InstanceStatsFn == nil {
		panic("MockStatsRepository.InstanceStatsFn not set")
	}
	return m.InstanceStatsFn(ctx, now)
}
