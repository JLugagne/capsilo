package app_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore/filestoretest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/examplerepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/examplerepo/examplerepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/folderrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/folderrepo/folderrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/originrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/templaterepo/templaterepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow/uowtest"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/templatefs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type exampleRow struct {
	user       domain.UserID
	key        string
	artefactID domain.ArtefactID
}

type exampleStore struct {
	mu        sync.Mutex
	folders   map[domain.FolderID]*domain.Folder
	artefacts map[domain.ArtefactID]*domain.Artefact
	trashed   map[domain.ArtefactID]bool
	seeds     map[domain.UserID]bool
	examples  []exampleRow
	failTitle string
	disabled  map[string]bool
	custom    []domain.TemplateEntry
	customTpl map[string]domain.Template
	listErr   error
}

func newExampleStore() *exampleStore {
	return &exampleStore{
		folders:   map[domain.FolderID]*domain.Folder{},
		artefacts: map[domain.ArtefactID]*domain.Artefact{},
		trashed:   map[domain.ArtefactID]bool{},
		seeds:     map[domain.UserID]bool{},
		disabled:  map[string]bool{},
		customTpl: map[string]domain.Template{},
	}
}

func (s *exampleStore) foldersOf(owner domain.UserID) []*domain.Folder {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*domain.Folder
	for _, f := range s.folders {
		if f.OwnerID() == owner {
			out = append(out, f)
		}
	}
	return out
}

func (s *exampleStore) artefactsIn(folderID domain.FolderID) []*domain.Artefact {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*domain.Artefact
	for _, a := range s.artefacts {
		if fid := a.FolderID(); fid != nil && *fid == folderID && !s.trashed[a.ID()] {
			out = append(out, a)
		}
	}
	return out
}

func (s *exampleStore) exampleKeys(owner domain.UserID) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, e := range s.examples {
		if e.user == owner {
			out = append(out, e.key)
		}
	}
	return out
}

func (s *exampleStore) folderRepo() folderrepo.FolderRepository {
	return &folderrepotest.MockFolderRepository{
		ListByOwnerFn: func(_ context.Context, owner domain.UserID) ([]*domain.Folder, error) {
			return s.foldersOf(owner), nil
		},
		CreateFn: func(_ context.Context, f *domain.Folder) error {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.folders[f.ID()] = f
			return nil
		},
		FindByIDForOwnerFn: func(_ context.Context, id domain.FolderID, owner domain.UserID) (*domain.Folder, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if f, ok := s.folders[id]; ok && f.OwnerID() == owner {
				return f, nil
			}
			return nil, domain.ErrFolderNotFound
		},
	}
}

func (s *exampleStore) artefactRepo() artefactrepo.ArtefactRepository {
	return &artefactrepotest.MockArtefactRepository{
		CreateFn: func(_ context.Context, a *domain.Artefact) error {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.failTitle != "" && a.Title() == s.failTitle {
				return errors.New("storage unavailable")
			}
			s.artefacts[a.ID()] = a
			return nil
		},
		CreateVersionFn: func(context.Context, *domain.ArtefactVersion) error { return nil },
		UpdateFn:        func(context.Context, *domain.Artefact) error { return nil },
	}
}

func (s *exampleStore) exampleRepo() examplerepo.ExampleRepository {
	return &examplerepotest.MockExampleRepository{
		ClaimSeedFn: func(_ context.Context, user domain.UserID, _ time.Time) (bool, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.seeds[user] {
				return false, nil
			}
			s.seeds[user] = true
			return true, nil
		},
		LockFolderFn: func(context.Context, domain.UserID) error { return nil },
		HasRootExamplesFn: func(_ context.Context, user domain.UserID) (bool, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			for _, e := range s.examples {
				if a, ok := s.artefacts[e.artefactID]; ok && e.user == user && !s.trashed[e.artefactID] && a.FolderID() == nil {
					return true, nil
				}
			}
			return false, nil
		},
		AdoptRootExamplesFn: func(_ context.Context, user domain.UserID, folderID domain.FolderID) (int, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			moved := 0
			for _, e := range s.examples {
				a, ok := s.artefacts[e.artefactID]
				if !ok || e.user != user || s.trashed[e.artefactID] || a.FolderID() != nil {
					continue
				}
				if err := a.UpdateMetadata(a.Title(), a.Description(), &folderID, a.EntryFile(), time.Now()); err != nil {
					return moved, err
				}
				moved++
			}
			return moved, nil
		},
		RecordFn: func(_ context.Context, user domain.UserID, key string, id domain.ArtefactID, _ time.Time) error {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.examples = append(s.examples, exampleRow{user: user, key: key, artefactID: id})
			return nil
		},
		LiveTemplateKeysFn: func(_ context.Context, user domain.UserID) (map[string]bool, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			out := map[string]bool{}
			for _, e := range s.examples {
				if _, ok := s.artefacts[e.artefactID]; ok && e.user == user && !s.trashed[e.artefactID] {
					out[e.key] = true
				}
			}
			return out, nil
		},
	}
}

func (s *exampleStore) newApp(t *testing.T) *app.App {
	t.Helper()
	cat, err := templatefs.Load(fstest.MapFS{
		"alpha/manifest.json": {Data: []byte(`{"label":"Alpha board","description":"a","order":1}`)},
		"alpha/index.html":    {Data: []byte("<h1>{{title}}</h1>")},
		"beta/manifest.json":  {Data: []byte(`{"label":"Beta notes","description":"b","order":2,"db_enabled":true}`)},
		"beta/index.html":     {Data: []byte("<h1>{{title}}</h1>")},
		"gamma/manifest.json": {Data: []byte(`{"label":"Gamma deck","description":"c","order":3}`)},
		"gamma/index.html":    {Data: []byte("<h1>{{title}}</h1>")},
	})
	require.NoError(t, err)
	folders := s.folderRepo()
	artefacts := s.artefactRepo()
	examples := s.exampleRepo()
	files := &filestoretest.MockFileStore{
		PutVersionFilesFn: func(context.Context, domain.VersionID, []domain.ArtefactFile) error { return nil },
	}
	repos := &uowtest.MockRepositories{
		OriginsFn:   func() originrepo.OriginRepository { return acceptingOrigins() },
		FoldersFn:   func() folderrepo.FolderRepository { return folders },
		ArtefactsFn: func() artefactrepo.ArtefactRepository { return artefacts },
		FilesFn:     func() filestore.FileStore { return files },
		SearchFn:    func() searchrepo.SearchRepository { return acceptingSearch() },
		ExamplesFn:  func() examplerepo.ExampleRepository { return examples },
	}
	return app.New(app.Deps{
		Folders:   folders,
		Artefacts: artefacts,
		Files:     files,
		Examples:  examples,
		UoW: &uowtest.MockUnitOfWork{
			DoFn: func(ctx context.Context, fn func(context.Context, uow.Repositories) error) error {
				return fn(ctx, repos)
			},
		},
		Templates: cat,
		TemplateStore: &templaterepotest.MockTemplateRepository{
			DisabledFn: func(context.Context) (map[string]bool, error) {
				s.mu.Lock()
				defer s.mu.Unlock()
				out := map[string]bool{}
				for k, v := range s.disabled {
					out[k] = v
				}
				return out, nil
			},
			ListCustomFn: func(context.Context) ([]domain.TemplateEntry, error) {
				s.mu.Lock()
				defer s.mu.Unlock()
				return s.custom, s.listErr
			},
			GetCustomFn: func(_ context.Context, key string) (domain.Template, error) {
				if tpl, ok := s.customTpl[key]; ok {
					return tpl, nil
				}
				return domain.Template{}, domain.ErrTemplateNotFound
			},
		},
		Now: time.Now,
	})
}

func titles(list []*domain.Artefact) []string {
	out := make([]string, len(list))
	for i, a := range list {
		out[i] = a.Title()
	}
	return out
}

func TestEnsureExamplesSeedsOnceThenDoesNothing(t *testing.T) {
	s := newExampleStore()
	a := s.newApp(t)
	actor := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	ctx := context.Background()

	res, err := a.EnsureExamples(ctx, actor)
	require.NoError(t, err)
	assert.True(t, res.Seeded)
	assert.Equal(t, 3, res.Added)
	assert.Empty(t, res.Failed)

	folders := s.foldersOf(actor.UserID)
	require.Len(t, folders, 1)
	assert.Equal(t, domain.ExamplesFolderName, folders[0].Name())
	assert.Nil(t, folders[0].ParentID())
	assert.Equal(t, folders[0].ID(), res.FolderID)
	arts := s.artefactsIn(folders[0].ID())
	assert.ElementsMatch(t, []string{"Alpha board", "Beta notes", "Gamma deck"}, titles(arts))
	for _, art := range arts {
		assert.Equal(t, actor.UserID, art.OwnerID())
		assert.Equal(t, domain.ExampleDescription(art.Title()), art.Description())
		assert.Equal(t, domain.AccessNone, art.PublicAccess())
		assert.Equal(t, domain.AccessNone, art.OrgAccess())
	}
	assert.Equal(t, []string{"gamma", "beta", "alpha"}, s.exampleKeys(actor.UserID),
		"created in reverse catalogue order so that recency sorts list them in catalogue order")

	again, err := a.EnsureExamples(ctx, actor)
	require.NoError(t, err)
	assert.Equal(t, domain.ExamplesResult{}, again)
	assert.Len(t, s.foldersOf(actor.UserID), 1)
	assert.Len(t, s.artefactsIn(folders[0].ID()), 3)
}

func TestEnsureExamplesSeedsOnceUnderConcurrentFirstCalls(t *testing.T) {
	s := newExampleStore()
	pods := []*app.App{s.newApp(t), s.newApp(t)}
	actor := &domain.Actor{UserID: domain.UserID(domain.NewID())}

	const calls = 8
	results := make([]domain.ExamplesResult, calls)
	errs := make([]error, calls)
	var wg sync.WaitGroup
	for i := range calls {
		wg.Go(func() {
			results[i], errs[i] = pods[i%len(pods)].EnsureExamples(context.Background(), actor)
		})
	}
	wg.Wait()

	seeded := 0
	for i := range calls {
		require.NoError(t, errs[i])
		if results[i].Seeded {
			seeded++
		}
	}
	assert.Equal(t, 1, seeded)
	require.Len(t, s.foldersOf(actor.UserID), 1)
	assert.Len(t, s.exampleKeys(actor.UserID), 3)
}

func TestEnsureExamplesNeverRecreatesADeletedFolder(t *testing.T) {
	s := newExampleStore()
	a := s.newApp(t)
	actor := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	ctx := context.Background()
	res, err := a.EnsureExamples(ctx, actor)
	require.NoError(t, err)
	require.True(t, res.Seeded)

	s.mu.Lock()
	delete(s.folders, res.FolderID)
	for id := range s.artefacts {
		s.trashed[id] = true
	}
	s.mu.Unlock()

	again, err := a.EnsureExamples(ctx, actor)
	require.NoError(t, err)
	assert.False(t, again.Seeded)
	assert.Empty(t, s.foldersOf(actor.UserID))
	assert.Len(t, s.exampleKeys(actor.UserID), 3)
}

func TestAddExamplesReAddsOnlyMissingExamplesInTheExistingFolder(t *testing.T) {
	s := newExampleStore()
	a := s.newApp(t)
	actor := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	ctx := context.Background()
	existing, err := domain.NewFolder(actor.UserID, nil, domain.ExamplesFolderName, time.Now())
	require.NoError(t, err)
	s.folders[existing.ID()] = existing

	res, err := a.EnsureExamples(ctx, actor)
	require.NoError(t, err)
	require.True(t, res.Seeded)
	assert.Equal(t, existing.ID(), res.FolderID, "the root Examples folder is reused")
	require.Len(t, s.foldersOf(actor.UserID), 1)

	s.mu.Lock()
	for _, e := range s.examples {
		if e.key == "beta" {
			s.trashed[e.artefactID] = true
		}
		if e.key == "gamma" {
			delete(s.artefacts, e.artefactID)
		}
	}
	s.mu.Unlock()

	added, err := a.AddExamples(ctx, actor)
	require.NoError(t, err)
	assert.False(t, added.Seeded)
	assert.Equal(t, 2, added.Added)
	assert.Equal(t, existing.ID(), added.FolderID)
	assert.ElementsMatch(t, []string{"Alpha board", "Beta notes", "Gamma deck"}, titles(s.artefactsIn(existing.ID())))
	require.Len(t, s.foldersOf(actor.UserID), 1)

	none, err := a.AddExamples(ctx, actor)
	require.NoError(t, err)
	assert.Equal(t, 0, none.Added, "clicking twice adds nothing")
	assert.Len(t, s.artefactsIn(existing.ID()), 3)
}

func TestAddExamplesCreatesTheFolderWhenItWasDeleted(t *testing.T) {
	s := newExampleStore()
	a := s.newApp(t)
	actor := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	ctx := context.Background()
	res, err := a.EnsureExamples(ctx, actor)
	require.NoError(t, err)

	s.mu.Lock()
	delete(s.folders, res.FolderID)
	for id := range s.artefacts {
		delete(s.artefacts, id)
	}
	s.mu.Unlock()

	added, err := a.AddExamples(ctx, actor)
	require.NoError(t, err)
	assert.Equal(t, 3, added.Added)
	folders := s.foldersOf(actor.UserID)
	require.Len(t, folders, 1)
	assert.Equal(t, domain.ExamplesFolderName, folders[0].Name())
	assert.NotEqual(t, res.FolderID, folders[0].ID())
}

func TestExamplesSkipDisabledAndGalleryTemplatesButIncludeEnabledCustomOnes(t *testing.T) {
	s := newExampleStore()
	s.disabled["beta"] = true
	s.disabled["brand-off"] = true
	files := []domain.ArtefactFile{{Path: "index.html", MIMEType: "text/html", Content: []byte("<h1>{{title}}</h1>")}}
	for _, tpl := range []domain.Template{
		{Key: "brand", Label: "Brand page", Kind: domain.KindCode, EntryFile: "index.html", Order: 10, Scope: domain.TemplateScopeAdmin, Files: files},
		{Key: "brand-off", Label: "Old brand", Kind: domain.KindCode, EntryFile: "index.html", Order: 11, Scope: domain.TemplateScopeAdmin, Files: files},
		{Key: "u-org", Label: "Org gallery", Kind: domain.KindCode, EntryFile: "index.html", Order: domain.UserTemplateOrder, Scope: domain.TemplateScopeOrg, Files: files},
		{Key: "u-grp", Label: "Group gallery", Kind: domain.KindCode, EntryFile: "index.html", Order: domain.UserTemplateOrder, Scope: domain.TemplateScopeGroup, GroupName: "eng", Files: files},
	} {
		s.customTpl[tpl.Key] = tpl
		s.custom = append(s.custom, domain.TemplateEntry{Template: tpl, Enabled: !s.disabled[tpl.Key]})
	}
	a := s.newApp(t)
	actor := &domain.Actor{UserID: domain.UserID(domain.NewID()), Groups: []string{"eng"}}

	res, err := a.EnsureExamples(context.Background(), actor)
	require.NoError(t, err)
	assert.Equal(t, 3, res.Added)
	assert.ElementsMatch(t, []string{"Alpha board", "Gamma deck", "Brand page"}, titles(s.artefactsIn(res.FolderID)))
	assert.ElementsMatch(t, []string{"alpha", "gamma", "brand"}, s.exampleKeys(actor.UserID))
}

func TestOneFailingExampleDoesNotStopTheOthers(t *testing.T) {
	s := newExampleStore()
	s.failTitle = "Beta notes"
	a := s.newApp(t)
	actor := &domain.Actor{UserID: domain.UserID(domain.NewID())}

	res, err := a.EnsureExamples(context.Background(), actor)
	require.NoError(t, err)
	assert.True(t, res.Seeded)
	assert.Equal(t, 2, res.Added)
	assert.Equal(t, []string{"beta"}, res.Failed)
	assert.ElementsMatch(t, []string{"Alpha board", "Gamma deck"}, titles(s.artefactsIn(res.FolderID)))

	s.mu.Lock()
	s.failTitle = ""
	s.mu.Unlock()
	added, err := a.AddExamples(context.Background(), actor)
	require.NoError(t, err)
	assert.Equal(t, 1, added.Added, "the button retries the failed template only")
	assert.Empty(t, added.Failed)
}

func TestExamplesRequireAnActorAndTheBackendWiring(t *testing.T) {
	s := newExampleStore()
	a := s.newApp(t)
	_, err := a.EnsureExamples(context.Background(), nil)
	assert.ErrorIs(t, err, domain.ErrActorRequired)
	_, err = a.AddExamples(context.Background(), &domain.Actor{})
	assert.ErrorIs(t, err, domain.ErrActorRequired)

	frontend := app.New(app.Deps{})
	_, err = frontend.EnsureExamples(context.Background(), &domain.Actor{UserID: domain.UserID(domain.NewID())})
	assert.ErrorIs(t, err, domain.ErrForbidden)
	_, err = frontend.AddExamples(context.Background(), &domain.Actor{UserID: domain.UserID(domain.NewID())})
	assert.ErrorIs(t, err, domain.ErrForbidden)
}

func TestEnsureExamplesKeepsTheSeedWhenTheCatalogueCannotBeLoaded(t *testing.T) {
	s := newExampleStore()
	s.listErr = errors.New("connection reset")
	a := s.newApp(t)
	actor := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	ctx := context.Background()

	_, err := a.EnsureExamples(ctx, actor)
	require.Error(t, err)
	assert.Empty(t, s.foldersOf(actor.UserID), "no empty Examples folder is left behind")

	s.mu.Lock()
	s.listErr = nil
	s.mu.Unlock()
	res, err := a.EnsureExamples(ctx, actor)
	require.NoError(t, err)
	assert.True(t, res.Seeded, "a transient failure does not use up the automatic seeding")
	assert.Equal(t, 3, res.Added)
	assert.Len(t, s.foldersOf(actor.UserID), 1)
}
