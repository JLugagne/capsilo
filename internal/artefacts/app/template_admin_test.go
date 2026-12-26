package app_test

import (
	"bytes"
	"context"
	"testing"
	"testing/fstest"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore/filestoretest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo/sharerepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/templaterepo/templaterepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/templatefs"
	"github.com/JLugagne/capsilo/internal/pkg/zipbundle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type templateFixture struct {
	app      *app.App
	custom   map[string]domain.Template
	disabled map[string]bool
	src      *domain.Artefact
	owner    *domain.Actor
	reader   *domain.Actor
	stranger *domain.Actor
}

func newTemplateFixture(t *testing.T) *templateFixture {
	t.Helper()
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	cat, err := templatefs.Load(fstest.MapFS{
		"board/manifest.json": {Data: []byte(`{"label":"Board","order":10}`)},
		"board/index.html":    {Data: []byte("<title>{{title}}</title>")},
	})
	require.NoError(t, err)
	fx := &templateFixture{custom: map[string]domain.Template{}, disabled: map[string]bool{}}
	ownerID := domain.UserID(domain.NewID())
	readerID := domain.UserID(domain.NewID())
	fx.owner = &domain.Actor{UserID: ownerID}
	fx.reader = &domain.Actor{UserID: readerID}
	fx.stranger = &domain.Actor{UserID: domain.UserID(domain.NewID())}
	fx.src = domain.ReconstituteArtefact(domain.NewArtefactID(), ownerID, nil, "Deck", "", "slides.html", 2, true, 1<<20, domain.AccessNone, domain.AccessNone, 1, now, now)
	_ = fx.src.SetKind(domain.KindPresentation)
	version := domain.ReconstituteArtefactVersion(domain.VersionID(domain.NewID()), fx.src.ID(), 2, "v2", ownerID, 10, 1, now)
	shares := []*domain.Share{
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), fx.src.ID(), domain.PrincipalUser, string(readerID), "r", domain.RoleRead, ownerID, now, now),
	}
	store := &templaterepotest.MockTemplateRepository{
		ListCustomFn: func(context.Context) ([]domain.TemplateEntry, error) {
			out := []domain.TemplateEntry{}
			for _, tpl := range fx.custom {
				out = append(out, domain.TemplateEntry{Template: tpl, Enabled: !fx.disabled[tpl.Key]})
			}
			return out, nil
		},
		GetCustomFn: func(_ context.Context, key string) (domain.Template, error) {
			tpl, ok := fx.custom[key]
			if !ok {
				return domain.Template{}, domain.ErrTemplateNotFound
			}
			return tpl, nil
		},
		CreateCustomFn: func(_ context.Context, tpl domain.Template, by domain.UserID, at time.Time) error {
			if _, ok := fx.custom[tpl.Key]; ok {
				return domain.ErrTemplateExists
			}
			fx.custom[tpl.Key] = tpl
			return nil
		},
		DeleteCustomFn: func(_ context.Context, key string) error {
			if _, ok := fx.custom[key]; !ok {
				return domain.ErrTemplateNotFound
			}
			delete(fx.custom, key)
			return nil
		},
		DisabledFn: func(context.Context) (map[string]bool, error) { return fx.disabled, nil },
		SetEnabledFn: func(_ context.Context, key string, enabled bool, _ time.Time) error {
			fx.disabled[key] = !enabled
			return nil
		},
	}
	fx.app = app.New(app.Deps{
		Artefacts: &artefactrepotest.MockArtefactRepository{
			FindByIDFn: func(_ context.Context, id domain.ArtefactID) (*domain.Artefact, error) {
				if id == fx.src.ID() {
					return fx.src, nil
				}
				return nil, domain.ErrArtefactNotFound
			},
			FindVersionFn: func(_ context.Context, id domain.ArtefactID, n int) (*domain.ArtefactVersion, error) {
				require.Equal(t, 2, n)
				return version, nil
			},
		},
		Shares: &sharerepotest.MockShareRepository{
			ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return shares, nil },
		},
		Files: &filestoretest.MockFileStore{
			ListVersionFilesFn: func(context.Context, domain.VersionID) ([]domain.ArtefactFile, error) {
				return []domain.ArtefactFile{{Path: "slides.html", Content: []byte("<!doctype html>")}}, nil
			},
		},
		Templates:     cat,
		TemplateStore: store,
		FileLimits:    domain.FileLimits{MaxFileSizeBytes: 1 << 10, MaxVersionSizeBytes: 4 << 10},
		Now:           func() time.Time { return now },
	})
	return fx
}

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var in []zipbundle.File
	for p, c := range files {
		in = append(in, zipbundle.File{Path: p, Content: []byte(c)})
	}
	var buf bytes.Buffer
	require.NoError(t, zipbundle.Write(&buf, in, time.Now()))
	return buf.Bytes()
}

func keys(list []domain.Template) []string {
	out := make([]string, len(list))
	for i, t := range list {
		out[i] = t.Key
	}
	return out
}

func TestCustomTemplateFromArchiveJoinsTheCatalogue(t *testing.T) {
	fx := newTemplateFixture(t)
	ctx := context.Background()

	e, err := fx.app.CreateTemplateFromArchive(ctx, fx.stranger, artefactuc.TemplateMeta{
		Key: "kanban", Label: " Kanban ", Kind: domain.KindCode, Order: 1,
	}, zipOf(t, map[string]string{"index.html": "<h1>{{title}}</h1>", "app.js": "1"}))
	require.NoError(t, err)
	assert.Equal(t, "Kanban", e.Label)
	assert.True(t, e.Enabled)
	assert.False(t, e.Builtin)
	assert.Len(t, e.Files, 2)
	for _, f := range e.Files {
		assert.Nil(t, f.Content, "entries never carry file content")
	}

	list, err := fx.app.ListTemplates(ctx, fx.reader)
	require.NoError(t, err)
	assert.Equal(t, []string{"kanban", "board"}, keys(list), "sorted by order then key")

	_, err = fx.app.CreateTemplateFromArchive(ctx, fx.stranger, artefactuc.TemplateMeta{Key: "board", Label: "Board 2"},
		zipOf(t, map[string]string{"index.html": "x"}))
	assert.ErrorIs(t, err, domain.ErrTemplateExists, "built-in keys are reserved")
	_, err = fx.app.CreateTemplateFromArchive(ctx, fx.stranger, artefactuc.TemplateMeta{Key: "kanban", Label: "Again"},
		zipOf(t, map[string]string{"index.html": "x"}))
	assert.ErrorIs(t, err, domain.ErrTemplateExists)
}

func TestCustomTemplateArchiveValidation(t *testing.T) {
	fx := newTemplateFixture(t)
	ctx := context.Background()
	cases := map[string]struct {
		meta    artefactuc.TemplateMeta
		archive []byte
		want    error
	}{
		"bad key":          {artefactuc.TemplateMeta{Key: "-x", Label: "X"}, zipOf(t, map[string]string{"index.html": "x"}), domain.ErrInvalidTemplateKey},
		"upper key":        {artefactuc.TemplateMeta{Key: "Board", Label: "X"}, zipOf(t, map[string]string{"index.html": "x"}), domain.ErrInvalidTemplateKey},
		"no label":         {artefactuc.TemplateMeta{Key: "x", Label: "  "}, zipOf(t, map[string]string{"index.html": "x"}), domain.ErrInvalidTemplate},
		"missing entry":    {artefactuc.TemplateMeta{Key: "x", Label: "X", EntryFile: "main.html"}, zipOf(t, map[string]string{"index.html": "x"}), domain.ErrTemplateEntryMissing},
		"not a zip":        {artefactuc.TemplateMeta{Key: "x", Label: "X"}, []byte("nope"), domain.ErrInvalidArchive},
		"file too large":   {artefactuc.TemplateMeta{Key: "x", Label: "X"}, zipOf(t, map[string]string{"index.html": string(make([]byte, 2<<10))}), domain.ErrFileTooLarge},
		"unsupported mime": {artefactuc.TemplateMeta{Key: "x", Label: "X"}, zipOf(t, map[string]string{"index.html": "x", "run.exe": "x"}), domain.ErrUnsupportedMIME},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := fx.app.CreateTemplateFromArchive(ctx, fx.stranger, tc.meta, tc.archive)
			assert.ErrorIs(t, err, tc.want)
		})
	}
	assert.Empty(t, fx.custom)
}

func TestDisabledTemplatesLeaveTheUserCatalogue(t *testing.T) {
	fx := newTemplateFixture(t)
	ctx := context.Background()

	require.NoError(t, fx.app.SetTemplateEnabled(ctx, "board", false))
	list, err := fx.app.ListTemplates(ctx, fx.reader)
	require.NoError(t, err)
	assert.Empty(t, list)

	_, err = fx.app.CreateFromTemplate(ctx, fx.reader, "board", artefactuc.CreateFromTemplateInput{Title: "x"})
	assert.ErrorIs(t, err, domain.ErrTemplateNotFound)

	all, err := fx.app.CatalogueEntries(ctx)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.True(t, all[0].Builtin)
	assert.False(t, all[0].Enabled)

	assert.ErrorIs(t, fx.app.SetTemplateEnabled(ctx, "ghost", false), domain.ErrTemplateNotFound)
}

func TestBuiltinTemplatesCannotBeDeleted(t *testing.T) {
	fx := newTemplateFixture(t)
	ctx := context.Background()

	assert.ErrorIs(t, fx.app.DeleteCustomTemplate(ctx, "board"), domain.ErrBuiltinTemplate)
	assert.ErrorIs(t, fx.app.DeleteCustomTemplate(ctx, "ghost"), domain.ErrTemplateNotFound)

	_, err := fx.app.CreateTemplateFromArchive(ctx, fx.stranger, artefactuc.TemplateMeta{Key: "mine", Label: "Mine"},
		zipOf(t, map[string]string{"index.html": "x"}))
	require.NoError(t, err)
	require.NoError(t, fx.app.DeleteCustomTemplate(ctx, "mine"))
	assert.Empty(t, fx.custom)
}

func TestPromotingAnArtefactRequiresEditorRights(t *testing.T) {
	fx := newTemplateFixture(t)
	ctx := context.Background()
	meta := artefactuc.TemplateMeta{Key: "deck", Label: "Deck", Kind: domain.KindCode, EntryFile: "ignored.html"}

	_, err := fx.app.CreateTemplateFromArtefact(ctx, fx.stranger, fx.src.ID(), meta)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound, "no access answers not found")
	_, err = fx.app.CreateTemplateFromArtefact(ctx, fx.reader, fx.src.ID(), meta)
	require.Error(t, err, "readers cannot copy sources into a template")
	assert.Empty(t, fx.custom)

	e, err := fx.app.CreateTemplateFromArtefact(ctx, fx.owner, fx.src.ID(), meta)
	require.NoError(t, err)
	assert.Equal(t, domain.KindPresentation, e.Kind)
	assert.Equal(t, "slides.html", e.EntryFile)
	assert.True(t, e.DBEnabled)
	require.Contains(t, fx.custom, "deck")
	assert.Equal(t, "<!doctype html>", string(fx.custom["deck"].Files[0].Content))
}
