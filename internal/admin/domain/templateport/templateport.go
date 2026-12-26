// Package templateport declares the bridge to the artefacts template catalogue.
package templateport

import (
	"context"

	"github.com/JLugagne/capsilo/internal/admin/domain"
)

// Templates manages the catalogue. Errors are admin domain errors carrying the
// artefacts error codes.
type Templates interface {
	// List returns every template, disabled ones included.
	List(ctx context.Context) ([]domain.Template, error)
	// CreateFromArchive stores a custom template from a zip bundle.
	CreateFromArchive(ctx context.Context, actor *domain.Actor, in domain.TemplateInput, archive []byte) (domain.Template, error)
	// CreateFromArtefact copies an artefact the actor can edit as a regular user;
	// otherwise it answers a not-found error.
	CreateFromArtefact(ctx context.Context, actor *domain.Actor, artefactID string, in domain.TemplateInput) (domain.Template, error)
	// ReplaceFilesFromArchive replaces the files of an administrator template, keeping
	// its key; built-in and user templates are refused.
	ReplaceFilesFromArchive(ctx context.Context, actor *domain.Actor, key string, archive []byte) (domain.Template, error)
	// ReplaceFilesFromArtefact copies an artefact the actor can edit as a regular user
	// over an administrator template; otherwise it answers a not-found error.
	ReplaceFilesFromArtefact(ctx context.Context, actor *domain.Actor, key, artefactID string) (domain.Template, error)
	SetEnabled(ctx context.Context, key string, enabled bool) error
	// Delete refuses built-in templates.
	Delete(ctx context.Context, key string) error
}
