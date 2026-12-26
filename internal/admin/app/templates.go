package app

import (
	"context"
	"strconv"

	"github.com/JLugagne/capsilo/internal/admin/domain"
)

func (a *App) ListTemplates(ctx context.Context, actor *domain.Actor) ([]domain.Template, error) {
	if err := domain.RequireAdmin(actor); err != nil {
		return nil, err
	}
	return a.templates.List(ctx)
}

func (a *App) CreateTemplateFromArchive(ctx context.Context, actor *domain.Actor, in domain.TemplateInput, archive []byte) (domain.Template, error) {
	if err := domain.RequireAdmin(actor); err != nil {
		return domain.Template{}, err
	}
	t, err := a.templates.CreateFromArchive(ctx, actor, in, archive)
	if err != nil {
		return domain.Template{}, err
	}
	return t, a.record(ctx, actor, domain.ActionTemplateCreate, t.Key, createdDetails(t, "archive"))
}

func (a *App) CreateTemplateFromArtefact(ctx context.Context, actor *domain.Actor, artefactID string, in domain.TemplateInput) (domain.Template, error) {
	if err := domain.RequireAdmin(actor); err != nil {
		return domain.Template{}, err
	}
	t, err := a.templates.CreateFromArtefact(ctx, actor, artefactID, in)
	if err != nil {
		return domain.Template{}, err
	}
	return t, a.record(ctx, actor, domain.ActionTemplateCreate, t.Key, createdDetails(t, "artefact"))
}

func (a *App) ReplaceTemplateFilesFromArchive(ctx context.Context, actor *domain.Actor, key string, archive []byte) (domain.Template, error) {
	if err := domain.RequireAdmin(actor); err != nil {
		return domain.Template{}, err
	}
	t, err := a.templates.ReplaceFilesFromArchive(ctx, actor, key, archive)
	if err != nil {
		return domain.Template{}, err
	}
	return t, a.record(ctx, actor, domain.ActionTemplateReplaceFiles, t.Key, replacedDetails(t, "archive"))
}

func (a *App) ReplaceTemplateFilesFromArtefact(ctx context.Context, actor *domain.Actor, key, artefactID string) (domain.Template, error) {
	if err := domain.RequireAdmin(actor); err != nil {
		return domain.Template{}, err
	}
	t, err := a.templates.ReplaceFilesFromArtefact(ctx, actor, key, artefactID)
	if err != nil {
		return domain.Template{}, err
	}
	return t, a.record(ctx, actor, domain.ActionTemplateReplaceFiles, t.Key, replacedDetails(t, "artefact"))
}

func replacedDetails(t domain.Template, source string) map[string]string {
	return map[string]string{
		"source": source,
		"kind":   t.Kind,
		"files":  strconv.Itoa(len(t.Files)),
	}
}

func createdDetails(t domain.Template, source string) map[string]string {
	return map[string]string{
		"source": source,
		"label":  t.Label,
		"kind":   t.Kind,
		"files":  strconv.Itoa(len(t.Files)),
	}
}

func (a *App) SetTemplateEnabled(ctx context.Context, actor *domain.Actor, key string, enabled bool) error {
	if err := domain.RequireAdmin(actor); err != nil {
		return err
	}
	if err := a.templates.SetEnabled(ctx, key, enabled); err != nil {
		return err
	}
	action := domain.ActionTemplateDisable
	if enabled {
		action = domain.ActionTemplateEnable
	}
	return a.record(ctx, actor, action, key, nil)
}

func (a *App) DeleteTemplate(ctx context.Context, actor *domain.Actor, key string) error {
	if err := domain.RequireAdmin(actor); err != nil {
		return err
	}
	if err := a.templates.Delete(ctx, key); err != nil {
		return err
	}
	return a.record(ctx, actor, domain.ActionTemplateDelete, key, nil)
}
