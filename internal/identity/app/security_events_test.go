package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/app"
	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/oauthrepo/oauthrepotest"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/patrepo/patrepotest"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/securityeventrepo/securityeventrepotest"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/sessionrepo/sessionrepotest"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/userrepo/userrepotest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type securityFixture struct {
	now      time.Time
	recorded []domain.SecurityEvent
	events   *securityeventrepotest.MockSecurityEventRepository
	pats     []*domain.PersonalAccessToken
	client   *domain.OAuthClient
	app      *app.App
}

func newSecurityFixture(t *testing.T) *securityFixture {
	t.Helper()
	fx := &securityFixture{now: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}
	fx.events = &securityeventrepotest.MockSecurityEventRepository{
		RecordFn: func(_ context.Context, ev domain.SecurityEvent) error {
			fx.recorded = append(fx.recorded, ev)
			return nil
		},
	}
	fx.app = app.New(app.Deps{
		Users: &userrepotest.MockUserRepository{
			FindByExternalFn: func(context.Context, string, string) (*domain.User, error) { return nil, domain.ErrUserNotFound },
			UpsertFn:         func(context.Context, *domain.User) error { return nil },
		},
		Sessions: &sessionrepotest.MockSessionRepository{
			CreateFn: func(context.Context, *domain.Session) error { return nil },
		},
		PATs: &patrepotest.MockPATRepository{
			CreateFn: func(_ context.Context, p *domain.PersonalAccessToken) error {
				fx.pats = append(fx.pats, p)
				return nil
			},
			ListByUserFn: func(context.Context, domain.UserID) ([]*domain.PersonalAccessToken, error) { return fx.pats, nil },
			RevokeFn:     func(context.Context, domain.PATID, domain.UserID, time.Time) error { return nil },
		},
		OAuth: &oauthrepotest.MockOAuthRepository{
			FindClientFn:     func(context.Context, string) (*domain.OAuthClient, error) { return fx.client, nil },
			CreateAuthCodeFn: func(context.Context, *domain.OAuthAuthCode) error { return nil },
		},
		SecurityEvents:  fx.events,
		DevLoginEnabled: true,
		Now:             func() time.Time { return fx.now },
	})
	return fx
}

func TestSecuritySensitiveActionsAreRecordedForTheUser(t *testing.T) {
	ctx := context.Background()
	fx := newSecurityFixture(t)

	res, err := fx.app.DevLogin(ctx, "alice@corp.io", "Alice", nil)
	require.NoError(t, err)
	actor := &domain.Actor{UserID: res.User.ID()}
	created, err := fx.app.CreatePAT(ctx, actor, "<b>laptop</b>", nil, nil)
	require.NoError(t, err)
	require.NoError(t, fx.app.RevokePAT(ctx, actor, created.PAT.ID()))

	require.Len(t, fx.recorded, 3)
	for _, ev := range fx.recorded {
		assert.Equal(t, res.User.ID(), ev.UserID)
		assert.Equal(t, fx.now, ev.CreatedAt)
	}
	assert.Equal(t, domain.SecurityLogin, fx.recorded[0].Action)
	assert.Equal(t, map[string]string{"provider": "dev", "method": "dev"}, fx.recorded[0].Details, "no IP address is stored")
	assert.Equal(t, domain.SecurityPATCreate, fx.recorded[1].Action)
	assert.Equal(t, map[string]string{"pat_id": string(created.PAT.ID()), "name": "<b>laptop</b>"}, fx.recorded[1].Details)
	assert.NotContains(t, fx.recorded[1].Details["name"], created.RawToken)
	assert.Equal(t, domain.SecurityPATRevoke, fx.recorded[2].Action)
	assert.Equal(t, "<b>laptop</b>", fx.recorded[2].Details["name"])
	for _, ev := range fx.recorded {
		for _, v := range ev.Details {
			assert.NotContains(t, v, created.RawToken, "secrets never reach the log")
			assert.NotContains(t, v, res.SessionToken)
		}
	}
}

func TestSSOLoginRecordsProviderAndMethod(t *testing.T) {
	fx := newSecurityFixture(t)
	_, err := fx.app.LoginWithExternal(context.Background(), "oidc", "sub", "a@corp.io", "A", nil)
	require.NoError(t, err)
	require.Len(t, fx.recorded, 1)
	assert.Equal(t, map[string]string{"provider": "oidc", "method": "sso"}, fx.recorded[0].Details)
}

func TestOAuthAuthorizationIsRecorded(t *testing.T) {
	fx := newSecurityFixture(t)
	client, err := domain.NewOAuthClient("client-1", "Rogue <img src=x onerror=alert(1)>", []string{"http://127.0.0.1:9/cb"}, fx.now)
	require.NoError(t, err)
	fx.client = client
	actor := &domain.Actor{UserID: domain.UserID(domain.NewID())}

	_, err = fx.app.Authorize(context.Background(), actor, client.ClientID(), "http://127.0.0.1:9/cb", "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", "S256", nil)
	require.NoError(t, err)
	require.Len(t, fx.recorded, 1)
	assert.Equal(t, domain.SecurityOAuthAuthorize, fx.recorded[0].Action)
	assert.Equal(t, actor.UserID, fx.recorded[0].UserID)
	assert.Equal(t, client.Name(), fx.recorded[0].Details["client_name"])
}

func TestFailedRevocationRecordsNothing(t *testing.T) {
	fx := newSecurityFixture(t)
	fx.app = app.New(app.Deps{
		PATs: &patrepotest.MockPATRepository{
			ListByUserFn: func(context.Context, domain.UserID) ([]*domain.PersonalAccessToken, error) { return nil, nil },
			RevokeFn: func(context.Context, domain.PATID, domain.UserID, time.Time) error {
				return domain.ErrPATNotFound
			},
		},
		SecurityEvents: fx.events,
	})
	err := fx.app.RevokePAT(context.Background(), &domain.Actor{UserID: "u"}, domain.PATID(domain.NewID()))
	require.ErrorIs(t, err, domain.ErrPATNotFound)
	assert.Empty(t, fx.recorded)
}

func TestSecurityEventRecordingFailureNeverBlocksLogin(t *testing.T) {
	fx := newSecurityFixture(t)
	fx.events.RecordFn = func(context.Context, domain.SecurityEvent) error { return errors.New("db down") }
	_, err := fx.app.DevLogin(context.Background(), "alice@corp.io", "Alice", nil)
	require.NoError(t, err)
}

func TestListSecurityEventsIsScopedToTheCaller(t *testing.T) {
	ctx := context.Background()
	fx := newSecurityFixture(t)
	caller := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	all := []domain.SecurityEvent{
		domain.NewSecurityEvent(caller.UserID, domain.SecurityLogin, nil, fx.now),
		domain.NewSecurityEvent(caller.UserID, domain.SecurityLogin, nil, fx.now),
		domain.NewSecurityEvent(caller.UserID, domain.SecurityLogin, nil, fx.now),
	}
	var gotUser domain.UserID
	var gotBefore *domain.SecurityEventID
	fx.events.ListByUserFn = func(_ context.Context, uid domain.UserID, before *domain.SecurityEventID, limit int) ([]domain.SecurityEvent, error) {
		gotUser, gotBefore = uid, before
		if limit > len(all) {
			return all, nil
		}
		return all[:limit], nil
	}

	_, err := fx.app.ListSecurityEvents(ctx, nil, "", 0)
	require.ErrorIs(t, err, domain.ErrActorRequired)
	_, err = fx.app.ListSecurityEvents(ctx, caller, "nope", 0)
	require.ErrorIs(t, err, domain.ErrInvalidID)

	page, err := fx.app.ListSecurityEvents(ctx, caller, "", 2)
	require.NoError(t, err)
	assert.Equal(t, caller.UserID, gotUser)
	assert.Len(t, page.Events, 2)
	assert.Equal(t, string(all[1].ID), page.NextBefore)

	page, err = fx.app.ListSecurityEvents(ctx, caller, page.NextBefore, 2)
	require.NoError(t, err)
	require.NotNil(t, gotBefore)
	assert.Equal(t, all[1].ID, *gotBefore)
}

func TestSecurityEventCountsAndPurge(t *testing.T) {
	fx := newSecurityFixture(t)
	since := fx.now.Add(-30 * 24 * time.Hour)
	fx.events.CountByActionFn = func(_ context.Context, s time.Time) (map[domain.SecurityAction]int64, error) {
		assert.Equal(t, since, s)
		return map[domain.SecurityAction]int64{domain.SecurityLogin: 4}, nil
	}
	var cutoff time.Time
	fx.events.PurgeFn = func(_ context.Context, before time.Time) (int64, error) {
		cutoff = before
		return 1, nil
	}

	counts, err := fx.app.SecurityEventCounts(context.Background(), since)
	require.NoError(t, err)
	assert.Equal(t, int64(4), counts[domain.SecurityLogin])
	n, err := fx.app.PurgeExpiredSecurityEvents(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)
	assert.Equal(t, fx.now.Add(-180*24*time.Hour), cutoff)
}
