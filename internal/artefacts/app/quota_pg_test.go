package app_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/pgadapter"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newPgQuotaApp(pool *pgxpool.Pool, defaultQuota int64) *app.App {
	return app.New(app.Deps{
		Folders:               pgadapter.NewFolderRepository(pool),
		Artefacts:             pgadapter.NewArtefactRepository(pool),
		Shares:                pgadapter.NewShareRepository(pool),
		Files:                 pgadapter.NewFileStore(pool),
		UoW:                   pgadapter.NewUnitOfWork(pool),
		Search:                pgadapter.NewSearchRepository(pool),
		Origins:               pgadapter.NewOriginRepository(pool),
		Policy:                pgadapter.NewPolicyRepository(pool),
		Quotas:                pgadapter.NewQuotaRepository(pool),
		DefaultUserQuotaBytes: defaultQuota,
	})
}

func htmlOf(n int, fill string) []domain.ArtefactFile {
	return []domain.ArtefactFile{{Path: "index.html", Content: []byte(strings.Repeat(fill, n))}}
}

func TestUserQuotaIsEnforcedInTheWriteTransactionWithDeduplication(t *testing.T) {
	pool := startExamplesPostgres(t)
	ctx := context.Background()
	a := newPgQuotaApp(pool, 100)
	owner := &domain.Actor{UserID: domain.UserID(domain.NewID())}

	first, err := a.CreateArtefact(ctx, owner, artefactuc.CreateArtefactInput{Title: "one", Files: htmlOf(60, "a")})
	require.NoError(t, err)
	_, err = a.CreateArtefact(ctx, owner, artefactuc.CreateArtefactInput{Title: "copy", Files: htmlOf(60, "a")})
	require.NoError(t, err, "identical content is already counted")
	_, err = a.PublishVersion(ctx, owner, first.Artefact.ID(), artefactuc.UpdateFilesInput{Files: htmlOf(60, "a")})
	require.NoError(t, err, "re-publishing identical files costs nothing")

	_, err = a.CreateArtefact(ctx, owner, artefactuc.CreateArtefactInput{Title: "big", Files: htmlOf(60, "b")})
	require.ErrorIs(t, err, domain.ErrStorageQuotaExceeded)
	_, err = a.PublishVersion(ctx, owner, first.Artefact.ID(), artefactuc.UpdateFilesInput{Files: htmlOf(60, "c")})
	require.ErrorIs(t, err, domain.ErrStorageQuotaExceeded)

	list, err := a.ListMyArtefacts(ctx, owner, nil, false)
	require.NoError(t, err)
	assert.Len(t, list, 2, "the refused creation was rolled back")
	versions, err := a.ListVersions(ctx, owner, first.Artefact.ID())
	require.NoError(t, err)
	assert.Len(t, versions, 2, "the refused version was rolled back")

	st, err := a.MyStorage(ctx, owner)
	require.NoError(t, err)
	assert.Equal(t, int64(60), st.Usage.Total())
	assert.Equal(t, int64(100), st.Quota)

	require.NoError(t, a.DeleteArtefact(ctx, owner, first.Artefact.ID()))
	st, err = a.MyStorage(ctx, owner)
	require.NoError(t, err)
	assert.Equal(t, int64(60), st.Usage.Total(), "trashed artefacts still count")

	require.NoError(t, a.SetUserQuota(ctx, owner.UserID, 0))
	_, err = a.CreateArtefact(ctx, owner, artefactuc.CreateArtefactInput{Title: "big", Files: htmlOf(60, "b")})
	require.NoError(t, err, "a zero override lifts the default quota")
}

func TestConcurrentWritesOfOneOwnerCannotBothPassTheQuota(t *testing.T) {
	pool := startExamplesPostgres(t)
	ctx := context.Background()
	a := newPgQuotaApp(pool, 100)
	owner := &domain.Actor{UserID: domain.UserID(domain.NewID())}

	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = a.CreateArtefact(ctx, owner, artefactuc.CreateArtefactInput{
				Title: "racer", Files: htmlOf(60, string(rune('k'+i))),
			})
		})
	}
	wg.Wait()
	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
			continue
		}
		require.ErrorIs(t, err, domain.ErrStorageQuotaExceeded)
	}
	assert.Equal(t, 1, succeeded)
}
