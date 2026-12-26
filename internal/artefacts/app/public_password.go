package app

import (
	"context"
	"errors"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
)

func (a *App) SetPublicPassword(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, password string) (*domain.Artefact, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleOwner)
	if err != nil {
		return nil, err
	}
	if err := domain.ValidatePublicPassword(password); err != nil {
		return nil, err
	}
	hash, err := crypto.HashPassword(ctx, password)
	if err != nil {
		return nil, err
	}
	if err := a.artefacts.SetPublicPassword(ctx, art.ID(), hash); err != nil {
		return nil, err
	}
	art.RestorePublicPassword(true)
	a.recordEvent(ctx, art.ID(), actor, domain.EventPublicPasswordSet, nil)
	a.notifyArtefactChange(ctx, art, "artefact.updated", nil, nil)
	return art, nil
}

func (a *App) RemovePublicPassword(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID) (*domain.Artefact, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleOwner)
	if err != nil {
		return nil, err
	}
	if !art.HasPublicPassword() {
		return art, nil
	}
	if err := a.artefacts.SetPublicPassword(ctx, art.ID(), ""); err != nil {
		return nil, err
	}
	art.RestorePublicPassword(false)
	a.recordEvent(ctx, art.ID(), actor, domain.EventPublicPasswordRemove, nil)
	a.notifyArtefactChange(ctx, art, "artefact.updated", nil, nil)
	return art, nil
}

func (a *App) PublicRenderGateForRender(ctx context.Context, artefactID domain.ArtefactID) (domain.PublicRenderGate, error) {
	art, err := a.artefacts.FindByID(ctx, artefactID)
	if err != nil {
		return domain.PublicRenderGate{Level: domain.AccessNone}, err
	}
	gate := domain.PublicRenderGate{Level: art.PublicAccessAt(a.now()), ExpiresAt: publicExpiry(art)}
	if !art.HasPublicPassword() {
		return gate, nil
	}
	hash, err := a.artefacts.FindPublicPassword(ctx, art.ID())
	if err != nil {
		return domain.PublicRenderGate{Level: domain.AccessNone}, err
	}
	gate.Binding = domain.PublicPasswordBinding(hash)
	return gate, nil
}

func (a *App) VerifyPublicPasswordForRender(ctx context.Context, artefactID domain.ArtefactID, password string) (domain.PublicRenderGate, error) {
	none := domain.PublicRenderGate{Level: domain.AccessNone}
	art, err := a.artefacts.FindByID(ctx, artefactID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return none, domain.ErrArtefactNotFound
		}
		return none, err
	}
	level := art.PublicAccessAt(a.now())
	if !level.IsActive() {
		return none, domain.ErrArtefactNotFound
	}
	if !art.HasPublicPassword() {
		return domain.PublicRenderGate{Level: level}, nil
	}
	hash, err := a.artefacts.FindPublicPassword(ctx, art.ID())
	if err != nil {
		return none, err
	}
	if hash == "" {
		return domain.PublicRenderGate{Level: level}, nil
	}
	if password == "" {
		return none, domain.ErrPublicPasswordRequired
	}
	if len(password) > 4*domain.MaxPublicPasswordLen {
		return none, domain.ErrPublicPasswordInvalid
	}
	ok, err := crypto.VerifyPassword(ctx, password, hash)
	if err != nil {
		return none, err
	}
	if !ok {
		return none, domain.ErrPublicPasswordInvalid
	}
	return domain.PublicRenderGate{Level: level, Binding: domain.PublicPasswordBinding(hash), ExpiresAt: publicExpiry(art)}, nil
}

func publicExpiry(art *domain.Artefact) time.Time {
	if exp := art.PublicAccessExpiresAt(); exp != nil {
		return *exp
	}
	return time.Time{}
}

func (a *App) RecordViewForRender(ctx context.Context, artefactID domain.ArtefactID) error {
	if a.views == nil {
		return nil
	}
	return a.views.Increment(ctx, artefactID, a.now())
}

func (a *App) ListViews(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, days int) (artefactuc.ViewStats, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleOwner)
	if err != nil {
		return artefactuc.ViewStats{}, err
	}
	days = domain.ClampViewDays(days)
	today := domain.ViewDay(a.now())
	var rows []domain.DailyViews
	if a.views != nil {
		if rows, err = a.views.List(ctx, art.ID(), today.AddDate(0, 0, -(days-1)), today); err != nil {
			return artefactuc.ViewStats{}, err
		}
	}
	stats := artefactuc.ViewStats{Days: domain.ViewSeries(rows, today, days)}
	for _, d := range stats.Days {
		stats.Total += d.Views
	}
	return stats, nil
}
