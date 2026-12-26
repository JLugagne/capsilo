package templateadapter_test

import (
	"context"
	"errors"
	"testing"

	"github.com/JLugagne/capsilo/internal/admin/bridge/templateadapter"
	"github.com/JLugagne/capsilo/internal/admin/domain"
	artdomain "github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeCatalogue struct {
	artefactuc.TemplateAdmin
	deleteErr error
	promoted  *artdomain.Actor
	entries   []artdomain.TemplateEntry
}

func (f *fakeCatalogue) CatalogueEntries(context.Context) ([]artdomain.TemplateEntry, error) {
	return f.entries, nil
}

func (f *fakeCatalogue) DeleteCustomTemplate(context.Context, string) error { return f.deleteErr }

func (f *fakeCatalogue) CreateTemplateFromArtefact(_ context.Context, actor *artdomain.Actor, _ artdomain.ArtefactID, m artefactuc.TemplateMeta) (artdomain.TemplateEntry, error) {
	f.promoted = actor
	return artdomain.TemplateEntry{
		Template: artdomain.Template{Key: m.Key, Files: []artdomain.ArtefactFile{{Path: "index.html", Content: []byte("x")}}},
		Enabled:  true,
	}, nil
}

func TestArtefactsErrorsBecomeAdminErrorsWithTheirCode(t *testing.T) {
	cases := map[*artdomain.Error]error{
		artdomain.ErrBuiltinTemplate:    domain.ErrConflict,
		artdomain.ErrTemplateNotFound:   domain.ErrNotFound,
		artdomain.ErrInvalidTemplateKey: domain.ErrValidation,
		artdomain.ErrForbidden:          domain.ErrForbidden,
	}
	for in, category := range cases {
		err := templateadapter.New(&fakeCatalogue{deleteErr: in}).Delete(context.Background(), "k")
		require.ErrorIs(t, err, category)
		var derr *domain.Error
		require.True(t, errors.As(err, &derr))
		assert.Equal(t, in.Code, derr.Code)
	}
	plain := errors.New("db down")
	assert.Same(t, plain, templateadapter.New(&fakeCatalogue{deleteErr: plain}).Delete(context.Background(), "k"))
}

func TestPromotionCarriesTheUserIdentityAndNoContent(t *testing.T) {
	f := &fakeCatalogue{}
	a := templateadapter.New(f)
	actor := &domain.Actor{UserID: "0190f1f2-0000-7000-8000-000000000001", Email: "a@x", Groups: []string{"team"}, Admin: true}

	_, err := a.CreateFromArtefact(context.Background(), actor, "not-an-id", domain.TemplateInput{Key: "k"})
	assert.ErrorIs(t, err, domain.ErrNotFound)
	assert.Nil(t, f.promoted)

	tpl, err := a.CreateFromArtefact(context.Background(), actor, artdomain.NewID(), domain.TemplateInput{Key: "k"})
	require.NoError(t, err)
	assert.Equal(t, []string{"index.html"}, tpl.Files)
	require.NotNil(t, f.promoted)
	assert.Equal(t, artdomain.UserID(actor.UserID), f.promoted.UserID)
	assert.Equal(t, []string{"team"}, f.promoted.Groups)
}

func TestListMapsScopesAndNeverLeaksGroupTemplateContent(t *testing.T) {
	files := []artdomain.ArtefactFile{{Path: "secret-plan.html"}}
	f := &fakeCatalogue{entries: []artdomain.TemplateEntry{
		{Template: artdomain.Template{Key: "board", Label: "Board"}, Builtin: true, Enabled: true},
		{Template: artdomain.Template{Key: "kanban", Label: "Kanban", Scope: artdomain.TemplateScopeAdmin, Files: files}, Enabled: true},
		{Template: artdomain.Template{Key: "u-org", Label: "Org kit", Scope: artdomain.TemplateScopeOrg, Files: files}, Enabled: true},
		{Template: artdomain.Template{
			Key: "u-grp", Label: "Secret", Description: "Hidden", Kind: artdomain.KindCode, EntryFile: "secret-plan.html",
			Scope: artdomain.TemplateScopeGroup, GroupName: "design", Files: files,
		}, Enabled: false, SizeBytes: 42},
	}}
	list, err := templateadapter.New(f).List(context.Background())
	require.NoError(t, err)
	require.Len(t, list, 4)
	assert.Equal(t, "builtin", list[0].Scope)
	assert.Equal(t, "admin", list[1].Scope)
	assert.Equal(t, "org", list[2].Scope)
	assert.Equal(t, "Org kit", list[2].Label, "org templates are shown fully")
	assert.Equal(t, []string{"secret-plan.html"}, list[2].Files)
	assert.Equal(t, domain.Template{Key: "u-grp", Scope: "group", GroupName: "design", SizeBytes: 42, Files: []string{}}, list[3],
		"group templates carry only key, scope, group, size and state")
}
