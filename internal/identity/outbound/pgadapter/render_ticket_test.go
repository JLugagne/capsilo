package pgadapter_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/outbound/pgadapter"
	"github.com/JLugagne/capsilo/internal/pkg/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

func startIdentityPostgres(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping postgres integration test in -short mode")
	}
	ctx := context.Background()
	container, err := tcpostgres.Run(ctx, "postgres:18-alpine",
		tcpostgres.WithDatabase("identity_test"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Skipf("docker/postgres unavailable: %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })
	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	pool, err := postgres.Connect(ctx, postgres.PoolConfig{DSN: dsn, MaxConns: 5})
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	require.NoError(t, postgres.Migrate(ctx, pool, pgadapter.Migrations(), "identity", nil))
	return pool
}

func TestPinnedRenderTicketAndSessionPersistTheirVersion(t *testing.T) {
	pool := startIdentityPostgres(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	user, err := domain.NewUser("oidc", "sub-1", "alice@corp.io", "Alice", nil, now)
	require.NoError(t, err)
	require.NoError(t, pgadapter.NewUserRepository(pool).Upsert(ctx, user))
	tickets := pgadapter.NewTicketRepository(pool)

	tk, err := domain.NewRenderTicket("hash-pinned", user.ID(), "art-1", "owner", now.Add(time.Minute), now)
	require.NoError(t, err)
	tk.PinVersion(4)
	require.NoError(t, tickets.CreateTicket(ctx, tk))
	consumed, err := tickets.ConsumeTicket(ctx, "hash-pinned", "art-1", now)
	require.NoError(t, err)
	assert.Equal(t, 4, consumed.VersionNum())
	assert.Equal(t, "read", consumed.Role())

	sess, err := domain.NewRenderSession(user.ID(), "art-1", consumed.Role(), "cookie-h", "tab-h", now.Add(time.Hour), now)
	require.NoError(t, err)
	sess.PinVersion(consumed.VersionNum())
	require.NoError(t, tickets.CreateRenderSession(ctx, sess))
	byCookie, err := tickets.FindRenderSessionByCookieHash(ctx, "cookie-h", "art-1")
	require.NoError(t, err)
	assert.Equal(t, 4, byCookie.VersionNum())
	assert.Equal(t, "read", byCookie.Role())
	byTab, err := tickets.FindRenderSessionByTabTokenHash(ctx, "tab-h", "art-1")
	require.NoError(t, err)
	assert.Equal(t, 4, byTab.VersionNum())

	plain, err := domain.NewRenderTicket("hash-plain", user.ID(), "art-1", "editor", now.Add(time.Minute), now)
	require.NoError(t, err)
	require.NoError(t, tickets.CreateTicket(ctx, plain))
	got, err := tickets.ConsumeTicket(ctx, "hash-plain", "art-1", now)
	require.NoError(t, err)
	assert.Equal(t, 0, got.VersionNum())
	assert.Equal(t, "editor", got.Role())

	_, err = pool.Exec(ctx, `INSERT INTO identity_render_sessions (id, user_id, artefact_id, role, cookie_hash, tab_token_hash, expires_at, created_at, version_num)
		VALUES (gen_random_uuid(), $1, 'art-1', 'editor', 'c2', 't2', $2, $2, 2)`, string(user.ID()), now)
	assert.Error(t, err, "the database refuses a pinned session with a role above read")
}
