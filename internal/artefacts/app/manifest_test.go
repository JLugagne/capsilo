package app_test

import (
	"context"
	"errors"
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

type manifestFixture struct {
	id     domain.ArtefactID
	app    *app.App
	owner  *domain.Actor
	editor *domain.Actor
	docdb  *docdbporttest.MockDocDB
	art    *domain.Artefact
	saved  []domain.FileRules
}

func newManifestFixture(t *testing.T, dbEnabled bool) *manifestFixture {
	t.Helper()
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	ownerID := domain.UserID(domain.NewID())
	editorID := domain.UserID(domain.NewID())
	art := domain.ReconstituteArtefact(domain.NewArtefactID(), ownerID, nil, "Poll", "", "index.html", 1, dbEnabled, 1<<20, domain.AccessNone, domain.AccessNone, 1, now, now)
	shares := []*domain.Share{
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), art.ID(), domain.PrincipalUser, string(editorID), "e", domain.RoleEditor, ownerID, now, now),
	}
	artRepo := &artefactrepotest.MockArtefactRepository{
		FindByIDFn:      func(context.Context, domain.ArtefactID) (*domain.Artefact, error) { return art, nil },
		UpdateFn:        func(context.Context, *domain.Artefact) error { return nil },
		CreateVersionFn: func(context.Context, *domain.ArtefactVersion) error { return nil },
		FindVersionFn: func(_ context.Context, id domain.ArtefactID, n int) (*domain.ArtefactVersion, error) {
			return domain.ReconstituteArtefactVersion(domain.VersionID(domain.NewID()), id, n, "", ownerID, 0, 0, now), nil
		},
	}
	files := &filestoretest.MockFileStore{
		PutVersionFilesFn: func(context.Context, domain.VersionID, []domain.ArtefactFile) error { return nil },
	}
	db := &docdbporttest.MockDocDB{}
	fx := &manifestFixture{}
	artRepo.SetFileRulesFn = func(_ context.Context, _ domain.ArtefactID, r domain.FileRules) error {
		fx.saved = append(fx.saved, r)
		return nil
	}
	a := app.New(app.Deps{
		Artefacts: artRepo,
		Shares: &sharerepotest.MockShareRepository{
			ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return shares, nil },
		},
		Files: files,
		UoW: &uowtest.MockUnitOfWork{
			DoFn: func(ctx context.Context, fn func(context.Context, uow.Repositories) error) error {
				return fn(ctx, &uowtest.MockRepositories{
					OriginsFn:   func() originrepo.OriginRepository { return acceptingOrigins() },
					ArtefactsFn: func() artefactrepo.ArtefactRepository { return artRepo },
					FilesFn:     func() filestore.FileStore { return files },
					SearchFn:    func() searchrepo.SearchRepository { return acceptingSearch() },
				})
			},
		},
		DocDB: db,
		Now:   func() time.Time { return now },
	})
	*fx = manifestFixture{id: art.ID(), app: a, owner: &domain.Actor{UserID: ownerID}, editor: &domain.Actor{UserID: editorID}, docdb: db, art: art}
	return fx
}

func (fx *manifestFixture) publish(t *testing.T, actor *domain.Actor, manifest string) []domain.FileWarning {
	t.Helper()
	detail, err := fx.app.PublishVersion(context.Background(), actor, fx.id, artefactuc.UpdateFilesInput{
		Files: []domain.ArtefactFile{
			{Path: "index.html", Content: []byte("<!doctype html><title>x</title>")},
			{Path: domain.ManifestPath, Content: []byte(manifest)},
		},
	})
	require.NoError(t, err)
	return detail.Warnings
}

func warningCodes(ws []domain.FileWarning) []string {
	out := make([]string, 0, len(ws))
	for _, w := range ws {
		out = append(out, w.Code)
	}
	return out
}

func TestOwnerManifestAppliesDocDBRules(t *testing.T) {
	fx := newManifestFixture(t, true)
	var applied docdbport.Rules
	fx.docdb.SetRulesFn = func(_ context.Context, _ domain.ArtefactID, r docdbport.Rules) (docdbport.Rules, error) {
		applied = r
		return r, nil
	}

	ws := fx.publish(t, fx.owner, `{"docdb":{"rules":{"default":"open","collections":{"votes":"append_only"}}}}`)

	assert.NotContains(t, warningCodes(ws), "MANIFEST_IGNORED")
	assert.Equal(t, "open", applied.Default)
	assert.Equal(t, "append_only", applied.Collections["votes"])
}

func TestEditorManifestIsIgnored(t *testing.T) {
	fx := newManifestFixture(t, true)

	ws := fx.publish(t, fx.editor, `{"docdb":{"rules":{"default":"open"}}}`)

	assert.Contains(t, warningCodes(ws), "MANIFEST_IGNORED")
}

func TestManifestWarnings(t *testing.T) {
	disabled := newManifestFixture(t, false)
	assert.Contains(t, warningCodes(disabled.publish(t, disabled.owner, `{"docdb":{"rules":{"default":"open"}}}`)), "MANIFEST_DOCDB_DISABLED")

	invalid := newManifestFixture(t, true)
	assert.Contains(t, warningCodes(invalid.publish(t, invalid.owner, `{"oops":true}`)), "MANIFEST_INVALID")

	rejected := newManifestFixture(t, true)
	rejected.docdb.SetRulesFn = func(context.Context, domain.ArtefactID, docdbport.Rules) (docdbport.Rules, error) {
		return docdbport.Rules{}, errors.Join(domain.ErrValidation, errors.New("bad policy"))
	}
	assert.Contains(t, warningCodes(rejected.publish(t, rejected.owner, `{"docdb":{"rules":{"default":"everyone"}}}`)), "MANIFEST_INVALID")
}

func TestOwnerManifestReplacesVisitorFileRulesLikeDocDBRules(t *testing.T) {
	fx := newManifestFixture(t, false)
	require.NoError(t, fx.art.SetFileRules(domain.FileRules{Default: domain.FilePolicyOpen, Buckets: map[string]domain.FilePolicy{"old": domain.FilePolicyOpen}}, time.Now()))

	ws := fx.publish(t, fx.owner, `{"files":{"photos":"read_own"}}`)

	assert.Empty(t, warningCodes(ws))
	want := domain.FileRules{Buckets: map[string]domain.FilePolicy{"photos": domain.FilePolicyReadOwn}}
	assert.Equal(t, []domain.FileRules{want}, fx.saved, "the manifest replaces every rule, default included, like docdb.rules")
	assert.Equal(t, domain.FilePolicyOwnerWrite, fx.art.FileRules().PolicyFor("old"))
	assert.Equal(t, domain.FilePolicyReadOwn, fx.art.FileRules().PolicyFor("photos"))
}

func TestEditorManifestLeavesVisitorFileRulesUnchanged(t *testing.T) {
	fx := newManifestFixture(t, false)

	ws := fx.publish(t, fx.editor, `{"files":{"photos":"open"}}`)

	assert.Contains(t, warningCodes(ws), "MANIFEST_IGNORED")
	assert.Empty(t, fx.saved)
}

func TestInvalidVisitorFileRulesInTheManifestWarn(t *testing.T) {
	fx := newManifestFixture(t, false)

	ws := fx.publish(t, fx.owner, `{"files":{"photos":"everyone"}}`)

	assert.Contains(t, warningCodes(ws), "MANIFEST_INVALID")
	assert.Empty(t, fx.saved)
}

func TestEditorPlantedManifestDoesNotApplyOnOwnersNextPatch(t *testing.T) {
	for _, mode := range []string{"replace", "patch"} {
		t.Run(mode, func(t *testing.T) {
			fx := newManifestFixture(t, true)
			stored := []domain.ArtefactFile{
				{Path: "index.html", Content: []byte("<!doctype html><title>v1</title>")},
			}
			// Wire stateful file storage so the owner's subsequent patch reads the editor's committed files.
			now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
			var docdbCalls int
			fx.docdb.SetRulesFn = func(_ context.Context, _ domain.ArtefactID, r docdbport.Rules) (docdbport.Rules, error) {
				docdbCalls++
				return r, nil
			}
			artRepo := &artefactrepotest.MockArtefactRepository{
				FindByIDFn:      func(context.Context, domain.ArtefactID) (*domain.Artefact, error) { return fx.art, nil },
				UpdateFn:        func(context.Context, *domain.Artefact) error { return nil },
				CreateVersionFn: func(context.Context, *domain.ArtefactVersion) error { return nil },
				FindVersionFn: func(_ context.Context, id domain.ArtefactID, n int) (*domain.ArtefactVersion, error) {
					return domain.ReconstituteArtefactVersion(domain.VersionID(domain.NewID()), id, n, "", fx.owner.UserID, 0, 0, now), nil
				},
				SetFileRulesFn: func(_ context.Context, _ domain.ArtefactID, r domain.FileRules) error {
					fx.saved = append(fx.saved, r)
					return nil
				},
			}
			fileStore := &filestoretest.MockFileStore{
				ListVersionFilesFn: func(context.Context, domain.VersionID) ([]domain.ArtefactFile, error) {
					return append([]domain.ArtefactFile(nil), stored...), nil
				},
				PutVersionFilesFn: func(_ context.Context, _ domain.VersionID, files []domain.ArtefactFile) error {
					stored = append([]domain.ArtefactFile(nil), files...)
					return nil
				},
			}
			shares := []*domain.Share{
				domain.ReconstituteShare(domain.ShareID(domain.NewID()), fx.art.ID(), domain.PrincipalUser, string(fx.editor.UserID), "e", domain.RoleEditor, fx.owner.UserID, now, now),
			}
			a := app.New(app.Deps{
				Artefacts: artRepo,
				Shares: &sharerepotest.MockShareRepository{
					ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return shares, nil },
				},
				Files: fileStore,
				UoW: &uowtest.MockUnitOfWork{
					DoFn: func(ctx context.Context, fn func(context.Context, uow.Repositories) error) error {
						return fn(ctx, &uowtest.MockRepositories{
							OriginsFn:   func() originrepo.OriginRepository { return acceptingOrigins() },
							ArtefactsFn: func() artefactrepo.ArtefactRepository { return artRepo },
							FilesFn:     func() filestore.FileStore { return fileStore },
							SearchFn:    func() searchrepo.SearchRepository { return acceptingSearch() },
						})
					},
				},
				DocDB: fx.docdb,
				Now:   func() time.Time { return now },
			})

			// 1. Editor tries to plant artefact.json opening DocDB and visitor files.
			edDetail, err := a.PublishVersion(context.Background(), fx.editor, fx.art.ID(), artefactuc.UpdateFilesInput{
				Mode: mode,
				Files: []domain.ArtefactFile{
					{Path: "index.html", Content: []byte("<!doctype html><title>v2</title>")},
					{Path: domain.ManifestPath, Content: []byte(`{"docdb":{"rules":{"default":"open"}},"files":{"photos":"open"}}`)},
				},
			})
			require.NoError(t, err)
			assert.Contains(t, warningCodes(edDetail.Warnings), "MANIFEST_IGNORED")
			for _, f := range stored {
				assert.NotEqual(t, domain.ManifestPath, f.Path, "editor-planted artefact.json must not be persisted")
			}

			// 2. Owner later publishes an unrelated patch to index.html.
			_, err = a.PublishVersion(context.Background(), fx.owner, fx.art.ID(), artefactuc.UpdateFilesInput{
				Mode: "patch",
				Files: []domain.ArtefactFile{
					{Path: "index.html", Content: []byte("<!doctype html><title>v3</title>")},
				},
			})
			require.NoError(t, err)
			assert.Equal(t, 0, docdbCalls, "owner's unrelated patch must not apply editor-planted DocDB rules")
			assert.Empty(t, fx.saved, "owner's unrelated patch must not apply editor-planted file rules")
		})
	}
}
