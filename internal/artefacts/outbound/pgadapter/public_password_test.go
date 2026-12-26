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

func TestPublicPasswordHashIsStoredApartFromTheAggregate(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewArtefactRepository(pool)
	art := newArtefact(t, pool)
	other := newArtefact(t, pool)

	hash, err := repo.FindPublicPassword(ctx, art.ID())
	require.NoError(t, err)
	assert.Empty(t, hash)

	const stored = "$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$a2V5"
	require.NoError(t, repo.SetPublicPassword(ctx, art.ID(), stored))
	hash, err = repo.FindPublicPassword(ctx, art.ID())
	require.NoError(t, err)
	assert.Equal(t, stored, hash)

	found, err := repo.FindByID(ctx, art.ID())
	require.NoError(t, err)
	assert.True(t, found.HasPublicPassword())
	untouched, err := repo.FindByID(ctx, other.ID())
	require.NoError(t, err)
	assert.False(t, untouched.HasPublicPassword())

	found.SetAllowRemix(true, time.Now())
	require.NoError(t, repo.Update(ctx, found))
	hash, err = repo.FindPublicPassword(ctx, art.ID())
	require.NoError(t, err)
	assert.Equal(t, stored, hash, "metadata updates never touch the password")

	owned, err := repo.ListOwned(ctx, art.OwnerID(), nil, false)
	require.NoError(t, err)
	require.Len(t, owned, 1)
	assert.True(t, owned[0].HasPublicPassword())

	require.NoError(t, repo.SetPublicPassword(ctx, art.ID(), ""))
	hash, err = repo.FindPublicPassword(ctx, art.ID())
	require.NoError(t, err)
	assert.Empty(t, hash)

	assert.ErrorIs(t, repo.SetPublicPassword(ctx, domain.NewArtefactID(), stored), domain.ErrArtefactNotFound)
	_, err = repo.FindPublicPassword(ctx, domain.NewArtefactID())
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)

	require.NoError(t, repo.Trash(ctx, other.ID(), time.Now()))
	assert.ErrorIs(t, repo.SetPublicPassword(ctx, other.ID(), stored), domain.ErrArtefactNotFound)
}

func TestViewCountsAreDailyUpserts(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	views := pgadapter.NewViewRepository(pool)
	art := newArtefact(t, pool)
	other := newArtefact(t, pool)
	day := time.Date(2026, 12, 4, 23, 59, 0, 0, time.UTC)

	for range 3 {
		require.NoError(t, views.Increment(ctx, art.ID(), day))
	}
	require.NoError(t, views.Increment(ctx, art.ID(), day.AddDate(0, 0, -1)))
	require.NoError(t, views.Increment(ctx, other.ID(), day))

	got, err := views.List(ctx, art.ID(), day.AddDate(0, 0, -6), day)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), got[0].Day)
	assert.Equal(t, int64(1), got[0].Views)
	assert.Equal(t, time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC), got[1].Day)
	assert.Equal(t, int64(3), got[1].Views)

	var cols []string
	rows, err := pool.Query(ctx, `SELECT column_name FROM information_schema.columns WHERE table_name = 'artefacts_view_counts' ORDER BY column_name`)
	require.NoError(t, err)
	for rows.Next() {
		var c string
		require.NoError(t, rows.Scan(&c))
		cols = append(cols, c)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []string{"artefact_id", "day", "views"}, cols, "no IP, user agent or visitor identifier column")

	_, err = pool.Exec(ctx, `DELETE FROM artefacts_artefacts WHERE id = $1`, string(art.ID()))
	require.NoError(t, err)
	got, err = views.List(ctx, art.ID(), day.AddDate(0, 0, -6), day)
	require.NoError(t, err)
	assert.Empty(t, got, "counters go with the artefact")
}
