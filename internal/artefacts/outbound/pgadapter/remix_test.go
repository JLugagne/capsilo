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

func TestRemixFlagAndForkLinkArePersisted(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewArtefactRepository(pool)
	src := newArtefact(t, pool)
	src.SetAllowRemix(true, time.Now())
	require.NoError(t, repo.Update(ctx, src))

	fork, err := domain.NewArtefact(domain.UserID(domain.NewID()), nil, "Fork", "", "index.html", false, 0, time.Now())
	require.NoError(t, err)
	fork.MarkForkedFrom(src.ID())
	require.NoError(t, repo.Create(ctx, fork))

	got, err := repo.FindByID(ctx, src.ID())
	require.NoError(t, err)
	assert.True(t, got.AllowRemix())
	gotFork, err := repo.FindByID(ctx, fork.ID())
	require.NoError(t, err)
	require.NotNil(t, gotFork.ForkedFrom())
	assert.Equal(t, src.ID(), *gotFork.ForkedFrom())

	require.NoError(t, repo.Delete(ctx, src.ID()))
	gotFork, err = repo.FindByID(ctx, fork.ID())
	require.NoError(t, err)
	assert.Nil(t, gotFork.ForkedFrom(), "deleting the source for good unlinks its forks")
}
