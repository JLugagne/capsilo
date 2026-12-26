// Package identityporttest provides function-based test doubles for renderer identityport.
package identityporttest

import (
	"context"

	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport"
)

type MockIdentity struct {
	ExchangeTicketFn   func(ctx context.Context, rawTicket, artefactID string) (identityport.ExchangedTokens, error)
	ValidateCookieFn   func(ctx context.Context, rawCookie, artefactID string) (identityport.Session, error)
	ValidateTabTokenFn func(ctx context.Context, rawTabToken, artefactID string) (identityport.Session, error)
	OpenAnonymousFn    func(ctx context.Context, artefactID, role, binding string) (identityport.ExchangedTokens, error)
}

func (m *MockIdentity) OpenAnonymousSession(ctx context.Context, artefactID, role, binding string) (identityport.ExchangedTokens, error) {
	if m.OpenAnonymousFn == nil {
		panic("MockIdentity.OpenAnonymousFn not set")
	}
	return m.OpenAnonymousFn(ctx, artefactID, role, binding)
}

var _ identityport.Identity = (*MockIdentity)(nil)

func (m *MockIdentity) ExchangeTicket(ctx context.Context, rawTicket, artefactID string) (identityport.ExchangedTokens, error) {
	if m.ExchangeTicketFn == nil {
		panic("MockIdentity.ExchangeTicketFn not set")
	}
	return m.ExchangeTicketFn(ctx, rawTicket, artefactID)
}

func (m *MockIdentity) ValidateCookie(ctx context.Context, rawCookie, artefactID string) (identityport.Session, error) {
	if m.ValidateCookieFn == nil {
		panic("MockIdentity.ValidateCookieFn not set")
	}
	return m.ValidateCookieFn(ctx, rawCookie, artefactID)
}

func (m *MockIdentity) ValidateTabToken(ctx context.Context, rawTabToken, artefactID string) (identityport.Session, error) {
	if m.ValidateTabTokenFn == nil {
		panic("MockIdentity.ValidateTabTokenFn not set")
	}
	return m.ValidateTabTokenFn(ctx, rawTabToken, artefactID)
}
