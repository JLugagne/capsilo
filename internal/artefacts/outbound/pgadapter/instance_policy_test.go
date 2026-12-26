package pgadapter_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/pgadapter"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setMode(t *testing.T, pool *pgxpool.Pool, mode domain.PublicAccessMode) {
	t.Helper()
	require.NoError(t, pgadapter.NewPolicyRepository(pool).Set(context.Background(),
		domain.PublicAccessPolicy{Mode: mode, Groups: []string{}}, time.Now()))
}

func publicArtefact(t *testing.T, pool *pgxpool.Pool, owner domain.UserID, level domain.AccessLevel) *domain.Artefact {
	t.Helper()
	ctx := context.Background()
	art, err := domain.NewArtefact(owner, nil, "Public "+string(level), "", "index.html", true, 0, time.Now())
	require.NoError(t, err)
	repo := pgadapter.NewArtefactRepository(pool)
	require.NoError(t, repo.Create(ctx, art))
	require.NoError(t, art.SetPublicAccess(domain.PublicAccessChange{Public: level, ConfirmAnonymousWrite: true}, time.Now()))
	require.NoError(t, repo.Update(ctx, art))
	fresh, err := repo.FindByID(ctx, art.ID())
	require.NoError(t, err)
	return fresh
}

func TestPolicyRepositoryRoundTrip(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewPolicyRepository(pool)

	p, err := repo.Get(ctx)
	require.NoError(t, err)
	assert.Equal(t, domain.DefaultPublicAccessPolicy(), p, "the migration seeds the default policy")

	want := domain.PublicAccessPolicy{Mode: domain.PublicAccessModeReadOnly, Groups: []string{"publishers", "staff"}}
	require.NoError(t, repo.Set(ctx, want, time.Now()))
	got, err := repo.Get(ctx)
	require.NoError(t, err)
	assert.Equal(t, want, got)

	_, err = pool.Exec(ctx, `UPDATE artefacts_instance_policy SET public_access_mode = 'everyone'`)
	assert.Error(t, err, "the table only accepts known modes")
}

func TestInstanceModeCapsLoadedArtefactsWithoutRewritingThem(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewArtefactRepository(pool)
	owner := domain.UserID(domain.NewID())
	read := publicArtefact(t, pool, owner, domain.AccessRead)
	contrib := publicArtefact(t, pool, owner, domain.AccessContribute)
	require.NoError(t, repo.SetSlug(ctx, read.ID(), "capped-link"))
	now := time.Now()

	setMode(t, pool, domain.PublicAccessModeReadOnly)
	got, err := repo.FindByID(ctx, contrib.ID())
	require.NoError(t, err)
	assert.Equal(t, domain.AccessRead, got.PublicAccessAt(now))
	assert.Equal(t, domain.AccessContribute, got.PublicAccess(), "the configured level is kept")

	setMode(t, pool, domain.PublicAccessModeOff)
	got, err = repo.FindByID(ctx, read.ID())
	require.NoError(t, err)
	assert.Equal(t, domain.AccessNone, got.PublicAccessAt(now))
	bySlug, err := repo.FindBySlug(ctx, "capped-link")
	require.NoError(t, err)
	assert.Equal(t, domain.AccessNone, bySlug.PublicAccessAt(now))
	assert.False(t, domain.CanResolveSlug(nil, bySlug, nil, now))

	setMode(t, pool, domain.PublicAccessModeAll)
	got, err = repo.FindByID(ctx, contrib.ID())
	require.NoError(t, err)
	assert.Equal(t, domain.AccessContribute, got.PublicAccessAt(now), "raising the mode restores the link")
}

func TestInstanceModeFiltersPublicListingsExpiryNoticesAndStats(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewArtefactRepository(pool)
	stats := pgadapter.NewStatsRepository(pool)
	owner := domain.UserID(domain.NewID())
	read := publicArtefact(t, pool, owner, domain.AccessRead)
	contrib := publicArtefact(t, pool, owner, domain.AccessContribute)
	orgOnly, err := domain.NewArtefact(owner, nil, "Org", "", "index.html", false, 0, time.Now())
	require.NoError(t, err)
	require.NoError(t, repo.Create(ctx, orgOnly))
	require.NoError(t, orgOnly.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessNone, Org: domain.AccessRead}, time.Now()))
	require.NoError(t, repo.Update(ctx, orgOnly))
	now := time.Now()
	window := now.Add(48 * time.Hour)

	ids := func(list []*domain.Artefact) []domain.ArtefactID {
		out := make([]domain.ArtefactID, len(list))
		for i, a := range list {
			out[i] = a.ID()
		}
		return out
	}

	listed, err := repo.ListPublicOwned(ctx, owner)
	require.NoError(t, err)
	assert.ElementsMatch(t, []domain.ArtefactID{read.ID(), contrib.ID(), orgOnly.ID()}, ids(listed))
	expiring, err := repo.ListPublicWriteExpiring(ctx, now, window, 10)
	require.NoError(t, err)
	assert.Equal(t, []domain.ArtefactID{contrib.ID()}, ids(expiring))
	s, err := stats.InstanceStats(ctx, now)
	require.NoError(t, err)
	assert.Equal(t, [2]int64{1, 1}, [2]int64{s.PublicRead, s.PublicWrite})

	setMode(t, pool, domain.PublicAccessModeReadOnly)
	listed, err = repo.ListPublicOwned(ctx, owner)
	require.NoError(t, err)
	assert.ElementsMatch(t, []domain.ArtefactID{read.ID(), contrib.ID(), orgOnly.ID()}, ids(listed))
	expiring, err = repo.ListPublicWriteExpiring(ctx, now, window, 10)
	require.NoError(t, err)
	assert.Empty(t, expiring, "no anonymous write expires while the mode caps it to read")
	s, err = stats.InstanceStats(ctx, now)
	require.NoError(t, err)
	assert.Equal(t, [2]int64{2, 0}, [2]int64{s.PublicRead, s.PublicWrite}, "capped contribute links count as read")

	setMode(t, pool, domain.PublicAccessModeOff)
	listed, err = repo.ListPublicOwned(ctx, owner)
	require.NoError(t, err)
	assert.Equal(t, []domain.ArtefactID{orgOnly.ID()}, ids(listed), "org access is not a public link")
	s, err = stats.InstanceStats(ctx, now)
	require.NoError(t, err)
	assert.Equal(t, [2]int64{0, 0}, [2]int64{s.PublicRead, s.PublicWrite})
	assert.Equal(t, int64(1), s.OrgAccess)
}

func TestMissingPolicyRowClosesPublicLinks(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewArtefactRepository(pool)
	read := publicArtefact(t, pool, domain.UserID(domain.NewID()), domain.AccessRead)

	_, err := pool.Exec(ctx, `DELETE FROM artefacts_instance_policy`)
	require.NoError(t, err)

	got, err := repo.FindByID(ctx, read.ID())
	require.NoError(t, err)
	assert.Equal(t, domain.AccessNone, got.PublicAccessAt(time.Now()), "without a policy row public links fail closed")

	policy, err := pgadapter.NewPolicyRepository(pool).Get(ctx)
	require.NoError(t, err)
	assert.Equal(t, domain.PublicAccessModeOff, policy.Mode, "the admin console shows the mode actually enforced")
}

func TestCountPublicLinksUsesConfiguredLevelsOfLiveArtefacts(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewArtefactRepository(pool)
	owner := domain.UserID(domain.NewID())
	publicArtefact(t, pool, owner, domain.AccessRead)
	publicArtefact(t, pool, owner, domain.AccessContribute)
	trashed := publicArtefact(t, pool, owner, domain.AccessRead)
	require.NoError(t, repo.Trash(ctx, trashed.ID(), time.Now()))
	expired := publicArtefact(t, pool, owner, domain.AccessContribute)
	_, err := pool.Exec(ctx, `UPDATE artefacts_artefacts SET public_access_expires_at = now() - interval '1 minute' WHERE id = $1`, string(expired.ID()))
	require.NoError(t, err)
	setMode(t, pool, domain.PublicAccessModeOff)

	got, err := pgadapter.NewPolicyRepository(pool).CountPublicLinks(ctx, time.Now())
	require.NoError(t, err)
	assert.Equal(t, map[domain.AccessLevel]int64{domain.AccessRead: 1, domain.AccessContribute: 1}, got,
		"counts configured levels whatever the mode, without trash or expired links")
}
