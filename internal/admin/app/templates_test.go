package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/admin/app"
	"github.com/JLugagne/capsilo/internal/admin/domain"
	"github.com/JLugagne/capsilo/internal/admin/domain/repositories/auditrepo/auditrepotest"
	"github.com/JLugagne/capsilo/internal/admin/domain/templateport/templateporttest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTemplatesApp(tpl *templateporttest.MockTemplates) (*app.App, *[]domain.AuditEntry) {
	var recorded []domain.AuditEntry
	return app.New(app.Deps{
		Templates: tpl,
		Audit: &auditrepotest.MockAuditRepository{RecordFn: func(_ context.Context, e domain.AuditEntry) error {
			recorded = append(recorded, e)
			return nil
		}},
		Now: func() time.Time { return time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC) },
	}), &recorded
}

func TestTemplateWritesAreAuditedForAdminsOnly(t *testing.T) {
	ctx := context.Background()
	var promotedBy *domain.Actor
	a, recorded := newTemplatesApp(&templateporttest.MockTemplates{
		CreateFromArchiveFn: func(_ context.Context, _ *domain.Actor, in domain.TemplateInput, archive []byte) (domain.Template, error) {
			return domain.Template{Key: in.Key, Label: in.Label, Kind: "code", Files: []string{"index.html"}}, nil
		},
		CreateFromArtefactFn: func(_ context.Context, actor *domain.Actor, id string, in domain.TemplateInput) (domain.Template, error) {
			promotedBy = actor
			return domain.Template{Key: in.Key, Label: in.Label, Kind: "document", Files: []string{"a.md", "b.md"}}, nil
		},
		SetEnabledFn: func(context.Context, string, bool) error { return nil },
		DeleteFn:     func(context.Context, string) error { return nil },
	})
	bob := &domain.Actor{UserID: "u", DisplayName: "Bob"}

	_, err := a.CreateTemplateFromArchive(ctx, bob, domain.TemplateInput{Key: "k"}, []byte("zip"))
	assert.ErrorIs(t, err, domain.ErrAdminRequired)
	_, err = a.CreateTemplateFromArtefact(ctx, bob, "id", domain.TemplateInput{Key: "k"})
	assert.ErrorIs(t, err, domain.ErrAdminRequired)
	assert.ErrorIs(t, a.SetTemplateEnabled(ctx, bob, "k", false), domain.ErrAdminRequired)
	assert.ErrorIs(t, a.DeleteTemplate(ctx, bob, "k"), domain.ErrAdminRequired)
	_, err = a.ListTemplates(ctx, bob)
	assert.ErrorIs(t, err, domain.ErrAdminRequired)
	assert.Empty(t, *recorded)

	_, err = a.CreateTemplateFromArchive(ctx, admin, domain.TemplateInput{Key: "kanban", Label: "Kanban"}, []byte("zip"))
	require.NoError(t, err)
	_, err = a.CreateTemplateFromArtefact(ctx, admin, "0190f1f2-0000-7000-8000-00000000abcd", domain.TemplateInput{Key: "notes", Label: "Notes"})
	require.NoError(t, err)
	assert.Same(t, admin, promotedBy, "promotion runs with the admin's own user identity")
	require.NoError(t, a.SetTemplateEnabled(ctx, admin, "board", false))
	require.NoError(t, a.SetTemplateEnabled(ctx, admin, "board", true))
	require.NoError(t, a.DeleteTemplate(ctx, admin, "kanban"))

	require.Len(t, *recorded, 5)
	got := *recorded
	assert.Equal(t, domain.ActionTemplateCreate, got[0].Action)
	assert.Equal(t, "kanban", got[0].Target)
	assert.Equal(t, map[string]string{"source": "archive", "label": "Kanban", "kind": "code", "files": "1"}, got[0].Details)
	assert.Equal(t, map[string]string{"source": "artefact", "label": "Notes", "kind": "document", "files": "2"}, got[1].Details)
	for _, e := range got {
		for _, v := range e.Details {
			assert.NotContains(t, v, "abcd", "the promoted artefact id never reaches the audit trail")
		}
	}
	assert.Equal(t, domain.ActionTemplateDisable, got[2].Action)
	assert.Equal(t, domain.ActionTemplateEnable, got[3].Action)
	assert.Equal(t, domain.ActionTemplateDelete, got[4].Action)
	assert.Equal(t, "Root", got[4].ActorName)
}

func TestFailedTemplateWritesAreNotAudited(t *testing.T) {
	ctx := context.Background()
	refused := domain.Wrap(domain.ErrConflict, "BUILTIN_TEMPLATE", "built-in")
	a, recorded := newTemplatesApp(&templateporttest.MockTemplates{
		DeleteFn:     func(context.Context, string) error { return refused },
		SetEnabledFn: func(context.Context, string, bool) error { return domain.ErrNotFound },
	})
	assert.ErrorIs(t, a.DeleteTemplate(ctx, admin, "board"), refused)
	assert.ErrorIs(t, a.SetTemplateEnabled(ctx, admin, "ghost", true), domain.ErrNotFound)
	assert.Empty(t, *recorded)
}

func TestReplaceTemplateFilesIsAuditedWithoutTheSourceArtefact(t *testing.T) {
	ctx := context.Background()
	var replacedBy *domain.Actor
	a, recorded := newTemplatesApp(&templateporttest.MockTemplates{
		ReplaceFromArchiveFn: func(_ context.Context, _ *domain.Actor, key string, _ []byte) (domain.Template, error) {
			if key == "board" {
				return domain.Template{}, domain.Wrap(domain.ErrConflict, "BUILTIN_TEMPLATE", "built-in")
			}
			return domain.Template{Key: key, Kind: "code", Files: []string{"index.html"}}, nil
		},
		ReplaceFromArtefactFn: func(_ context.Context, actor *domain.Actor, key, _ string) (domain.Template, error) {
			replacedBy = actor
			return domain.Template{Key: key, Kind: "document", Files: []string{"a.md", "b.md"}}, nil
		},
	})
	bob := &domain.Actor{UserID: "u", DisplayName: "Bob"}
	_, err := a.ReplaceTemplateFilesFromArchive(ctx, bob, "kanban", []byte("zip"))
	assert.ErrorIs(t, err, domain.ErrAdminRequired)
	_, err = a.ReplaceTemplateFilesFromArtefact(ctx, bob, "kanban", "id")
	assert.ErrorIs(t, err, domain.ErrAdminRequired)
	_, err = a.ReplaceTemplateFilesFromArchive(ctx, admin, "board", []byte("zip"))
	assert.ErrorIs(t, err, domain.ErrConflict)
	assert.Empty(t, *recorded)

	_, err = a.ReplaceTemplateFilesFromArchive(ctx, admin, "kanban", []byte("zip"))
	require.NoError(t, err)
	_, err = a.ReplaceTemplateFilesFromArtefact(ctx, admin, "notes", "0190f1f2-0000-7000-8000-00000000abcd")
	require.NoError(t, err)
	assert.Same(t, admin, replacedBy, "the source artefact is read with the admin's own user identity")

	require.Len(t, *recorded, 2)
	got := *recorded
	assert.Equal(t, domain.ActionTemplateReplaceFiles, got[0].Action)
	assert.Equal(t, "kanban", got[0].Target)
	assert.Equal(t, map[string]string{"source": "archive", "kind": "code", "files": "1"}, got[0].Details)
	assert.Equal(t, map[string]string{"source": "artefact", "kind": "document", "files": "2"}, got[1].Details)
	for _, v := range got[1].Details {
		assert.NotContains(t, v, "abcd", "the source artefact id never reaches the audit trail")
	}
}
