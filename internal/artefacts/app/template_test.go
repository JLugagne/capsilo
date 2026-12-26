package app_test

import (
	"context"
	"testing"
	"testing/fstest"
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
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow/uowtest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/templatefs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateFromTemplate(t *testing.T) {
	cat, err := templatefs.Load(fstest.MapFS{
		"board/manifest.json": {Data: []byte(`{"label":"Board","description":"d","db_enabled":true,"entry_file":"board.html"}`)},
		"board/board.html":    {Data: []byte("<title>{{title}}</title>")},
	})
	require.NoError(t, err)
	var stored []domain.ArtefactFile
	repo := &artefactrepotest.MockArtefactRepository{
		CreateFn:        func(context.Context, *domain.Artefact) error { return nil },
		CreateVersionFn: func(context.Context, *domain.ArtefactVersion) error { return nil },
		UpdateFn:        func(context.Context, *domain.Artefact) error { return nil },
	}
	files := &filestoretest.MockFileStore{
		PutVersionFilesFn: func(_ context.Context, _ domain.VersionID, f []domain.ArtefactFile) error {
			stored = f
			return nil
		},
	}
	provisioned := false
	a := app.New(app.Deps{
		Artefacts: repo,
		Files:     files,
		UoW: &uowtest.MockUnitOfWork{
			DoFn: func(ctx context.Context, fn func(context.Context, uow.Repositories) error) error {
				return fn(ctx, &uowtest.MockRepositories{
					OriginsFn:   func() originrepo.OriginRepository { return acceptingOrigins() },
					ArtefactsFn: func() artefactrepo.ArtefactRepository { return repo },
					FilesFn:     func() filestore.FileStore { return files },
					SearchFn:    func() searchrepo.SearchRepository { return acceptingSearch() },
				})
			},
		},
		DocDB: &docdbporttest.MockDocDB{
			ProvisionFn: func(context.Context, domain.ArtefactID, *int64) (int64, error) {
				provisioned = true
				return 1 << 20, nil
			},
		},
		Templates: cat,
		Now:       func() time.Time { return time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC) },
	})
	actor := &domain.Actor{UserID: domain.UserID(domain.NewID())}

	list, err := a.ListTemplates(context.Background(), actor)
	require.NoError(t, err)
	require.Len(t, list, 1)

	d, err := a.CreateFromTemplate(context.Background(), actor, "board", artefactuc.CreateFromTemplateInput{Title: "R&D"})
	require.NoError(t, err)
	assert.Equal(t, "R&D", d.Artefact.Title())
	assert.Equal(t, "board.html", d.Artefact.EntryFile())
	assert.True(t, provisioned, "the template's DocumentDB default applies when unspecified")
	require.Len(t, stored, 1)
	assert.Equal(t, "<title>R&amp;D</title>", string(stored[0].Content))

	off := false
	provisioned = false
	_, err = a.CreateFromTemplate(context.Background(), actor, "board", artefactuc.CreateFromTemplateInput{Title: "x", DBEnabled: &off})
	require.NoError(t, err)
	assert.False(t, provisioned)

	_, err = a.CreateFromTemplate(context.Background(), actor, "nope", artefactuc.CreateFromTemplateInput{Title: "x"})
	assert.ErrorIs(t, err, domain.ErrTemplateNotFound)
}
