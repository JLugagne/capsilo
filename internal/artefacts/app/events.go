package app

import (
	"context"
	"log/slog"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/pkg/logger"
)

func (a *App) recordEvent(ctx context.Context, artID domain.ArtefactID, actor *domain.Actor, action domain.EventAction, details map[string]string) {
	if a.events == nil {
		return
	}
	var actorID domain.UserID
	if actor != nil {
		actorID = actor.UserID
	}
	ev := domain.NewEvent(artID, actorID, a.actorName(ctx, actor), action, details, a.now())
	if err := a.events.Record(ctx, ev); err != nil {
		logger.FromContext(ctx).Warn("artefacts: record event failed", slog.Any("error", err),
			slog.String("artefact_id", string(artID)), slog.String("action", string(action)))
	}
}

func (a *App) ListEvents(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, before string, limit int) (artefactuc.EventPage, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleOwner)
	if err != nil {
		return artefactuc.EventPage{}, err
	}
	var cursor *domain.EventID
	if before != "" {
		c, err := domain.ParseEventID(before)
		if err != nil {
			return artefactuc.EventPage{}, err
		}
		cursor = &c
	}
	if a.events == nil {
		return artefactuc.EventPage{Events: []domain.Event{}}, nil
	}
	limit = domain.ClampEventLimit(limit)
	list, err := a.events.List(ctx, art.ID(), cursor, limit+1)
	if err != nil {
		return artefactuc.EventPage{}, err
	}
	page := artefactuc.EventPage{Events: list}
	if len(list) > limit {
		page.Events = list[:limit]
		page.NextBefore = string(list[limit-1].ID)
	}
	return page, nil
}

// PurgeExpiredEvents deletes events older than domain.EventRetention (backend only).
func (a *App) PurgeExpiredEvents(ctx context.Context) (int64, error) {
	if a.events == nil {
		return 0, nil
	}
	return a.events.Purge(ctx, a.now().Add(-domain.EventRetention))
}
