// Package identityadapter bridges renderer to identity render-ticket/session use cases.
package identityadapter

import (
	"context"
	"errors"

	idomain "github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport"
)

type Adapter struct {
	cmds authuc.RenderAuthCommands
	qrys authuc.RenderAuthQueries
}

var _ identityport.Identity = (*Adapter)(nil)

func New(cmds authuc.RenderAuthCommands, qrys authuc.RenderAuthQueries) *Adapter {
	return &Adapter{cmds: cmds, qrys: qrys}
}

func (a *Adapter) ExchangeTicket(ctx context.Context, rawTicket, artefactID string) (identityport.ExchangedTokens, error) {
	res, err := a.cmds.ExchangeRenderTicket(ctx, rawTicket, artefactID)
	if err != nil {
		return identityport.ExchangedTokens{}, mapErr(err)
	}
	return identityport.ExchangedTokens{
		Session:     toSession(res.Session),
		CookieToken: res.CookieToken,
		TabToken:    res.TabToken,
	}, nil
}

func (a *Adapter) OpenAnonymousSession(ctx context.Context, artefactID, role, binding string) (identityport.ExchangedTokens, error) {
	res, err := a.cmds.OpenAnonymousRenderSession(ctx, artefactID, role, binding)
	if err != nil {
		return identityport.ExchangedTokens{}, mapErr(err)
	}
	return identityport.ExchangedTokens{
		Session:     toSession(res.Session),
		CookieToken: res.CookieToken,
		TabToken:    res.TabToken,
	}, nil
}

func toSession(sess *idomain.RenderSession) identityport.Session {
	return identityport.Session{
		UserID:      string(sess.UserID()),
		Email:       sess.UserEmail(),
		DisplayName: sess.UserDisplayName(),
		Groups:      sess.UserGroups(),
		ArtefactID:  sess.ArtefactID(),
		Role:        sess.Role(),
		VersionNum:  sess.VersionNum(),
		AnonBinding: sess.AnonBinding(),
		OwnRole:     sess.OwnRole(),
		ExpiresAt:   sess.ExpiresAt(),
	}
}

func (a *Adapter) ValidateCookie(ctx context.Context, rawCookie, artefactID string) (identityport.Session, error) {
	sess, err := a.qrys.ValidateRenderCookie(ctx, rawCookie, artefactID)
	if err != nil {
		return identityport.Session{}, mapErr(err)
	}
	return toSession(sess), nil
}

func (a *Adapter) ValidateTabToken(ctx context.Context, rawTabToken, artefactID string) (identityport.Session, error) {
	sess, err := a.qrys.ValidateRenderTabToken(ctx, rawTabToken, artefactID)
	if err != nil {
		return identityport.Session{}, mapErr(err)
	}
	return toSession(sess), nil
}

func mapErr(err error) error {
	switch {
	case errors.Is(err, idomain.ErrUnauthorized):
		return domain.ErrUnauthorized
	case errors.Is(err, idomain.ErrForbidden):
		return domain.ErrForbidden
	default:
		return err
	}
}
