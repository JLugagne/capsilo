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

func TestTrashedArtefactsDisappearFromLookupsAndListings(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewArtefactRepository(pool)
	art := newArtefact(t, pool)
	require.NoError(t, art.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessRead, Org: domain.AccessNone}, time.Now()))
	require.NoError(t, repo.Update(ctx, art))

	trashedAt := time.Now().UTC().Truncate(time.Microsecond)
	require.NoError(t, repo.Trash(ctx, art.ID(), trashedAt))
	assert.ErrorIs(t, repo.Trash(ctx, art.ID(), trashedAt), domain.ErrArtefactNotFound, "trashing twice is a not-found")

	_, err := repo.FindByID(ctx, art.ID())
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	owned, err := repo.ListOwned(ctx, art.OwnerID(), nil, false)
	require.NoError(t, err)
	assert.Empty(t, owned)
	public, err := repo.ListPublicOwned(ctx, art.OwnerID())
	require.NoError(t, err)
	assert.Empty(t, public)

	cutoff := trashedAt.Add(-time.Hour)
	trash, err := repo.ListTrashed(ctx, art.OwnerID(), cutoff)
	require.NoError(t, err)
	require.Len(t, trash, 1)
	require.NotNil(t, trash[0].DeletedAt())
	assert.True(t, trash[0].DeletedAt().Equal(trashedAt))
	assert.Equal(t, domain.AccessNone, trash[0].PublicAccess(), "trashing cuts public access")

	other := domain.UserID(domain.NewID())
	assert.ErrorIs(t, repo.Restore(ctx, art.ID(), other, cutoff, time.Now()), domain.ErrArtefactNotFound)
	assert.ErrorIs(t, repo.Restore(ctx, art.ID(), art.OwnerID(), trashedAt.Add(time.Second), time.Now()), domain.ErrArtefactNotFound,
		"expired trash entries cannot be restored")

	require.NoError(t, repo.Restore(ctx, art.ID(), art.OwnerID(), cutoff, time.Now()))
	restored, err := repo.FindByID(ctx, art.ID())
	require.NoError(t, err)
	assert.Nil(t, restored.DeletedAt())
	assert.Equal(t, domain.AccessNone, restored.PublicAccess(), "restoring never re-exposes the artefact")
	assert.ErrorIs(t, repo.Restore(ctx, art.ID(), art.OwnerID(), cutoff, time.Now()), domain.ErrArtefactNotFound)
}

func TestListTrashedBeforeOnlyReturnsExpiredEntries(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewArtefactRepository(pool)
	old := newArtefact(t, pool)
	recent := newArtefact(t, pool)
	live := newArtefact(t, pool)
	now := time.Now()
	require.NoError(t, repo.Trash(ctx, old.ID(), now.Add(-40*24*time.Hour)))
	require.NoError(t, repo.Trash(ctx, recent.ID(), now.Add(-time.Hour)))

	expired, err := repo.ListTrashedBefore(ctx, now.Add(-30*24*time.Hour), 10)
	require.NoError(t, err)
	require.Len(t, expired, 1)
	assert.Equal(t, old.ID(), expired[0].ID())

	trash, err := repo.ListTrashed(ctx, old.OwnerID(), now.Add(-30*24*time.Hour))
	require.NoError(t, err)
	assert.Empty(t, trash, "expired entries are hidden from the trash view")

	_, err = repo.FindByID(ctx, live.ID())
	require.NoError(t, err)
}
