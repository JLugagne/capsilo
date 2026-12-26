package app

import (
	"context"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
)

func (a *App) IssueRenderTicket(ctx context.Context, userID domain.UserID, artefactID, role, ownRole string) (string, time.Time, error) {
	return a.issueTicket(ctx, userID, artefactID, role, ownRole, 0, a.ticketTTL)
}

// IssuePinnedRenderTicket mints a single-use, READ-only render ticket bound to one
// artefact version: the session it opens serves only that version's files.
func (a *App) IssuePinnedRenderTicket(ctx context.Context, userID domain.UserID, artefactID string, versionNum int, ownRole string) (string, time.Time, error) {
	if versionNum <= 0 {
		return "", time.Time{}, domain.ErrInvalidID
	}
	return a.issueTicket(ctx, userID, artefactID, "read", ownRole, versionNum, a.ticketTTL)
}

// IssuePreviewTicket mints a single-use, READ-only render ticket valid for
// domain.PreviewTicketTTL, meant to be carried in a preview link's URL fragment.
func (a *App) IssuePreviewTicket(ctx context.Context, userID domain.UserID, artefactID, ownRole string) (string, time.Time, error) {
	return a.issueTicket(ctx, userID, artefactID, "read", ownRole, 0, domain.PreviewTicketTTL)
}

func (a *App) issueTicket(ctx context.Context, userID domain.UserID, artefactID, role, ownRole string, versionNum int, ttl time.Duration) (string, time.Time, error) {
	rawTicket, err := crypto.RandomToken(32)
	if err != nil {
		return "", time.Time{}, err
	}
	now := a.now()
	expiresAt := now.Add(ttl)
	ticket, err := domain.NewRenderTicket(crypto.SHA256Hex(rawTicket), userID, artefactID, role, expiresAt, now)
	if err != nil {
		return "", time.Time{}, err
	}
	ticket.PinVersion(versionNum)
	if err := ticket.SetOwnRole(ownRole); err != nil {
		return "", time.Time{}, err
	}
	// Snapshot the user's non-sensitive SSO profile on the ticket so the restricted
	// frontend pod can serve /_auth/me without ever needing SELECT on identity_users.
	if a.users != nil {
		if u, uErr := a.users.FindByID(ctx, userID); uErr == nil && u != nil {
			ticket.SetUserSnapshot(u.Email(), u.DisplayName(), u.Groups())
		}
	}
	if err := a.tickets.CreateTicket(ctx, ticket); err != nil {
		return "", time.Time{}, err
	}
	return rawTicket, expiresAt, nil
}

func (a *App) ExchangeRenderTicket(ctx context.Context, rawTicket, artefactID string) (authuc.RenderSessionTokens, error) {
	rawTicket = strings.TrimSpace(rawTicket)
	if rawTicket == "" || strings.TrimSpace(artefactID) == "" {
		return authuc.RenderSessionTokens{}, domain.ErrTicketInvalid
	}
	now := a.now()
	ticket, err := a.tickets.ConsumeTicket(ctx, crypto.SHA256Hex(rawTicket), artefactID, now)
	if err != nil {
		return authuc.RenderSessionTokens{}, domain.ErrTicketInvalid
	}

	cookieToken, err := crypto.RandomToken(32)
	if err != nil {
		return authuc.RenderSessionTokens{}, err
	}
	tabToken, err := crypto.RandomToken(32)
	if err != nil {
		return authuc.RenderSessionTokens{}, err
	}
	sess, err := domain.NewRenderSession(
		ticket.UserID(),
		ticket.ArtefactID(),
		ticket.Role(),
		crypto.SHA256Hex(cookieToken),
		crypto.SHA256Hex(tabToken),
		now.Add(a.renderTokenTTL),
		now,
	)
	if err != nil {
		return authuc.RenderSessionTokens{}, err
	}
	sess.SetUserSnapshot(ticket.UserEmail(), ticket.UserDisplayName(), ticket.UserGroups())
	sess.PinVersion(ticket.VersionNum())
	sess.RestoreOwnRole(ticket.OwnRole())
	if err := a.tickets.CreateRenderSession(ctx, sess); err != nil {
		return authuc.RenderSessionTokens{}, err
	}
	return authuc.RenderSessionTokens{
		Session:     sess,
		CookieToken: cookieToken,
		TabToken:    tabToken,
	}, nil
}

func (a *App) OpenAnonymousRenderSession(ctx context.Context, artefactID, role, binding string) (authuc.RenderSessionTokens, error) {
	if strings.TrimSpace(artefactID) == "" {
		return authuc.RenderSessionTokens{}, domain.ErrInvalidID
	}
	cookieToken, err := crypto.RandomToken(32)
	if err != nil {
		return authuc.RenderSessionTokens{}, err
	}
	tabToken, err := crypto.RandomToken(32)
	if err != nil {
		return authuc.RenderSessionTokens{}, err
	}
	now := a.now()
	sess, err := domain.NewAnonymousRenderSession(artefactID, role, binding,
		crypto.SHA256Hex(cookieToken), crypto.SHA256Hex(tabToken), now.Add(a.renderTokenTTL), now)
	if err != nil {
		return authuc.RenderSessionTokens{}, err
	}
	if err := a.tickets.CreateRenderSession(ctx, sess); err != nil {
		return authuc.RenderSessionTokens{}, err
	}
	return authuc.RenderSessionTokens{Session: sess, CookieToken: cookieToken, TabToken: tabToken}, nil
}

func (a *App) ValidateRenderCookie(ctx context.Context, rawCookie, artefactID string) (*domain.RenderSession, error) {
	if strings.TrimSpace(rawCookie) == "" || strings.TrimSpace(artefactID) == "" {
		return nil, domain.ErrInvalidToken
	}
	sess, err := a.tickets.FindRenderSessionByCookieHash(ctx, crypto.SHA256Hex(rawCookie), artefactID)
	if err != nil {
		return nil, domain.ErrInvalidToken
	}
	if !sess.IsValidFor(artefactID, a.now()) {
		return nil, domain.ErrInvalidToken
	}
	return sess, nil
}

func (a *App) ValidateRenderTabToken(ctx context.Context, rawTabToken, artefactID string) (*domain.RenderSession, error) {
	if strings.TrimSpace(rawTabToken) == "" || strings.TrimSpace(artefactID) == "" {
		return nil, domain.ErrInvalidToken
	}
	sess, err := a.tickets.FindRenderSessionByTabTokenHash(ctx, crypto.SHA256Hex(rawTabToken), artefactID)
	if err != nil {
		return nil, domain.ErrInvalidToken
	}
	if !sess.IsValidFor(artefactID, a.now()) {
		return nil, domain.ErrInvalidToken
	}
	return sess, nil
}
