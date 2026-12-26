package pgadapter_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/admin/domain"
	"github.com/JLugagne/capsilo/internal/admin/outbound/pgadapter"
	"github.com/JLugagne/capsilo/internal/pkg/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

func startPostgres(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping postgres integration test in -short mode")
	}
	ctx := context.Background()
	container, err := tcpostgres.Run(ctx, "postgres:18-alpine",
		tcpostgres.WithDatabase("admin_test"),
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
	require.NoError(t, postgres.Migrate(ctx, pool, pgadapter.Migrations(), "admin", nil))
	require.NoError(t, postgres.Migrate(ctx, pool, pgadapter.Migrations(), "admin", nil))
	return pool
}

func TestAuditRecordAndPage(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewAuditRepository(pool)
	actor := &domain.Actor{UserID: uuid.NewString(), DisplayName: "Root", Admin: true}
	t0 := time.Now().UTC().Truncate(time.Millisecond)

	require.NoError(t, repo.Record(ctx, domain.NewAuditEntry(actor, domain.ActionTemplateCreate, "kanban", map[string]string{"source": "zip"}, t0)))
	require.NoError(t, repo.Record(ctx, domain.NewAuditEntry(actor, domain.ActionTemplateDisable, "blank", nil, t0.Add(time.Second))))
	require.NoError(t, repo.Record(ctx, domain.NewAuditEntry(actor, domain.ActionTemplateDelete, "kanban", nil, t0.Add(2*time.Second))))

	page, err := repo.List(ctx, nil, 2)
	require.NoError(t, err)
	require.Len(t, page, 2)
	assert.Equal(t, domain.ActionTemplateDelete, page[0].Action)
	assert.Equal(t, "blank", page[1].Target)
	assert.Equal(t, map[string]string{}, page[1].Details)
	assert.Equal(t, "Root", page[0].ActorName)

	next, err := repo.List(ctx, &page[1].CreatedAt, 2)
	require.NoError(t, err)
	require.Len(t, next, 1)
	assert.Equal(t, map[string]string{"source": "zip"}, next[0].Details)
	assert.True(t, next[0].CreatedAt.Equal(t0))
}
