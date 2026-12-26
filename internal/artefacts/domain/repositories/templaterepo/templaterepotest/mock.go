// Package templaterepotest provides a function-field mock of templaterepo.TemplateRepository.
package templaterepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/templaterepo"
)

type MockTemplateRepository struct {
	ListCustomFn       func(ctx context.Context) ([]domain.TemplateEntry, error)
	GetCustomFn        func(ctx context.Context, key string) (domain.Template, error)
	CreateCustomFn     func(ctx context.Context, t domain.Template, createdBy domain.UserID, now time.Time) error
	DeleteCustomFn     func(ctx context.Context, key string) error
	PublishFn          func(ctx context.Context, t domain.Template, pub domain.TemplatePublication) error
	ListPublishedFn    func(ctx context.Context, source domain.ArtefactID) ([]domain.TemplateEntry, error)
	UnpublishFn        func(ctx context.Context, key string, source domain.ArtefactID) error
	CountPublishedByFn func(ctx context.Context, owner domain.UserID) (int, error)
	DisabledFn         func(ctx context.Context) (map[string]bool, error)
	SetEnabledFn       func(ctx context.Context, key string, enabled bool, now time.Time) error
	ReplaceFilesFn     func(ctx context.Context, t domain.Template, source *domain.ArtefactID, at time.Time) error
}

var _ templaterepo.TemplateRepository = (*MockTemplateRepository)(nil)

func (m *MockTemplateRepository) ListCustom(ctx context.Context) ([]domain.TemplateEntry, error) {
	if m.ListCustomFn == nil {
		panic("MockTemplateRepository.ListCustomFn not set")
	}
	return m.ListCustomFn(ctx)
}

func (m *MockTemplateRepository) GetCustom(ctx context.Context, key string) (domain.Template, error) {
	if m.GetCustomFn == nil {
		panic("MockTemplateRepository.GetCustomFn not set")
	}
	return m.GetCustomFn(ctx, key)
}

func (m *MockTemplateRepository) CreateCustom(ctx context.Context, t domain.Template, createdBy domain.UserID, now time.Time) error {
	if m.CreateCustomFn == nil {
		panic("MockTemplateRepository.CreateCustomFn not set")
	}
	return m.CreateCustomFn(ctx, t, createdBy, now)
}

func (m *MockTemplateRepository) DeleteCustom(ctx context.Context, key string) error {
	if m.DeleteCustomFn == nil {
		panic("MockTemplateRepository.DeleteCustomFn not set")
	}
	return m.DeleteCustomFn(ctx, key)
}

func (m *MockTemplateRepository) Disabled(ctx context.Context) (map[string]bool, error) {
	if m.DisabledFn == nil {
		panic("MockTemplateRepository.DisabledFn not set")
	}
	return m.DisabledFn(ctx)
}

func (m *MockTemplateRepository) SetEnabled(ctx context.Context, key string, enabled bool, now time.Time) error {
	if m.SetEnabledFn == nil {
		panic("MockTemplateRepository.SetEnabledFn not set")
	}
	return m.SetEnabledFn(ctx, key, enabled, now)
}

func (m *MockTemplateRepository) Publish(ctx context.Context, t domain.Template, pub domain.TemplatePublication) error {
	if m.PublishFn == nil {
		panic("MockTemplateRepository.PublishFn not set")
	}
	return m.PublishFn(ctx, t, pub)
}

func (m *MockTemplateRepository) ListPublished(ctx context.Context, source domain.ArtefactID) ([]domain.TemplateEntry, error) {
	if m.ListPublishedFn == nil {
		panic("MockTemplateRepository.ListPublishedFn not set")
	}
	return m.ListPublishedFn(ctx, source)
}

func (m *MockTemplateRepository) Unpublish(ctx context.Context, key string, source domain.ArtefactID) error {
	if m.UnpublishFn == nil {
		panic("MockTemplateRepository.UnpublishFn not set")
	}
	return m.UnpublishFn(ctx, key, source)
}

func (m *MockTemplateRepository) CountPublishedBy(ctx context.Context, owner domain.UserID) (int, error) {
	if m.CountPublishedByFn == nil {
		panic("MockTemplateRepository.CountPublishedByFn not set")
	}
	return m.CountPublishedByFn(ctx, owner)
}

func (m *MockTemplateRepository) ReplaceFiles(ctx context.Context, t domain.Template, source *domain.ArtefactID, at time.Time) error {
	if m.ReplaceFilesFn == nil {
		panic("MockTemplateRepository.ReplaceFilesFn not set")
	}
	return m.ReplaceFilesFn(ctx, t, source, at)
}
