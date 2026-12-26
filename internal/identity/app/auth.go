package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
)

func (a *App) LoginWithExternal(ctx context.Context, provider, externalSub, email, displayName string, groups []string) (authuc.LoginResult, error) {
	now := a.now()
	u, err := a.users.FindByExternal(ctx, provider, externalSub)
	if errors.Is(err, domain.ErrUserNotFound) {
		u, err = domain.NewUser(provider, externalSub, email, displayName, groups, now)
		if err != nil {
			return authuc.LoginResult{}, err
		}
	} else if err != nil {
		return authuc.LoginResult{}, err
	} else {
		if err := u.SyncProfile(email, displayName, groups, now); err != nil {
			return authuc.LoginResult{}, err
		}
	}

	if err := a.users.Upsert(ctx, u); err != nil {
		return authuc.LoginResult{}, err
	}

	rawToken, err := crypto.RandomToken(32)
	if err != nil {
		return authuc.LoginResult{}, err
	}
	expiresAt := now.Add(a.sessionTTL)
	sess := domain.NewSession(u.ID(), crypto.SHA256Hex(rawToken), expiresAt, now)
	if err := a.sessions.Create(ctx, sess); err != nil {
		return authuc.LoginResult{}, err
	}
	method := "sso"
	if provider == "dev" {
		method = "dev"
	}
	a.recordSecurityEvent(ctx, u.ID(), domain.SecurityLogin, map[string]string{"provider": provider, "method": method})
	return authuc.LoginResult{
		User:         u,
		SessionToken: rawToken,
		ExpiresAt:    expiresAt,
	}, nil
}

func (a *App) DevLogin(ctx context.Context, email, displayName string, groups []string) (authuc.LoginResult, error) {
	if !a.devLoginEnabled {
		return authuc.LoginResult{}, domain.ErrProviderDisabled
	}
	sub := strings.ToLower(strings.TrimSpace(email))
	return a.LoginWithExternal(ctx, "dev", sub, email, displayName, groups)
}

func (a *App) Logout(ctx context.Context, rawSessionToken string) error {
	if rawSessionToken == "" {
		return nil
	}
	return a.sessions.DeleteByTokenHash(ctx, crypto.SHA256Hex(rawSessionToken))
}

func (a *App) StartOIDC(state, codeVerifier, nonce string) (string, error) {
	if a.oidc == nil {
		return "", domain.ErrProviderDisabled
	}
	return a.oidc.AuthCodeURL(state, codeVerifier, nonce), nil
}

func (a *App) CompleteOIDC(ctx context.Context, code, codeVerifier, expectedNonce string) (authuc.LoginResult, error) {
	if a.oidc == nil {
		return authuc.LoginResult{}, domain.ErrProviderDisabled
	}
	ext, err := a.oidc.Exchange(ctx, code, codeVerifier, expectedNonce)
	if err != nil {
		return authuc.LoginResult{}, errors.Join(domain.ErrUnauthorized, err)
	}
	return a.LoginWithExternal(ctx, ext.Provider, ext.ExternalSub, ext.Email, ext.DisplayName, ext.Groups)
}

func (a *App) SAMLMetadata() ([]byte, error) {
	if a.saml == nil {
		return nil, domain.ErrProviderDisabled
	}
	return a.saml.MetadataXML()
}

func (a *App) StartSAML(relayState string) (string, error) {
	if a.saml == nil {
		return "", domain.ErrProviderDisabled
	}
	return a.saml.AuthRedirectURL(relayState)
}

func (a *App) CompleteSAML(ctx context.Context, r *http.Request) (authuc.LoginResult, string, error) {
	if a.saml == nil {
		return authuc.LoginResult{}, "", domain.ErrProviderDisabled
	}
	ext, relayState, err := a.saml.ParseResponse(r)
	if err != nil {
		return authuc.LoginResult{}, "", errors.Join(domain.ErrUnauthorized, err)
	}
	res, err := a.LoginWithExternal(ctx, ext.Provider, ext.ExternalSub, ext.Email, ext.DisplayName, ext.Groups)
	return res, relayState, err
}

func (a *App) AuthenticateSession(ctx context.Context, rawSessionToken string) (*domain.User, error) {
	if strings.TrimSpace(rawSessionToken) == "" {
		return nil, domain.ErrSessionNotFound
	}
	sess, err := a.sessions.FindByTokenHash(ctx, crypto.SHA256Hex(rawSessionToken))
	if err != nil {
		return nil, err
	}
	if sess.IsExpired(a.now()) {
		return nil, domain.ErrSessionExpired
	}
	return a.users.FindByID(ctx, sess.UserID())
}

func (a *App) AuthenticateBearer(ctx context.Context, rawBearer string) (*domain.User, string, []string, error) {
	rawBearer = strings.TrimSpace(rawBearer)
	if rawBearer == "" {
		return nil, "", nil, domain.ErrInvalidToken
	}
	now := a.now()
	hash := crypto.SHA256Hex(rawBearer)

	// Personal Access Tokens start with "oat_".
	if strings.HasPrefix(rawBearer, "oat_") {
		pat, err := a.pats.FindByTokenHash(ctx, hash)
		if err != nil {
			return nil, "", nil, domain.ErrInvalidToken
		}
		if !pat.IsActive(now) {
			return nil, "", nil, domain.ErrInvalidToken
		}
		_ = a.pats.TouchLastUsed(ctx, pat.ID(), now)
		u, err := a.users.FindByID(ctx, pat.UserID())
		if err != nil {
			return nil, "", nil, domain.ErrInvalidToken
		}
		return u, "pat", pat.Scopes(), nil
	}

	// OAuth 2.1 access tokens start with "oao_".
	tok, err := a.oauth.FindAccessTokenByHash(ctx, hash)
	if err != nil {
		return nil, "", nil, domain.ErrInvalidToken
	}
	if !tok.IsActive(now) {
		return nil, "", nil, domain.ErrInvalidToken
	}
	u, err := a.users.FindByID(ctx, tok.UserID())
	if err != nil {
		return nil, "", nil, domain.ErrInvalidToken
	}
	return u, "oauth", tok.Scopes(), nil
}

func (a *App) FindUserByID(ctx context.Context, id domain.UserID) (*domain.User, error) {
	return a.users.FindByID(ctx, id)
}

func (a *App) FindUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	return a.users.FindByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
}

func (a *App) UserCounts(ctx context.Context, activeSince time.Time) (domain.UserCounts, error) {
	return a.users.Count(ctx, activeSince)
}

func (a *App) SearchDirectory(ctx context.Context, query string, limit int) ([]*domain.User, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	if limit < 1 {
		limit = 1
	}
	if limit > 20 {
		limit = 20
	}
	return a.users.Search(ctx, query, limit)
}
