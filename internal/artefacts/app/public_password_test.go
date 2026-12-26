package app_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/eventrepo/eventrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo/sharerepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/viewrepo/viewrepotest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type passwordFixture struct {
	now      time.Time
	art      *domain.Artefact
	hash     string
	owner    *domain.Actor
	editor   *domain.Actor
	stranger *domain.Actor
	actions  []domain.EventAction
	details  []map[string]string
	views    map[time.Time]int64
	app      *app.App
}

func newPasswordFixture(t *testing.T, public domain.AccessLevel) *passwordFixture {
	t.Helper()
	fx := &passwordFixture{now: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC), views: map[time.Time]int64{}}
	fx.owner = &domain.Actor{UserID: domain.UserID(domain.NewID())}
	fx.editor = &domain.Actor{UserID: domain.UserID(domain.NewID())}
	fx.stranger = &domain.Actor{UserID: domain.UserID(domain.NewID())}
	fx.art = domain.ReconstituteArtefact(domain.NewArtefactID(), fx.owner.UserID, nil, "Protected", "", "index.html", 1, false, 0, public, domain.AccessNone, 1, fx.now, fx.now)
	shares := []*domain.Share{
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), fx.art.ID(), domain.PrincipalUser, string(fx.editor.UserID), "ed", domain.RoleEditor, fx.owner.UserID, fx.now, fx.now),
	}
	repo := &artefactrepotest.MockArtefactRepository{
		FindByIDFn: func(_ context.Context, id domain.ArtefactID) (*domain.Artefact, error) {
			if id != fx.art.ID() {
				return nil, domain.ErrArtefactNotFound
			}
			fx.art.RestorePublicPassword(fx.hash != "")
			return fx.art, nil
		},
		SetPublicPasswordFn: func(_ context.Context, id domain.ArtefactID, hash string) error {
			fx.hash = hash
			return nil
		},
		FindPublicPasswordFn: func(context.Context, domain.ArtefactID) (string, error) { return fx.hash, nil },
		ListVersionsFn:       func(context.Context, domain.ArtefactID) ([]*domain.ArtefactVersion, error) { return nil, nil },
	}
	fx.app = app.New(app.Deps{
		Artefacts: repo,
		Shares: &sharerepotest.MockShareRepository{
			ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return shares, nil },
		},
		Events: &eventrepotest.MockEventRepository{
			RecordFn: func(_ context.Context, ev domain.Event) error {
				fx.actions = append(fx.actions, ev.Action)
				fx.details = append(fx.details, ev.Details)
				return nil
			},
		},
		Views: &viewrepotest.MockViewRepository{
			IncrementFn: func(_ context.Context, id domain.ArtefactID, at time.Time) error {
				fx.views[domain.ViewDay(at)]++
				return nil
			},
			ListFn: func(_ context.Context, _ domain.ArtefactID, from, to time.Time) ([]domain.DailyViews, error) {
				out := []domain.DailyViews{}
				for d, n := range fx.views {
					if !d.Before(from) && !d.After(to) {
						out = append(out, domain.DailyViews{Day: d, Views: n})
					}
				}
				return out, nil
			},
		},
		Now: func() time.Time { return fx.now },
	})
	return fx
}

func TestSetPublicPasswordStoresOnlyAnArgon2idHash(t *testing.T) {
	ctx := context.Background()
	fx := newPasswordFixture(t, domain.AccessRead)

	art, err := fx.app.SetPublicPassword(ctx, fx.owner, fx.art.ID(), "correct horse battery")
	require.NoError(t, err)
	assert.True(t, art.HasPublicPassword())
	assert.True(t, strings.HasPrefix(fx.hash, "$argon2id$"), fx.hash)
	assert.NotContains(t, fx.hash, "correct horse")
	assert.Equal(t, []domain.EventAction{domain.EventPublicPasswordSet}, fx.actions)
	for _, d := range fx.details {
		for _, v := range d {
			assert.NotContains(t, v, "correct horse", "the password never reaches the event log")
		}
	}

	_, err = fx.app.SetPublicPassword(ctx, fx.owner, fx.art.ID(), "short")
	assert.ErrorIs(t, err, domain.ErrInvalidPublicPassword)

	art, err = fx.app.RemovePublicPassword(ctx, fx.owner, fx.art.ID())
	require.NoError(t, err)
	assert.False(t, art.HasPublicPassword())
	assert.Empty(t, fx.hash)
	_, err = fx.app.RemovePublicPassword(ctx, fx.owner, fx.art.ID())
	require.NoError(t, err)
	assert.Equal(t, []domain.EventAction{domain.EventPublicPasswordSet, domain.EventPublicPasswordRemove}, fx.actions, "removing nothing records nothing")
}

func TestPublicPasswordIsOwnerOnly(t *testing.T) {
	ctx := context.Background()
	fx := newPasswordFixture(t, domain.AccessNone)
	_, err := fx.app.SetPublicPassword(ctx, fx.editor, fx.art.ID(), "correct horse battery")
	assert.ErrorIs(t, err, domain.ErrForbidden)
	_, err = fx.app.SetPublicPassword(ctx, fx.stranger, fx.art.ID(), "correct horse battery")
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	_, err = fx.app.RemovePublicPassword(ctx, fx.stranger, fx.art.ID())
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	_, err = fx.app.ListViews(ctx, fx.editor, fx.art.ID(), 30)
	assert.ErrorIs(t, err, domain.ErrForbidden)
	_, err = fx.app.ListViews(ctx, fx.stranger, fx.art.ID(), 30)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	assert.Empty(t, fx.hash)
	assert.Empty(t, fx.actions)
}

// Once protected, public access no longer opens the artefact to signed-in strangers
// through the API, while the renderer password check admits the right password only.
func TestProtectedLinkNeedsThePasswordEverywhere(t *testing.T) {
	ctx := context.Background()
	fx := newPasswordFixture(t, domain.AccessRead)
	_, err := fx.app.ListVersions(ctx, fx.stranger, fx.art.ID())
	require.NoError(t, err, "an open public link is readable by any signed-in user")

	_, err = fx.app.SetPublicPassword(ctx, fx.owner, fx.art.ID(), "correct horse battery")
	require.NoError(t, err)
	_, err = fx.app.ListVersions(ctx, fx.stranger, fx.art.ID())
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	_, err = fx.app.IssueRenderTicket(ctx, fx.stranger, fx.art.ID())
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)

	lvl, err := fx.app.GetPublicAccessForRender(ctx, fx.art.ID())
	require.NoError(t, err)
	assert.Equal(t, domain.AccessNone, lvl, "tabless anonymous requests get nothing")

	_, err = fx.app.VerifyPublicPasswordForRender(ctx, fx.art.ID(), "")
	assert.ErrorIs(t, err, domain.ErrPublicPasswordRequired)
	_, err = fx.app.VerifyPublicPasswordForRender(ctx, fx.art.ID(), "correct horse batterY")
	assert.ErrorIs(t, err, domain.ErrPublicPasswordInvalid)
	_, err = fx.app.VerifyPublicPasswordForRender(ctx, fx.art.ID(), strings.Repeat("x", 4096))
	assert.ErrorIs(t, err, domain.ErrPublicPasswordInvalid)
	gate, err := fx.app.VerifyPublicPasswordForRender(ctx, fx.art.ID(), "correct horse battery")
	require.NoError(t, err)
	assert.Equal(t, domain.AccessRead, gate.Level)
	assert.Equal(t, domain.PublicPasswordBinding(fx.hash), gate.Binding)

	current, err := fx.app.PublicRenderGateForRender(ctx, fx.art.ID())
	require.NoError(t, err)
	assert.Equal(t, gate, current)

	_, err = fx.app.SetPublicPassword(ctx, fx.owner, fx.art.ID(), "another password!")
	require.NoError(t, err)
	current, err = fx.app.PublicRenderGateForRender(ctx, fx.art.ID())
	require.NoError(t, err)
	assert.NotEqual(t, gate.Binding, current.Binding, "a new password ends the sessions of the old one")
}

func TestVerifyPublicPasswordIsNoExistenceOracle(t *testing.T) {
	ctx := context.Background()
	fx := newPasswordFixture(t, domain.AccessNone)
	_, err := fx.app.SetPublicPassword(ctx, fx.owner, fx.art.ID(), "correct horse battery")
	require.NoError(t, err)
	for _, pw := range []string{"", "correct horse battery", "wrong"} {
		_, err = fx.app.VerifyPublicPasswordForRender(ctx, fx.art.ID(), pw)
		assert.ErrorIs(t, err, domain.ErrArtefactNotFound, "private artefact, password %q", pw)
		_, err = fx.app.VerifyPublicPasswordForRender(ctx, domain.NewArtefactID(), pw)
		assert.ErrorIs(t, err, domain.ErrArtefactNotFound, "unknown artefact, password %q", pw)
	}
}

func TestViewsAreCountedAndListedForTheOwner(t *testing.T) {
	ctx := context.Background()
	fx := newPasswordFixture(t, domain.AccessRead)
	require.NoError(t, fx.app.RecordViewForRender(ctx, fx.art.ID()))
	require.NoError(t, fx.app.RecordViewForRender(ctx, fx.art.ID()))
	fx.views[domain.ViewDay(fx.now.AddDate(0, 0, -2))] = 4
	fx.views[domain.ViewDay(fx.now.AddDate(0, 0, -40))] = 100

	stats, err := fx.app.ListViews(ctx, fx.owner, fx.art.ID(), 0)
	require.NoError(t, err)
	require.Len(t, stats.Days, domain.DefaultViewDays)
	assert.Equal(t, int64(6), stats.Total)
	assert.Equal(t, int64(2), stats.Days[len(stats.Days)-1].Views)
	assert.Equal(t, int64(4), stats.Days[len(stats.Days)-3].Views)
	assert.Equal(t, domain.ViewDay(fx.now), stats.Days[len(stats.Days)-1].Day)

	stats, err = fx.app.ListViews(ctx, fx.owner, fx.art.ID(), 365)
	require.NoError(t, err)
	assert.Equal(t, int64(106), stats.Total)
}

// The render gate carries the link expiry so the renderer never remembers a password
// past it.
func TestRenderGateCarriesThePublicLinkExpiry(t *testing.T) {
	ctx := context.Background()
	fx := newPasswordFixture(t, domain.AccessRead)
	_, err := fx.app.SetPublicPassword(ctx, fx.owner, fx.art.ID(), "correct horse battery")
	require.NoError(t, err)

	gate, err := fx.app.VerifyPublicPasswordForRender(ctx, fx.art.ID(), "correct horse battery")
	require.NoError(t, err)
	assert.True(t, gate.ExpiresAt.IsZero(), "a read link without expiry")

	exp := fx.now.Add(3 * time.Hour)
	fx.art.RestorePublicAccessExpiry(&exp)
	gate, err = fx.app.VerifyPublicPasswordForRender(ctx, fx.art.ID(), "correct horse battery")
	require.NoError(t, err)
	assert.True(t, gate.ExpiresAt.Equal(exp))
	current, err := fx.app.PublicRenderGateForRender(ctx, fx.art.ID())
	require.NoError(t, err)
	assert.Equal(t, gate, current)
}
