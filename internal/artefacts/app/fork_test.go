package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport"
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
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type forkFixture struct {
	app     *app.App
	src     *domain.Artefact
	owner   *domain.Actor
	editor  *domain.Actor
	reader  *domain.Actor
	created []*domain.Artefact
	rules   map[domain.ArtefactID]docdbport.Rules
}

func newForkFixture(t *testing.T) *forkFixture {
	t.Helper()
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	fx := &forkFixture{rules: map[domain.ArtefactID]docdbport.Rules{}}
	ownerID := domain.UserID(domain.NewID())
	editorID := domain.UserID(domain.NewID())
	readerID := domain.UserID(domain.NewID())
	fx.owner = &domain.Actor{UserID: ownerID}
	fx.editor = &domain.Actor{UserID: editorID}
	fx.reader = &domain.Actor{UserID: readerID}
	fx.src = domain.ReconstituteArtefact(domain.NewArtefactID(), ownerID, nil, "Board", "Team board", "board.html", 3, true, 2<<20, domain.AccessNone, domain.AccessNone, 1, now, now)
	_ = fx.src.SetKind(domain.KindCode)
	shares := []*domain.Share{
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), fx.src.ID(), domain.PrincipalUser, string(editorID), "e", domain.RoleEditor, ownerID, now, now),
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), fx.src.ID(), domain.PrincipalUser, string(readerID), "r", domain.RoleRead, ownerID, now, now),
	}
	srcVersion := domain.ReconstituteArtefactVersion(domain.VersionID(domain.NewID()), fx.src.ID(), 3, "v3", ownerID, 10, 1, now)
	repo := &artefactrepotest.MockArtefactRepository{
		FindByIDFn: func(_ context.Context, id domain.ArtefactID) (*domain.Artefact, error) {
			if id == fx.src.ID() {
				return fx.src, nil
			}
			for _, c := range fx.created {
				if c.ID() == id {
					return c, nil
				}
			}
			return nil, domain.ErrArtefactNotFound
		},
		FindVersionFn: func(_ context.Context, id domain.ArtefactID, n int) (*domain.ArtefactVersion, error) {
			require.Equal(t, fx.src.ID(), id)
			require.Equal(t, 3, n)
			return srcVersion, nil
		},
		CreateFn: func(_ context.Context, a *domain.Artefact) error {
			fx.created = append(fx.created, a)
			return nil
		},
		CreateVersionFn: func(context.Context, *domain.ArtefactVersion) error { return nil },
		UpdateFn:        func(context.Context, *domain.Artefact) error { return nil },
	}
	files := &filestoretest.MockFileStore{
		ListVersionFilesFn: func(_ context.Context, v domain.VersionID) ([]domain.ArtefactFile, error) {
			require.Equal(t, srcVersion.ID(), v)
			return []domain.ArtefactFile{{Path: "board.html", Content: []byte("<!doctype html><title>b</title>")}}, nil
		},
		PutVersionFilesFn: func(context.Context, domain.VersionID, []domain.ArtefactFile) error { return nil },
	}
	db := &docdbporttest.MockDocDB{
		ProvisionFn: func(_ context.Context, _ domain.ArtefactID, max *int64) (int64, error) {
			require.NotNil(t, max)
			return *max, nil
		},
		GetRulesFn: func(_ context.Context, id domain.ArtefactID) (docdbport.Rules, error) {
			require.Equal(t, fx.src.ID(), id)
			return docdbport.Rules{Default: "owner_write", Collections: map[string]string{"board": "open"}}, nil
		},
		SetRulesFn: func(_ context.Context, id domain.ArtefactID, r docdbport.Rules) (docdbport.Rules, error) {
			fx.rules[id] = r
			return r, nil
		},
	}
	fx.app = app.New(app.Deps{
		Artefacts: repo,
		Shares: &sharerepotest.MockShareRepository{
			ListByArtefactFn: func(_ context.Context, id domain.ArtefactID) ([]*domain.Share, error) {
				if id == fx.src.ID() {
					return shares, nil
				}
				return nil, nil
			},
		},
		Files: files,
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
		DocDB: db,
		Now:   func() time.Time { return now },
	})
	return fx
}

func TestForkCopiesCurrentFilesIntoTheCallersRoot(t *testing.T) {
	fx := newForkFixture(t)

	d, err := fx.app.ForkArtefact(context.Background(), fx.editor, fx.src.ID(), artefactuc.ForkInput{})
	require.NoError(t, err)

	fork := d.Artefact
	assert.NotEqual(t, fx.src.ID(), fork.ID())
	assert.Equal(t, fx.editor.UserID, fork.OwnerID())
	assert.Nil(t, fork.FolderID())
	assert.Equal(t, "Board (fork)", fork.Title())
	assert.Equal(t, "board.html", fork.EntryFile())
	assert.Equal(t, 1, fork.CurrentVersion())
	require.NotNil(t, fork.ForkedFrom())
	assert.Equal(t, fx.src.ID(), *fork.ForkedFrom())
	assert.False(t, fork.AllowRemix())
	assert.Equal(t, domain.AccessNone, fork.PublicAccess())
	assert.Equal(t, domain.RoleOwner, d.Role)
	assert.True(t, fork.DBEnabled(), "the fork gets its own empty DocumentDB")
	assert.Equal(t, "open", fx.rules[fork.ID()].Collections["board"], "DocumentDB rules are configuration and follow the fork")
	require.Len(t, d.Files, 1)
	assert.Equal(t, "board.html", d.Files[0].Path)
}

func TestForkByReaderNeedsAllowRemix(t *testing.T) {
	fx := newForkFixture(t)

	_, err := fx.app.ForkArtefact(context.Background(), fx.reader, fx.src.ID(), artefactuc.ForkInput{})
	assert.ErrorIs(t, err, domain.ErrForbidden)

	_, err = fx.app.ForkArtefact(context.Background(), &domain.Actor{UserID: domain.UserID(domain.NewID())}, fx.src.ID(), artefactuc.ForkInput{})
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound, "strangers get 404 (anti-IDOR)")

	fx.src.SetAllowRemix(true, time.Now())
	d, err := fx.app.ForkArtefact(context.Background(), fx.reader, fx.src.ID(), artefactuc.ForkInput{Title: "Mine"})
	require.NoError(t, err)
	assert.Equal(t, "Mine", d.Artefact.Title())
}

func TestOwnerTogglesAllowRemix(t *testing.T) {
	fx := newForkFixture(t)
	allow := true

	_, err := fx.app.UpdateArtefactMetadata(context.Background(), fx.editor, fx.src.ID(), artefactuc.UpdateMetadataInput{AllowRemix: &allow})
	assert.ErrorIs(t, err, domain.ErrForbidden)

	art, err := fx.app.UpdateArtefactMetadata(context.Background(), fx.owner, fx.src.ID(), artefactuc.UpdateMetadataInput{AllowRemix: &allow})
	require.NoError(t, err)
	assert.True(t, art.AllowRemix())
	assert.Equal(t, "Team board", art.Description(), "omitted fields are kept")
}
