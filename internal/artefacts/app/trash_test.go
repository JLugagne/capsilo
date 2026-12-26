package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport/docdbporttest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore/filestoretest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/originrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo/sharerepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow/uowtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type trashFixture struct {
	now     time.Time
	art     *domain.Artefact
	owner   *domain.Actor
	repo    *artefactrepotest.MockArtefactRepository
	docdb   *docdbporttest.MockDocDB
	purged  []domain.ArtefactID
	dropped []domain.ArtefactID
}

func newTrashFixture(t *testing.T, retention time.Duration) (*trashFixture, *app.App) {
	t.Helper()
	fx := &trashFixture{now: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}
	ownerID := domain.UserID(domain.NewID())
	fx.owner = &domain.Actor{UserID: ownerID}
	fx.art = domain.ReconstituteArtefact(domain.NewArtefactID(), ownerID, nil, "Doomed", "", "index.html", 1, true, 1<<20, domain.AccessNone, domain.AccessNone, 1, fx.now, fx.now)
	fx.repo = &artefactrepotest.MockArtefactRepository{
		FindByIDFn: func(context.Context, domain.ArtefactID) (*domain.Artefact, error) { return fx.art, nil },
		ListVersionsFn: func(context.Context, domain.ArtefactID) ([]*domain.ArtefactVersion, error) {
			return nil, nil
		},
		DeleteFn: func(_ context.Context, id domain.ArtefactID) error {
			fx.purged = append(fx.purged, id)
			return nil
		},
	}
	files := &filestoretest.MockFileStore{
		DeleteVersionFilesFn: func(context.Context, []domain.VersionID) error { return nil },
	}
	fx.docdb = &docdbporttest.MockDocDB{
		DropFn: func(_ context.Context, id domain.ArtefactID) error {
			fx.dropped = append(fx.dropped, id)
			return nil
		},
	}
	a := app.New(app.Deps{
		Artefacts: fx.repo,
		Shares: &sharerepotest.MockShareRepository{
			ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return nil, nil },
		},
		Files: files,
		UoW: &uowtest.MockUnitOfWork{
			DoFn: func(ctx context.Context, fn func(context.Context, uow.Repositories) error) error {
				return fn(ctx, &uowtest.MockRepositories{
					OriginsFn:   func() originrepo.OriginRepository { return acceptingOrigins() },
					ArtefactsFn: func() artefactrepo.ArtefactRepository { return fx.repo },
					FilesFn:     func() filestore.FileStore { return files },
					SearchFn:    func() searchrepo.SearchRepository { return acceptingSearch() },
				})
			},
		},
		DocDB:          fx.docdb,
		TrashRetention: retention,
		Now:            func() time.Time { return fx.now },
	})
	return fx, a
}

func TestDeleteArtefactMovesItToTheTrash(t *testing.T) {
	fx, a := newTrashFixture(t, 30*24*time.Hour)
	var trashedAt time.Time
	fx.repo.TrashFn = func(_ context.Context, id domain.ArtefactID, at time.Time) error {
		assert.Equal(t, fx.art.ID(), id)
		trashedAt = at
		return nil
	}

	require.NoError(t, a.DeleteArtefact(context.Background(), fx.owner, fx.art.ID()))

	assert.Equal(t, fx.now, trashedAt)
	assert.Empty(t, fx.purged, "rows stay until the retention elapses")
	assert.Empty(t, fx.dropped, "the DocumentDB survives in the trash")
}

func TestDeleteArtefactWithoutRetentionDeletesForGood(t *testing.T) {
	fx, a := newTrashFixture(t, 0)

	require.NoError(t, a.DeleteArtefact(context.Background(), fx.owner, fx.art.ID()))

	assert.Equal(t, []domain.ArtefactID{fx.art.ID()}, fx.purged)
	assert.Equal(t, []domain.ArtefactID{fx.art.ID()}, fx.dropped)
}

func TestListTrashReportsPurgeDate(t *testing.T) {
	fx, a := newTrashFixture(t, 30*24*time.Hour)
	deleted := fx.now.Add(-24 * time.Hour)
	fx.art.RestoreDeletedAt(&deleted)
	fx.repo.ListTrashedFn = func(_ context.Context, owner domain.UserID, notBefore time.Time) ([]*domain.Artefact, error) {
		assert.Equal(t, fx.owner.UserID, owner)
		assert.Equal(t, fx.now.Add(-30*24*time.Hour), notBefore)
		return []*domain.Artefact{fx.art}, nil
	}

	items, err := a.ListTrash(context.Background(), fx.owner)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, deleted.Add(30*24*time.Hour), items[0].PurgeAt)
}

func TestRestoreArtefactIsScopedToTheOwnerAndRetention(t *testing.T) {
	fx, a := newTrashFixture(t, 30*24*time.Hour)
	fx.repo.RestoreFn = func(_ context.Context, id domain.ArtefactID, owner domain.UserID, notBefore, now time.Time) error {
		if owner != fx.owner.UserID {
			return domain.ErrArtefactNotFound
		}
		assert.Equal(t, fx.now.Add(-30*24*time.Hour), notBefore)
		assert.Equal(t, fx.now, now)
		return nil
	}

	restored, err := a.RestoreArtefact(context.Background(), fx.owner, fx.art.ID())
	require.NoError(t, err)
	assert.Equal(t, fx.art.ID(), restored.ID())

	_, err = a.RestoreArtefact(context.Background(), &domain.Actor{UserID: domain.UserID(domain.NewID())}, fx.art.ID())
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
}

func TestPurgeTrashedArtefactDropsEverything(t *testing.T) {
	fx, a := newTrashFixture(t, 30*24*time.Hour)
	fx.repo.FindTrashedFn = func(_ context.Context, _ domain.ArtefactID, owner domain.UserID, _ time.Time) (*domain.Artefact, error) {
		if owner != fx.owner.UserID {
			return nil, domain.ErrArtefactNotFound
		}
		return fx.art, nil
	}

	err := a.PurgeTrashedArtefact(context.Background(), &domain.Actor{UserID: domain.UserID(domain.NewID())}, fx.art.ID())
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	assert.Empty(t, fx.purged)

	require.NoError(t, a.PurgeTrashedArtefact(context.Background(), fx.owner, fx.art.ID()))
	assert.Equal(t, []domain.ArtefactID{fx.art.ID()}, fx.purged)
	assert.Equal(t, []domain.ArtefactID{fx.art.ID()}, fx.dropped)
}

func TestPurgeExpiredTrash(t *testing.T) {
	fx, a := newTrashFixture(t, 30*24*time.Hour)
	calls := 0
	fx.repo.ListTrashedBeforeFn = func(_ context.Context, before time.Time, _ int) ([]*domain.Artefact, error) {
		assert.Equal(t, fx.now.Add(-30*24*time.Hour), before)
		calls++
		if calls > 1 {
			return nil, nil
		}
		return []*domain.Artefact{fx.art}, nil
	}

	n, err := a.PurgeExpiredTrash(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	assert.Equal(t, []domain.ArtefactID{fx.art.ID()}, fx.purged)
	assert.Equal(t, []domain.ArtefactID{fx.art.ID()}, fx.dropped)

	_, noTrash := newTrashFixture(t, 0)
	n, err = noTrash.PurgeExpiredTrash(context.Background())
	require.NoError(t, err)
	assert.Zero(t, n)
}

func TestEmptyTrashPurgesEveryTrashedArtefactOfTheOwner(t *testing.T) {
	fx, a := newTrashFixture(t, 30*24*time.Hour)
	other := domain.ReconstituteArtefact(domain.NewArtefactID(), fx.owner.UserID, nil, "No DB", "", "index.html", 1, false, 0, domain.AccessNone, domain.AccessNone, 1, fx.now, fx.now)
	fx.repo.ListTrashedFn = func(_ context.Context, owner domain.UserID, notBefore time.Time) ([]*domain.Artefact, error) {
		assert.Equal(t, fx.now.Add(-30*24*time.Hour), notBefore)
		if owner != fx.owner.UserID {
			return nil, nil
		}
		return []*domain.Artefact{fx.art, other}, nil
	}

	n, err := a.EmptyTrash(context.Background(), &domain.Actor{UserID: domain.UserID(domain.NewID())})
	require.NoError(t, err)
	assert.Zero(t, n)
	assert.Empty(t, fx.purged)

	n, err = a.EmptyTrash(context.Background(), fx.owner)
	require.NoError(t, err)
	assert.Equal(t, 2, n)
	assert.Equal(t, []domain.ArtefactID{fx.art.ID(), other.ID()}, fx.purged)
	assert.Equal(t, []domain.ArtefactID{fx.art.ID()}, fx.dropped, "only artefacts with a DocumentDB drop one")
}

func TestEmptyTrashKeepsGoingWhenOneArtefactFails(t *testing.T) {
	fx, a := newTrashFixture(t, 30*24*time.Hour)
	other := domain.ReconstituteArtefact(domain.NewArtefactID(), fx.owner.UserID, nil, "Second", "", "index.html", 1, true, 1<<20, domain.AccessNone, domain.AccessNone, 1, fx.now, fx.now)
	fx.repo.ListTrashedFn = func(context.Context, domain.UserID, time.Time) ([]*domain.Artefact, error) {
		return []*domain.Artefact{fx.art, other}, nil
	}
	boom := errors.New("drop failed")
	fx.docdb.DropFn = func(_ context.Context, id domain.ArtefactID) error {
		if id == fx.art.ID() {
			return boom
		}
		fx.dropped = append(fx.dropped, id)
		return nil
	}

	n, err := a.EmptyTrash(context.Background(), fx.owner)
	assert.ErrorIs(t, err, boom)
	assert.Equal(t, 1, n)
	assert.Equal(t, []domain.ArtefactID{other.ID()}, fx.purged)
}

func TestEmptyTrashWithoutRetentionIsANoop(t *testing.T) {
	_, a := newTrashFixture(t, 0)
	n, err := a.EmptyTrash(context.Background(), &domain.Actor{UserID: domain.UserID(domain.NewID())})
	require.NoError(t, err)
	assert.Zero(t, n)

	_, err = a.EmptyTrash(context.Background(), nil)
	assert.ErrorIs(t, err, domain.ErrActorRequired)
}
