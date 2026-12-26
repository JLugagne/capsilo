// Package oauthrepotest provides function-based test doubles for oauthrepo.
package oauthrepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/oauthrepo"
)

type MockOAuthRepository struct {
	CreateClientFn          func(ctx context.Context, client *domain.OAuthClient) error
	FindClientFn            func(ctx context.Context, clientID string) (*domain.OAuthClient, error)
	CreateAuthCodeFn        func(ctx context.Context, code *domain.OAuthAuthCode) error
	ConsumeAuthCodeFn       func(ctx context.Context, codeHash string, now time.Time) (*domain.OAuthAuthCode, error)
	CreateAccessTokenFn     func(ctx context.Context, tok *domain.OAuthAccessToken) error
	FindAccessTokenByHashFn func(ctx context.Context, tokenHash string) (*domain.OAuthAccessToken, error)
}

var _ oauthrepo.OAuthRepository = (*MockOAuthRepository)(nil)

func (m *MockOAuthRepository) CreateClient(ctx context.Context, client *domain.OAuthClient) error {
	if m.CreateClientFn == nil {
		panic("MockOAuthRepository.CreateClientFn not set")
	}
	return m.CreateClientFn(ctx, client)
}

func (m *MockOAuthRepository) FindClient(ctx context.Context, clientID string) (*domain.OAuthClient, error) {
	if m.FindClientFn == nil {
		panic("MockOAuthRepository.FindClientFn not set")
	}
	return m.FindClientFn(ctx, clientID)
}

func (m *MockOAuthRepository) CreateAuthCode(ctx context.Context, code *domain.OAuthAuthCode) error {
	if m.CreateAuthCodeFn == nil {
		panic("MockOAuthRepository.CreateAuthCodeFn not set")
	}
	return m.CreateAuthCodeFn(ctx, code)
}

func (m *MockOAuthRepository) ConsumeAuthCode(ctx context.Context, codeHash string, now time.Time) (*domain.OAuthAuthCode, error) {
	if m.ConsumeAuthCodeFn == nil {
		panic("MockOAuthRepository.ConsumeAuthCodeFn not set")
	}
	return m.ConsumeAuthCodeFn(ctx, codeHash, now)
}

func (m *MockOAuthRepository) CreateAccessToken(ctx context.Context, tok *domain.OAuthAccessToken) error {
	if m.CreateAccessTokenFn == nil {
		panic("MockOAuthRepository.CreateAccessTokenFn not set")
	}
	return m.CreateAccessTokenFn(ctx, tok)
}

func (m *MockOAuthRepository) FindAccessTokenByHash(ctx context.Context, tokenHash string) (*domain.OAuthAccessToken, error) {
	if m.FindAccessTokenByHashFn == nil {
		panic("MockOAuthRepository.FindAccessTokenByHashFn not set")
	}
	return m.FindAccessTokenByHashFn(ctx, tokenHash)
}
