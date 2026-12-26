package pgadapter_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/docdb"
	"github.com/JLugagne/capsilo/internal/docdb/domain"
	"github.com/JLugagne/capsilo/internal/pkg/config"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
	"github.com/JLugagne/capsilo/internal/pkg/postgres"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

func TestDocumentWritesCountTheArtefactVisitorFiles(t *testing.T) {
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
	dsn, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	pool, err := postgres.Connect(ctx, postgres.PoolConfig{DSN: dsn})
	require.NoError(t, err)
	defer pool.Close()
	key, err := crypto.ParseMasterKey("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	require.NoError(t, err)
	mod, err := docdb.New(docdb.Deps{
		Ctx: ctx, Pool: pool, AdminPool: pool, BaseDSN: dsn, MasterKey: key,
		Config: config.DocDBConfig{DefaultMaxSizeBytes: 256 << 10, HardMaxSizeBytes: 2 << 20, MaxCachedPools: 8, PoolIdleTTL: time.Minute},
	})
	require.NoError(t, err)

	full, roomy := uuid.NewString(), uuid.NewString()
	_, err = pool.Exec(ctx, `CREATE TABLE fake_visitor_bytes (artefact_id TEXT PRIMARY KEY, bytes BIGINT NOT NULL)`)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `CREATE FUNCTION public.artefacts_visitor_files_bytes(p TEXT) RETURNS BIGINT LANGUAGE sql STABLE AS
		$$ SELECT COALESCE((SELECT bytes FROM public.fake_visitor_bytes WHERE artefact_id = p), 0) $$`)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `REVOKE ALL ON FUNCTION public.artefacts_visitor_files_bytes(TEXT) FROM PUBLIC`)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO fake_visitor_bytes VALUES ($1, $2)`, full, int64(256<<10))
	require.NoError(t, err)

	for _, id := range []string{full, roomy} {
		_, err = mod.SchemaCommands().Provision(ctx, id, nil)
		require.NoError(t, err)
	}
	doc := json.RawMessage(`{"title":"hello"}`)
	_, err = mod.DocumentCommands().PutDocument(ctx, full, "todos", "t1", doc, nil, system)
	assert.ErrorIs(t, err, domain.ErrQuotaExceeded, "visitor files already fill the shared data quota")
	_, err = mod.DocumentCommands().PutDocument(ctx, roomy, "todos", "t1", doc, nil, system)
	require.NoError(t, err, "the per-artefact role writes through the shared trigger")

	var used int64
	require.NoError(t, pool.QueryRow(ctx, `SELECT public.docdb_used_bytes($1)`, roomy).Scan(&used))
	assert.Positive(t, used)
	require.NoError(t, pool.QueryRow(ctx, `SELECT public.docdb_used_bytes($1)`, uuid.NewString()).Scan(&used))
	assert.Zero(t, used, "an artefact without a DocumentDB uses nothing")
}
