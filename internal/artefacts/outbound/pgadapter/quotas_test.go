package pgadapter_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/pgadapter"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ownedArtefact(t *testing.T, pool *pgxpool.Pool, owner domain.UserID, dbEnabled bool) *domain.Artefact {
	t.Helper()
	art, err := domain.NewArtefact(owner, nil, "Quota", "", "index.html", dbEnabled, 1<<20, time.Now())
	require.NoError(t, err)
	require.NoError(t, pgadapter.NewArtefactRepository(pool).Create(context.Background(), art))
	return art
}

func TestFileBytesCountsDistinctBlobsOfOwnedArtefactsIncludingTrash(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewQuotaRepository(pool)
	alice := domain.UserID(domain.NewID())
	bob := domain.UserID(domain.NewID())
	nobody := domain.UserID(domain.NewID())

	first := ownedArtefact(t, pool, alice, false)
	seedVersion(t, pool, first, 1, map[string]string{"index.html": "0123456789", "a.css": "abc"})
	seedVersion(t, pool, first, 2, map[string]string{"index.html": "0123456789", "a.css": "abcd"})
	second := ownedArtefact(t, pool, alice, false)
	seedVersion(t, pool, second, 1, map[string]string{"index.html": "0123456789"})
	trashed := ownedArtefact(t, pool, alice, false)
	seedVersion(t, pool, trashed, 1, map[string]string{"index.html": "trashed!"})
	require.NoError(t, pgadapter.NewArtefactRepository(pool).Trash(ctx, trashed.ID(), time.Now()))
	shared := ownedArtefact(t, pool, bob, false)
	seedVersion(t, pool, shared, 1, map[string]string{"index.html": "0123456789"})

	got, err := repo.FileBytes(ctx, []domain.UserID{alice, bob, nobody})
	require.NoError(t, err)
	assert.Equal(t, int64(10+3+4+8), got[alice], "identical content across versions and artefacts counts once, trash included")
	assert.Equal(t, int64(10), got[bob], "a blob shared with another owner counts for both")
	assert.Zero(t, got[nobody])

	// CRDT updates count toward the owner's storage usage.
	_, err = pgadapter.NewCRDTRepository(pool).Append(ctx, first.ID(), "doc", []byte("123456"))
	require.NoError(t, err)
	gotWithCRDT, err := repo.FileBytes(ctx, []domain.UserID{alice})
	require.NoError(t, err)
	assert.Equal(t, int64(10+3+4+8+6), gotWithCRDT[alice], "CRDT bytes are included in owner storage")

	empty, err := repo.FileBytes(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, empty)
}

func TestDocDBArtefactsAndOverrides(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewQuotaRepository(pool)
	alice := domain.UserID(domain.NewID())
	bob := domain.UserID(domain.NewID())
	withDB := ownedArtefact(t, pool, alice, true)
	ownedArtefact(t, pool, alice, false)
	trashedDB := ownedArtefact(t, pool, alice, true)
	require.NoError(t, pgadapter.NewArtefactRepository(pool).Trash(ctx, trashedDB.ID(), time.Now()))

	dbs, err := repo.DocDBArtefacts(ctx, []domain.UserID{alice, bob})
	require.NoError(t, err)
	assert.ElementsMatch(t, []domain.ArtefactID{withDB.ID(), trashedDB.ID()}, dbs[alice])
	assert.Empty(t, dbs[bob])

	require.NoError(t, repo.SetOverride(ctx, alice, 1000, time.Now()))
	require.NoError(t, repo.SetOverride(ctx, alice, 0, time.Now()))
	got, err := repo.Overrides(ctx, []domain.UserID{alice, bob})
	require.NoError(t, err)
	assert.Equal(t, map[domain.UserID]int64{alice: 0}, got)

	require.NoError(t, repo.DeleteOverride(ctx, alice))
	require.NoError(t, repo.DeleteOverride(ctx, alice), "deleting a missing override is a no-op")
	got, err = repo.Overrides(ctx, []domain.UserID{alice})
	require.NoError(t, err)
	assert.Empty(t, got)

	assert.Error(t, repo.SetOverride(ctx, bob, -1, time.Now()), "the table refuses negative limits")
}

func TestLockOwnerSerialisesTransactionsOfTheSameOwner(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	owner := domain.UserID(domain.NewID())

	first, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = first.Rollback(ctx) }()
	require.NoError(t, pgadapter.NewQuotaRepository(first).LockOwner(ctx, owner))

	other, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = other.Rollback(ctx) }()
	require.NoError(t, pgadapter.NewQuotaRepository(other).LockOwner(ctx, domain.UserID(domain.NewID())), "other owners are not blocked")

	second, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = second.Rollback(ctx) }()
	_, err = second.Exec(ctx, `SET LOCAL lock_timeout = '200ms'`)
	require.NoError(t, err)
	err = pgadapter.NewQuotaRepository(second).LockOwner(ctx, owner)
	assert.Error(t, err, "a second transaction of the same owner waits for the first")

	require.NoError(t, first.Rollback(ctx))
	third, err := pool.BeginTx(ctx, pgx.TxOptions{})
	require.NoError(t, err)
	defer func() { _ = third.Rollback(ctx) }()
	require.NoError(t, pgadapter.NewQuotaRepository(third).LockOwner(ctx, owner), "the lock is released at the end of the transaction")
}
