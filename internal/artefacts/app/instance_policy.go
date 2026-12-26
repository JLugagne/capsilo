package app

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

func (a *App) publicAccessPolicy(ctx context.Context) (domain.PublicAccessPolicy, error) {
	if a.policy == nil {
		return domain.DefaultPublicAccessPolicy(), nil
	}
	return a.policy.Get(ctx)
}

func (a *App) PublicAccessPolicy(ctx context.Context) (domain.PublicAccessPolicy, error) {
	return a.publicAccessPolicy(ctx)
}

func (a *App) SetPublicAccessPolicy(ctx context.Context, mode string, groups []string) (domain.PublicAccessPolicy, error) {
	if a.policy == nil {
		return domain.PublicAccessPolicy{}, domain.ErrForbidden
	}
	p, err := domain.NewPublicAccessPolicy(mode, groups)
	if err != nil {
		return domain.PublicAccessPolicy{}, err
	}
	if err := a.policy.Set(ctx, p, a.now()); err != nil {
		return domain.PublicAccessPolicy{}, err
	}
	return p, nil
}

func (a *App) MyPublicAccess(ctx context.Context, actor *domain.Actor) (domain.PublicAccessGrant, error) {
	if err := requireActor(actor); err != nil {
		return domain.PublicAccessGrant{}, err
	}
	p, err := a.publicAccessPolicy(ctx)
	if err != nil {
		return domain.PublicAccessGrant{}, err
	}
	return domain.PublicAccessGrant{Mode: p.Mode, MaxLevel: p.Mode.MaxLevel(), MayGrant: p.MayGrant(actor.Groups)}, nil
}

func (a *App) PublicAccessImpact(ctx context.Context, mode string) (domain.PublicAccessImpact, error) {
	if a.policy == nil {
		return domain.PublicAccessImpact{}, domain.ErrForbidden
	}
	m, err := domain.ParsePublicAccessMode(mode)
	if err != nil {
		return domain.PublicAccessImpact{}, err
	}
	links, err := a.policy.CountPublicLinks(ctx, a.now())
	if err != nil {
		return domain.PublicAccessImpact{}, err
	}
	return domain.ImpactOf(m, links), nil
}
