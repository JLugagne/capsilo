package pgadapter_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/outbound/pgadapter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSecurityEventsArePerUserPaginatedCountedAndPurged(t *testing.T) {
	pool := startIdentityPostgres(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	users := pgadapter.NewUserRepository(pool)
	alice, err := domain.NewUser("dev", "alice", "alice@corp.io", "Alice", nil, now)
	require.NoError(t, err)
	bob, err := domain.NewUser("dev", "bob", "bob@corp.io", "Bob", nil, now)
	require.NoError(t, err)
	require.NoError(t, users.Upsert(ctx, alice))
	require.NoError(t, users.Upsert(ctx, bob))
	repo := pgadapter.NewSecurityEventRepository(pool)

	old := domain.NewSecurityEvent(alice.ID(), domain.SecurityLogin, map[string]string{"provider": "dev"}, now.Add(-200*24*time.Hour))
	login := domain.NewSecurityEvent(alice.ID(), domain.SecurityLogin, map[string]string{"provider": "dev"}, now.Add(-time.Hour))
	pat := domain.NewSecurityEvent(alice.ID(), domain.SecurityPATCreate, map[string]string{"name": "<b>x</b>"}, now)
	bobs := domain.NewSecurityEvent(bob.ID(), domain.SecurityLogin, nil, now)
	for _, ev := range []domain.SecurityEvent{old, login, pat, bobs} {
		require.NoError(t, repo.Record(ctx, ev))
	}

	list, err := repo.ListByUser(ctx, alice.ID(), nil, 10)
	require.NoError(t, err)
	require.Len(t, list, 3, "never another user's events")
	assert.Equal(t, pat.ID, list[0].ID)
	assert.Equal(t, "<b>x</b>", list[0].Details["name"])
	assert.Equal(t, now, list[0].CreatedAt.UTC())

	next, err := repo.ListByUser(ctx, alice.ID(), &list[0].ID, 1)
	require.NoError(t, err)
	require.Len(t, next, 1)
	assert.Equal(t, login.ID, next[0].ID)

	counts, err := repo.CountByAction(ctx, now.Add(-30*24*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, map[domain.SecurityAction]int64{domain.SecurityLogin: 2, domain.SecurityPATCreate: 1}, counts)

	n, err := repo.Purge(ctx, now.Add(-domain.SecurityEventRetention))
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)
}
