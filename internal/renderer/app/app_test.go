package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/renderer/app"
	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport/artefactporttest"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport/identityporttest"
	"github.com/JLugagne/capsilo/internal/renderer/domain/usecases/renderuc"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServeFileDoesNotFallBackToPublicWhenCookieIsInvalid(t *testing.T) {
	artID := uuid.NewString()
	var gotVersions []int
	svc := app.New(app.Deps{
		Identity: &identityporttest.MockIdentity{
			ValidateCookieFn: func(_ context.Context, ck, aid string) (identityport.Session, error) {
				if ck == "valid-pinned" && aid == artID {
					return identityport.Session{UserID: "u1", ArtefactID: aid, Role: "read", VersionNum: 2}, nil
				}
				return identityport.Session{}, domain.ErrUnauthorized
			},
		},
		Artefacts: &artefactporttest.MockArtefacts{
			GetPublicAccessFn: func(context.Context, string) (string, error) { return "read", nil },
			GetFileFn: func(_ context.Context, _ string, _ string, v int) (artefactport.File, error) {
				gotVersions = append(gotVersions, v)
				return artefactport.File{Path: "index.html", VersionNum: v}, nil
			},
		},
	})

	// Expired/invalid pinned-version token MUST fail with ErrUnauthorized and NEVER fall back to current public version.
	_, err := svc.ServeFile(context.Background(), "expired-pinned-token", artID, "index.html")
	assert.ErrorIs(t, err, domain.ErrUnauthorized)
	assert.Empty(t, gotVersions)

	// Valid pinned token serves its exact pinned version.
	f, err := svc.ServeFile(context.Background(), "valid-pinned", artID, "index.html")
	require.NoError(t, err)
	assert.Equal(t, 2, f.VersionNum)
	assert.Equal(t, []int{2}, gotVersions)

	// Empty cookie (i.e. /t/public/) uses the open public link.
	f, err = svc.ServeFile(context.Background(), "", artID, "index.html")
	require.NoError(t, err)
	assert.Equal(t, 0, f.VersionNum)
	assert.Equal(t, []int{2, 0}, gotVersions)
}

func TestResolveTabSessionAndAuthorizeWriteRejectInvalidTokenOnPublicArtefact(t *testing.T) {
	artID := uuid.NewString()
	svc := app.New(app.Deps{
		Identity: &identityporttest.MockIdentity{
			ValidateTabTokenFn: func(_ context.Context, tok, aid string) (identityport.Session, error) {
				if tok == "reader-tok" && aid == artID {
					return identityport.Session{UserID: "u1", ArtefactID: aid, Role: "read"}, nil
				}
				return identityport.Session{}, domain.ErrUnauthorized
			},
		},
		Artefacts: &artefactporttest.MockArtefacts{
			GetPublicAccessFn: func(context.Context, string) (string, error) { return "contribute", nil },
		},
	})

	_, err := svc.ValidateTabToken(context.Background(), "forged-tok", artID)
	assert.ErrorIs(t, err, domain.ErrUnauthorized)

	err = svc.AuthorizeWrite(context.Background(), renderuc.TabAuth{Token: "forged-tok"}, artID)
	assert.ErrorIs(t, err, domain.ErrUnauthorized)

	err = svc.AuthorizeWrite(context.Background(), renderuc.TabAuth{Token: "reader-tok"}, artID)
	assert.ErrorIs(t, err, domain.ErrForbidden)

	err = svc.AuthorizeWrite(context.Background(), renderuc.TabAuth{}, artID)
	assert.NoError(t, err, "empty token uses open public contribute role")
}

func TestAdmitSignedInFollowsPublicLinkState(t *testing.T) {
	artID := uuid.NewString()
	gate := artefactport.PublicGate{Level: "contribute"}
	sess := identityport.Session{UserID: "u1", ArtefactID: artID, Role: "contribute", OwnRole: "read"}

	svc := app.New(app.Deps{
		Identity: &identityporttest.MockIdentity{
			ValidateTabTokenFn: func(_ context.Context, tok, aid string) (identityport.Session, error) {
				return sess, nil
			},
		},
		Artefacts: &artefactporttest.MockArtefacts{
			PublicGateFn: func(context.Context, string) (artefactport.PublicGate, error) { return gate, nil },
		},
	})

	// Open contribute link grants contribute.
	got, err := svc.ValidateTabToken(context.Background(), "tok", artID)
	require.NoError(t, err)
	assert.Equal(t, "contribute", got.Role)

	// Setting a password drops the user back to their own_role ("read").
	gate = artefactport.PublicGate{Level: "contribute", Binding: "pw-bind"}
	got, err = svc.ValidateTabToken(context.Background(), "tok", artID)
	require.NoError(t, err)
	assert.Equal(t, "read", got.Role)

	// Lowering the open link to read also caps the role at read.
	gate = artefactport.PublicGate{Level: "read"}
	got, err = svc.ValidateTabToken(context.Background(), "tok", artID)
	require.NoError(t, err)
	assert.Equal(t, "read", got.Role)

	// With own_role "none", a password-protected or closed link refuses access outright.
	sess.OwnRole = "none"
	gate = artefactport.PublicGate{Level: "none"}
	_, err = svc.ValidateTabToken(context.Background(), "tok", artID)
	assert.ErrorIs(t, err, domain.ErrUnauthorized)
}

func TestPublicPasswordUnlockFlow(t *testing.T) {
	artID := uuid.NewString()
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	gate := artefactport.PublicGate{Level: "read", Binding: "bind-v1", ExpiresAt: now.Add(2 * time.Hour)}
	views := 0
	key := []byte("0123456789abcdef0123456789abcdef")

	svc := app.New(app.Deps{
		Unlock: domain.NewUnlockKeys(key),
		Now:    func() time.Time { return now },
		Identity: &identityporttest.MockIdentity{
			OpenAnonymousFn: func(_ context.Context, aid, role, binding string) (identityport.ExchangedTokens, error) {
				return identityport.ExchangedTokens{
					CookieToken: "ck",
					TabToken:    "tab",
					Session:     identityport.Session{ArtefactID: aid, Role: role, AnonBinding: binding},
				}, nil
			},
		},
		Artefacts: &artefactporttest.MockArtefacts{
			VerifyPasswordFn: func(_ context.Context, _ string, pw string) (artefactport.PublicGate, error) {
				if pw == "" {
					return artefactport.PublicGate{}, domain.ErrPasswordRequired
				}
				if pw != "secret" {
					return artefactport.PublicGate{}, domain.ErrPasswordInvalid
				}
				return gate, nil
			},
			PublicGateFn: func(context.Context, string) (artefactport.PublicGate, error) { return gate, nil },
			RecordViewFn: func(context.Context, string) error { views++; return nil },
		},
	})

	_, _, err := svc.ExchangeAnonymous(context.Background(), artID, "")
	assert.ErrorIs(t, err, domain.ErrPasswordRequired)

	_, _, err = svc.ExchangeAnonymous(context.Background(), artID, "wrong")
	assert.ErrorIs(t, err, domain.ErrPasswordInvalid)

	tokens, unlock, err := svc.ExchangeAnonymous(context.Background(), artID, "secret")
	require.NoError(t, err)
	assert.Equal(t, "bind-v1", tokens.Session.AnonBinding)
	assert.Equal(t, 2*time.Hour, unlock.MaxAge)
	require.NotEmpty(t, unlock.Token)
	assert.Equal(t, 1, views)

	// Valid unlock cookie opens the same anonymous session without password.
	tokens2, err := svc.ExchangeUnlock(context.Background(), artID, unlock.Token)
	require.NoError(t, err)
	assert.Equal(t, "bind-v1", tokens2.Session.AnonBinding)
	assert.Equal(t, 2, views)

	// Password rotation invalidates the unlock cookie immediately.
	gate.Binding = "bind-v2"
	_, err = svc.ExchangeUnlock(context.Background(), artID, unlock.Token)
	assert.ErrorIs(t, err, domain.ErrUnlockInvalid)

	// Closing the link invalidates it too.
	gate = artefactport.PublicGate{Level: "none", Binding: "bind-v1"}
	_, err = svc.ExchangeUnlock(context.Background(), artID, unlock.Token)
	assert.ErrorIs(t, err, domain.ErrUnlockInvalid)
}
