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

func TestSlugsAreUniqueAmongLiveArtefactsAndFreedByTrash(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewArtefactRepository(pool)
	art := newArtefact(t, pool)
	other := newArtefact(t, pool)

	_, err := repo.FindBySlug(ctx, "team-roadmap")
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)

	require.NoError(t, repo.SetSlug(ctx, art.ID(), "team-roadmap"))
	found, err := repo.FindBySlug(ctx, "team-roadmap")
	require.NoError(t, err)
	assert.Equal(t, art.ID(), found.ID())
	assert.Equal(t, "team-roadmap", found.Slug())
	byID, err := repo.FindByID(ctx, art.ID())
	require.NoError(t, err)
	assert.Equal(t, "team-roadmap", byID.Slug())

	assert.ErrorIs(t, repo.SetSlug(ctx, other.ID(), "team-roadmap"), domain.ErrSlugTaken)
	require.NoError(t, repo.SetSlug(ctx, art.ID(), "team-roadmap"), "re-setting the same slug is fine")

	byID.SetAllowRemix(true, time.Now())
	require.NoError(t, repo.Update(ctx, byID))
	byID, err = repo.FindByID(ctx, art.ID())
	require.NoError(t, err)
	assert.Equal(t, "team-roadmap", byID.Slug(), "metadata updates never touch the slug")

	require.NoError(t, repo.Trash(ctx, art.ID(), time.Now()))
	_, err = repo.FindBySlug(ctx, "team-roadmap")
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	trashed, err := repo.FindTrashed(ctx, art.ID(), art.OwnerID(), time.Now().Add(-time.Hour))
	require.NoError(t, err)
	assert.Empty(t, trashed.Slug(), "trashing clears the slug")
	assert.ErrorIs(t, repo.SetSlug(ctx, art.ID(), "again"), domain.ErrArtefactNotFound)

	require.NoError(t, repo.SetSlug(ctx, other.ID(), "team-roadmap"), "a trashed artefact frees its slug")
	require.NoError(t, repo.Restore(ctx, art.ID(), art.OwnerID(), time.Now().Add(-time.Hour), time.Now()))
	restored, err := repo.FindByID(ctx, art.ID())
	require.NoError(t, err)
	assert.Empty(t, restored.Slug(), "restoring never takes a slug back")

	require.NoError(t, repo.SetSlug(ctx, other.ID(), ""))
	_, err = repo.FindBySlug(ctx, "team-roadmap")
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	assert.ErrorIs(t, repo.SetSlug(ctx, domain.NewArtefactID(), "nobody"), domain.ErrArtefactNotFound)
}

func TestSlugShapeIsCheckedByTheDatabase(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewArtefactRepository(pool)
	art := newArtefact(t, pool)

	for _, bad := range []string{"ab", "-abc", "ABC", "a_b", "<script>", "abc-"} {
		assert.Error(t, repo.SetSlug(ctx, art.ID(), bad), bad)
	}
	_, err := pool.Exec(ctx, `UPDATE artefacts_artefacts SET slug = 'ok-slug', deleted_at = now() WHERE id = $1`, string(art.ID()))
	assert.Error(t, err, "a trashed artefact can never keep a slug")
}

func TestSharedListingCarriesTheSlug(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewArtefactRepository(pool)
	art := newArtefact(t, pool)
	require.NoError(t, repo.SetSlug(ctx, art.ID(), "shared-plan"))
	reader := domain.UserID(domain.NewID())
	share, err := domain.NewShare(art.ID(), domain.PrincipalUser, string(reader), "reader", domain.RoleRead, art.OwnerID(), time.Now())
	require.NoError(t, err)
	require.NoError(t, pgadapter.NewShareRepository(pool).Upsert(ctx, share))

	items, err := repo.ListSharedWith(ctx, reader, nil)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, art.ID(), items[0].Artefact.ID())
	assert.Equal(t, "shared-plan", items[0].Artefact.Slug())
	assert.Equal(t, domain.RoleRead, items[0].Role)
}
