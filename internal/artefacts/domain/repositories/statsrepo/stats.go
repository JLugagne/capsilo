// Package statsrepo declares the port computing instance-wide aggregates.
package statsrepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

type StatsRepository interface {
	// InstanceStats counts live artefacts apart from trashed ones; exposure counts
	// ignore expired public access at now.
	InstanceStats(ctx context.Context, now time.Time) (domain.InstanceStats, error)
}
