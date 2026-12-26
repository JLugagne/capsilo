// Package templateadapter bridges the admin template port to the artefacts template
// catalogue use cases, translating artefacts errors into admin errors.
package templateadapter

import (
	"context"
	"errors"
	"slices"

	"github.com/JLugagne/capsilo/internal/admin/domain"
	"github.com/JLugagne/capsilo/internal/admin/domain/templateport"
	artdomain "github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
)

type Adapter struct{ uc artefactuc.TemplateAdmin }

var _ templateport.Templates = Adapter{}

func New(uc artefactuc.TemplateAdmin) Adapter { return Adapter{uc: uc} }

func (a Adapter) List(ctx context.Context) ([]domain.Template, error) {
	entries, err := a.uc.CatalogueEntries(ctx)
	if err != nil {
		return nil, translate(err)
	}
	out := make([]domain.Template, len(entries))
	for i, e := range entries {
		out[i] = toTemplate(e)
	}
	return out, nil
}

func (a Adapter) CreateFromArchive(ctx context.Context, actor *domain.Actor, in domain.TemplateInput, archive []byte) (domain.Template, error) {
	e, err := a.uc.CreateTemplateFromArchive(ctx, toActor(actor), toMeta(in), archive)
	if err != nil {
		return domain.Template{}, translate(err)
	}
	return toTemplate(e), nil
}

func (a Adapter) CreateFromArtefact(ctx context.Context, actor *domain.Actor, artefactID string, in domain.TemplateInput) (domain.Template, error) {
	id, err := artdomain.ParseArtefactID(artefactID)
	if err != nil {
		return domain.Template{}, translate(artdomain.ErrArtefactNotFound)
	}
	e, err := a.uc.CreateTemplateFromArtefact(ctx, toActor(actor), id, toMeta(in))
	if err != nil {
		return domain.Template{}, translate(err)
	}
	return toTemplate(e), nil
}

func (a Adapter) ReplaceFilesFromArchive(ctx context.Context, actor *domain.Actor, key string, archive []byte) (domain.Template, error) {
	e, err := a.uc.ReplaceTemplateFilesFromArchive(ctx, toActor(actor), key, archive)
	if err != nil {
		return domain.Template{}, translate(err)
	}
	return toTemplate(e), nil
}

func (a Adapter) ReplaceFilesFromArtefact(ctx context.Context, actor *domain.Actor, key, artefactID string) (domain.Template, error) {
	id, err := artdomain.ParseArtefactID(artefactID)
	if err != nil {
		return domain.Template{}, translate(artdomain.ErrArtefactNotFound)
	}
	e, err := a.uc.ReplaceTemplateFilesFromArtefact(ctx, toActor(actor), key, id)
	if err != nil {
		return domain.Template{}, translate(err)
	}
	return toTemplate(e), nil
}

func (a Adapter) SetEnabled(ctx context.Context, key string, enabled bool) error {
	return translate(a.uc.SetTemplateEnabled(ctx, key, enabled))
}

func (a Adapter) Delete(ctx context.Context, key string) error {
	return translate(a.uc.DeleteCustomTemplate(ctx, key))
}

func toActor(a *domain.Actor) *artdomain.Actor {
	return &artdomain.Actor{UserID: artdomain.UserID(a.UserID), Email: a.Email, DisplayName: a.DisplayName, Groups: a.Groups}
}

func toMeta(in domain.TemplateInput) artefactuc.TemplateMeta {
	return artefactuc.TemplateMeta{
		Key: in.Key, Label: in.Label, Description: in.Description, Badge: in.Badge, Placeholder: in.Placeholder,
		Kind: artdomain.ArtefactKind(in.Kind), EntryFile: in.EntryFile, DBEnabled: in.DBEnabled, Order: in.Order,
	}
}

func toTemplate(e artdomain.TemplateEntry) domain.Template {
	files := make([]string, len(e.Files))
	for i, f := range e.Files {
		files[i] = f.Path
	}
	slices.Sort(files)
	scope := string(e.Scope)
	if e.Builtin {
		scope = "builtin"
	}
	if e.Scope == artdomain.TemplateScopeGroup {
		return domain.Template{
			Key: e.Key, Scope: scope, GroupName: e.GroupName, Enabled: e.Enabled, SizeBytes: e.SizeBytes,
			CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt, Files: []string{},
		}
	}
	return domain.Template{
		Key: e.Key, Label: e.Label, Description: e.Description, Badge: e.Badge, Placeholder: e.Placeholder,
		Kind: string(e.Kind), EntryFile: e.EntryFile, DBEnabled: e.DBEnabled, Order: e.Order,
		Builtin: e.Builtin, Enabled: e.Enabled, Files: files, SizeBytes: e.SizeBytes, CreatedAt: e.CreatedAt,
		UpdatedAt: e.UpdatedAt, Scope: scope, GroupName: e.GroupName,
	}
}

func translate(err error) error {
	if err == nil {
		return nil
	}
	var aerr *artdomain.Error
	if !errors.As(err, &aerr) {
		return err
	}
	var category *domain.Error
	switch {
	case errors.Is(err, artdomain.ErrNotFound):
		category = domain.ErrNotFound
	case errors.Is(err, artdomain.ErrValidation), errors.Is(err, artdomain.ErrQuotaExceeded):
		category = domain.ErrValidation
	case errors.Is(err, artdomain.ErrConflict):
		category = domain.ErrConflict
	case errors.Is(err, artdomain.ErrForbidden):
		category = domain.ErrForbidden
	case errors.Is(err, artdomain.ErrUnauthorized):
		category = domain.ErrUnauthorized
	default:
		return err
	}
	return domain.Wrap(category, aerr.Code, aerr.Message)
}
