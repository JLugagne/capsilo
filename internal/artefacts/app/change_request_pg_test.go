package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/pgadapter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListChangeRequestsOnlyCoversArtefactsTheCallerCanEdit(t *testing.T) {
	pool := startExamplesPostgres(t)
	ctx := context.Background()
	now := time.Now().UTC()
	arts, shares, comments := pgadapter.NewArtefactRepository(pool), pgadapter.NewShareRepository(pool), pgadapter.NewCommentRepository(pool)
	a := app.New(app.Deps{Artefacts: arts, Shares: shares, Comments: comments, UoW: pgadapter.NewUnitOfWork(pool), Now: func() time.Time { return now }})

	me := &domain.Actor{UserID: domain.UserID(domain.NewID()), Groups: []string{"design"}}
	other := domain.UserID(domain.NewID())

	mkArt := func(owner domain.UserID, title string, public domain.AccessLevel) *domain.Artefact {
		art, err := domain.NewArtefact(owner, nil, title, "", "index.html", false, 0, now)
		require.NoError(t, err)
		if public != domain.AccessNone {
			art = domain.ReconstituteArtefact(art.ID(), owner, nil, title, "", "index.html", 1, false, 0, public, domain.AccessNone, 1, now, now)
		}
		require.NoError(t, arts.Create(ctx, art))
		return art
	}
	share := func(art *domain.Artefact, pt domain.PrincipalType, id string, role domain.Role) {
		sh, err := domain.NewShare(art.ID(), pt, id, id, role, art.OwnerID(), now)
		require.NoError(t, err)
		require.NoError(t, shares.Upsert(ctx, sh))
	}
	request := func(art *domain.Artefact, body string, at time.Time) *domain.Comment {
		c, err := domain.NewChangeRequest(art.ID(), other, "o@x.io", "Other", body, "", nil, "", "", at)
		require.NoError(t, err)
		require.NoError(t, comments.Create(ctx, c))
		return c
	}

	owned := mkArt(me.UserID, "owned", domain.AccessNone)
	userEditor := mkArt(other, "user share editor", domain.AccessNone)
	share(userEditor, domain.PrincipalUser, string(me.UserID), domain.RoleEditor)
	groupEditor := mkArt(other, "group share editor", domain.AccessNone)
	share(groupEditor, domain.PrincipalGroup, "design", domain.RoleEditor)
	readOnly := mkArt(other, "read-only share", domain.AccessNone)
	share(readOnly, domain.PrincipalUser, string(me.UserID), domain.RoleRead)
	contrib := mkArt(other, "contribute share", domain.AccessNone)
	share(contrib, domain.PrincipalUser, string(me.UserID), domain.RoleContribute)
	publicLink := mkArt(other, "public link", domain.AccessContribute)
	stranger := mkArt(other, "private", domain.AccessNone)

	want := map[domain.ArtefactID]*domain.Comment{
		owned.ID():       request(owned, "owned", now.Add(1*time.Second)),
		userEditor.ID():  request(userEditor, "user editor", now.Add(2*time.Second)),
		groupEditor.ID(): request(groupEditor, "group editor", now.Add(3*time.Second)),
	}
	for _, art := range []*domain.Artefact{readOnly, contrib, publicLink, stranger} {
		request(art, "hidden", now.Add(10*time.Second))
	}

	page, err := a.ListChangeRequests(ctx, me, artefactuc.RequestsInput{})
	require.NoError(t, err)
	var got []domain.CommentID
	for _, th := range page.Threads {
		got = append(got, th.Root.ID())
		_, ok := want[th.Artefact.ID()]
		assert.True(t, ok, "unexpected artefact %q", th.Artefact.Title())
	}
	assert.Equal(t, []domain.CommentID{want[groupEditor.ID()].ID(), want[userEditor.ID()].ID(), want[owned.ID()].ID()}, got, "newest first")

	for _, art := range []*domain.Artefact{readOnly, contrib, publicLink, stranger} {
		id := art.ID()
		_, err := a.ListChangeRequests(ctx, me, artefactuc.RequestsInput{ArtefactID: &id})
		assert.ErrorIs(t, err, domain.ErrArtefactNotFound, art.Title())
	}
}

func TestChangeRequestLifecyclePersists(t *testing.T) {
	pool := startExamplesPostgres(t)
	ctx := context.Background()
	now := time.Now().UTC()
	arts, shares, comments := pgadapter.NewArtefactRepository(pool), pgadapter.NewShareRepository(pool), pgadapter.NewCommentRepository(pool)
	a := app.New(app.Deps{Artefacts: arts, Shares: shares, Comments: comments, UoW: pgadapter.NewUnitOfWork(pool), Now: func() time.Time { return now }})

	owner := &domain.Actor{UserID: domain.UserID(domain.NewID()), Email: "o@x.io", DisplayName: "O"}
	reader := &domain.Actor{UserID: domain.UserID(domain.NewID()), Email: "r@x.io", DisplayName: "R"}
	art, err := domain.NewArtefact(owner.UserID, nil, "doc", "", "index.html", false, 0, now)
	require.NoError(t, err)
	require.NoError(t, arts.Create(ctx, art))
	sh, err := domain.NewShare(art.ID(), domain.PrincipalUser, string(reader.UserID), "r", domain.RoleRead, owner.UserID, now)
	require.NoError(t, err)
	require.NoError(t, shares.Upsert(ctx, sh))

	req, err := a.AddChangeRequest(ctx, reader, art.ID(), artefactuc.ChangeRequestInput{Body: "Rename the heading"})
	require.NoError(t, err)
	_, err = a.ClaimChangeRequest(ctx, owner, art.ID(), req.ID())
	require.NoError(t, err)
	got, err := comments.FindByID(ctx, art.ID(), req.ID())
	require.NoError(t, err)
	r, _ := got.Request()
	assert.Equal(t, domain.RequestInProgress, r.Status)
	assert.Equal(t, owner.UserID, *r.ClaimedBy)
	assert.Equal(t, "O", r.ClaimedByName)

	_, err = a.CompleteChangeRequest(ctx, owner, art.ID(), req.ID(), art.CurrentVersion())
	assert.ErrorIs(t, err, domain.ErrInvalidResolvedVersion, "the artefact has no version row yet")

	_, err = a.DeclineChangeRequest(ctx, owner, art.ID(), req.ID(), "Not now")
	require.NoError(t, err)
	got, err = comments.FindByID(ctx, art.ID(), req.ID())
	require.NoError(t, err)
	r, _ = got.Request()
	assert.Equal(t, domain.RequestDeclined, r.Status)
	assert.Equal(t, "Not now", r.StatusReason)
	assert.True(t, got.Resolved())

	_, err = a.SetCommentResolved(ctx, owner, art.ID(), req.ID(), false)
	require.NoError(t, err)
	got, err = comments.FindByID(ctx, art.ID(), req.ID())
	require.NoError(t, err)
	r, _ = got.Request()
	assert.Equal(t, domain.RequestOpen, r.Status)
	assert.Nil(t, r.ClaimedBy)
	assert.False(t, got.Resolved())
}
