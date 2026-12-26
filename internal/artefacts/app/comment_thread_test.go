package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/commentrepo/commentrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo/sharerepotest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type threadFixture struct {
	app      *app.App
	art      *domain.Artefact
	owner    *domain.Actor
	reader   *domain.Actor
	comments map[domain.CommentID]*domain.Comment
}

func newThreadFixture(t *testing.T) *threadFixture {
	t.Helper()
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	ownerID := domain.UserID(domain.NewID())
	readerID := domain.UserID(domain.NewID())
	fx := &threadFixture{
		owner:    &domain.Actor{UserID: ownerID, Email: "o@x.io", DisplayName: "O"},
		reader:   &domain.Actor{UserID: readerID, Email: "r@x.io", DisplayName: "R"},
		comments: map[domain.CommentID]*domain.Comment{},
	}
	fx.art = domain.ReconstituteArtefact(domain.NewArtefactID(), ownerID, nil, "Doc", "", "index.html", 1, false, 0, domain.AccessNone, domain.AccessNone, 1, now, now)
	shares := []*domain.Share{
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), fx.art.ID(), domain.PrincipalUser, string(readerID), "r", domain.RoleRead, ownerID, now, now),
	}
	fx.app = app.New(app.Deps{
		Artefacts: &artefactrepotest.MockArtefactRepository{
			FindByIDFn: func(context.Context, domain.ArtefactID) (*domain.Artefact, error) { return fx.art, nil },
		},
		Shares: &sharerepotest.MockShareRepository{
			ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return shares, nil },
		},
		Comments: &commentrepotest.MockCommentRepository{
			CreateFn: func(_ context.Context, c *domain.Comment) error {
				fx.comments[c.ID()] = c
				return nil
			},
			FindByIDFn: func(_ context.Context, art domain.ArtefactID, id domain.CommentID) (*domain.Comment, error) {
				c, ok := fx.comments[id]
				if !ok || c.ArtefactID() != art {
					return nil, domain.ErrCommentNotFound
				}
				return c, nil
			},
			UpdateFn: func(_ context.Context, c *domain.Comment) error {
				fx.comments[c.ID()] = c
				return nil
			},
		},
		Now: func() time.Time { return now },
	})
	return fx
}

func TestReplyToCommentAndResolveTheThread(t *testing.T) {
	fx := newThreadFixture(t)
	ctx := context.Background()
	root, err := fx.app.AddComment(ctx, fx.owner, fx.art.ID(), "Typo here", "", nil, "", nil)
	require.NoError(t, err)

	reply, err := fx.app.ReplyToComment(ctx, fx.reader, fx.art.ID(), root.ID(), "Fixed it", nil)
	require.NoError(t, err)
	assert.Equal(t, root.ID(), *reply.ParentID())
	assert.Equal(t, "r@x.io", reply.AuthorEmail())

	_, err = fx.app.ReplyToComment(ctx, fx.owner, fx.art.ID(), reply.ID(), "nested", nil)
	assert.ErrorIs(t, err, domain.ErrInvalidComment)
	_, err = fx.app.ReplyToComment(ctx, fx.owner, fx.art.ID(), domain.CommentID(domain.NewID()), "nowhere", nil)
	assert.ErrorIs(t, err, domain.ErrCommentNotFound)

	resolved, err := fx.app.SetCommentResolved(ctx, fx.owner, fx.art.ID(), reply.ID(), true)
	require.NoError(t, err)
	assert.Equal(t, root.ID(), resolved.ID(), "resolving a reply resolves its thread root")
	assert.True(t, fx.comments[root.ID()].Resolved())
	assert.False(t, fx.comments[reply.ID()].Resolved())

	_, err = fx.app.SetCommentResolved(ctx, fx.reader, fx.art.ID(), reply.ID(), false)
	assert.ErrorIs(t, err, domain.ErrForbidden, "only the thread author or editors reopen a thread")
}
