// Package oauthrepo declares the outbound persistence port for MCP OAuth 2.1 clients, codes, and tokens.
package oauthrepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
)

// OAuthRepository persists OAuth 2.1 clients, PKCE authorization codes, and access tokens.
type OAuthRepository interface {
	CreateClient(ctx context.Context, client *domain.OAuthClient) error
	FindClient(ctx context.Context, clientID string) (*domain.OAuthClient, error)

	CreateAuthCode(ctx context.Context, code *domain.OAuthAuthCode) error
	ConsumeAuthCode(ctx context.Context, codeHash string, now time.Time) (*domain.OAuthAuthCode, error)

	CreateAccessToken(ctx context.Context, tok *domain.OAuthAccessToken) error
	FindAccessTokenByHash(ctx context.Context, tokenHash string) (*domain.OAuthAccessToken, error)
}
