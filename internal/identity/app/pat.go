package app

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
)

const maxPATExpiry = 3650 * 24 * time.Hour

func (a *App) CreatePAT(ctx context.Context, actor *domain.Actor, name string, scopes []string, expiresIn *time.Duration) (authuc.CreatedPAT, error) {
	if err := requireActor(actor); err != nil {
		return authuc.CreatedPAT{}, err
	}
	now := a.now()
	var exp *time.Time
	if expiresIn != nil {
		if *expiresIn <= 0 || *expiresIn > maxPATExpiry {
			return authuc.CreatedPAT{}, domain.ErrInvalidExpiry
		}
		t := now.Add(*expiresIn)
		exp = &t
	}
	secret, err := crypto.RandomToken(32)
	if err != nil {
		return authuc.CreatedPAT{}, err
	}
	rawToken := "oat_" + secret
	prefix := rawToken[:12]

	pat, err := domain.NewPersonalAccessToken(actor.UserID, name, prefix, crypto.SHA256Hex(rawToken), scopes, exp, now)
	if err != nil {
		return authuc.CreatedPAT{}, err
	}
	if err := a.pats.Create(ctx, pat); err != nil {
		return authuc.CreatedPAT{}, err
	}
	details := map[string]string{"pat_id": string(pat.ID()), "name": pat.Name()}
	if exp != nil {
		details["expires_at"] = exp.UTC().Format(time.RFC3339)
	}
	a.recordSecurityEvent(ctx, actor.UserID, domain.SecurityPATCreate, details)
	return authuc.CreatedPAT{PAT: pat, RawToken: rawToken}, nil
}

func (a *App) ListPATs(ctx context.Context, actor *domain.Actor) ([]*domain.PersonalAccessToken, error) {
	if err := requireActor(actor); err != nil {
		return nil, err
	}
	return a.pats.ListByUser(ctx, actor.UserID)
}

func (a *App) RevokePAT(ctx context.Context, actor *domain.Actor, id domain.PATID) error {
	if err := requireActor(actor); err != nil {
		return err
	}
	name := a.patName(ctx, actor.UserID, id)
	if err := a.pats.Revoke(ctx, id, actor.UserID, a.now()); err != nil {
		return err
	}
	a.recordSecurityEvent(ctx, actor.UserID, domain.SecurityPATRevoke, map[string]string{"pat_id": string(id), "name": name})
	return nil
}

func (a *App) patName(ctx context.Context, userID domain.UserID, id domain.PATID) string {
	if a.securityEvents == nil {
		return ""
	}
	pats, err := a.pats.ListByUser(ctx, userID)
	if err != nil {
		return ""
	}
	for _, p := range pats {
		if p.ID() == id {
			return p.Name()
		}
	}
	return ""
}
