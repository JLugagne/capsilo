package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/eventrepo/eventrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo/sharerepotest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type slugFixture struct {
	now      time.Time
	art      *domain.Artefact
	slugs    map[string]domain.ArtefactID
	owner    *domain.Actor
	editor   *domain.Actor
	reader   *domain.Actor
	stranger *domain.Actor
	actions  []domain.EventAction
	details  []map[string]string
	lookups  int
	app      *app.App
}

func newSlugFixture(t *testing.T, public domain.AccessLevel) *slugFixture {
	t.Helper()
	fx := &slugFixture{now: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC), slugs: map[string]domain.ArtefactID{}}
	fx.owner = &domain.Actor{UserID: domain.UserID(domain.NewID())}
	fx.editor = &domain.Actor{UserID: domain.UserID(domain.NewID())}
	fx.reader = &domain.Actor{UserID: domain.UserID(domain.NewID())}
	fx.stranger = &domain.Actor{UserID: domain.UserID(domain.NewID())}
	fx.art = domain.ReconstituteArtefact(domain.NewArtefactID(), fx.owner.UserID, nil, "Roadmap", "", "index.html", 1, false, 0, public, domain.AccessNone, 1, fx.now, fx.now)
	shares := []*domain.Share{
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), fx.art.ID(), domain.PrincipalUser, string(fx.editor.UserID), "ed", domain.RoleEditor, fx.owner.UserID, fx.now, fx.now),
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), fx.art.ID(), domain.PrincipalUser, string(fx.reader.UserID), "rd", domain.RoleRead, fx.owner.UserID, fx.now, fx.now),
	}
	repo := &artefactrepotest.MockArtefactRepository{
		FindByIDFn: func(_ context.Context, id domain.ArtefactID) (*domain.Artefact, error) {
			if id != fx.art.ID() {
				return nil, domain.ErrArtefactNotFound
			}
			return fx.art, nil
		},
		SetSlugFn: func(_ context.Context, id domain.ArtefactID, slug string) error {
			if owner, ok := fx.slugs[slug]; ok && owner != id {
				return domain.ErrSlugTaken
			}
			for s, owner := range fx.slugs {
				if owner == id {
					delete(fx.slugs, s)
				}
			}
			if slug != "" {
				fx.slugs[slug] = id
			}
			fx.art.RestoreSlug(slug)
			return nil
		},
		FindBySlugFn: func(_ context.Context, slug string) (*domain.Artefact, error) {
			fx.lookups++
			if fx.slugs[slug] == fx.art.ID() {
				return fx.art, nil
			}
			return nil, domain.ErrArtefactNotFound
		},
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
		Now: func() time.Time { return fx.now },
	})
	return fx
}

func TestSetSlugNormalizesAndRecordsEvents(t *testing.T) {
	ctx := context.Background()
	fx := newSlugFixture(t, domain.AccessNone)

	art, err := fx.app.SetSlug(ctx, fx.owner, fx.art.ID(), "  Team-Roadmap ")
	require.NoError(t, err)
	assert.Equal(t, "team-roadmap", art.Slug())
	assert.Equal(t, fx.art.ID(), fx.slugs["team-roadmap"])

	_, err = fx.app.SetSlug(ctx, fx.owner, fx.art.ID(), "team-roadmap")
	require.NoError(t, err)

	_, err = fx.app.SetSlug(ctx, fx.owner, fx.art.ID(), "q4-roadmap")
	require.NoError(t, err)

	art, err = fx.app.RemoveSlug(ctx, fx.owner, fx.art.ID())
	require.NoError(t, err)
	assert.Empty(t, art.Slug())
	assert.Empty(t, fx.slugs)
	_, err = fx.app.RemoveSlug(ctx, fx.owner, fx.art.ID())
	require.NoError(t, err)

	assert.Equal(t, []domain.EventAction{domain.EventSlugSet, domain.EventSlugSet, domain.EventSlugRemove}, fx.actions, "unchanged and absent slugs record nothing")
	assert.Equal(t, map[string]string{"slug": "team-roadmap"}, fx.details[0])
	assert.Equal(t, map[string]string{"slug": "q4-roadmap", "previous": "team-roadmap"}, fx.details[1])
	assert.Equal(t, map[string]string{"slug": "q4-roadmap"}, fx.details[2])
}

func TestSetSlugRejectsInvalidReservedAndTaken(t *testing.T) {
	ctx := context.Background()
	fx := newSlugFixture(t, domain.AccessNone)
	fx.slugs["taken"] = domain.NewArtefactID()

	_, err := fx.app.SetSlug(ctx, fx.owner, fx.art.ID(), "<script>alert(1)</script>")
	assert.ErrorIs(t, err, domain.ErrInvalidSlug)
	_, err = fx.app.SetSlug(ctx, fx.owner, fx.art.ID(), string(domain.NewArtefactID()))
	assert.ErrorIs(t, err, domain.ErrInvalidSlug, "a slug never shadows an id")
	_, err = fx.app.SetSlug(ctx, fx.owner, fx.art.ID(), "admin")
	assert.ErrorIs(t, err, domain.ErrSlugReserved)
	_, err = fx.app.SetSlug(ctx, fx.owner, fx.art.ID(), "taken")
	assert.ErrorIs(t, err, domain.ErrSlugTaken)
	assert.Empty(t, fx.actions)
}

func TestSlugChangesAreOwnerOnly(t *testing.T) {
	ctx := context.Background()
	fx := newSlugFixture(t, domain.AccessNone)

	_, err := fx.app.SetSlug(ctx, fx.editor, fx.art.ID(), "mine")
	assert.ErrorIs(t, err, domain.ErrForbidden)
	_, err = fx.app.RemoveSlug(ctx, fx.editor, fx.art.ID())
	assert.ErrorIs(t, err, domain.ErrForbidden)
	_, err = fx.app.SetSlug(ctx, fx.stranger, fx.art.ID(), "mine")
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound, "anti-IDOR: no access is a 404")
	_, err = fx.app.SetSlug(ctx, nil, fx.art.ID(), "mine")
	assert.ErrorIs(t, err, domain.ErrActorRequired)
	assert.Empty(t, fx.slugs)
}

func TestResolveSlugOfAPrivateArtefact(t *testing.T) {
	ctx := context.Background()
	fx := newSlugFixture(t, domain.AccessNone)
	_, err := fx.app.SetSlug(ctx, fx.owner, fx.art.ID(), "secret-plan")
	require.NoError(t, err)

	for _, actor := range []*domain.Actor{fx.owner, fx.editor, fx.reader} {
		id, err := fx.app.ResolveSlug(ctx, actor, "secret-plan")
		require.NoError(t, err)
		assert.Equal(t, fx.art.ID(), id)
	}

	_, takenErr := fx.app.ResolveSlug(ctx, fx.stranger, "secret-plan")
	_, freeErr := fx.app.ResolveSlug(ctx, fx.stranger, "free-name")
	assert.ErrorIs(t, takenErr, domain.ErrArtefactNotFound)
	assert.Equal(t, freeErr, takenErr, "taken-but-private and free look the same")

	_, err = fx.app.ResolveSlug(ctx, nil, "secret-plan")
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	_, err = fx.app.ResolveSlug(ctx, &domain.Actor{}, "secret-plan")
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound, "an actor without user id is anonymous")
}

func TestResolveSlugOfAPublicArtefact(t *testing.T) {
	ctx := context.Background()
	fx := newSlugFixture(t, domain.AccessRead)
	_, err := fx.app.SetSlug(ctx, fx.owner, fx.art.ID(), "open-plan")
	require.NoError(t, err)

	id, err := fx.app.ResolveSlug(ctx, nil, "Open-Plan")
	require.NoError(t, err)
	assert.Equal(t, fx.art.ID(), id)
	id, err = fx.app.ResolveSlug(ctx, fx.stranger, "open-plan")
	require.NoError(t, err)
	assert.Equal(t, fx.art.ID(), id)

	fx.art.RestorePublicPassword(true)
	id, err = fx.app.ResolveSlug(ctx, nil, "open-plan")
	require.NoError(t, err, "a password-protected public link resolves; the password is asked by the viewer")
	assert.Equal(t, fx.art.ID(), id)

	past := fx.now.Add(-time.Second)
	fx.art.RestorePublicAccessExpiry(&past)
	_, err = fx.app.ResolveSlug(ctx, nil, "open-plan")
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound, "expired public access resolves nothing anonymously")
	_, err = fx.app.ResolveSlug(ctx, fx.stranger, "open-plan")
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	id, err = fx.app.ResolveSlug(ctx, fx.reader, "open-plan")
	require.NoError(t, err)
	assert.Equal(t, fx.art.ID(), id)
}

func TestResolveSlugNeverLooksUpInvalidSlugs(t *testing.T) {
	ctx := context.Background()
	fx := newSlugFixture(t, domain.AccessRead)
	for _, raw := range []string{"admin", "ab", "<img src=x onerror=alert(1)>", string(fx.art.ID()), "../../api/v1/me"} {
		_, err := fx.app.ResolveSlug(ctx, fx.owner, raw)
		assert.ErrorIs(t, err, domain.ErrArtefactNotFound, raw)
	}
	assert.Zero(t, fx.lookups)
}
