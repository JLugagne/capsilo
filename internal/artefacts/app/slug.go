package app

import (
	"context"
	"errors"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

func (a *App) SetSlug(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, slug string) (*domain.Artefact, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleOwner)
	if err != nil {
		return nil, err
	}
	normalized, err := domain.NormalizeSlug(slug)
	if err != nil {
		return nil, err
	}
	previous := art.Slug()
	if previous == normalized {
		return art, nil
	}
	if err := a.artefacts.SetSlug(ctx, art.ID(), normalized); err != nil {
		return nil, err
	}
	art.RestoreSlug(normalized)
	details := map[string]string{"slug": normalized}
	if previous != "" {
		details["previous"] = previous
	}
	a.recordEvent(ctx, art.ID(), actor, domain.EventSlugSet, details)
	a.notifyArtefactChange(ctx, art, "artefact.updated", nil, nil)
	return art, nil
}

func (a *App) RemoveSlug(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID) (*domain.Artefact, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleOwner)
	if err != nil {
		return nil, err
	}
	previous := art.Slug()
	if previous == "" {
		return art, nil
	}
	if err := a.artefacts.SetSlug(ctx, art.ID(), ""); err != nil {
		return nil, err
	}
	art.RestoreSlug("")
	a.recordEvent(ctx, art.ID(), actor, domain.EventSlugRemove, map[string]string{"slug": previous})
	a.notifyArtefactChange(ctx, art, "artefact.updated", nil, nil)
	return art, nil
}

func (a *App) ResolveSlug(ctx context.Context, actor *domain.Actor, slug string) (domain.ArtefactID, error) {
	normalized, err := domain.NormalizeSlug(slug)
	if err != nil {
		return "", domain.ErrArtefactNotFound
	}
	art, err := a.artefacts.FindBySlug(ctx, normalized)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return "", domain.ErrArtefactNotFound
		}
		return "", err
	}
	if actor != nil && actor.UserID == "" {
		actor = nil
	}
	var shares []*domain.Share
	if actor != nil && !art.PublicAccessAt(a.now()).IsActive() {
		if shares, err = a.shares.ListByArtefact(ctx, art.ID()); err != nil {
			return "", err
		}
	}
	if !domain.CanResolveSlug(actor, art, shares, a.now()) {
		return "", domain.ErrArtefactNotFound
	}
	return art.ID(), nil
}
