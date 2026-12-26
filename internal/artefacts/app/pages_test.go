package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport/docdbporttest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore/filestoretest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/commentrepo/commentrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/folderrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/folderrepo/folderrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/originrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/originrepo/originrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo/sharerepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow/uowtest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/templatefs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type pagesFixture struct {
	app            *app.App
	owner, editor  *domain.Actor
	reader         *domain.Actor
	arts           map[domain.ArtefactID]*domain.Artefact
	versions       map[domain.ArtefactID]map[int]*domain.ArtefactVersion
	files          map[domain.VersionID][]domain.ArtefactFile
	origins        map[domain.ArtefactID]domain.Origin
	versionOrigins map[domain.VersionID]domain.Origin
	shares         []*domain.Share
	rules          []docdbport.Rules
	provisioned    int
}

func newPagesFixture(t *testing.T) *pagesFixture {
	t.Helper()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	f := &pagesFixture{
		owner:          &domain.Actor{UserID: domain.UserID(domain.NewID())},
		editor:         &domain.Actor{UserID: domain.UserID(domain.NewID())},
		reader:         &domain.Actor{UserID: domain.UserID(domain.NewID())},
		arts:           map[domain.ArtefactID]*domain.Artefact{},
		versions:       map[domain.ArtefactID]map[int]*domain.ArtefactVersion{},
		files:          map[domain.VersionID][]domain.ArtefactFile{},
		origins:        map[domain.ArtefactID]domain.Origin{},
		versionOrigins: map[domain.VersionID]domain.Origin{},
	}
	cat, err := templatefs.Load(fstest.MapFS{
		"kanban/manifest.json": {Data: []byte(`{"label":"Kanban","description":"d","db_enabled":true,"entry_file":"index.html"}`)},
		"kanban/index.html":    {Data: []byte(`<title>{{title}}</title><link rel="stylesheet" href="/style.css">`)},
		"kanban/style.css":     {Data: []byte("body{}")},
		"kanban/artefact.json": {Data: []byte(`{"docdb":{"rules":{"default":"owner_write","collections":{"cards":"open"}}}}`)},
		"deck/manifest.json":   {Data: []byte(`{"label":"Deck","description":"d","entry_file":"deck.html"}`)},
		"deck/deck.html":       {Data: []byte("<title>{{title}}</title>")},
	})
	require.NoError(t, err)

	artRepo := &artefactrepotest.MockArtefactRepository{
		CreateFn: func(_ context.Context, a *domain.Artefact) error {
			f.arts[a.ID()] = a
			f.versions[a.ID()] = map[int]*domain.ArtefactVersion{}
			return nil
		},
		UpdateFn: func(_ context.Context, a *domain.Artefact) error { f.arts[a.ID()] = a; return nil },
		FindByIDFn: func(_ context.Context, id domain.ArtefactID) (*domain.Artefact, error) {
			a, ok := f.arts[id]
			if !ok {
				return nil, domain.ErrArtefactNotFound
			}
			return a, nil
		},
		CreateVersionFn: func(_ context.Context, v *domain.ArtefactVersion) error {
			f.versions[v.ArtefactID()][v.VersionNum()] = domain.ReconstituteArtefactVersion(
				v.ID(), v.ArtefactID(), v.VersionNum(), v.Message(), v.CreatedBy(), v.TotalSizeBytes(), v.FileCount(), v.CreatedAt(),
			).WithPages(v.Pages())
			return nil
		},
		FindVersionFn: func(_ context.Context, id domain.ArtefactID, n int) (*domain.ArtefactVersion, error) {
			v, ok := f.versions[id][n]
			if !ok {
				return nil, domain.ErrVersionNotFound
			}
			return v, nil
		},
		ListVersionsFn: func(_ context.Context, id domain.ArtefactID) ([]*domain.ArtefactVersion, error) {
			var out []*domain.ArtefactVersion
			for _, v := range f.versions[id] {
				out = append(out, v)
			}
			return out, nil
		},
		ListOwnedFn: func(_ context.Context, owner domain.UserID, _ *domain.FolderID, _ bool) ([]*domain.Artefact, error) {
			var out []*domain.Artefact
			for _, a := range f.arts {
				if a.OwnerID() == owner {
					out = append(out, a)
				}
			}
			return out, nil
		},
		ListSharedWithFn: func(_ context.Context, uid domain.UserID, _ []string) ([]artefactrepo.SharedItem, error) {
			var out []artefactrepo.SharedItem
			for _, s := range f.shares {
				if s.PrincipalID() == string(uid) {
					out = append(out, artefactrepo.SharedItem{Artefact: f.arts[s.ArtefactID()], Role: s.Role()})
				}
			}
			return out, nil
		},
	}
	fileStore := &filestoretest.MockFileStore{
		PutVersionFilesFn: func(_ context.Context, vid domain.VersionID, files []domain.ArtefactFile) error {
			f.files[vid] = files
			return nil
		},
		ListVersionFilesFn: func(_ context.Context, vid domain.VersionID) ([]domain.ArtefactFile, error) {
			return slices.Clone(f.files[vid]), nil
		},
		GetVersionFileFn: func(_ context.Context, vid domain.VersionID, p string) (domain.ArtefactFile, error) {
			for _, file := range f.files[vid] {
				if file.Path == p {
					return file, nil
				}
			}
			return domain.ArtefactFile{}, domain.ErrFileNotFound
		},
	}
	origins := &originrepotest.MockOriginRepository{
		SetArtefactOriginFn: func(_ context.Context, id domain.ArtefactID, o domain.Origin, _ time.Time) error {
			f.origins[id] = o
			return nil
		},
		SetProjectFn: func(_ context.Context, id domain.ArtefactID, project string, _ time.Time) error {
			o := f.origins[id]
			o.Project = project
			f.origins[id] = o
			return nil
		},
		SetVersionOriginFn: func(_ context.Context, _ domain.ArtefactID, vid domain.VersionID, o domain.Origin) error {
			f.versionOrigins[vid] = o
			return nil
		},
		FindArtefactOriginsFn: func(_ context.Context, ids []domain.ArtefactID) (map[domain.ArtefactID]domain.Origin, error) {
			out := map[domain.ArtefactID]domain.Origin{}
			for _, id := range ids {
				if o, ok := f.origins[id]; ok {
					out[id] = o
				}
			}
			return out, nil
		},
		FindVersionOriginsFn: func(_ context.Context, _ domain.ArtefactID) (map[domain.VersionID]domain.Origin, error) {
			return f.versionOrigins, nil
		},
	}
	shareRepo := &sharerepotest.MockShareRepository{
		ListByArtefactFn: func(_ context.Context, id domain.ArtefactID) ([]*domain.Share, error) {
			var out []*domain.Share
			for _, s := range f.shares {
				if s.ArtefactID() == id {
					out = append(out, s)
				}
			}
			return out, nil
		},
	}
	repos := &uowtest.MockRepositories{
		ArtefactsFn: func() artefactrepo.ArtefactRepository { return artRepo },
		FilesFn:     func() filestore.FileStore { return fileStore },
		SearchFn:    func() searchrepo.SearchRepository { return acceptingSearch() },
		OriginsFn:   func() originrepo.OriginRepository { return origins },
		SharesFn:    func() sharerepo.ShareRepository { return shareRepo },
		FoldersFn:   func() folderrepo.FolderRepository { return &folderrepotest.MockFolderRepository{} },
	}
	f.app = app.New(app.Deps{
		Artefacts: artRepo,
		Shares:    shareRepo,
		Files:     fileStore,
		Origins:   origins,
		Templates: cat,
		Comments:  &commentrepotest.MockCommentRepository{CreateFn: func(context.Context, *domain.Comment) error { return nil }},
		UoW: &uowtest.MockUnitOfWork{DoFn: func(ctx context.Context, fn func(context.Context, uow.Repositories) error) error {
			return fn(ctx, repos)
		}},
		DocDB: &docdbporttest.MockDocDB{
			ProvisionFn: func(context.Context, domain.ArtefactID, *int64) (int64, error) {
				f.provisioned++
				return 1 << 20, nil
			},
			SetRulesFn: func(_ context.Context, _ domain.ArtefactID, r docdbport.Rules) (docdbport.Rules, error) {
				f.rules = append(f.rules, r)
				return r, nil
			},
		},
		Now: func() time.Time { return now },
	})
	return f
}

func (f *pagesFixture) share(t *testing.T, id domain.ArtefactID, actor *domain.Actor, role domain.Role) {
	t.Helper()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	f.shares = append(f.shares, domain.ReconstituteShare(domain.ShareID(domain.NewID()), id, domain.PrincipalUser, string(actor.UserID), "x", role, f.owner.UserID, now, now))
}

func (f *pagesFixture) singlePage(t *testing.T) *artefactuc.ArtefactDetail {
	t.Helper()
	d, err := f.app.CreateArtefact(context.Background(), f.owner, artefactuc.CreateArtefactInput{
		Title: "Landing",
		Files: []domain.ArtefactFile{
			{Path: "index.html", Content: []byte("<h1>A</h1>")},
			{Path: "shared.css", Content: []byte("body{}")},
		},
	})
	require.NoError(t, err)
	return d
}

func html(path, body string) domain.ArtefactFile {
	return domain.ArtefactFile{Path: path, Content: []byte(body)}
}

func slugs(pages []domain.Page) []string {
	out := make([]string, len(pages))
	for i, p := range pages {
		out[i] = p.Slug
	}
	return out
}

func TestCreateArtefactWithPagesHasNoRootPageAndRecordsOrigin(t *testing.T) {
	f := newPagesFixture(t)
	d, err := f.app.CreateArtefact(context.Background(), f.owner, artefactuc.CreateArtefactInput{
		Title: "Designs",
		Pages: []artefactuc.PageInput{
			{Title: "Design A", Files: []domain.ArtefactFile{html("index.html", "<h1>A</h1>")}},
			{Title: "Design B", Template: "kanban"},
		},
		Origin: domain.Origin{Source: domain.OriginMCP, Repository: "https://bob:s3cret@git.example.com/acme/shop.git", Commit: "ABCDEF1", Request: "two\nvariants"},
	})
	require.NoError(t, err)

	assert.Equal(t, []string{"design-a", "design-b"}, slugs(d.Pages))
	assert.Equal(t, "pages/design-b", d.Pages[1].Dir)
	assert.Equal(t, "kanban", d.Pages[1].Template)
	paths := make([]string, 0, len(d.Files))
	for _, file := range d.Files {
		paths = append(paths, file.Path)
	}
	assert.ElementsMatch(t, []string{"pages/design-a/index.html", "pages/design-b/index.html", "pages/design-b/style.css", "pages/design-b/artefact.json"}, paths)
	assert.Equal(t, 1, f.provisioned, "a DocumentDB template page provisions the DocumentDB")
	require.Len(t, f.rules, 1)
	assert.Equal(t, map[string]string{"design-b--cards": "open"}, f.rules[0].Collections, "page rules are prefixed with the page slug")

	o := f.origins[d.Artefact.ID()]
	assert.Equal(t, domain.OriginMCP, o.Source)
	assert.Equal(t, "https://git.example.com/acme/shop.git", o.Repository, "credentials are never stored")
	assert.Equal(t, "shop", o.Project, "the project defaults to the repository name")
	assert.Equal(t, "abcdef1", o.Commit)
	assert.Equal(t, "two variants", o.Request)
	assert.Equal(t, o, f.versionOrigins[d.Version.ID()])
}

func TestCreateArtefactDefaultsOriginSourceToWeb(t *testing.T) {
	f := newPagesFixture(t)
	d := f.singlePage(t)
	assert.Equal(t, domain.OriginWeb, f.origins[d.Artefact.ID()].Source)
	require.Len(t, d.Pages, 1)
	assert.True(t, d.Pages[0].IsRoot())
	assert.Equal(t, domain.DefaultPageSlug, d.Pages[0].Slug)
}

func TestCreateArtefactRejectsInvalidOrigin(t *testing.T) {
	f := newPagesFixture(t)
	_, err := f.app.CreateArtefact(context.Background(), f.owner, artefactuc.CreateArtefactInput{
		Title:  "X",
		Files:  []domain.ArtefactFile{html("index.html", "x")},
		Origin: domain.Origin{Commit: "not-a-hash"},
	})
	assert.ErrorIs(t, err, domain.ErrInvalidOrigin)
}

func TestAddPageKeepsTheRootPageAndItsFiles(t *testing.T) {
	f := newPagesFixture(t)
	d := f.singlePage(t)

	d2, err := f.app.AddPage(context.Background(), f.owner, d.Artefact.ID(), artefactuc.PageInput{Title: "Deck", Template: "deck"}, "", domain.Origin{})
	require.NoError(t, err)
	assert.Equal(t, 2, d2.Version.VersionNum())
	assert.Equal(t, []string{"main", "deck"}, slugs(d2.Pages))
	assert.True(t, d2.Pages[0].IsRoot())
	assert.Equal(t, "deck.html", d2.Pages[1].EntryFile)
	stored := f.versions[d.Artefact.ID()][2].Pages()
	assert.Len(t, stored, 2, "the manifest is stored once a second page exists")

	_, err = f.app.AddPage(context.Background(), f.owner, d.Artefact.ID(), artefactuc.PageInput{Slug: "deck", Title: "Again", Template: "deck"}, "", domain.Origin{})
	assert.ErrorIs(t, err, domain.ErrPageExists)
	_, err = f.app.AddPage(context.Background(), f.owner, d.Artefact.ID(), artefactuc.PageInput{Title: "Nothing"}, "", domain.Origin{})
	assert.ErrorIs(t, err, domain.ErrEmptyFiles)
}

func TestAddPageAccessControl(t *testing.T) {
	f := newPagesFixture(t)
	d := f.singlePage(t)
	f.share(t, d.Artefact.ID(), f.reader, domain.RoleRead)
	f.share(t, d.Artefact.ID(), f.editor, domain.RoleEditor)
	ctx := context.Background()

	_, err := f.app.AddPage(ctx, &domain.Actor{UserID: domain.UserID(domain.NewID())}, d.Artefact.ID(), artefactuc.PageInput{Title: "X", Template: "deck"}, "", domain.Origin{})
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound, "strangers get 404")
	_, err = f.app.AddPage(ctx, f.reader, d.Artefact.ID(), artefactuc.PageInput{Title: "X", Template: "deck"}, "", domain.Origin{})
	assert.ErrorIs(t, err, domain.ErrForbidden)
	_, err = f.app.AddPage(ctx, f.editor, d.Artefact.ID(), artefactuc.PageInput{Title: "Board", Template: "kanban"}, "", domain.Origin{})
	assert.ErrorIs(t, err, domain.ErrDocDBRequired, "only the owner can enable the DocumentDB a template needs")
	_, err = f.app.AddPage(ctx, f.editor, d.Artefact.ID(), artefactuc.PageInput{Title: "X", Template: "deck"}, "", domain.Origin{})
	require.NoError(t, err)
}

func TestDeletePage(t *testing.T) {
	f := newPagesFixture(t)
	d := f.singlePage(t)
	ctx := context.Background()
	_, err := f.app.DeletePage(ctx, f.owner, d.Artefact.ID(), "main", "", domain.Origin{})
	assert.ErrorIs(t, err, domain.ErrLastPage)

	_, err = f.app.AddPage(ctx, f.owner, d.Artefact.ID(), artefactuc.PageInput{Title: "Deck", Template: "deck"}, "", domain.Origin{})
	require.NoError(t, err)
	d3, err := f.app.DeletePage(ctx, f.owner, d.Artefact.ID(), "main", "", domain.Origin{})
	require.NoError(t, err)
	assert.Equal(t, []string{"deck"}, slugs(d3.Pages))
	require.Len(t, d3.Files, 1, "deleting the root page removes every file outside the other pages")
	assert.Equal(t, "pages/deck/deck.html", d3.Files[0].Path)

	_, err = f.app.DeletePage(ctx, f.owner, d.Artefact.ID(), "nope", "", domain.Origin{})
	assert.ErrorIs(t, err, domain.ErrPageNotFound)
}

func TestReorderAndUpdatePages(t *testing.T) {
	f := newPagesFixture(t)
	d := f.singlePage(t)
	ctx := context.Background()
	_, err := f.app.AddPage(ctx, f.owner, d.Artefact.ID(), artefactuc.PageInput{Title: "Deck", Template: "deck"}, "", domain.Origin{})
	require.NoError(t, err)

	_, err = f.app.ReorderPages(ctx, f.owner, d.Artefact.ID(), []string{"deck"}, "", domain.Origin{})
	assert.ErrorIs(t, err, domain.ErrInvalidPageOrder)
	_, err = f.app.ReorderPages(ctx, f.owner, d.Artefact.ID(), []string{"deck", "deck"}, "", domain.Origin{})
	assert.ErrorIs(t, err, domain.ErrInvalidPageOrder)
	r, err := f.app.ReorderPages(ctx, f.owner, d.Artefact.ID(), []string{"deck", "main"}, "", domain.Origin{})
	require.NoError(t, err)
	assert.Equal(t, []string{"deck", "main"}, slugs(r.Pages))

	title := "  Slides  "
	u, err := f.app.UpdatePage(ctx, f.owner, d.Artefact.ID(), "deck", artefactuc.UpdatePageInput{Title: &title})
	require.NoError(t, err)
	assert.Equal(t, "Slides", u.Pages[0].Title)
	missing := "missing.html"
	_, err = f.app.UpdatePage(ctx, f.owner, d.Artefact.ID(), "deck", artefactuc.UpdatePageInput{EntryFile: &missing})
	assert.ErrorIs(t, err, domain.ErrPageEntryMissing)
}

func TestUpdateRootPageIsTransactionalAndUpdatesKindAndEntryFile(t *testing.T) {
	f := newPagesFixture(t)
	d := f.singlePage(t)
	ctx := context.Background()

	// Add a second file and a sub-page whose entry we can make invalid to fail publish pre-tx.
	_, err := f.app.PublishVersion(ctx, f.owner, d.Artefact.ID(), artefactuc.UpdateFilesInput{
		Mode: "patch",
		Files: []domain.ArtefactFile{
			html("doc.html", "<h1>Doc</h1>"),
		},
	})
	require.NoError(t, err)

	// Make a failing UpdatePage call using a root page with an invalid title -> fails inside publish tx or pre-tx without mutating artefact.
	var txCalls int
	artClone := func(a *domain.Artefact) *domain.Artefact {
		c := domain.ReconstituteArtefact(
			a.ID(), a.OwnerID(), a.FolderID(), a.Title(), a.Description(), a.EntryFile(),
			a.CurrentVersion(), a.DBEnabled(), a.DBMaxSizeBytes(), a.PublicAccess(), a.OrgAccess(),
			a.LockVersion(), a.CreatedAt(), a.UpdatedAt(),
		)
		_ = c.SetKind(a.Kind())
		return c
	}
	var updateCalls int
	saved := artClone(f.arts[d.Artefact.ID()])
	failUpdate := errors.New("db write failed")
	artRepo := &artefactrepotest.MockArtefactRepository{
		FindByIDFn: func(_ context.Context, id domain.ArtefactID) (*domain.Artefact, error) {
			return artClone(saved), nil
		},
		UpdateFn: func(_ context.Context, a *domain.Artefact) error {
			updateCalls++
			if failUpdate != nil {
				return failUpdate
			}
			saved = artClone(a)
			return nil
		},
		FindVersionFn: func(_ context.Context, id domain.ArtefactID, n int) (*domain.ArtefactVersion, error) {
			return f.versions[id][n], nil
		},
		CreateVersionFn: func(_ context.Context, v *domain.ArtefactVersion) error {
			return nil
		},
	}
	fileStore := &filestoretest.MockFileStore{
		ListVersionFilesFn: func(_ context.Context, vid domain.VersionID) ([]domain.ArtefactFile, error) {
			return slices.Clone(f.files[vid]), nil
		},
		PutVersionFilesFn: func(context.Context, domain.VersionID, []domain.ArtefactFile) error { return nil },
	}
	repos := &uowtest.MockRepositories{
		ArtefactsFn: func() artefactrepo.ArtefactRepository { return artRepo },
		FilesFn:     func() filestore.FileStore { return fileStore },
		SearchFn:    func() searchrepo.SearchRepository { return acceptingSearch() },
		OriginsFn:   func() originrepo.OriginRepository { return acceptingOrigins() },
	}
	txApp := app.New(app.Deps{
		Artefacts: artRepo,
		Shares: &sharerepotest.MockShareRepository{
			ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return nil, nil },
		},
		Files: fileStore,
		UoW: &uowtest.MockUnitOfWork{DoFn: func(ctx context.Context, fn func(context.Context, uow.Repositories) error) error {
			txCalls++
			return fn(ctx, repos)
		}},
	})

	docKind := domain.KindDocument
	entry := "doc.html"

	// When Update inside publish tx fails, root artefact must remain unchanged and only ONE Update call occurred (inside tx).
	_, err = txApp.UpdatePage(ctx, f.owner, d.Artefact.ID(), "main", artefactuc.UpdatePageInput{
		Kind:      &docKind,
		EntryFile: &entry,
	})
	assert.ErrorIs(t, err, failUpdate)
	assert.Equal(t, 1, txCalls)
	assert.Equal(t, 1, updateCalls, "root page update must happen inside the publish transaction, never before it")
	assert.Equal(t, domain.KindCode, saved.Kind())
	assert.Equal(t, "index.html", saved.EntryFile())

	// Non-owner editor cannot change root kind or entry file.
	f.share(t, d.Artefact.ID(), f.editor, domain.RoleEditor)
	_, err = f.app.UpdatePage(ctx, f.editor, d.Artefact.ID(), "main", artefactuc.UpdatePageInput{
		Kind:      &docKind,
		EntryFile: &entry,
	})
	assert.ErrorIs(t, err, domain.ErrForbidden)

	// Owner update applies kind + entry file atomically inside publish tx.
	failUpdate = nil
	txCalls = 0
	updateCalls = 0
	u, err := txApp.UpdatePage(ctx, f.owner, d.Artefact.ID(), "main", artefactuc.UpdatePageInput{
		Kind:      &docKind,
		EntryFile: &entry,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, txCalls)
	assert.Equal(t, 1, updateCalls, "root kind, entry_file and version bump happen in a single Update inside tx")
	assert.Equal(t, domain.KindDocument, u.Artefact.Kind())
	assert.Equal(t, "doc.html", u.Artefact.EntryFile())
	assert.Equal(t, domain.KindDocument, saved.Kind())
	assert.Equal(t, "doc.html", saved.EntryFile())
}

func TestRollbackRestoresThePageManifest(t *testing.T) {
	f := newPagesFixture(t)
	d := f.singlePage(t)
	ctx := context.Background()
	_, err := f.app.AddPage(ctx, f.owner, d.Artefact.ID(), artefactuc.PageInput{Title: "Deck", Template: "deck"}, "", domain.Origin{})
	require.NoError(t, err)

	r, err := f.app.RollbackVersion(ctx, f.owner, d.Artefact.ID(), 1, "", domain.Origin{})
	require.NoError(t, err)
	assert.Equal(t, []string{"main"}, slugs(r.Pages))
	assert.Empty(t, f.versions[d.Artefact.ID()][3].Pages())
}

func TestPublishWithStaleExpectedVersionFails(t *testing.T) {
	f := newPagesFixture(t)
	d := f.singlePage(t)
	_, err := f.app.PublishVersion(context.Background(), f.owner, d.Artefact.ID(), artefactuc.UpdateFilesInput{
		Mode: "patch", ExpectedVersion: 7, Files: []domain.ArtefactFile{html("index.html", "x")},
	})
	assert.ErrorIs(t, err, domain.ErrStaleVersion)
	_, err = f.app.PublishVersion(context.Background(), f.owner, d.Artefact.ID(), artefactuc.UpdateFilesInput{
		Mode: "merge", Files: []domain.ArtefactFile{html("index.html", "x")},
	})
	assert.ErrorIs(t, err, domain.ErrInvalidPublishMode)
	_, err = f.app.PublishVersion(context.Background(), f.owner, d.Artefact.ID(), artefactuc.UpdateFilesInput{
		Mode: "patch", ExpectedVersion: 1, Files: []domain.ArtefactFile{html("index.html", "x")},
	})
	require.NoError(t, err)
}

func TestPatchPublishThatDropsAPageEntryFails(t *testing.T) {
	f := newPagesFixture(t)
	d := f.singlePage(t)
	ctx := context.Background()
	_, err := f.app.AddPage(ctx, f.owner, d.Artefact.ID(), artefactuc.PageInput{Title: "Deck", Template: "deck"}, "", domain.Origin{})
	require.NoError(t, err)
	_, err = f.app.PublishVersion(ctx, f.owner, d.Artefact.ID(), artefactuc.UpdateFilesInput{
		Mode: "patch", DeletePaths: []string{"pages/deck/deck.html"}, Files: []domain.ArtefactFile{html("index.html", "x")},
	})
	assert.ErrorIs(t, err, domain.ErrPageEntryMissing)
}

func TestGetFileForRenderResolvesPages(t *testing.T) {
	f := newPagesFixture(t)
	d, err := f.app.CreateArtefact(context.Background(), f.owner, artefactuc.CreateArtefactInput{
		Title: "Designs",
		Pages: []artefactuc.PageInput{
			{Slug: "a", Title: "A", Files: []domain.ArtefactFile{html("index.html", "<h1>A</h1>")}},
			{Slug: "b", Title: "B", Files: []domain.ArtefactFile{html("index.html", "<h1>B</h1>"), html("app.js", "1")}},
		},
	})
	require.NoError(t, err)
	ctx := context.Background()
	id := d.Artefact.ID()

	rf, err := f.app.GetFileForRender(ctx, id, "", 0)
	require.NoError(t, err)
	assert.Equal(t, "pages/a/index.html", rf.File.Path, "without root page the first page is served")
	require.NotNil(t, rf.Page)
	assert.Equal(t, "a", rf.Page.Slug)

	for _, p := range []string{"pages/b", "pages/b/", "/pages/b/"} {
		rf, err = f.app.GetFileForRender(ctx, id, p, 0)
		require.NoError(t, err, p)
		assert.Equal(t, "pages/b/index.html", rf.File.Path, p)
		assert.Equal(t, "b--", rf.Page.DataPrefix())
	}

	rf, err = f.app.GetFileForRender(ctx, id, "pages/b/app.js", 0)
	require.NoError(t, err)
	assert.Equal(t, "b", rf.Page.Slug)

	rf, err = f.app.GetFileForRender(ctx, id, "pages/b/settings/42", 0)
	require.NoError(t, err)
	assert.Equal(t, "pages/b/index.html", rf.File.Path, "SPA routes fall back to the entry of their page")

	_, err = f.app.GetFileForRender(ctx, id, "pages/b/missing.js", 0)
	assert.ErrorIs(t, err, domain.ErrFileNotFound)
	_, err = f.app.GetFileForRender(ctx, id, "pages/../etc", 0)
	assert.ErrorIs(t, err, domain.ErrFileNotFound)

	pages, err := f.app.GetPagesForRender(ctx, id, 0)
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, slugs(pages))
	_, err = f.app.GetPagesForRender(ctx, id, 9)
	assert.ErrorIs(t, err, domain.ErrVersionNotFound)

	title, err := f.app.GetTitleForRender(ctx, id, 0)
	require.NoError(t, err)
	assert.Equal(t, "Designs", title)
	title, err = f.app.GetTitleForRender(ctx, id, 1)
	require.NoError(t, err)
	assert.Equal(t, "Designs", title)
	_, err = f.app.GetTitleForRender(ctx, id, 9)
	assert.ErrorIs(t, err, domain.ErrVersionNotFound)
}

func TestOriginsAreOnlyShownToEditorsAndOwners(t *testing.T) {
	f := newPagesFixture(t)
	d := f.singlePage(t)
	f.share(t, d.Artefact.ID(), f.reader, domain.RoleRead)
	f.share(t, d.Artefact.ID(), f.editor, domain.RoleEditor)
	ctx := context.Background()

	got, err := f.app.GetArtefact(ctx, f.reader, d.Artefact.ID(), nil)
	require.NoError(t, err)
	assert.Nil(t, got.Origin)
	versions, err := f.app.ListVersions(ctx, f.reader, d.Artefact.ID())
	require.NoError(t, err)
	assert.Nil(t, versions[0].Origin())
	shared, err := f.app.ListSharedWithMe(ctx, f.reader)
	require.NoError(t, err)
	require.Len(t, shared, 1)
	assert.Nil(t, shared[0].Origin)

	got, err = f.app.GetArtefact(ctx, f.editor, d.Artefact.ID(), nil)
	require.NoError(t, err)
	require.NotNil(t, got.Origin)
	assert.Equal(t, domain.OriginWeb, got.Origin.Source)
	versions, err = f.app.ListVersions(ctx, f.editor, d.Artefact.ID())
	require.NoError(t, err)
	assert.NotNil(t, versions[0].Origin())
}

func TestProjects(t *testing.T) {
	f := newPagesFixture(t)
	ctx := context.Background()
	mk := func(actor *domain.Actor, title, project string) domain.ArtefactID {
		d, err := f.app.CreateArtefact(ctx, actor, artefactuc.CreateArtefactInput{
			Title: title, Files: []domain.ArtefactFile{html("index.html", "x")}, Origin: domain.Origin{Project: project},
		})
		require.NoError(t, err)
		return d.Artefact.ID()
	}
	mk(f.owner, "One", "shop")
	mk(f.owner, "Two", "shop")
	mk(f.owner, "Three", "")
	other := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	editable := mk(other, "Shared edit", "shop")
	readable := mk(other, "Shared read", "secret-project")
	f.share(t, editable, f.owner, domain.RoleEditor)
	f.share(t, readable, f.owner, domain.RoleRead)

	projects, err := f.app.ListProjects(ctx, f.owner)
	require.NoError(t, err)
	assert.Equal(t, []domain.ProjectCount{{Name: "shop", Count: 3}}, projects, "read-only artefacts never reveal their project")

	list, err := f.app.ListByProject(ctx, f.owner, "shop")
	require.NoError(t, err)
	assert.Len(t, list, 3)
	list, err = f.app.ListByProject(ctx, f.owner, "secret-project")
	require.NoError(t, err)
	assert.Empty(t, list)

	one := mk(f.owner, "Four", "")
	renamed := "  billing "
	_, err = f.app.UpdateArtefactMetadata(ctx, f.owner, one, artefactuc.UpdateMetadataInput{Project: &renamed})
	require.NoError(t, err)
	assert.Equal(t, "billing", f.origins[one].Project)
}

func TestAddCommentBindsAnExistingPage(t *testing.T) {
	f := newPagesFixture(t)
	d := f.singlePage(t)
	ctx := context.Background()
	_, err := f.app.AddPage(ctx, f.owner, d.Artefact.ID(), artefactuc.PageInput{Title: "Deck", Template: "deck"}, "", domain.Origin{})
	require.NoError(t, err)

	c, err := f.app.AddComment(ctx, f.owner, d.Artefact.ID(), "nice", "", nil, "deck", nil)
	require.NoError(t, err)
	assert.Equal(t, "deck", c.Page())
	c, err = f.app.AddComment(ctx, f.owner, d.Artefact.ID(), "root", "", nil, "main", nil)
	require.NoError(t, err)
	assert.Empty(t, c.Page(), "the root page is stored as the empty page")
	_, err = f.app.AddComment(ctx, f.owner, d.Artefact.ID(), "x", "", nil, "ghost", nil)
	assert.ErrorIs(t, err, domain.ErrPageNotFound)
}
