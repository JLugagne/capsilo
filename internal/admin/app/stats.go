package app

import (
	"context"
	"slices"

	"github.com/JLugagne/capsilo/internal/admin/domain"
)

func (a *App) Stats(ctx context.Context, actor *domain.Actor) (domain.Stats, error) {
	if err := domain.RequireAdmin(actor); err != nil {
		return domain.Stats{}, err
	}
	now := a.now().UTC()
	users, err := a.users.UserStats(ctx, now.Add(-domain.ActiveWindow))
	if err != nil {
		return domain.Stats{}, err
	}
	agg, err := a.artefacts.ArtefactAggregates(ctx)
	if err != nil {
		return domain.Stats{}, err
	}
	docdbs, err := a.docdbs.DocDBStats(ctx)
	if err != nil {
		return domain.Stats{}, err
	}
	security, err := a.users.SecurityEventCounts(ctx, now.Add(-domain.EventWindow))
	if err != nil {
		return domain.Stats{}, err
	}
	artefactEvents := agg.Events
	if artefactEvents == nil {
		artefactEvents = map[string]int64{}
	}
	return domain.Stats{
		GeneratedAt: now,
		Users:       users,
		Artefacts:   agg.Artefacts,
		Exposure:    agg.Exposure,
		DocDB:       docdbs,
		Realtime:    agg.Realtime,
		Events:      domain.EventStats{Window: domain.EventWindow, Artefacts: artefactEvents, Security: security},
	}, nil
}

func (a *App) Settings(_ context.Context, actor *domain.Actor) ([]domain.Setting, string, error) {
	if err := domain.RequireAdmin(actor); err != nil {
		return nil, "", err
	}
	return slices.Clone(a.settings), a.version, nil
}
