package app

import (
	"context"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
)

func (a *App) RegisterClient(ctx context.Context, name string, redirectURIs []string) (*domain.OAuthClient, error) {
	cid, err := crypto.RandomToken(18)
	if err != nil {
		return nil, err
	}
	client, err := domain.NewOAuthClient("oac_"+cid, name, redirectURIs, a.now())
	if err != nil {
		return nil, err
	}
	if err := a.oauth.CreateClient(ctx, client); err != nil {
		return nil, err
	}
	return client, nil
}

func (a *App) GetClient(ctx context.Context, clientID string) (*domain.OAuthClient, error) {
	return a.oauth.FindClient(ctx, clientID)
}

func (a *App) Authorize(ctx context.Context, actor *domain.Actor, clientID, redirectURI, codeChallenge, codeChallengeMethod string, scopes []string) (string, error) {
	if err := requireActor(actor); err != nil {
		return "", err
	}
	// OAuth 2.1 requires PKCE S256.
	if codeChallengeMethod != "S256" {
		return "", domain.ErrInvalidPKCE
	}
	client, err := a.oauth.FindClient(ctx, clientID)
	if err != nil {
		return "", err
	}
	if !client.AllowsRedirectURI(redirectURI) {
		return "", domain.ErrInvalidRedirectURI
	}
	rawCode, err := crypto.RandomToken(32)
	if err != nil {
		return "", err
	}
	now := a.now()
	normScopes, err := domain.NormalizeScopes(scopes, []string{domain.ScopeMCP})
	if err != nil {
		return "", err
	}
	for _, sc := range normScopes {
		if sc != domain.ScopeMCP {
			return "", domain.ErrInvalidScope
		}
	}
	authCode, err := domain.NewOAuthAuthCode(
		crypto.SHA256Hex(rawCode),
		client.ClientID(),
		actor.UserID,
		redirectURI,
		codeChallenge,
		normScopes,
		now.Add(5*time.Minute),
		now,
	)
	if err != nil {
		return "", err
	}
	if err := a.oauth.CreateAuthCode(ctx, authCode); err != nil {
		return "", err
	}
	a.recordSecurityEvent(ctx, actor.UserID, domain.SecurityOAuthAuthorize, map[string]string{
		"client_id":   client.ClientID(),
		"client_name": client.Name(),
	})
	return rawCode, nil
}

func (a *App) ExchangeCode(ctx context.Context, clientID, redirectURI, code, codeVerifier string) (authuc.OAuthTokenResult, error) {
	if len(codeVerifier) < 43 || len(codeVerifier) > 128 {
		return authuc.OAuthTokenResult{}, domain.ErrInvalidPKCE
	}
	now := a.now()
	authCode, err := a.oauth.ConsumeAuthCode(ctx, crypto.SHA256Hex(code), now)
	if err != nil {
		return authuc.OAuthTokenResult{}, domain.ErrInvalidAuthCode
	}
	if authCode.ClientID() != clientID || authCode.RedirectURI() != redirectURI || !now.Before(authCode.ExpiresAt()) {
		return authuc.OAuthTokenResult{}, domain.ErrInvalidAuthCode
	}
	computed := crypto.SHA256Base64URL(codeVerifier)
	if !crypto.ConstantTimeEqual(computed, authCode.CodeChallenge()) {
		return authuc.OAuthTokenResult{}, domain.ErrInvalidPKCE
	}

	rawSecret, err := crypto.RandomToken(32)
	if err != nil {
		return authuc.OAuthTokenResult{}, err
	}
	rawToken := "oao_" + rawSecret
	tok := domain.NewOAuthAccessToken(
		crypto.SHA256Hex(rawToken),
		authCode.ClientID(),
		authCode.UserID(),
		authCode.Scopes(),
		now.Add(a.oauthAccessTTL),
		now,
	)
	if err := a.oauth.CreateAccessToken(ctx, tok); err != nil {
		return authuc.OAuthTokenResult{}, err
	}
	return authuc.OAuthTokenResult{
		AccessToken: rawToken,
		TokenType:   "Bearer",
		ExpiresIn:   int64(a.oauthAccessTTL.Seconds()),
		Scope:       strings.Join(authCode.Scopes(), " "),
	}, nil
}
