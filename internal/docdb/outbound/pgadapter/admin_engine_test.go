package pgadapter_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"testing"

	"github.com/JLugagne/capsilo/internal/docdb/outbound/pgadapter"
	"github.com/JLugagne/capsilo/internal/pkg/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

// ProvisionSchema runs as the database owner (a non-superuser CREATEROLE role in production, CNPG "app"), and runs
// again for an artefact whose role already exists (EnableDocDB called twice): that second call must succeed.
func TestProvisionSchemaIsRepeatableAsNonSuperuserOwner(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping postgres integration test in -short mode")
	}
	ctx := context.Background()
	pgContainer, err := tcpostgres.Run(ctx, "postgres:18-alpine",
		tcpostgres.WithDatabase("capsilo_test"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Skipf("docker/postgres unavailable: %v", err)
	}
	t.Cleanup(func() { _ = pgContainer.Terminate(context.Background()) })

	superDSN, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	superPool, err := postgres.Connect(ctx, postgres.PoolConfig{DSN: superDSN})
	require.NoError(t, err)
	defer superPool.Close()

	for _, stmt := range []string{
		`CREATE ROLE oa_owner LOGIN CREATEROLE NOSUPERUSER NOCREATEDB NOREPLICATION PASSWORD 'owner'`,
		`ALTER DATABASE capsilo_test OWNER TO oa_owner`,
		`ALTER SCHEMA public OWNER TO oa_owner`,
	} {
		_, err := superPool.Exec(ctx, stmt)
		require.NoError(t, err, stmt)
	}

	host, err := pgContainer.Host(ctx)
	require.NoError(t, err)
	port, err := pgContainer.MappedPort(ctx, "5432/tcp")
	require.NoError(t, err)
	ownerPool, err := postgres.Connect(ctx, postgres.PoolConfig{
		DSN: fmt.Sprintf("postgres://oa_owner:owner@%s:%s/capsilo_test?sslmode=disable", host, port.Port()),
	})
	require.NoError(t, err)
	defer ownerPool.Close()

	require.NoError(t, postgres.Migrate(ctx, ownerPool, pgadapter.Migrations(), "docdb", slog.New(slog.NewTextHandler(io.Discard, nil))))
	admin := pgadapter.NewAdminEngine(ownerPool)
	require.NoError(t, admin.ProvisionSchema(ctx, "art_reprov", "art_rw_reprov", "first", 1<<20))
	require.NoError(t, admin.ProvisionSchema(ctx, "art_reprov", "art_rw_reprov", "second", 2<<20),
		"re-provisioning an existing artefact role must work for a non-superuser owner")

	var super, createDB, createRole, replication, inherit bool
	require.NoError(t, superPool.QueryRow(ctx,
		`SELECT rolsuper, rolcreatedb, rolcreaterole, rolreplication, rolinherit FROM pg_roles WHERE rolname = 'art_rw_reprov'`,
	).Scan(&super, &createDB, &createRole, &replication, &inherit))
	assert.False(t, super)
	assert.False(t, createDB)
	assert.False(t, createRole)
	assert.False(t, replication)
	assert.False(t, inherit)

	rolePool, err := postgres.Connect(ctx, postgres.PoolConfig{
		DSN: fmt.Sprintf("postgres://art_rw_reprov:second@%s:%s/capsilo_test?sslmode=disable", host, port.Port()),
	})
	require.NoError(t, err, "the password of the second call must be in effect")
	rolePool.Close()
}
