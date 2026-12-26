package pgadapter_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/pgadapter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommentRepliesArePersistedAndDeletedWithTheirRoot(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewCommentRepository(pool)
	art := newArtefact(t, pool)
	now := time.Now().UTC()

	root, err := domain.NewComment(art.ID(), art.OwnerID(), "a@x.io", "A", "root", "", nil, now)
	require.NoError(t, err)
	require.NoError(t, repo.Create(ctx, root))
	reply, err := domain.NewReply(root, domain.UserID(domain.NewID()), "b@x.io", "B", "reply", now.Add(time.Second))
	require.NoError(t, err)
	require.NoError(t, repo.Create(ctx, reply))

	list, err := repo.ListByArtefact(ctx, art.ID())
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Nil(t, list[0].ParentID())
	require.NotNil(t, list[1].ParentID())
	assert.Equal(t, root.ID(), *list[1].ParentID())

	got, err := repo.FindByID(ctx, art.ID(), reply.ID())
	require.NoError(t, err)
	require.NotNil(t, got.ParentID())

	require.NoError(t, repo.Delete(ctx, art.ID(), root.ID()))
	_, err = repo.FindByID(ctx, art.ID(), reply.ID())
	assert.ErrorIs(t, err, domain.ErrCommentNotFound, "deleting a thread root deletes its replies")
}
