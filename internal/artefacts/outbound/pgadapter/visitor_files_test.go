package pgadapter_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/visitorfilerepo"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/pgadapter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func visitorFile(t *testing.T, art *domain.Artefact, bucket string, by domain.UserID, content string) domain.VisitorFile {
	t.Helper()
	f, err := domain.NewVisitorFile(art.ID(), bucket, "notes.txt", by, "Visitor", []byte(content), 1<<20, time.Now())
	require.NoError(t, err)
	return f
}

func TestVisitorFileRepositoryLifecycle(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewVisitorFileRepository(pool)
	owner, alice, bob := domain.UserID(domain.NewID()), domain.UserID(domain.NewID()), domain.UserID(domain.NewID())
	art := ownedArtefact(t, pool, owner, false)
	other := ownedArtefact(t, pool, owner, false)

	a1 := visitorFile(t, art, "home--photos", alice, "alice one")
	require.NoError(t, repo.Create(ctx, a1, 1<<20))
	require.NoError(t, repo.Create(ctx, visitorFile(t, art, "home--photos", bob, "bob one"), 1<<20))
	require.NoError(t, repo.Create(ctx, visitorFile(t, art, "docs", alice, "alice doc"), 1<<20))

	found, err := repo.Find(ctx, art.ID(), a1.ID)
	require.NoError(t, err)
	assert.Equal(t, "home", found.Page)
	assert.Equal(t, a1.SHA256, found.SHA256)
	assert.Equal(t, "text/plain; charset=utf-8", found.ContentType)
	assert.Nil(t, found.Content, "Find never loads the bytes")
	opened, err := repo.Open(ctx, art.ID(), a1.ID)
	require.NoError(t, err)
	assert.Equal(t, []byte("alice one"), opened.Content)
	_, err = repo.Find(ctx, other.ID(), a1.ID)
	assert.ErrorIs(t, err, domain.ErrFileNotFound, "a file id never resolves through another artefact")

	page, err := repo.List(ctx, art.ID(), visitorfilerepo.ListFilter{Bucket: "home--photos", Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, int64(2), page.Total)
	assert.Len(t, page.Items, 1)
	mine, err := repo.List(ctx, art.ID(), visitorfilerepo.ListFilter{Bucket: "home--photos", CreatedBy: bob})
	require.NoError(t, err)
	require.Len(t, mine.Items, 1)
	assert.Equal(t, bob, mine.Items[0].CreatedBy)

	used, err := repo.UsedBytes(ctx, art.ID())
	require.NoError(t, err)
	assert.Equal(t, int64(len("alice one")+len("bob one")+len("alice doc")), used)
	buckets, err := repo.Buckets(ctx, art.ID())
	require.NoError(t, err)
	assert.ElementsMatch(t, []visitorfilerepo.BucketUsage{{Bucket: "docs", Files: 1, Bytes: 9}, {Bucket: "home--photos", Files: 2, Bytes: 16}}, buckets)

	visitorBytes, err := pgadapter.NewQuotaRepository(pool).VisitorFileBytes(ctx, []domain.UserID{owner, alice})
	require.NoError(t, err)
	assert.Equal(t, used, visitorBytes[owner], "visitor files count toward the artefact owner")
	assert.Zero(t, visitorBytes[alice], "never toward the uploader")

	assert.ErrorIs(t, repo.Delete(ctx, other.ID(), a1.ID), domain.ErrFileNotFound)
	require.NoError(t, repo.Delete(ctx, art.ID(), a1.ID))
	assert.ErrorIs(t, repo.Delete(ctx, art.ID(), a1.ID), domain.ErrFileNotFound)

	require.NoError(t, pgadapter.NewArtefactRepository(pool).Trash(ctx, art.ID(), time.Now()))
	visitorBytes, err = pgadapter.NewQuotaRepository(pool).VisitorFileBytes(ctx, []domain.UserID{owner})
	require.NoError(t, err)
	assert.Positive(t, visitorBytes[owner], "trashed artefacts still count until purged")
	require.NoError(t, pgadapter.NewArtefactRepository(pool).Delete(ctx, art.ID()))
	var left int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM artefacts_visitor_files WHERE artefact_id = $1`, string(art.ID())).Scan(&left))
	assert.Zero(t, left, "purging the artefact deletes its visitor files")
}

func TestVisitorFileCreateEnforcesTheBudgetUnderConcurrency(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewVisitorFileRepository(pool)
	owner := domain.UserID(domain.NewID())
	art := ownedArtefact(t, pool, owner, false)

	require.NoError(t, repo.Create(ctx, visitorFile(t, art, "b", owner, "0123456789"), 15))
	assert.ErrorIs(t, repo.Create(ctx, visitorFile(t, art, "b", owner, "0123456789"), 15), domain.ErrDataQuotaExceeded)

	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Go(func() { errs[i] = repo.Create(ctx, visitorFile(t, art, "b", owner, "abcde"), 30) })
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else {
			assert.ErrorIs(t, err, domain.ErrDataQuotaExceeded)
		}
	}
	assert.Equal(t, 4, ok, "the per-artefact lock never lets concurrent uploads overshoot the budget")
	used, err := repo.UsedBytes(ctx, art.ID())
	require.NoError(t, err)
	assert.Equal(t, int64(30), used)
}

func TestVisitorFileTableRefusesTypesOutsideTheAllowlist(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	art := ownedArtefact(t, pool, domain.UserID(domain.NewID()), false)
	_, err := pool.Exec(ctx, `INSERT INTO artefacts_visitor_files (id, artefact_id, bucket, created_by, name, content_type, size_bytes, sha256, bytes)
		VALUES ($1, $2, 'b', $3, 'x.svg', 'image/svg+xml', 6, repeat('a', 64), '<svg/>')`, domain.NewID(), string(art.ID()), domain.NewID())
	assert.Error(t, err, "the database refuses SVG even if the sniffer were bypassed")
}

func TestArtefactRepositoryPersistsUploadsSwitchAndFileRules(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewArtefactRepository(pool)
	art := ownedArtefact(t, pool, domain.UserID(domain.NewID()), false)
	art.SetUploadsEnabled(true, time.Now())
	require.NoError(t, repo.Update(ctx, art))
	rules := domain.FileRules{Default: domain.FilePolicyAppendOnly, Buckets: map[string]domain.FilePolicy{"photos": domain.FilePolicyReadOwn}}
	require.NoError(t, repo.SetFileRules(ctx, art.ID(), rules))

	got, err := repo.FindByID(ctx, art.ID())
	require.NoError(t, err)
	assert.True(t, got.UploadsEnabled())
	assert.Equal(t, rules, got.FileRules())
	assert.ErrorIs(t, repo.SetFileRules(ctx, domain.NewArtefactID(), rules), domain.ErrArtefactNotFound)
}

func TestVisitorFileCreateSharesTheDataQuotaAndLockWithTheDocumentDB(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewVisitorFileRepository(pool)
	owner := domain.UserID(domain.NewID())
	art := ownedArtefact(t, pool, owner, false)

	require.NoError(t, repo.Create(ctx, visitorFile(t, art, "b", owner, "0123456789"), 15), "no DocumentDB function: only files count")
	var files int64
	require.NoError(t, pool.QueryRow(ctx, `SELECT public.artefacts_visitor_files_bytes($1)`, string(art.ID())).Scan(&files))
	assert.Equal(t, int64(10), files, "the DocumentDB trigger reads the same visitor bytes")

	for _, stmt := range []string{
		`CREATE TABLE public.fake_docdb_bytes (artefact_id TEXT PRIMARY KEY, bytes BIGINT NOT NULL)`,
		`CREATE FUNCTION public.docdb_used_bytes(p TEXT) RETURNS BIGINT LANGUAGE sql STABLE AS
			$$ SELECT COALESCE((SELECT bytes FROM public.fake_docdb_bytes WHERE artefact_id = p), 0) $$`,
	} {
		_, err := pool.Exec(ctx, stmt)
		require.NoError(t, err, stmt)
	}
	_, err := pool.Exec(ctx, `INSERT INTO public.fake_docdb_bytes VALUES ($1, 20)`, string(art.ID()))
	require.NoError(t, err)
	assert.ErrorIs(t, repo.Create(ctx, visitorFile(t, art, "b", owner, "abcde"), 34), domain.ErrDataQuotaExceeded,
		"documents and files never exceed the data quota together")
	require.NoError(t, repo.Create(ctx, visitorFile(t, art, "b", owner, "abcde"), 35))

	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('capsilo_data_quota:' || $1::text, 0))`, string(art.ID()))
	require.NoError(t, err)
	blocked, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	assert.Error(t, repo.Create(blocked, visitorFile(t, art, "b", owner, "x"), 1<<20),
		"an upload waits for a DocumentDB write of the same artefact holding the data quota lock")
}
