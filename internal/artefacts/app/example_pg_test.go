package app_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport/docdbporttest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/pgadapter"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/templatefs"
	"github.com/JLugagne/capsilo/internal/pkg/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

func startExamplesPostgres(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping postgres integration test in -short mode")
	}
	ctx := context.Background()
	container, err := tcpostgres.Run(ctx, "postgres:18-alpine",
		tcpostgres.WithDatabase("artefacts_examples_test"),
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
	pool, err := postgres.Connect(ctx, postgres.PoolConfig{DSN: dsn, MaxConns: 20})
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	require.NoError(t, postgres.Migrate(ctx, pool, pgadapter.Migrations(), "artefacts", nil))
	return pool
}

type gatedUoW struct {
	inner  uow.UnitOfWork
	calls  atomic.Int32
	before func(call int32)
}

func (g *gatedUoW) Do(ctx context.Context, fn func(ctx context.Context, r uow.Repositories) error) error {
	g.before(g.calls.Add(1))
	return g.inner.Do(ctx, fn)
}

type pgPod struct {
	uow   uow.UnitOfWork
	docdb docdbport.DocDB
}

func newPgExamplesApp(t *testing.T, pool *pgxpool.Pool, pod pgPod) *app.App {
	t.Helper()
	cat, err := templatefs.Load(fstest.MapFS{
		"alpha/manifest.json": {Data: []byte(`{"label":"Alpha board","description":"a","order":1}`)},
		"alpha/index.html":    {Data: []byte("<title>{{title}}</title><h1>{{title}}</h1>")},
		"beta/manifest.json":  {Data: []byte(`{"label":"Beta notes","description":"b","order":2,"db_enabled":true}`)},
		"beta/index.html":     {Data: []byte("<h1>{{title}}</h1>")},
		"gamma/manifest.json": {Data: []byte(`{"label":"Gamma deck","description":"c","order":3}`)},
		"gamma/index.html":    {Data: []byte("<h1>{{title}}</h1>")},
	})
	require.NoError(t, err)
	if pod.uow == nil {
		pod.uow = pgadapter.NewUnitOfWork(pool)
	}
	return app.New(app.Deps{
		Templates:       cat,
		TemplateStore:   pgadapter.NewTemplateRepository(pool),
		TemplateOrigins: pgadapter.NewTemplateOriginRepository(pool),
		Examples:        pgadapter.NewExampleRepository(pool),
		Folders:         pgadapter.NewFolderRepository(pool),
		Artefacts:       pgadapter.NewArtefactRepository(pool),
		Shares:          pgadapter.NewShareRepository(pool),
		Search:          pgadapter.NewSearchRepository(pool),
		Files:           pgadapter.NewFileStore(pool),
		UoW:             pod.uow,
		DocDB:           pod.docdb,
		Now:             time.Now,
	})
}

func newPgUser(t *testing.T) *domain.Actor {
	t.Helper()
	return &domain.Actor{UserID: domain.UserID(domain.NewID())}
}

func rootExampleFolders(t *testing.T, pool *pgxpool.Pool, owner domain.UserID) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT id FROM artefacts_folders WHERE owner_id = $1 AND parent_id IS NULL AND name = $2`,
		string(owner), domain.ExamplesFolderName)
	require.NoError(t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		require.NoError(t, rows.Scan(&id))
		out = append(out, id)
	}
	require.NoError(t, rows.Err())
	return out
}

func liveExampleCounts(t *testing.T, pool *pgxpool.Pool, owner domain.UserID) map[string]int {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT a.title, count(*) FROM artefacts_artefacts a
		WHERE a.owner_id = $1 AND a.deleted_at IS NULL
		GROUP BY a.title`, string(owner))
	require.NoError(t, err)
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var title string
		var n int
		require.NoError(t, rows.Scan(&title, &n))
		out[title] = n
	}
	require.NoError(t, rows.Err())
	return out
}

func artefactsInFolder(t *testing.T, pool *pgxpool.Pool, owner domain.UserID, folderID string) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(context.Background(), `
		SELECT count(*) FROM artefacts_artefacts
		WHERE owner_id = $1 AND folder_id = $2 AND deleted_at IS NULL`, string(owner), folderID).Scan(&n))
	return n
}

func acceptingDocDB() *docdbporttest.MockDocDB {
	return &docdbporttest.MockDocDB{
		ProvisionFn: func(context.Context, domain.ArtefactID, *int64) (int64, error) { return 1 << 20, nil },
		DropFn:      func(context.Context, domain.ArtefactID) error { return nil },
	}
}

func TestAddExamplesOnAnotherPodDuringSeedingCreatesNoDuplicate(t *testing.T) {
	pool := startExamplesPostgres(t)
	actor := newPgUser(t)
	reached := make(chan struct{})
	release := make(chan struct{})
	gated := &gatedUoW{inner: pgadapter.NewUnitOfWork(pool), before: func(call int32) {
		if call == 2 {
			close(reached)
			<-release
		}
	}}
	podA := newPgExamplesApp(t, pool, pgPod{uow: gated, docdb: acceptingDocDB()})
	podB := newPgExamplesApp(t, pool, pgPod{docdb: acceptingDocDB()})

	var seeded domain.ExamplesResult
	var seedErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		seeded, seedErr = podA.EnsureExamples(context.Background(), actor)
	}()
	<-reached
	added, err := podB.AddExamples(context.Background(), actor)
	require.NoError(t, err)
	close(release)
	<-done
	require.NoError(t, seedErr)

	assert.True(t, seeded.Seeded)
	assert.Empty(t, seeded.Failed)
	assert.Empty(t, added.Failed)
	assert.Equal(t, 3, seeded.Added+added.Added, "each template is created exactly once across both pods")
	assert.Equal(t, map[string]int{"Alpha board": 1, "Beta notes": 1, "Gamma deck": 1}, liveExampleCounts(t, pool, actor.UserID))
	folders := rootExampleFolders(t, pool, actor.UserID)
	require.Len(t, folders, 1)
	assert.Equal(t, 3, artefactsInFolder(t, pool, actor.UserID, folders[0]))
}

func TestConcurrentAddExamplesAcrossPodsCreateOneFolderAndNoDuplicate(t *testing.T) {
	pool := startExamplesPostgres(t)
	actor := newPgUser(t)
	pods := []*app.App{
		newPgExamplesApp(t, pool, pgPod{docdb: acceptingDocDB()}),
		newPgExamplesApp(t, pool, pgPod{docdb: acceptingDocDB()}),
		newPgExamplesApp(t, pool, pgPod{docdb: acceptingDocDB()}),
		newPgExamplesApp(t, pool, pgPod{docdb: acceptingDocDB()}),
	}

	start := make(chan struct{})
	results := make([]domain.ExamplesResult, len(pods))
	errs := make([]error, len(pods))
	var wg sync.WaitGroup
	for i, pod := range pods {
		wg.Go(func() {
			<-start
			results[i], errs[i] = pod.AddExamples(context.Background(), actor)
		})
	}
	close(start)
	wg.Wait()

	total := 0
	for i := range pods {
		require.NoError(t, errs[i])
		assert.Empty(t, results[i].Failed)
		total += results[i].Added
	}
	assert.Equal(t, 3, total)
	assert.Equal(t, map[string]int{"Alpha board": 1, "Beta notes": 1, "Gamma deck": 1}, liveExampleCounts(t, pool, actor.UserID))
	assert.Len(t, rootExampleFolders(t, pool, actor.UserID), 1)
}

func TestAddExamplesRestoresTheFolderDeletedFromTheDashboard(t *testing.T) {
	pool := startExamplesPostgres(t)
	ctx := context.Background()
	actor := newPgUser(t)
	a := newPgExamplesApp(t, pool, pgPod{docdb: acceptingDocDB()})
	seeded, err := a.EnsureExamples(ctx, actor)
	require.NoError(t, err)
	require.Equal(t, 3, seeded.Added)

	work, err := a.CreateFolder(ctx, actor, nil, "Work")
	require.NoError(t, err)
	var moved string
	require.NoError(t, pool.QueryRow(ctx, `SELECT id FROM artefacts_artefacts WHERE owner_id = $1 AND title = 'Gamma deck'`,
		string(actor.UserID)).Scan(&moved))
	_, err = pool.Exec(ctx, `UPDATE artefacts_artefacts SET folder_id = $1 WHERE id = $2`, string(work.ID()), moved)
	require.NoError(t, err)

	require.NoError(t, a.DeleteFolder(ctx, actor, seeded.FolderID))
	require.Empty(t, rootExampleFolders(t, pool, actor.UserID))
	again, err := a.EnsureExamples(ctx, actor)
	require.NoError(t, err)
	require.False(t, again.Seeded)
	require.Empty(t, rootExampleFolders(t, pool, actor.UserID), "reloading never brings the folder back")

	res, err := a.AddExamples(ctx, actor)
	require.NoError(t, err)
	folders := rootExampleFolders(t, pool, actor.UserID)
	require.Len(t, folders, 1, "Add examples restores the folder")
	assert.Equal(t, domain.FolderID(folders[0]), res.FolderID)
	assert.Equal(t, 0, res.Added)
	assert.Equal(t, 2, artefactsInFolder(t, pool, actor.UserID, folders[0]),
		"the examples left at the root go back into the restored folder")
	assert.Equal(t, 1, artefactsInFolder(t, pool, actor.UserID, string(work.ID())),
		"an example the user moved to another folder stays there")
	assert.Equal(t, map[string]int{"Alpha board": 1, "Beta notes": 1, "Gamma deck": 1}, liveExampleCounts(t, pool, actor.UserID))

	none, err := a.AddExamples(ctx, actor)
	require.NoError(t, err)
	assert.Equal(t, domain.ExamplesResult{}, none, "clicking twice changes nothing")
}

func TestExampleWhoseDatabaseCannotBeProvisionedIsRetriedByAddExamples(t *testing.T) {
	pool := startExamplesPostgres(t)
	ctx := context.Background()
	actor := newPgUser(t)
	var failProvision atomic.Bool
	failProvision.Store(true)
	var dropped sync.Map
	docdb := &docdbporttest.MockDocDB{
		ProvisionFn: func(context.Context, domain.ArtefactID, *int64) (int64, error) {
			if failProvision.Load() {
				return 0, errors.New("docdb unavailable")
			}
			return 1 << 20, nil
		},
		DropFn: func(_ context.Context, id domain.ArtefactID) error {
			dropped.Store(id, true)
			return nil
		},
	}
	a := newPgExamplesApp(t, pool, pgPod{docdb: docdb})

	res, err := a.EnsureExamples(ctx, actor)
	require.NoError(t, err)
	assert.Equal(t, 2, res.Added)
	assert.Equal(t, []string{"beta"}, res.Failed)
	assert.Equal(t, map[string]int{"Alpha board": 1, "Gamma deck": 1}, liveExampleCounts(t, pool, actor.UserID),
		"a failed example leaves nothing behind")
	var mappings int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM artefacts_examples WHERE user_id = $1 AND template_key = 'beta'`,
		string(actor.UserID)).Scan(&mappings))
	assert.Zero(t, mappings)

	failProvision.Store(false)
	added, err := a.AddExamples(ctx, actor)
	require.NoError(t, err)
	assert.Equal(t, 1, added.Added, "the button retries the template whose database failed")
	assert.Empty(t, added.Failed)
	var dbEnabled bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT db_enabled FROM artefacts_artefacts WHERE owner_id = $1 AND title = 'Beta notes' AND deleted_at IS NULL`,
		string(actor.UserID)).Scan(&dbEnabled))
	assert.True(t, dbEnabled)
}

func TestExamplesRecordTemplateOriginsAndTheBackfillIsIdempotent(t *testing.T) {
	pool := startExamplesPostgres(t)
	ctx := context.Background()
	a := newPgExamplesApp(t, pool, pgPod{})
	actor := newPgUser(t)
	res, err := a.AddExamples(ctx, actor)
	require.NoError(t, err)
	require.Equal(t, 3, res.Added)

	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM artefacts_template_origins`).Scan(&n))
	assert.Equal(t, 3, n, "seeding records the origin of every example")
	n, err = a.BackfillExampleTemplateOrigins(ctx)
	require.NoError(t, err)
	assert.Zero(t, n)

	var id, recorded, seededTitle string
	require.NoError(t, pool.QueryRow(ctx, `
		DELETE FROM artefacts_template_origins WHERE artefact_id = (SELECT artefact_id FROM artefacts_examples WHERE template_key = 'alpha')
		RETURNING artefact_id, base_revision`).Scan(&id, &recorded))
	require.NoError(t, pool.QueryRow(ctx, `SELECT title FROM artefacts_artefacts WHERE id = $1`, id).Scan(&seededTitle))
	_, err = pool.Exec(ctx, `UPDATE artefacts_artefacts SET title = 'Renamed' WHERE id = $1`, id)
	require.NoError(t, err)

	n, err = a.BackfillExampleTemplateOrigins(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	var title, revision string
	require.NoError(t, pool.QueryRow(ctx, `SELECT title_used, base_revision FROM artefacts_template_origins WHERE artefact_id = $1 AND page = ''`, id).Scan(&title, &revision))
	assert.Equal(t, recorded, revision, "the backfill rebuilds the base of version 1")
	assert.Equal(t, seededTitle, title, "the title comes from the <title> of version 1, not the current title")

	n, err = a.BackfillExampleTemplateOrigins(ctx)
	require.NoError(t, err)
	assert.Zero(t, n, "the backfill is idempotent")

	report, err := a.CheckTemplateUpdate(ctx, actor, domain.ArtefactID(id))
	require.NoError(t, err)
	assert.False(t, report.Available)
}
