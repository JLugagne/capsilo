package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
	"github.com/JLugagne/capsilo/internal/pkg/logger"
)

func (a *App) recordSecurityEvent(ctx context.Context, userID domain.UserID, action domain.SecurityAction, details map[string]string) {
	if a.securityEvents == nil || userID == "" {
		return
	}
	if err := a.securityEvents.Record(ctx, domain.NewSecurityEvent(userID, action, details, a.now())); err != nil {
		logger.FromContext(ctx).Warn("identity: record security event failed", slog.Any("error", err), slog.String("action", string(action)))
	}
}

func (a *App) ListSecurityEvents(ctx context.Context, actor *domain.Actor, before string, limit int) (authuc.SecurityEventPage, error) {
	if err := requireActor(actor); err != nil {
		return authuc.SecurityEventPage{}, err
	}
	var cursor *domain.SecurityEventID
	if before != "" {
		c, err := domain.ParseSecurityEventID(before)
		if err != nil {
			return authuc.SecurityEventPage{}, err
		}
		cursor = &c
	}
	if a.securityEvents == nil {
		return authuc.SecurityEventPage{Events: []domain.SecurityEvent{}}, nil
	}
	limit = domain.ClampSecurityEventLimit(limit)
	list, err := a.securityEvents.ListByUser(ctx, actor.UserID, cursor, limit+1)
	if err != nil {
		return authuc.SecurityEventPage{}, err
	}
	page := authuc.SecurityEventPage{Events: list}
	if len(list) > limit {
		page.Events = list[:limit]
		page.NextBefore = string(list[limit-1].ID)
	}
	return page, nil
}

func (a *App) SecurityEventCounts(ctx context.Context, since time.Time) (map[domain.SecurityAction]int64, error) {
	if a.securityEvents == nil {
		return map[domain.SecurityAction]int64{}, nil
	}
	return a.securityEvents.CountByAction(ctx, since)
}

// PurgeExpiredSecurityEvents deletes security events older than
// domain.SecurityEventRetention (backend only).
func (a *App) PurgeExpiredSecurityEvents(ctx context.Context) (int64, error) {
	if a.securityEvents == nil {
		return 0, nil
	}
	return a.securityEvents.Purge(ctx, a.now().Add(-domain.SecurityEventRetention))
}
