package app_test

import (
	"context"
	"maps"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore/filestoretest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/eventrepo/eventrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/originrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/quotarepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/quotarepo/quotarepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo/sharerepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/templateoriginrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/templateoriginrepo/templateoriginrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/templaterepo/templaterepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow/uowtest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/templatefs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type upgradeWorld struct {
	t         *testing.T
	now       time.Time
	arts      map[domain.ArtefactID]*domain.Artefact
	versions  map[domain.ArtefactID][]*domain.ArtefactVersion
	files     map[domain.VersionID][]domain.ArtefactFile
	shares    map[domain.ArtefactID][]*domain.Share
	origins   map[domain.ArtefactID]map[string]domain.TemplateOrigin
	custom    map[string]domain.Template
	disabled  map[string]bool
	examples  []templateoriginrepo.ExampleWithoutOrigin
	events    []domain.Event
	replaced  []*domain.ArtefactID
	quota     int64
	usedBytes int64
	owner     *domain.Actor
	app       *app.App
}

func newUpgradeWorld(t *testing.T) *upgradeWorld {
	t.Helper()
	w := &upgradeWorld{
		t:        t,
		now:      time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC),
		arts:     map[domain.ArtefactID]*domain.Artefact{},
		versions: map[domain.ArtefactID][]*domain.ArtefactVersion{},
		files:    map[domain.VersionID][]domain.ArtefactFile{},
		shares:   map[domain.ArtefactID][]*domain.Share{},
		origins:  map[domain.ArtefactID]map[string]domain.TemplateOrigin{},
		custom:   map[string]domain.Template{},
		disabled: map[string]bool{},
		owner:    &domain.Actor{UserID: domain.UserID(domain.NewID()), DisplayName: "Owner"},
	}
	w.custom["team"] = domain.Template{
		Key: "team", Label: "Team", Kind: domain.KindCode, EntryFile: "index.html", Scope: domain.TemplateScopeAdmin,
		Files: []domain.ArtefactFile{
			{Path: "index.html", Content: []byte("<title>{{title}}</title><h1>v1</h1>")},
			{Path: "app.js", Content: []byte("console.log('v1')\n")},
			{Path: "style.css", Content: []byte("body{color:red}\n")},
			{Path: "artefact.json", Content: []byte(`{"docdb":{"rules":{"collections":{"cards":"open"}}}}`)},
		},
	}
	cat, err := templatefs.Load(fstest.MapFS{
		"board/manifest.json": {Data: []byte(`{"label":"Board","entry_file":"index.html"}`)},
		"board/index.html":    {Data: []byte("<title>{{title}}</title>")},
	})
	require.NoError(t, err)

	artRepo := &artefactrepotest.MockArtefactRepository{
		CreateFn: func(_ context.Context, a *domain.Artefact) error { w.arts[a.ID()] = a; return nil },
		UpdateFn: func(_ context.Context, a *domain.Artefact) error { w.arts[a.ID()] = a; return nil },
		FindByIDFn: func(_ context.Context, id domain.ArtefactID) (*domain.Artefact, error) {
			if a, ok := w.arts[id]; ok {
				c := *a
				return &c, nil
			}
			return nil, domain.ErrArtefactNotFound
		},
		CreateVersionFn: func(_ context.Context, v *domain.ArtefactVersion) error {
			w.versions[v.ArtefactID()] = append(w.versions[v.ArtefactID()], v)
			return nil
		},
		FindVersionFn: func(_ context.Context, id domain.ArtefactID, n int) (*domain.ArtefactVersion, error) {
			for _, v := range w.versions[id] {
				if v.VersionNum() == n {
					return v, nil
				}
			}
			return nil, domain.ErrVersionNotFound
		},
	}
	fileStore := &filestoretest.MockFileStore{
		PutVersionFilesFn: func(_ context.Context, id domain.VersionID, f []domain.ArtefactFile) error {
			w.files[id] = f
			for _, x := range f {
				w.usedBytes += int64(len(x.Content))
			}
			return nil
		},
		ListVersionFilesFn: func(_ context.Context, id domain.VersionID) ([]domain.ArtefactFile, error) {
			return slices.Clone(w.files[id]), nil
		},
	}
	tplOrigins := &templateoriginrepotest.MockTemplateOriginRepository{
		PutFn: func(_ context.Context, o domain.TemplateOrigin) error {
			if w.origins[o.ArtefactID] == nil {
				w.origins[o.ArtefactID] = map[string]domain.TemplateOrigin{}
			}
			w.origins[o.ArtefactID][o.Page] = o
			return nil
		},
		PutIfAbsentFn: func(_ context.Context, o domain.TemplateOrigin) (bool, error) {
			if _, ok := w.origins[o.ArtefactID][o.Page]; ok {
				return false, nil
			}
			if w.origins[o.ArtefactID] == nil {
				w.origins[o.ArtefactID] = map[string]domain.TemplateOrigin{}
			}
			w.origins[o.ArtefactID][o.Page] = o
			return true, nil
		},
		ListFn: func(_ context.Context, id domain.ArtefactID) ([]domain.TemplateOrigin, error) {
			out := []domain.TemplateOrigin{}
			for _, k := range slices.Sorted(maps.Keys(w.origins[id])) {
				out = append(out, w.origins[id][k])
			}
			return out, nil
		},
		DeleteFn: func(_ context.Context, id domain.ArtefactID, page string) error {
			delete(w.origins[id], page)
			return nil
		},
		CopyFn: func(_ context.Context, from, to domain.ArtefactID, at time.Time) error {
			for _, o := range w.origins[from] {
				o.ArtefactID, o.CreatedAt, o.UpdatedAt = to, at, at
				if w.origins[to] == nil {
					w.origins[to] = map[string]domain.TemplateOrigin{}
				}
				w.origins[to][o.Page] = o
			}
			return nil
		},
		ListExamplesWithoutOriginFn: func(_ context.Context, after domain.ArtefactID, _ int) ([]templateoriginrepo.ExampleWithoutOrigin, error) {
			out := []templateoriginrepo.ExampleWithoutOrigin{}
			for _, e := range w.examples {
				if _, has := w.origins[e.ArtefactID]; !has && e.ArtefactID > after {
					out = append(out, e)
				}
			}
			return out, nil
		},
	}
	tplStore := &templaterepotest.MockTemplateRepository{
		DisabledFn: func(context.Context) (map[string]bool, error) { return maps.Clone(w.disabled), nil },
		ListCustomFn: func(context.Context) ([]domain.TemplateEntry, error) {
			out := []domain.TemplateEntry{}
			for _, k := range slices.Sorted(maps.Keys(w.custom)) {
				out = append(out, domain.TemplateEntry{Template: w.custom[k], Enabled: !w.disabled[k]})
			}
			return out, nil
		},
		GetCustomFn: func(_ context.Context, key string) (domain.Template, error) {
			if t, ok := w.custom[key]; ok {
				return t, nil
			}
			return domain.Template{}, domain.ErrTemplateNotFound
		},
		ReplaceFilesFn: func(_ context.Context, t domain.Template, source *domain.ArtefactID, _ time.Time) error {
			prev, ok := w.custom[t.Key]
			if !ok || (source == nil) == prev.IsUserTemplate() {
				return domain.ErrTemplateNotFound
			}
			w.custom[t.Key] = t
			w.replaced = append(w.replaced, source)
			return nil
		},
		ListPublishedFn: func(_ context.Context, _ domain.ArtefactID) ([]domain.TemplateEntry, error) {
			out := []domain.TemplateEntry{}
			for _, k := range slices.Sorted(maps.Keys(w.custom)) {
				if w.custom[k].IsUserTemplate() {
					out = append(out, domain.TemplateEntry{Template: w.custom[k], Enabled: true})
				}
			}
			return out, nil
		},
	}
	quotas := &quotarepotest.MockQuotaRepository{
		LockOwnerFn: func(context.Context, domain.UserID) error { return nil },
		VisitorFileBytesFn: func(context.Context, []domain.UserID) (map[domain.UserID]int64, error) {
			return map[domain.UserID]int64{}, nil
		},
		FileBytesFn: func(_ context.Context, owners []domain.UserID) (map[domain.UserID]int64, error) {
			return map[domain.UserID]int64{owners[0]: w.usedBytes}, nil
		},
		OverridesFn: func(_ context.Context, users []domain.UserID) (map[domain.UserID]int64, error) {
			return map[domain.UserID]int64{users[0]: w.quota}, nil
		},
	}
	repos := &uowtest.MockRepositories{
		ArtefactsFn:       func() artefactrepo.ArtefactRepository { return artRepo },
		FilesFn:           func() filestore.FileStore { return fileStore },
		SearchFn:          func() searchrepo.SearchRepository { return acceptingSearch() },
		OriginsFn:         func() originrepo.OriginRepository { return acceptingOrigins() },
		QuotasFn:          func() quotarepo.QuotaRepository { return quotas },
		TemplateOriginsFn: func() templateoriginrepo.TemplateOriginRepository { return tplOrigins },
	}
	w.app = app.New(app.Deps{
		Artefacts: artRepo,
		Files:     fileStore,
		Shares: &sharerepotest.MockShareRepository{ListByArtefactFn: func(_ context.Context, id domain.ArtefactID) ([]*domain.Share, error) {
			return w.shares[id], nil
		}},
		UoW: &uowtest.MockUnitOfWork{DoFn: func(ctx context.Context, fn func(context.Context, uow.Repositories) error) error {
			before, arts, versions := w.usedBytes, maps.Clone(w.arts), maps.Clone(w.versions)
			if err := fn(ctx, repos); err != nil {
				w.usedBytes, w.arts, w.versions = before, arts, versions
				return err
			}
			return nil
		}},
		Events: &eventrepotest.MockEventRepository{RecordFn: func(_ context.Context, ev domain.Event) error {
			w.events = append(w.events, ev)
			return nil
		}},
		Templates:       cat,
		TemplateStore:   tplStore,
		TemplateOrigins: tplOrigins,
		Quotas:          quotas,
		Now:             func() time.Time { return w.now },
	})
	return w
}

func (w *upgradeWorld) share(id domain.ArtefactID, role domain.Role) *domain.Actor {
	actor := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	w.shares[id] = append(w.shares[id], domain.ReconstituteShare(domain.ShareID(domain.NewID()), id, domain.PrincipalUser, string(actor.UserID), "x", role, w.owner.UserID, w.now, w.now))
	return actor
}

func (w *upgradeWorld) currentFiles(id domain.ArtefactID) map[string]string {
	art := w.arts[id]
	for _, v := range w.versions[id] {
		if v.VersionNum() == art.CurrentVersion() {
			out := map[string]string{}
			for _, f := range w.files[v.ID()] {
				out[f.Path] = string(f.Content)
			}
			return out
		}
	}
	w.t.Fatalf("no current version for %s", id)
	return nil
}

func (w *upgradeWorld) createTeam(title string) *artefactuc.ArtefactDetail {
	w.t.Helper()
	d, err := w.app.CreateFromTemplate(context.Background(), w.owner, "team", artefactuc.CreateFromTemplateInput{Title: title})
	require.NoError(w.t, err)
	return d
}

func (w *upgradeWorld) editFile(id domain.ArtefactID, path, content string) {
	w.t.Helper()
	_, err := w.app.PublishVersion(context.Background(), w.owner, id, artefactuc.UpdateFilesInput{
		Mode: "patch", Files: []domain.ArtefactFile{{Path: path, Content: []byte(content)}},
	})
	require.NoError(w.t, err)
}

func (w *upgradeWorld) setTemplateFile(key, path, content string) {
	tpl := w.custom[key]
	files := slices.Clone(tpl.Files)
	i := slices.IndexFunc(files, func(f domain.ArtefactFile) bool { return f.Path == path })
	if i < 0 {
		files = append(files, domain.ArtefactFile{Path: path, Content: []byte(content)})
	} else {
		files[i] = domain.ArtefactFile{Path: path, Content: []byte(content)}
	}
	tpl.Files = files
	w.custom[key] = tpl
}

func TestCreateFromTemplateRecordsTheRenderedBase(t *testing.T) {
	w := newUpgradeWorld(t)
	d := w.createTeam("R&D <board>")
	o, ok := w.origins[d.Artefact.ID()][""]
	require.True(t, ok)
	assert.Equal(t, "team", o.TemplateKey)
	assert.Equal(t, "R&D <board>", o.TitleUsed)
	assert.Equal(t, domain.ContentSHA256([]byte("<title>R&amp;D &lt;board&gt;</title><h1>v1</h1>")), o.BaseFiles["index.html"])
	assert.Len(t, o.BaseFiles, 4)
	assert.Equal(t, domain.TemplateRevision(o.BaseFiles), o.BaseRevision)

	report, err := w.app.CheckTemplateUpdate(context.Background(), w.owner, d.Artefact.ID())
	require.NoError(t, err)
	assert.False(t, report.Available)
	require.Len(t, report.Pages, 1)
	assert.Equal(t, domain.TemplateUpToDate, report.Pages[0].Status)
	assert.Equal(t, "Team", report.Pages[0].TemplateLabel)

	plain, err := w.app.CreateArtefact(context.Background(), w.owner, artefactuc.CreateArtefactInput{
		Title: "Plain", Files: []domain.ArtefactFile{{Path: "index.html", Content: []byte("x")}},
	})
	require.NoError(t, err)
	assert.Empty(t, w.origins[plain.Artefact.ID()], "artefacts not made from a template get no origin")
	report, err = w.app.CheckTemplateUpdate(context.Background(), w.owner, plain.Artefact.ID())
	require.NoError(t, err)
	assert.Empty(t, report.Pages)
}

func TestTemplateOriginsOfPagesAndForks(t *testing.T) {
	w := newUpgradeWorld(t)
	ctx := context.Background()
	d, err := w.app.CreateArtefact(ctx, w.owner, artefactuc.CreateArtefactInput{
		Title: "Designs",
		Pages: []artefactuc.PageInput{{Title: "Design A", Template: "team"}, {Title: "Design B", Files: []domain.ArtefactFile{{Path: "index.html", Content: []byte("b")}}}},
	})
	require.NoError(t, err)
	id := d.Artefact.ID()
	assert.Equal(t, []string{"design-a"}, slices.Sorted(maps.Keys(w.origins[id])), "only template pages get an origin")
	assert.Equal(t, "Design A", w.origins[id]["design-a"].TitleUsed)
	assert.Contains(t, w.origins[id]["design-a"].BaseFiles, "index.html", "base paths are relative to the page directory")

	_, err = w.app.AddPage(ctx, w.owner, id, artefactuc.PageInput{Title: "Board", Template: "board"}, "", domain.Origin{})
	require.NoError(t, err)
	assert.Equal(t, "board", w.origins[id]["board"].TemplateKey)

	_, err = w.app.DeletePage(ctx, w.owner, id, "board", "", domain.Origin{})
	require.NoError(t, err)
	assert.Contains(t, w.origins[id], "board", "a rollback may bring the page back: its origin stays")
	report, err := w.app.CheckTemplateUpdate(ctx, w.owner, id)
	require.NoError(t, err)
	assert.Len(t, report.Pages, 1, "origins of deleted pages are not reported")

	_, err = w.app.AddPage(ctx, w.owner, id, artefactuc.PageInput{Title: "Board", Slug: "board", Files: []domain.ArtefactFile{{Path: "index.html", Content: []byte("own")}}}, "", domain.Origin{})
	require.NoError(t, err)
	assert.NotContains(t, w.origins[id], "board", "a page re-added from files forgets the stale origin")

	fork, err := w.app.ForkArtefact(ctx, w.owner, id, artefactuc.ForkInput{})
	require.NoError(t, err)
	assert.Equal(t, w.origins[id]["design-a"].BaseRevision, w.origins[fork.Artefact.ID()]["design-a"].BaseRevision, "forks copy the origins of their source")
}

func TestApplyTemplateUpdateMergesIntoOneNewVersion(t *testing.T) {
	w := newUpgradeWorld(t)
	ctx := context.Background()
	d := w.createTeam("Sprint")
	id := d.Artefact.ID()
	w.editFile(id, "app.js", "console.log('mine')\n")
	w.editFile(id, "notes.md", "my notes")

	w.setTemplateFile("team", "app.js", "console.log('v2')\n")
	w.setTemplateFile("team", "style.css", "body{color:blue}\n")
	w.setTemplateFile("team", "help.html", "<p>help {{title}}</p>")
	w.setTemplateFile("team", "artefact.json", `{"docdb":{"rules":{"collections":{"cards":"append_only","votes":"open"}}}}`)

	report, err := w.app.CheckTemplateUpdate(ctx, w.owner, id)
	require.NoError(t, err)
	require.True(t, report.Available)
	assert.Equal(t, 3, report.Version)
	page := report.Pages[0]
	assert.Equal(t, domain.TemplateUpdateAvailable, page.Status)
	assert.Equal(t, []string{"help.html"}, page.Added)
	assert.Equal(t, []string{"style.css"}, page.Replaced)
	assert.Equal(t, []string{"votes"}, page.RulesAdded)
	require.Len(t, page.Conflicts, 1)
	assert.Equal(t, "app.js", page.Conflicts[0].Path)
	assert.Equal(t, domain.ConflictBothChanged, page.Conflicts[0].Kind)
	assert.Equal(t, 1, page.Conflicts[0].Diff.Additions)

	editor := w.share(id, domain.RoleEditor)
	detail, err := w.app.ApplyTemplateUpdate(ctx, editor, id, artefactuc.TemplateUpgradeInput{ExpectedVersion: 3})
	require.NoError(t, err)
	assert.Equal(t, 4, detail.Version.VersionNum(), "one new version")
	assert.Equal(t, domain.OriginTemplateUpgrade, detail.Version.Origin().Source)
	got := w.currentFiles(id)
	assert.Equal(t, "console.log('mine')\n", got["app.js"], "conflicts keep mine by default")
	assert.Equal(t, "body{color:blue}\n", got["style.css"])
	assert.Equal(t, "<p>help Sprint</p>", got["help.html"], "added files are rendered with the recorded title")
	assert.Equal(t, "my notes", got["notes.md"])
	assert.Contains(t, got["artefact.json"], `"cards": "open"`, "existing rules are kept")
	assert.Contains(t, got["artefact.json"], `"votes": "open"`)

	last := w.events[len(w.events)-1]
	assert.Equal(t, domain.EventTemplateUpgrade, last.Action)
	assert.Equal(t, map[string]string{
		"version": "4", "template": "team", "added": "1", "replaced": "1", "removed": "0",
		"rules_added": "1", "conflicts": "1", "kept": "1",
	}, last.Details)

	report, err = w.app.CheckTemplateUpdate(ctx, w.owner, id)
	require.NoError(t, err)
	assert.False(t, report.Available, "files kept as mine are not flagged again until the template changes")
	assert.Equal(t, domain.TemplateUpToDate, report.Pages[0].Status)

	_, err = w.app.ApplyTemplateUpdate(ctx, w.owner, id, artefactuc.TemplateUpgradeInput{ExpectedVersion: 4})
	assert.ErrorIs(t, err, domain.ErrNoTemplateUpdate)

	w.setTemplateFile("team", "app.js", "console.log('v3')\n")
	report, err = w.app.CheckTemplateUpdate(ctx, w.owner, id)
	require.NoError(t, err)
	require.True(t, report.Available)
	require.Len(t, report.Pages[0].Conflicts, 1, "a later template change flags the kept file again")
	_, err = w.app.ApplyTemplateUpdate(ctx, w.owner, id, artefactuc.TemplateUpgradeInput{
		ExpectedVersion: 4,
		Resolutions:     map[string]map[string]domain.TemplateResolution{"": {"app.js": domain.ResolveTemplate}},
	})
	require.NoError(t, err)
	assert.Equal(t, "console.log('v3')\n", w.currentFiles(id)["app.js"], "a template resolution takes the template file")
}

func TestApplyTemplateUpdateRefusals(t *testing.T) {
	w := newUpgradeWorld(t)
	ctx := context.Background()
	id := w.createTeam("Sprint").Artefact.ID()
	w.editFile(id, "app.js", "mine")
	w.setTemplateFile("team", "app.js", "v2")
	w.setTemplateFile("team", "style.css", "v2")

	stranger := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	_, err := w.app.CheckTemplateUpdate(ctx, stranger, id)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	_, err = w.app.ApplyTemplateUpdate(ctx, stranger, id, artefactuc.TemplateUpgradeInput{ExpectedVersion: 2})
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	for _, role := range []domain.Role{domain.RoleRead, domain.RoleContribute} {
		actor := w.share(id, role)
		_, err = w.app.CheckTemplateUpdate(ctx, actor, id)
		assert.ErrorIs(t, err, domain.ErrForbidden, role)
		_, err = w.app.ApplyTemplateUpdate(ctx, actor, id, artefactuc.TemplateUpgradeInput{ExpectedVersion: 2})
		assert.ErrorIs(t, err, domain.ErrForbidden, role)
	}

	_, err = w.app.ApplyTemplateUpdate(ctx, w.owner, id, artefactuc.TemplateUpgradeInput{})
	assert.ErrorIs(t, err, domain.ErrExpectedVersionRequired)
	_, err = w.app.ApplyTemplateUpdate(ctx, w.owner, id, artefactuc.TemplateUpgradeInput{ExpectedVersion: 1})
	assert.ErrorIs(t, err, domain.ErrStaleVersion)
	for name, res := range map[string]map[string]map[string]domain.TemplateResolution{
		"replaced file": {"": {"style.css": domain.ResolveMine}},
		"unknown page":  {"other": {"app.js": domain.ResolveMine}},
		"bad value":     {"": {"app.js": "both"}},
	} {
		_, err = w.app.ApplyTemplateUpdate(ctx, w.owner, id, artefactuc.TemplateUpgradeInput{ExpectedVersion: 2, Resolutions: res})
		assert.ErrorIs(t, err, domain.ErrInvalidTemplateResolution, name)
	}

	w.quota = w.usedBytes + 1
	_, err = w.app.ApplyTemplateUpdate(ctx, w.owner, id, artefactuc.TemplateUpgradeInput{ExpectedVersion: 2})
	assert.ErrorIs(t, err, domain.ErrStorageQuotaExceeded)
	assert.Equal(t, 2, w.arts[id].CurrentVersion())
	w.quota = 0

	w.disabled["team"] = true
	report, err := w.app.CheckTemplateUpdate(ctx, w.owner, id)
	require.NoError(t, err)
	assert.False(t, report.Available)
	assert.Equal(t, domain.TemplateUnavailable, report.Pages[0].Status)
	assert.Empty(t, report.Pages[0].Conflicts, "nothing is offered from an unavailable template")
	_, err = w.app.ApplyTemplateUpdate(ctx, w.owner, id, artefactuc.TemplateUpgradeInput{ExpectedVersion: 2})
	assert.ErrorIs(t, err, domain.ErrNoTemplateUpdate)

	delete(w.disabled, "team")
	tpl := w.custom["team"]
	tpl.Scope, tpl.GroupName = domain.TemplateScopeGroup, "design"
	w.custom["team"] = tpl
	report, err = w.app.CheckTemplateUpdate(ctx, w.owner, id)
	require.NoError(t, err)
	assert.Equal(t, domain.TemplateUnavailable, report.Pages[0].Status, "group templates are only offered to current members")
	member := &domain.Actor{UserID: w.owner.UserID, Groups: []string{"design"}}
	report, err = w.app.CheckTemplateUpdate(ctx, member, id)
	require.NoError(t, err)
	assert.True(t, report.Available)
}

func TestApplyTemplateUpdateWithoutFileChangesOnlyMovesTheBase(t *testing.T) {
	w := newUpgradeWorld(t)
	ctx := context.Background()
	id := w.createTeam("Sprint").Artefact.ID()
	w.editFile(id, "app.js", "same")
	w.setTemplateFile("team", "app.js", "same")
	report, err := w.app.CheckTemplateUpdate(ctx, w.owner, id)
	require.NoError(t, err)
	require.True(t, report.Available)
	d, err := w.app.ApplyTemplateUpdate(ctx, w.owner, id, artefactuc.TemplateUpgradeInput{ExpectedVersion: 2})
	require.NoError(t, err)
	assert.Equal(t, 2, d.Version.VersionNum(), "no version is published when no file changes")
	report, err = w.app.CheckTemplateUpdate(ctx, w.owner, id)
	require.NoError(t, err)
	assert.False(t, report.Available)
}

func TestBackfillExampleTemplateOrigins(t *testing.T) {
	w := newUpgradeWorld(t)
	ctx := context.Background()
	d, err := w.app.CreateArtefact(ctx, w.owner, artefactuc.CreateArtefactInput{
		Title: "Renamed later",
		Files: []domain.ArtefactFile{
			{Path: "index.html", Content: []byte("<title>Team &amp; co</title><h1>v1</h1>")},
			{Path: "app.js", Content: []byte("console.log('v1')\n")},
		},
	})
	require.NoError(t, err)
	gone := domain.NewArtefactID()
	w.examples = []templateoriginrepo.ExampleWithoutOrigin{{ArtefactID: d.Artefact.ID(), TemplateKey: "team"}, {ArtefactID: gone, TemplateKey: "team"}}

	n, err := w.app.BackfillExampleTemplateOrigins(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, n, "unreadable examples are skipped")
	o := w.origins[d.Artefact.ID()][""]
	assert.Equal(t, "Team & co", o.TitleUsed, "the title comes from the <title> element of version 1")
	assert.Equal(t, []string{"app.js", "index.html"}, slices.Sorted(maps.Keys(o.BaseFiles)))

	n, err = w.app.BackfillExampleTemplateOrigins(ctx)
	require.NoError(t, err)
	assert.Zero(t, n, "the backfill is idempotent")

	report, err := w.app.CheckTemplateUpdate(ctx, w.owner, d.Artefact.ID())
	require.NoError(t, err)
	require.Len(t, report.Pages, 1)
	assert.Equal(t, []string{"artefact.json", "style.css"}, report.Pages[0].Added)
	assert.Empty(t, report.Pages[0].Replaced, "files equal to the rendering at creation are untouched")
}

func TestReplaceAdminTemplateFiles(t *testing.T) {
	w := newUpgradeWorld(t)
	ctx := context.Background()
	admin := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	_, err := w.app.ReplaceTemplateFilesFromArchive(ctx, admin, "board", []byte("zip"))
	assert.ErrorIs(t, err, domain.ErrBuiltinTemplateFiles)
	_, err = w.app.ReplaceTemplateFilesFromArchive(ctx, admin, "ghost", []byte("zip"))
	assert.ErrorIs(t, err, domain.ErrTemplateNotFound)
	w.custom["u-abc"] = domain.Template{Key: "u-abc", Label: "U", Scope: domain.TemplateScopeOrg}
	_, err = w.app.ReplaceTemplateFilesFromArchive(ctx, admin, "u-abc", []byte("zip"))
	assert.ErrorIs(t, err, domain.ErrUserTemplate)
	_, err = w.app.ReplaceTemplateFilesFromArchive(ctx, admin, "team", []byte("not a zip"))
	assert.ErrorIs(t, err, domain.ErrInvalidArchive)

	src, err := w.app.CreateArtefact(ctx, w.owner, artefactuc.CreateArtefactInput{
		Title: "Src", EntryFile: "main.html", Files: []domain.ArtefactFile{{Path: "main.html", Content: []byte("<h1>{{title}} v2</h1>")}},
	})
	require.NoError(t, err)
	_, err = w.app.ReplaceTemplateFilesFromArtefact(ctx, admin, "team", src.Artefact.ID())
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound, "admins only reach what they were granted")
	reader := w.share(src.Artefact.ID(), domain.RoleRead)
	_, err = w.app.ReplaceTemplateFilesFromArtefact(ctx, reader, "team", src.Artefact.ID())
	assert.ErrorIs(t, err, domain.ErrForbidden)
	editor := w.share(src.Artefact.ID(), domain.RoleEditor)
	e, err := w.app.ReplaceTemplateFilesFromArtefact(ctx, editor, "team", src.Artefact.ID())
	require.NoError(t, err)
	assert.Equal(t, "team", e.Key)
	assert.Equal(t, "Team", e.Label, "metadata is kept")
	assert.Equal(t, "main.html", w.custom["team"].EntryFile)
	assert.Nil(t, w.replaced[0], "administrator templates are replaced without a source")
}

func TestUpdatePublishedTemplate(t *testing.T) {
	w := newUpgradeWorld(t)
	ctx := context.Background()
	src, err := w.app.CreateArtefact(ctx, w.owner, artefactuc.CreateArtefactInput{
		Title: "Kit", Files: []domain.ArtefactFile{{Path: "index.html", Content: []byte("v1")}},
	})
	require.NoError(t, err)
	id := src.Artefact.ID()
	w.custom["u-kit"] = domain.Template{Key: "u-kit", Label: "Kit", Kind: domain.KindCode, EntryFile: "index.html", Scope: domain.TemplateScopeGroup, GroupName: "design",
		Files: []domain.ArtefactFile{{Path: "index.html", Content: []byte("v1")}}}
	w.editFile(id, "index.html", "v2")

	editor := w.share(id, domain.RoleEditor)
	_, err = w.app.UpdatePublishedTemplate(ctx, editor, id, "u-kit")
	assert.ErrorIs(t, err, domain.ErrForbidden)
	_, err = w.app.UpdatePublishedTemplate(ctx, w.owner, id, "team")
	assert.ErrorIs(t, err, domain.ErrTemplateNotFound, "only templates published from the artefact")
	_, err = w.app.UpdatePublishedTemplate(ctx, w.owner, id, "u-kit")
	assert.ErrorIs(t, err, domain.ErrTemplateGroupNotMember, "group membership is checked again")

	member := &domain.Actor{UserID: w.owner.UserID, Groups: []string{"design"}}
	e, err := w.app.UpdatePublishedTemplate(ctx, member, id, "u-kit")
	require.NoError(t, err)
	assert.Equal(t, "u-kit", e.Key)
	assert.True(t, e.UpdatedAt.Equal(w.now), "the update is dated")
	assert.True(t, e.CreatedAt.IsZero(), "the publication date comes from the listing, untouched")
	assert.Equal(t, "v2", string(w.custom["u-kit"].Files[0].Content))
	require.NotNil(t, w.replaced[0])
	assert.Equal(t, id, *w.replaced[0])
	last := w.events[len(w.events)-1]
	assert.Equal(t, domain.EventTemplateUpdate, last.Action)
	assert.Equal(t, "u-kit", last.Details["template"])
	assert.Equal(t, "2", last.Details["version"])
}

func TestApplyTemplateUpdateKeepsTheEntryFileTheDefaultRuleAndTheDocumentDB(t *testing.T) {
	w := newUpgradeWorld(t)
	ctx := context.Background()
	id := w.createTeam("Sprint").Artefact.ID()
	tpl := w.custom["team"]
	tpl.Files = slices.DeleteFunc(slices.Clone(tpl.Files), func(f domain.ArtefactFile) bool { return f.Path == "index.html" })
	tpl.EntryFile, tpl.DBEnabled = "main.html", true
	w.custom["team"] = tpl
	w.setTemplateFile("team", "main.html", "<title>{{title}}</title><h1>v2</h1>")
	w.setTemplateFile("team", "artefact.json", `{"docdb":{"rules":{"default":"open","collections":{"cards":"open"}}}}`)

	report, err := w.app.CheckTemplateUpdate(ctx, w.owner, id)
	require.NoError(t, err)
	require.True(t, report.Available)
	page := report.Pages[0]
	assert.Equal(t, []string{"main.html"}, page.Added)
	assert.Empty(t, page.Removed)
	require.Len(t, page.Conflicts, 1)
	assert.Equal(t, domain.ConflictEntryFileRemoved, page.Conflicts[0].Kind)
	assert.Equal(t, "index.html", page.Conflicts[0].Path)
	require.NotNil(t, page.DefaultRule)
	assert.Equal(t, domain.TemplateDefaultRule{Current: "owner_write", Template: "open"}, *page.DefaultRule)
	assert.True(t, page.DBExpected, "the template expects a DocumentDB this artefact does not have")

	_, err = w.app.ApplyTemplateUpdate(ctx, w.owner, id, artefactuc.TemplateUpgradeInput{
		ExpectedVersion: 1, Resolutions: map[string]map[string]domain.TemplateResolution{"": {"index.html": domain.ResolveTemplate}},
	})
	assert.ErrorIs(t, err, domain.ErrInvalidTemplateResolution, "the entry file cannot be removed")

	d, err := w.app.ApplyTemplateUpdate(ctx, w.owner, id, artefactuc.TemplateUpgradeInput{ExpectedVersion: 1})
	require.NoError(t, err)
	assert.Equal(t, "index.html", d.Artefact.EntryFile(), "the artefact keeps its entry file")
	assert.False(t, d.Artefact.DBEnabled(), "an upgrade never enables the DocumentDB")
	got := w.currentFiles(id)
	assert.Equal(t, "<title>Sprint</title><h1>v1</h1>", got["index.html"])
	assert.Equal(t, "<title>Sprint</title><h1>v2</h1>", got["main.html"])
	assert.NotContains(t, got["artefact.json"], `"default"`, "the default policy is never changed")
	assert.Equal(t, "1", w.events[len(w.events)-1].Details["kept"])

	report, err = w.app.CheckTemplateUpdate(ctx, w.owner, id)
	require.NoError(t, err)
	assert.False(t, report.Available, "the kept entry file is not flagged again")
}
