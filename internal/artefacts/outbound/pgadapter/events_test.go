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

func TestEventLogIsPerArtefactNewestFirstAndPaginated(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewEventRepository(pool)
	art := newArtefact(t, pool)
	other := newArtefact(t, pool)
	now := time.Now().UTC().Truncate(time.Microsecond)

	payload := `<img src=x onerror=alert(1)>`
	var ids []domain.EventID
	for i, action := range []domain.EventAction{domain.EventShareSet, domain.EventVersionLabel, domain.EventArtefactTrash} {
		ev := domain.NewEvent(art.ID(), art.OwnerID(), "Owner", action, map[string]string{"label": payload}, now.Add(time.Duration(i)*time.Second))
		require.NoError(t, repo.Record(ctx, ev))
		ids = append(ids, ev.ID)
	}
	anon := domain.NewEvent(other.ID(), "", "", domain.EventVersionPublish, nil, now)
	require.NoError(t, repo.Record(ctx, anon))

	list, err := repo.List(ctx, art.ID(), nil, 10)
	require.NoError(t, err)
	require.Len(t, list, 3, "another artefact's events never leak in")
	assert.Equal(t, []domain.EventID{ids[2], ids[1], ids[0]}, []domain.EventID{list[0].ID, list[1].ID, list[2].ID})
	assert.Equal(t, domain.EventArtefactTrash, list[0].Action)
	assert.Equal(t, payload, list[0].Details["label"], "details round-trip as plain text")
	assert.Equal(t, art.OwnerID(), list[0].ActorID)
	assert.Equal(t, "Owner", list[0].ActorName)
	assert.Equal(t, now.Add(2*time.Second), list[0].CreatedAt.UTC())

	page, err := repo.List(ctx, art.ID(), &ids[1], 10)
	require.NoError(t, err)
	require.Len(t, page, 1)
	assert.Equal(t, ids[0], page[0].ID)

	otherList, err := repo.List(ctx, other.ID(), nil, 10)
	require.NoError(t, err)
	require.Len(t, otherList, 1)
	assert.Empty(t, otherList[0].ActorID, "anonymous actors are stored without an id")
	assert.Equal(t, map[string]string{}, otherList[0].Details)
}

func TestEventPurgeAndInstanceCounts(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewEventRepository(pool)
	art := newArtefact(t, pool)
	now := time.Now().UTC()

	require.NoError(t, repo.Record(ctx, domain.NewEvent(art.ID(), art.OwnerID(), "o", domain.EventShareSet, nil, now.Add(-200*24*time.Hour))))
	require.NoError(t, repo.Record(ctx, domain.NewEvent(art.ID(), art.OwnerID(), "o", domain.EventShareSet, nil, now.Add(-40*24*time.Hour))))
	require.NoError(t, repo.Record(ctx, domain.NewEvent(art.ID(), art.OwnerID(), "o", domain.EventShareSet, nil, now.Add(-time.Hour))))
	require.NoError(t, repo.Record(ctx, domain.NewEvent(art.ID(), art.OwnerID(), "o", domain.EventVersionPublish, nil, now)))

	stats, err := pgadapter.NewStatsRepository(pool).InstanceStats(ctx, now)
	require.NoError(t, err)
	assert.Equal(t, map[domain.EventAction]int64{domain.EventShareSet: 1, domain.EventVersionPublish: 1}, stats.EventCounts,
		"only the last 30 days are counted")

	n, err := repo.Purge(ctx, now.Add(-domain.EventRetention))
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)
	list, err := repo.List(ctx, art.ID(), nil, 10)
	require.NoError(t, err)
	assert.Len(t, list, 3)
}

func TestEventsGoWithTheirArtefact(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewEventRepository(pool)
	art := newArtefact(t, pool)
	require.NoError(t, repo.Record(ctx, domain.NewEvent(art.ID(), art.OwnerID(), "o", domain.EventShareSet, nil, time.Now())))

	require.NoError(t, pgadapter.NewArtefactRepository(pool).Delete(ctx, art.ID()))

	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM artefacts_events`).Scan(&n))
	assert.Zero(t, n)
}
