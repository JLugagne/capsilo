package pgadapter_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/pgadapter"
	"github.com/JLugagne/capsilo/internal/pkg/postgres"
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
		tcpostgres.WithDatabase("artefacts_test"),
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
	require.NoError(t, postgres.Migrate(ctx, pool, pgadapter.Migrations(), "artefacts", nil))
	return pool
}

func seedVersion(t *testing.T, pool *pgxpool.Pool, art *domain.Artefact, num int, files map[string]string) *domain.ArtefactVersion {
	t.Helper()
	ctx := context.Background()
	raw := make([]domain.ArtefactFile, 0, len(files))
	for p, c := range files {
		raw = append(raw, domain.ArtefactFile{Path: p, Content: []byte(c)})
	}
	validated, err := domain.ValidateFiles(raw, domain.FileLimits{})
	require.NoError(t, err)
	ver := domain.NewArtefactVersion(art.ID(), num, "", art.OwnerID(), validated, time.Now())
	require.NoError(t, pgadapter.NewArtefactRepository(pool).CreateVersion(ctx, ver))
	require.NoError(t, pgadapter.NewFileStore(pool).PutVersionFiles(ctx, ver.ID(), validated))
	return ver
}

func newArtefact(t *testing.T, pool *pgxpool.Pool) *domain.Artefact {
	t.Helper()
	art, err := domain.NewArtefact(domain.UserID(domain.NewID()), nil, "Blob test", "", "index.html", false, 0, time.Now())
	require.NoError(t, err)
	require.NoError(t, pgadapter.NewArtefactRepository(pool).Create(context.Background(), art))
	return art
}

func countBlobs(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT count(*) FROM artefacts_blobs`).Scan(&n))
	return n
}

func TestFileStoreDeduplicatesIdenticalContentAcrossVersions(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	art := newArtefact(t, pool)

	seedVersion(t, pool, art, 1, map[string]string{"index.html": "<h1>same</h1>", "style.css": "a{}"})
	v2 := seedVersion(t, pool, art, 2, map[string]string{"index.html": "<h1>same</h1>", "style.css": "b{}"})

	assert.Equal(t, 3, countBlobs(t, pool))

	fs := pgadapter.NewFileStore(pool)
	f, err := fs.GetVersionFile(ctx, v2.ID(), "style.css")
	require.NoError(t, err)
	assert.Equal(t, "b{}", string(f.Content))
	assert.Equal(t, int64(3), f.SizeBytes)

	list, err := fs.ListVersionFiles(ctx, v2.ID())
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, "<h1>same</h1>", string(list[0].Content))
}

func TestFileStoreDeleteVersionFilesPurgesOnlyOrphanBlobs(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	doomed := newArtefact(t, pool)
	survivor := newArtefact(t, pool)

	v1 := seedVersion(t, pool, doomed, 1, map[string]string{"index.html": "shared", "only.css": "doomed"})
	v2 := seedVersion(t, pool, doomed, 2, map[string]string{"index.html": "shared", "only.css": "doomed-2"})
	kept := seedVersion(t, pool, survivor, 1, map[string]string{"index.html": "shared"})
	require.Equal(t, 3, countBlobs(t, pool))

	require.NoError(t, pgadapter.NewFileStore(pool).DeleteVersionFiles(ctx, []domain.VersionID{v1.ID(), v2.ID()}))

	assert.Equal(t, 1, countBlobs(t, pool))
	f, err := pgadapter.NewFileStore(pool).GetVersionFile(ctx, kept.ID(), "index.html")
	require.NoError(t, err)
	assert.Equal(t, "shared", string(f.Content))
}
