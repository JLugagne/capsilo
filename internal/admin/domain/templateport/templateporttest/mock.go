// Package templateporttest provides a function-field mock of templateport.Templates.
package templateporttest

import (
	"context"

	"github.com/JLugagne/capsilo/internal/admin/domain"
	"github.com/JLugagne/capsilo/internal/admin/domain/templateport"
)

type MockTemplates struct {
	ListFn                func(ctx context.Context) ([]domain.Template, error)
	CreateFromArchiveFn   func(ctx context.Context, actor *domain.Actor, in domain.TemplateInput, archive []byte) (domain.Template, error)
	CreateFromArtefactFn  func(ctx context.Context, actor *domain.Actor, artefactID string, in domain.TemplateInput) (domain.Template, error)
	ReplaceFromArchiveFn  func(ctx context.Context, actor *domain.Actor, key string, archive []byte) (domain.Template, error)
	ReplaceFromArtefactFn func(ctx context.Context, actor *domain.Actor, key, artefactID string) (domain.Template, error)
	SetEnabledFn          func(ctx context.Context, key string, enabled bool) error
	DeleteFn              func(ctx context.Context, key string) error
}

var _ templateport.Templates = (*MockTemplates)(nil)

func (m *MockTemplates) List(ctx context.Context) ([]domain.Template, error) {
	if m.ListFn == nil {
		panic("MockTemplates.ListFn not set")
	}
	return m.ListFn(ctx)
}

func (m *MockTemplates) CreateFromArchive(ctx context.Context, actor *domain.Actor, in domain.TemplateInput, archive []byte) (domain.Template, error) {
	if m.CreateFromArchiveFn == nil {
		panic("MockTemplates.CreateFromArchiveFn not set")
	}
	return m.CreateFromArchiveFn(ctx, actor, in, archive)
}

func (m *MockTemplates) CreateFromArtefact(ctx context.Context, actor *domain.Actor, artefactID string, in domain.TemplateInput) (domain.Template, error) {
	if m.CreateFromArtefactFn == nil {
		panic("MockTemplates.CreateFromArtefactFn not set")
	}
	return m.CreateFromArtefactFn(ctx, actor, artefactID, in)
}

func (m *MockTemplates) SetEnabled(ctx context.Context, key string, enabled bool) error {
	if m.SetEnabledFn == nil {
		panic("MockTemplates.SetEnabledFn not set")
	}
	return m.SetEnabledFn(ctx, key, enabled)
}

func (m *MockTemplates) Delete(ctx context.Context, key string) error {
	if m.DeleteFn == nil {
		panic("MockTemplates.DeleteFn not set")
	}
	return m.DeleteFn(ctx, key)
}

func (m *MockTemplates) ReplaceFilesFromArchive(ctx context.Context, actor *domain.Actor, key string, archive []byte) (domain.Template, error) {
	if m.ReplaceFromArchiveFn == nil {
		panic("MockTemplates.ReplaceFromArchiveFn not set")
	}
	return m.ReplaceFromArchiveFn(ctx, actor, key, archive)
}

func (m *MockTemplates) ReplaceFilesFromArtefact(ctx context.Context, actor *domain.Actor, key, artefactID string) (domain.Template, error) {
	if m.ReplaceFromArtefactFn == nil {
		panic("MockTemplates.ReplaceFromArtefactFn not set")
	}
	return m.ReplaceFromArtefactFn(ctx, actor, key, artefactID)
}
