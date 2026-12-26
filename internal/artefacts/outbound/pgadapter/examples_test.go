package pgadapter_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/pgadapter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExampleSeedIsClaimedExactlyOncePerUser(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewExampleRepository(pool)
	user := domain.UserID(domain.NewID())

	const callers = 10
	wins := make([]bool, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Go(func() { wins[i], errs[i] = repo.ClaimSeed(ctx, user, time.Now()) })
	}
	wg.Wait()
	claimed := 0
	for i := range callers {
		require.NoError(t, errs[i])
		if wins[i] {
			claimed++
		}
	}
	assert.Equal(t, 1, claimed)

	again, err := repo.ClaimSeed(ctx, user, time.Now())
	require.NoError(t, err)
	assert.False(t, again)
	other, err := repo.ClaimSeed(ctx, domain.UserID(domain.NewID()), time.Now())
	require.NoError(t, err)
	assert.True(t, other)
}

func TestExampleSeedClaimRollsBackWithItsTransaction(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	user := domain.UserID(domain.NewID())
	boom := errors.New("folder creation failed")

	err := pgadapter.NewUnitOfWork(pool).Do(ctx, func(ctx context.Context, r uow.Repositories) error {
		claimed, err := r.Examples().ClaimSeed(ctx, user, time.Now())
		require.NoError(t, err)
		require.True(t, claimed)
		return boom
	})
	require.ErrorIs(t, err, boom)

	claimed, err := pgadapter.NewExampleRepository(pool).ClaimSeed(ctx, user, time.Now())
	require.NoError(t, err)
	assert.True(t, claimed, "a rolled back claim leaves the user unseeded")
}

func TestLiveExamplesIgnoreTrashAndForgetPurgedArtefacts(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewExampleRepository(pool)
	arts := pgadapter.NewArtefactRepository(pool)
	kanban := newArtefact(t, pool)
	owner := kanban.OwnerID()
	poll, err := domain.NewArtefact(owner, nil, "Poll", "", "index.html", false, 0, time.Now())
	require.NoError(t, err)
	require.NoError(t, arts.Create(ctx, poll))
	stranger := newArtefact(t, pool)

	require.NoError(t, repo.Record(ctx, owner, "kanban", kanban.ID(), time.Now()))
	require.NoError(t, repo.Record(ctx, owner, "poll", poll.ID(), time.Now()))
	require.NoError(t, repo.Record(ctx, stranger.OwnerID(), "kanban", stranger.ID(), time.Now()))
	require.Error(t, repo.Record(ctx, owner, "retro", domain.NewArtefactID(), time.Now()), "the artefact must exist")

	live, err := repo.LiveTemplateKeys(ctx, owner)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"kanban": true, "poll": true}, live)

	require.NoError(t, arts.Trash(ctx, poll.ID(), time.Now()))
	live, err = repo.LiveTemplateKeys(ctx, owner)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"kanban": true}, live, "trashed examples are not live")

	require.NoError(t, arts.Delete(ctx, kanban.ID()))
	var rows int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM artefacts_examples WHERE artefact_id = $1`, string(kanban.ID())).Scan(&rows))
	assert.Zero(t, rows, "purging the artefact cascades to its mapping")
	live, err = repo.LiveTemplateKeys(ctx, owner)
	require.NoError(t, err)
	assert.Empty(t, live)

	other, err := repo.LiveTemplateKeys(ctx, stranger.OwnerID())
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"kanban": true}, other)
}

func TestRecordRefusesASecondLiveExampleOfTheSameTemplate(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewExampleRepository(pool)
	arts := pgadapter.NewArtefactRepository(pool)
	first := newArtefact(t, pool)
	owner := first.OwnerID()
	second, err := domain.NewArtefact(owner, nil, "Kanban again", "", "index.html", false, 0, time.Now())
	require.NoError(t, err)
	require.NoError(t, arts.Create(ctx, second))
	stranger := newArtefact(t, pool)

	require.NoError(t, repo.Record(ctx, owner, "kanban", first.ID(), time.Now()))
	require.ErrorIs(t, repo.Record(ctx, owner, "kanban", second.ID(), time.Now()), domain.ErrExampleExists)
	require.NoError(t, repo.Record(ctx, stranger.OwnerID(), "kanban", stranger.ID(), time.Now()), "other users are independent")

	require.NoError(t, arts.Trash(ctx, first.ID(), time.Now()))
	require.NoError(t, repo.Record(ctx, owner, "kanban", second.ID(), time.Now()), "a trashed example is not live")
}

func TestConcurrentRecordsOfOneTemplateKeepASingleLiveExample(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	owner := domain.UserID(domain.NewID())
	const callers = 6
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Go(func() {
			errs[i] = pgadapter.NewUnitOfWork(pool).Do(ctx, func(ctx context.Context, r uow.Repositories) error {
				art, err := domain.NewArtefact(owner, nil, "Kanban", "", "index.html", false, 0, time.Now())
				if err != nil {
					return err
				}
				if err := r.Artefacts().Create(ctx, art); err != nil {
					return err
				}
				return r.Examples().Record(ctx, owner, "kanban", art.ID(), time.Now())
			})
		})
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
			continue
		}
		require.ErrorIs(t, err, domain.ErrExampleExists)
	}
	assert.Equal(t, 1, ok)
	var live int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM artefacts_artefacts WHERE owner_id = $1`, string(owner)).Scan(&live))
	assert.Equal(t, 1, live, "the losing transactions roll their artefact back")
}

func TestRootExamplesAreFoundAndAdoptedIntoTheOwnersFolder(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewExampleRepository(pool)
	arts := pgadapter.NewArtefactRepository(pool)
	folders := pgadapter.NewFolderRepository(pool)
	atRoot := newArtefact(t, pool)
	owner := atRoot.OwnerID()
	work, err := domain.NewFolder(owner, nil, "Work", time.Now())
	require.NoError(t, err)
	require.NoError(t, folders.Create(ctx, work))
	workID := work.ID()
	filed, err := domain.NewArtefact(owner, &workID, "Poll", "", "index.html", false, 0, time.Now())
	require.NoError(t, err)
	require.NoError(t, arts.Create(ctx, filed))
	plain, err := domain.NewArtefact(owner, nil, "Not an example", "", "index.html", false, 0, time.Now())
	require.NoError(t, err)
	require.NoError(t, arts.Create(ctx, plain))
	require.NoError(t, repo.Record(ctx, owner, "kanban", atRoot.ID(), time.Now()))
	require.NoError(t, repo.Record(ctx, owner, "poll", filed.ID(), time.Now()))

	stray, err := repo.HasRootExamples(ctx, owner)
	require.NoError(t, err)
	assert.True(t, stray)

	strangerFolder, err := domain.NewFolder(domain.UserID(domain.NewID()), nil, domain.ExamplesFolderName, time.Now())
	require.NoError(t, err)
	require.NoError(t, folders.Create(ctx, strangerFolder))
	moved, err := repo.AdoptRootExamples(ctx, owner, strangerFolder.ID())
	require.NoError(t, err)
	assert.Zero(t, moved, "never into a folder of another user")

	examples, err := domain.NewFolder(owner, nil, domain.ExamplesFolderName, time.Now())
	require.NoError(t, err)
	require.NoError(t, folders.Create(ctx, examples))
	err = pgadapter.NewUnitOfWork(pool).Do(ctx, func(ctx context.Context, r uow.Repositories) error {
		if err := r.Examples().LockFolder(ctx, owner); err != nil {
			return err
		}
		moved, err = r.Examples().AdoptRootExamples(ctx, owner, examples.ID())
		return err
	})
	require.NoError(t, err)
	assert.Equal(t, 1, moved)

	got, err := arts.FindByID(ctx, atRoot.ID())
	require.NoError(t, err)
	require.NotNil(t, got.FolderID())
	assert.Equal(t, examples.ID(), *got.FolderID())
	got, err = arts.FindByID(ctx, filed.ID())
	require.NoError(t, err)
	assert.Equal(t, workID, *got.FolderID(), "examples filed elsewhere stay put")
	got, err = arts.FindByID(ctx, plain.ID())
	require.NoError(t, err)
	assert.Nil(t, got.FolderID(), "other artefacts are never moved")

	stray, err = repo.HasRootExamples(ctx, owner)
	require.NoError(t, err)
	assert.False(t, stray)
}
