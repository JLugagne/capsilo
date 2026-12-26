package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/app"
	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/oauthrepo/oauthrepotest"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/patrepo/patrepotest"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/sessionrepo/sessionrepotest"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/ticketrepo/ticketrepotest"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/userrepo/userrepotest"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoginWithExternalSyncsGroupsAndCreatesSession(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	var savedUser *domain.User
	var savedSess *domain.Session

	a := app.New(app.Deps{
		Users: &userrepotest.MockUserRepository{
			FindByExternalFn: func(context.Context, string, string) (*domain.User, error) {
				return nil, domain.ErrUserNotFound
			},
			UpsertFn: func(_ context.Context, u *domain.User) error {
				savedUser = u
				return nil
			},
		},
		Sessions: &sessionrepotest.MockSessionRepository{
			CreateFn: func(_ context.Context, s *domain.Session) error {
				savedSess = s
				return nil
			},
		},
		Now: func() time.Time { return now },
	})

	res, err := a.LoginWithExternal(context.Background(), "oidc", "sub-42", "alice@corp.io", "Alice", []string{"devs", "platform"})
	require.NoError(t, err)
	require.NotNil(t, savedUser)
	require.NotNil(t, savedSess)
	assert.Equal(t, []string{"devs", "platform"}, res.User.Groups())
	assert.Equal(t, crypto.SHA256Hex(res.SessionToken), savedSess.TokenHash())
}

func TestDevLoginDisabledByDefault(t *testing.T) {
	a := app.New(app.Deps{DevLoginEnabled: false})
	_, err := a.DevLogin(context.Background(), "alice@corp.io", "Alice", nil)
	assert.ErrorIs(t, err, domain.ErrProviderDisabled)
}

func TestOAuthPKCEFlow(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	uid := domain.UserID(domain.NewID())
	var storedClient *domain.OAuthClient
	var storedCode *domain.OAuthAuthCode
	var storedTok *domain.OAuthAccessToken

	a := app.New(app.Deps{
		OAuth: &oauthrepotest.MockOAuthRepository{
			CreateClientFn: func(_ context.Context, c *domain.OAuthClient) error {
				storedClient = c
				return nil
			},
			FindClientFn: func(_ context.Context, cid string) (*domain.OAuthClient, error) {
				if storedClient != nil && storedClient.ClientID() == cid {
					return storedClient, nil
				}
				return nil, domain.ErrOAuthClientNotFound
			},
			CreateAuthCodeFn: func(_ context.Context, c *domain.OAuthAuthCode) error {
				storedCode = c
				return nil
			},
			ConsumeAuthCodeFn: func(_ context.Context, hash string, _ time.Time) (*domain.OAuthAuthCode, error) {
				if storedCode != nil && storedCode.CodeHash() == hash {
					return storedCode, nil
				}
				return nil, domain.ErrInvalidAuthCode
			},
			CreateAccessTokenFn: func(_ context.Context, tok *domain.OAuthAccessToken) error {
				storedTok = tok
				return nil
			},
			FindAccessTokenByHashFn: func(_ context.Context, hash string) (*domain.OAuthAccessToken, error) {
				if storedTok != nil && storedTok.TokenHash() == hash {
					return storedTok, nil
				}
				return nil, domain.ErrInvalidToken
			},
		},
		Users: &userrepotest.MockUserRepository{
			FindByIDFn: func(context.Context, domain.UserID) (*domain.User, error) {
				return domain.ReconstituteUser(uid, "oidc", "s", "alice@corp.io", "Alice", []string{"eng"}, now, now), nil
			},
		},
		Now: func() time.Time { return now },
	})

	client, err := a.RegisterClient(context.Background(), "Claude", []string{"http://127.0.0.1:9999/cb"})
	require.NoError(t, err)

	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	challenge := crypto.SHA256Base64URL(verifier)
	actor := &domain.Actor{UserID: uid}

	code, err := a.Authorize(context.Background(), actor, client.ClientID(), "http://127.0.0.1:9999/cb", challenge, "S256", []string{"mcp"})
	require.NoError(t, err)

	// Requesting api scope via OAuth 2.1 must be rejected.
	_, err = a.Authorize(context.Background(), actor, client.ClientID(), "http://127.0.0.1:9999/cb", challenge, "S256", []string{"mcp", "api"})
	assert.ErrorIs(t, err, domain.ErrInvalidScope)

	// Wrong verifier must fail PKCE.
	_, err = a.ExchangeCode(context.Background(), client.ClientID(), "http://127.0.0.1:9999/cb", code, "wrong-verifier-that-is-at-least-43-characters-long!!")
	assert.ErrorIs(t, err, domain.ErrInvalidPKCE)

	// Valid verifier succeeds.
	tokRes, err := a.ExchangeCode(context.Background(), client.ClientID(), "http://127.0.0.1:9999/cb", code, verifier)
	require.NoError(t, err)
	assert.Equal(t, "Bearer", tokRes.TokenType)

	// Bearer token authenticates user with groups and scope.
	u, method, scopes, err := a.AuthenticateBearer(context.Background(), tokRes.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, "oauth", method)
	assert.Equal(t, []string{domain.ScopeMCP}, scopes)
	assert.Equal(t, []string{"eng"}, u.Groups())
}

func TestPATCreateAndAuthenticate(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	uid := domain.UserID(domain.NewID())
	var storedPAT *domain.PersonalAccessToken

	a := app.New(app.Deps{
		PATs: &patrepotest.MockPATRepository{
			CreateFn: func(_ context.Context, pat *domain.PersonalAccessToken) error {
				storedPAT = pat
				return nil
			},
			FindByTokenHashFn: func(_ context.Context, hash string) (*domain.PersonalAccessToken, error) {
				if storedPAT != nil && storedPAT.TokenHash() == hash {
					return storedPAT, nil
				}
				return nil, domain.ErrPATNotFound
			},
			TouchLastUsedFn: func(context.Context, domain.PATID, time.Time) error { return nil },
		},
		Users: &userrepotest.MockUserRepository{
			FindByIDFn: func(context.Context, domain.UserID) (*domain.User, error) {
				return domain.ReconstituteUser(uid, "oidc", "s", "bob@corp.io", "Bob", []string{"ops"}, now, now), nil
			},
		},
		Now: func() time.Time { return now },
	})

	created, err := a.CreatePAT(context.Background(), &domain.Actor{UserID: uid}, "Cursor", nil, nil)
	require.NoError(t, err)
	assert.Contains(t, created.RawToken, "oat_")

	badNeg := -time.Hour
	_, err = a.CreatePAT(context.Background(), &domain.Actor{UserID: uid}, "Bad", nil, &badNeg)
	assert.ErrorIs(t, err, domain.ErrInvalidExpiry)
	tooLong := 4000 * 24 * time.Hour
	_, err = a.CreatePAT(context.Background(), &domain.Actor{UserID: uid}, "TooLong", nil, &tooLong)
	assert.ErrorIs(t, err, domain.ErrInvalidExpiry)

	u, method, scopes, err := a.AuthenticateBearer(context.Background(), created.RawToken)
	require.NoError(t, err)
	assert.Equal(t, "pat", method)
	assert.Equal(t, []string{domain.ScopeMCP, domain.ScopeAPI}, scopes)
	assert.Equal(t, "bob@corp.io", u.Email())
}

func TestRenderTicketExchangeIsolatesArtefacts(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	uid := domain.UserID(domain.NewID())
	var storedTicket *domain.RenderTicket
	var storedSess *domain.RenderSession

	a := app.New(app.Deps{
		Tickets: &ticketrepotest.MockTicketRepository{
			CreateTicketFn: func(_ context.Context, tk *domain.RenderTicket) error {
				storedTicket = tk
				return nil
			},
			ConsumeTicketFn: func(_ context.Context, hash, artID string, at time.Time) (*domain.RenderTicket, error) {
				if storedTicket != nil && storedTicket.TokenHash() == hash && storedTicket.IsValidFor(artID, at) {
					return storedTicket, nil
				}
				return nil, domain.ErrTicketInvalid
			},
			CreateRenderSessionFn: func(_ context.Context, s *domain.RenderSession) error {
				storedSess = s
				return nil
			},
			FindRenderSessionByTabTokenHashFn: func(_ context.Context, hash, artID string) (*domain.RenderSession, error) {
				if storedSess != nil && storedSess.TabTokenHash() == hash && storedSess.ArtefactID() == artID {
					return storedSess, nil
				}
				return nil, domain.ErrInvalidToken
			},
		},
		Now: func() time.Time { return now },
	})

	rawTicket, _, err := a.IssueRenderTicket(context.Background(), uid, "art-1", "contribute", "contribute")
	require.NoError(t, err)

	// Empty ownRole must fail closed.
	_, _, err = a.IssueRenderTicket(context.Background(), uid, "art-1", "read", "")
	assert.ErrorIs(t, err, domain.ErrInvalidRole)

	// Trying to redeem ticket on a different artefact must fail!
	_, err = a.ExchangeRenderTicket(context.Background(), rawTicket, "art-2")
	assert.ErrorIs(t, err, domain.ErrTicketInvalid)

	// Redeeming on the right artefact mints distinct cookie & tab tokens.
	tokens, err := a.ExchangeRenderTicket(context.Background(), rawTicket, "art-1")
	require.NoError(t, err)
	assert.NotEqual(t, tokens.CookieToken, tokens.TabToken)

	// Tab token works for art-1, rejected for art-2.
	sess, err := a.ValidateRenderTabToken(context.Background(), tokens.TabToken, "art-1")
	require.NoError(t, err)
	assert.Equal(t, "contribute", sess.Role())

	_, err = a.ValidateRenderTabToken(context.Background(), tokens.TabToken, "art-2")
	assert.ErrorIs(t, err, domain.ErrInvalidToken)
}

func TestPreviewTicketIsReadOnlyLongerLivedAndSingleUse(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	uid := domain.UserID(domain.NewID())
	var storedTicket *domain.RenderTicket
	used := false
	a := app.New(app.Deps{
		Tickets: &ticketrepotest.MockTicketRepository{
			CreateTicketFn: func(_ context.Context, tk *domain.RenderTicket) error { storedTicket = tk; return nil },
			ConsumeTicketFn: func(_ context.Context, hash, artID string, at time.Time) (*domain.RenderTicket, error) {
				if !used && storedTicket != nil && storedTicket.TokenHash() == hash && storedTicket.IsValidFor(artID, at) {
					used = true
					return storedTicket, nil
				}
				return nil, domain.ErrTicketInvalid
			},
			CreateRenderSessionFn: func(context.Context, *domain.RenderSession) error { return nil },
		},
		Now: func() time.Time { return now },
	})

	raw, exp, err := a.IssuePreviewTicket(context.Background(), uid, "art-1", "none")
	require.NoError(t, err)
	assert.Equal(t, now.Add(domain.PreviewTicketTTL), exp)
	assert.Equal(t, "read", storedTicket.Role(), "previews never grant more than read")
	assert.Equal(t, "none", storedTicket.OwnRole(), "preview ticket preserves caller ownRole")
	assert.NotEqual(t, raw, storedTicket.TokenHash(), "only the hash is stored")

	tokens, err := a.ExchangeRenderTicket(context.Background(), raw, "art-1")
	require.NoError(t, err)
	assert.Equal(t, "read", tokens.Session.Role())
	assert.Equal(t, "none", tokens.Session.OwnRole())
	_, err = a.ExchangeRenderTicket(context.Background(), raw, "art-1")
	assert.ErrorIs(t, err, domain.ErrTicketInvalid, "single use")
}

func TestPinnedRenderTicketOpensReadOnlySessionOnThatVersion(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	uid := domain.UserID(domain.NewID())
	var storedTicket *domain.RenderTicket
	var storedSess *domain.RenderSession
	a := app.New(app.Deps{
		Tickets: &ticketrepotest.MockTicketRepository{
			CreateTicketFn: func(_ context.Context, tk *domain.RenderTicket) error { storedTicket = tk; return nil },
			ConsumeTicketFn: func(_ context.Context, hash, artID string, at time.Time) (*domain.RenderTicket, error) {
				if storedTicket != nil && storedTicket.TokenHash() == hash && storedTicket.IsValidFor(artID, at) {
					return storedTicket, nil
				}
				return nil, domain.ErrTicketInvalid
			},
			CreateRenderSessionFn: func(_ context.Context, s *domain.RenderSession) error { storedSess = s; return nil },
		},
		Now: func() time.Time { return now },
	})

	_, _, err := a.IssuePinnedRenderTicket(context.Background(), uid, "art-1", 0, "read")
	require.ErrorIs(t, err, domain.ErrInvalidID)

	raw, _, err := a.IssuePinnedRenderTicket(context.Background(), uid, "art-1", 3, "none")
	require.NoError(t, err)
	assert.Equal(t, 3, storedTicket.VersionNum())
	assert.Equal(t, "read", storedTicket.Role())
	assert.Equal(t, "none", storedTicket.OwnRole(), "the own role travels with the ticket")

	tokens, err := a.ExchangeRenderTicket(context.Background(), raw, "art-1")
	require.NoError(t, err)
	assert.Equal(t, 3, tokens.Session.VersionNum())
	assert.Equal(t, "read", tokens.Session.Role())
	assert.Equal(t, storedSess, tokens.Session)
}

func TestPinVersionClampsRoleToRead(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	tk, err := domain.NewRenderTicket("h", domain.UserID(domain.NewID()), "art-1", "owner", now.Add(time.Minute), now)
	require.NoError(t, err)
	tk.PinVersion(0)
	assert.Equal(t, "owner", tk.Role(), "0 keeps the current version and the role")
	tk.PinVersion(2)
	assert.Equal(t, "read", tk.Role())
	assert.Equal(t, 2, tk.VersionNum())

	sess, err := domain.NewRenderSession(domain.UserID(domain.NewID()), "art-1", "editor", "c", "t", now.Add(time.Hour), now)
	require.NoError(t, err)
	sess.PinVersion(-1)
	assert.Equal(t, "editor", sess.Role())
	assert.Equal(t, 0, sess.VersionNum())
	sess.PinVersion(5)
	assert.Equal(t, "read", sess.Role())
	assert.Equal(t, 5, sess.VersionNum())
}

func TestSearchDirectoryTrimsAndClamps(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	var (
		searchCalled bool
		gotQuery     string
		gotLimit     int
	)
	a := app.New(app.Deps{
		Users: &userrepotest.MockUserRepository{
			SearchFn: func(_ context.Context, query string, limit int) ([]*domain.User, error) {
				searchCalled = true
				gotQuery = query
				gotLimit = limit
				return nil, nil
			},
		},
		Now: func() time.Time { return now },
	})

	// An empty (or whitespace-only) query short-circuits without touching the repository.
	users, err := a.SearchDirectory(context.Background(), "   ", 8)
	require.NoError(t, err)
	assert.Nil(t, users)
	assert.False(t, searchCalled)

	// The query is trimmed and the limit is clamped to 1..20.
	users, err = a.SearchDirectory(context.Background(), "  alice  ", 50)
	require.NoError(t, err)
	assert.Nil(t, users)
	require.True(t, searchCalled)
	assert.Equal(t, "alice", gotQuery)
	assert.Equal(t, 20, gotLimit)

	_, err = a.SearchDirectory(context.Background(), "bob", 0)
	require.NoError(t, err)
	assert.Equal(t, 1, gotLimit)
}
