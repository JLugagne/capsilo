package app_test

import (
	"context"
	"strings"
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
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo/sharerepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/templaterepo/templaterepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow/uowtest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/templatefs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type storedTemplate struct {
	tpl domain.Template
	pub *domain.TemplatePublication
}

type publishFixture struct {
	app      *app.App
	store    map[string]storedTemplate
	disabled map[string]bool
	src      *domain.Artefact
	owner    *domain.Actor
	editor   *domain.Actor
	member   *domain.Actor
	outsider *domain.Actor
	events   []domain.Event
	clashes  int
	created  []domain.ArtefactFile
}

func newPublishFixture(t *testing.T) *publishFixture {
	t.Helper()
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	cat, err := templatefs.Load(fstest.MapFS{
		"board/manifest.json": {Data: []byte(`{"label":"Board","order":10}`)},
		"board/index.html":    {Data: []byte("<title>{{title}}</title>")},
	})
	require.NoError(t, err)
	fx := &publishFixture{store: map[string]storedTemplate{}, disabled: map[string]bool{}}
	ownerID := domain.UserID(domain.NewID())
	editorID := domain.UserID(domain.NewID())
	fx.owner = &domain.Actor{UserID: ownerID, DisplayName: "Owner", Groups: []string{"design", "admins"}}
	fx.editor = &domain.Actor{UserID: editorID, Groups: []string{"design"}}
	fx.member = &domain.Actor{UserID: domain.UserID(domain.NewID()), Groups: []string{"design"}}
	fx.outsider = &domain.Actor{UserID: domain.UserID(domain.NewID()), Groups: []string{"sales"}}
	fx.src = domain.ReconstituteArtefact(domain.NewArtefactID(), ownerID, nil, `Roadmap <img src=x onerror=alert(1)>`, "Quarterly plan", "index.html", 3, false, 0, domain.AccessNone, domain.AccessNone, 1, now, now)
	version := domain.ReconstituteArtefactVersion(domain.VersionID(domain.NewID()), fx.src.ID(), 3, "v3", ownerID, 10, 2, now)
	shares := []*domain.Share{
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), fx.src.ID(), domain.PrincipalUser, string(editorID), "e", domain.RoleEditor, ownerID, now, now),
	}
	entry := func(st storedTemplate) domain.TemplateEntry {
		e := domain.TemplateEntry{Template: st.tpl, Enabled: !fx.disabled[st.tpl.Key]}
		e.Files = nil
		for _, f := range st.tpl.Files {
			e.Files = append(e.Files, domain.ArtefactFile{Path: f.Path, MIMEType: f.MIMEType, SizeBytes: f.SizeBytes})
			e.SizeBytes += f.SizeBytes
		}
		if st.pub != nil {
			e.CreatedAt = st.pub.PublishedAt
		}
		return e
	}
	store := &templaterepotest.MockTemplateRepository{
		ListCustomFn: func(context.Context) ([]domain.TemplateEntry, error) {
			out := []domain.TemplateEntry{}
			for _, st := range fx.store {
				out = append(out, entry(st))
			}
			return out, nil
		},
		GetCustomFn: func(_ context.Context, key string) (domain.Template, error) {
			st, ok := fx.store[key]
			if !ok {
				return domain.Template{}, domain.ErrTemplateNotFound
			}
			return st.tpl, nil
		},
		CreateCustomFn: func(_ context.Context, tpl domain.Template, _ domain.UserID, _ time.Time) error {
			if _, ok := fx.store[tpl.Key]; ok {
				return domain.ErrTemplateExists
			}
			fx.store[tpl.Key] = storedTemplate{tpl: tpl}
			return nil
		},
		DeleteCustomFn: func(_ context.Context, key string) error {
			delete(fx.store, key)
			return nil
		},
		PublishFn: func(_ context.Context, tpl domain.Template, pub domain.TemplatePublication) error {
			if fx.clashes > 0 {
				fx.clashes--
				return domain.ErrTemplateExists
			}
			fx.store[tpl.Key] = storedTemplate{tpl: tpl, pub: &pub}
			return nil
		},
		ListPublishedFn: func(_ context.Context, source domain.ArtefactID) ([]domain.TemplateEntry, error) {
			out := []domain.TemplateEntry{}
			for _, st := range fx.store {
				if st.pub != nil && st.pub.SourceArtefactID == source {
					out = append(out, entry(st))
				}
			}
			return out, nil
		},
		UnpublishFn: func(_ context.Context, key string, source domain.ArtefactID) error {
			st, ok := fx.store[key]
			if !ok || st.pub == nil || st.pub.SourceArtefactID != source {
				return domain.ErrTemplateNotFound
			}
			delete(fx.store, key)
			return nil
		},
		CountPublishedByFn: func(_ context.Context, owner domain.UserID) (int, error) {
			n := 0
			for _, st := range fx.store {
				if st.pub != nil && st.pub.OwnerID == owner {
					n++
				}
			}
			return n, nil
		},
		DisabledFn: func(context.Context) (map[string]bool, error) { return fx.disabled, nil },
		SetEnabledFn: func(_ context.Context, key string, enabled bool, _ time.Time) error {
			fx.disabled[key] = !enabled
			return nil
		},
	}
	repo := &artefactrepotest.MockArtefactRepository{
		FindByIDFn: func(_ context.Context, id domain.ArtefactID) (*domain.Artefact, error) {
			if id == fx.src.ID() {
				return fx.src, nil
			}
			return nil, domain.ErrArtefactNotFound
		},
		FindVersionFn: func(_ context.Context, id domain.ArtefactID, n int) (*domain.ArtefactVersion, error) {
			require.Equal(t, 3, n, "publishing snapshots the current version")
			return version, nil
		},
		CreateFn:        func(context.Context, *domain.Artefact) error { return nil },
		CreateVersionFn: func(context.Context, *domain.ArtefactVersion) error { return nil },
		UpdateFn:        func(context.Context, *domain.Artefact) error { return nil },
	}
	files := &filestoretest.MockFileStore{
		ListVersionFilesFn: func(context.Context, domain.VersionID) ([]domain.ArtefactFile, error) {
			return []domain.ArtefactFile{
				{Path: "index.html", Content: []byte("<h1>v3</h1>")},
				{Path: "app.js", Content: []byte("console.log(3)")},
			}, nil
		},
		PutVersionFilesFn: func(_ context.Context, _ domain.VersionID, f []domain.ArtefactFile) error {
			fx.created = f
			return nil
		},
	}
	fx.app = app.New(app.Deps{
		Artefacts: repo,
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
		Shares: &sharerepotest.MockShareRepository{
			ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return shares, nil },
		},
		Files: files,
		Events: &eventrepotest.MockEventRepository{
			RecordFn: func(_ context.Context, ev domain.Event) error {
				fx.events = append(fx.events, ev)
				return nil
			},
		},
		Templates:     cat,
		TemplateStore: store,
		FileLimits:    domain.FileLimits{MaxFileSizeBytes: 1 << 10, MaxVersionSizeBytes: 4 << 10},
		Now:           func() time.Time { return now },
	})
	return fx
}

func (fx *publishFixture) listKeys(t *testing.T, actor *domain.Actor) []string {
	t.Helper()
	list, err := fx.app.ListTemplates(context.Background(), actor)
	require.NoError(t, err)
	return keys(list)
}

func TestPublishTemplateToTheOrganisation(t *testing.T) {
	fx := newPublishFixture(t)
	ctx := context.Background()

	e, err := fx.app.PublishTemplate(ctx, fx.owner, fx.src.ID(), artefactuc.PublishTemplateInput{Scope: domain.TemplateScopeOrg})
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(e.Key, "u-"), "user template keys are generated")
	assert.Equal(t, domain.TemplateScopeOrg, e.Scope)
	assert.Equal(t, `Roadmap <img src=x onerror=alert(1)>`, e.Label, "the label defaults to the title, stored as text")
	assert.Equal(t, "Quarterly plan", e.Description)
	assert.Equal(t, domain.UserTemplateOrder, e.Order)
	assert.Len(t, e.Files, 2)
	for _, f := range e.Files {
		assert.Nil(t, f.Content, "entries never carry file content")
	}
	stored := fx.store[e.Key]
	require.NotNil(t, stored.pub)
	assert.Equal(t, fx.src.ID(), stored.pub.SourceArtefactID)
	assert.Equal(t, fx.owner.UserID, stored.pub.OwnerID)

	assert.Contains(t, fx.listKeys(t, fx.outsider), e.Key, "org templates are visible to every user")
	require.Len(t, fx.events, 1)
	assert.Equal(t, domain.EventTemplatePublish, fx.events[0].Action)
	assert.Equal(t, fx.src.ID(), fx.events[0].ArtefactID)
	assert.Equal(t, map[string]string{"template": e.Key, "scope": "org", "version": "3"}, fx.events[0].Details)

	detail, err := fx.app.CreateFromTemplate(ctx, fx.outsider, e.Key, artefactuc.CreateFromTemplateInput{Title: "Mine"})
	require.NoError(t, err, "org templates are usable by every user")
	assert.Equal(t, fx.outsider.UserID, detail.Artefact.OwnerID(), "the copy belongs to its creator")
	require.Len(t, fx.created, 2)
	paths := map[string]string{}
	for _, f := range fx.created {
		paths[f.Path] = string(f.Content)
	}
	assert.Equal(t, "<h1>v3</h1>", paths["index.html"])
}

func TestGroupTemplatesFollowMembershipAtUseTime(t *testing.T) {
	fx := newPublishFixture(t)
	ctx := context.Background()

	e, err := fx.app.PublishTemplate(ctx, fx.owner, fx.src.ID(), artefactuc.PublishTemplateInput{
		Scope: domain.TemplateScopeGroup, GroupName: "design", Label: "Design kit", Description: "For designers",
	})
	require.NoError(t, err)
	assert.Equal(t, "Design kit", e.Label)
	assert.Equal(t, "design", e.GroupName)
	assert.Equal(t, "group", fx.events[0].Details["scope"])
	assert.Equal(t, "design", fx.events[0].Details["group"])

	assert.Contains(t, fx.listKeys(t, fx.member), e.Key)
	assert.NotContains(t, fx.listKeys(t, fx.outsider), e.Key)
	_, err = fx.app.CreateFromTemplate(ctx, fx.outsider, e.Key, artefactuc.CreateFromTemplateInput{Title: "x"})
	assert.ErrorIs(t, err, domain.ErrTemplateNotFound, "non-members cannot use a group template by key")

	left := &domain.Actor{UserID: fx.member.UserID, Groups: nil}
	assert.NotContains(t, fx.listKeys(t, left), e.Key, "leaving the group hides it")
	_, err = fx.app.CreateFromTemplate(ctx, left, e.Key, artefactuc.CreateFromTemplateInput{Title: "x"})
	assert.ErrorIs(t, err, domain.ErrTemplateNotFound)

	require.NoError(t, fx.app.SetTemplateEnabled(ctx, e.Key, false))
	assert.NotContains(t, fx.listKeys(t, fx.member), e.Key, "administrators can disable any template")
}

func TestPublishTemplateRequiresTheOwner(t *testing.T) {
	fx := newPublishFixture(t)
	ctx := context.Background()
	in := artefactuc.PublishTemplateInput{Scope: domain.TemplateScopeOrg}

	_, err := fx.app.PublishTemplate(ctx, fx.outsider, fx.src.ID(), in)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound, "no access answers not found")
	_, err = fx.app.PublishTemplate(ctx, fx.editor, fx.src.ID(), in)
	assert.ErrorIs(t, err, domain.ErrForbidden, "editors cannot publish")
	_, err = fx.app.PublishTemplate(ctx, fx.owner, domain.NewArtefactID(), in)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	_, err = fx.app.PublishTemplate(ctx, nil, fx.src.ID(), in)
	assert.ErrorIs(t, err, domain.ErrActorRequired)

	_, err = fx.app.ListPublishedTemplates(ctx, fx.outsider, fx.src.ID())
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	_, err = fx.app.ListPublishedTemplates(ctx, fx.editor, fx.src.ID())
	assert.ErrorIs(t, err, domain.ErrForbidden)
	assert.Empty(t, fx.store)
	assert.Empty(t, fx.events)
}

func TestPublishTemplateValidatesTheAudience(t *testing.T) {
	fx := newPublishFixture(t)
	ctx := context.Background()
	cases := map[string]struct {
		in   artefactuc.PublishTemplateInput
		want error
	}{
		"admin scope":   {artefactuc.PublishTemplateInput{Scope: domain.TemplateScopeAdmin}, domain.ErrInvalidTemplateScope},
		"no scope":      {artefactuc.PublishTemplateInput{}, domain.ErrInvalidTemplateScope},
		"foreign group": {artefactuc.PublishTemplateInput{Scope: domain.TemplateScopeGroup, GroupName: "sales"}, domain.ErrTemplateGroupNotMember},
		"long label":    {artefactuc.PublishTemplateInput{Scope: domain.TemplateScopeOrg, Label: strings.Repeat("x", 81)}, domain.ErrInvalidTemplate},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := fx.app.PublishTemplate(ctx, fx.owner, fx.src.ID(), tc.in)
			assert.ErrorIs(t, err, tc.want)
		})
	}
	assert.Empty(t, fx.store)
}

func TestPublishTemplateRetriesKeyClashesAndCapsPublications(t *testing.T) {
	fx := newPublishFixture(t)
	ctx := context.Background()
	in := artefactuc.PublishTemplateInput{Scope: domain.TemplateScopeOrg}

	fx.clashes = 2
	_, err := fx.app.PublishTemplate(ctx, fx.owner, fx.src.ID(), in)
	require.NoError(t, err)
	fx.clashes = 3
	_, err = fx.app.PublishTemplate(ctx, fx.owner, fx.src.ID(), in)
	assert.ErrorIs(t, err, domain.ErrTemplateExists)

	for len(fx.store) < domain.MaxPublishedTemplatesPerOwner {
		_, err := fx.app.PublishTemplate(ctx, fx.owner, fx.src.ID(), in)
		require.NoError(t, err)
	}
	_, err = fx.app.PublishTemplate(ctx, fx.owner, fx.src.ID(), in)
	assert.ErrorIs(t, err, domain.ErrTooManyTemplates)
}

func TestUnpublishTemplate(t *testing.T) {
	fx := newPublishFixture(t)
	ctx := context.Background()

	e, err := fx.app.PublishTemplate(ctx, fx.owner, fx.src.ID(), artefactuc.PublishTemplateInput{Scope: domain.TemplateScopeGroup, GroupName: "design"})
	require.NoError(t, err)
	list, err := fx.app.ListPublishedTemplates(ctx, fx.owner, fx.src.ID())
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, e.Key, list[0].Key)

	assert.ErrorIs(t, fx.app.UnpublishTemplate(ctx, fx.editor, fx.src.ID(), e.Key), domain.ErrForbidden)
	assert.ErrorIs(t, fx.app.UnpublishTemplate(ctx, fx.outsider, fx.src.ID(), e.Key), domain.ErrArtefactNotFound)
	assert.ErrorIs(t, fx.app.UnpublishTemplate(ctx, fx.owner, fx.src.ID(), "board"), domain.ErrTemplateNotFound, "built-ins are not publications")
	assert.ErrorIs(t, fx.app.UnpublishTemplate(ctx, fx.owner, fx.src.ID(), "u-ghost"), domain.ErrTemplateNotFound)
	require.Contains(t, fx.store, e.Key)

	require.NoError(t, fx.app.UnpublishTemplate(ctx, fx.owner, fx.src.ID(), e.Key))
	assert.NotContains(t, fx.store, e.Key)
	assert.NotContains(t, fx.listKeys(t, fx.member), e.Key)
	last := fx.events[len(fx.events)-1]
	assert.Equal(t, domain.EventTemplateUnpublish, last.Action)
	assert.Equal(t, map[string]string{"template": e.Key, "scope": "group", "group": "design"}, last.Details)
}

func TestAdminCatalogueRedactsGroupTemplates(t *testing.T) {
	fx := newPublishFixture(t)
	ctx := context.Background()

	grp, err := fx.app.PublishTemplate(ctx, fx.owner, fx.src.ID(), artefactuc.PublishTemplateInput{
		Scope: domain.TemplateScopeGroup, GroupName: "design", Label: "Secret kit", Description: "Hidden",
	})
	require.NoError(t, err)
	org, err := fx.app.PublishTemplate(ctx, fx.owner, fx.src.ID(), artefactuc.PublishTemplateInput{Scope: domain.TemplateScopeOrg, Label: "Org kit"})
	require.NoError(t, err)

	all, err := fx.app.CatalogueEntries(ctx)
	require.NoError(t, err)
	byKey := map[string]domain.TemplateEntry{}
	for _, e := range all {
		byKey[e.Key] = e
	}
	g := byKey[grp.Key]
	assert.Equal(t, domain.TemplateScopeGroup, g.Scope)
	assert.Equal(t, "design", g.GroupName)
	assert.Positive(t, g.SizeBytes)
	assert.Empty(t, g.Label)
	assert.Empty(t, g.Description)
	assert.Empty(t, g.EntryFile)
	assert.Empty(t, g.Files, "administrators never see group template file paths")
	assert.Equal(t, "Org kit", byKey[org.Key].Label, "org templates are listed fully")
	assert.Len(t, byKey[org.Key].Files, 2)

	assert.ErrorIs(t, fx.app.DeleteCustomTemplate(ctx, grp.Key), domain.ErrUserTemplate, "administrators disable user templates, they do not delete them")
	assert.Contains(t, fx.store, grp.Key)
}

func TestAdministratorKeysCannotUseTheUserPrefix(t *testing.T) {
	fx := newPublishFixture(t)
	_, err := fx.app.CreateTemplateFromArchive(context.Background(), fx.owner, artefactuc.TemplateMeta{Key: "u-kanban", Label: "K"},
		zipOf(t, map[string]string{"index.html": "x"}))
	assert.ErrorIs(t, err, domain.ErrReservedTemplateKey)
	e, err := fx.app.CreateTemplateFromArchive(context.Background(), fx.owner, artefactuc.TemplateMeta{Key: "kanban", Label: "K"},
		zipOf(t, map[string]string{"index.html": "x"}))
	require.NoError(t, err)
	assert.Equal(t, domain.TemplateScopeAdmin, e.Scope)
}
