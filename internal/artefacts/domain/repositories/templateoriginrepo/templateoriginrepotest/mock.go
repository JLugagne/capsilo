// Package templateoriginrepotest provides a function-field mock of
// templateoriginrepo.TemplateOriginRepository.
package templateoriginrepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/templateoriginrepo"
)

type MockTemplateOriginRepository struct {
	PutFn                       func(ctx context.Context, o domain.TemplateOrigin) error
	PutIfAbsentFn               func(ctx context.Context, o domain.TemplateOrigin) (bool, error)
	ListFn                      func(ctx context.Context, id domain.ArtefactID) ([]domain.TemplateOrigin, error)
	DeleteFn                    func(ctx context.Context, id domain.ArtefactID, page string) error
	CopyFn                      func(ctx context.Context, from, to domain.ArtefactID, at time.Time) error
	ListExamplesWithoutOriginFn func(ctx context.Context, after domain.ArtefactID, limit int) ([]templateoriginrepo.ExampleWithoutOrigin, error)
}

var _ templateoriginrepo.TemplateOriginRepository = (*MockTemplateOriginRepository)(nil)

func (m *MockTemplateOriginRepository) Put(ctx context.Context, o domain.TemplateOrigin) error {
	if m.PutFn == nil {
		panic("MockTemplateOriginRepository.PutFn not set")
	}
	return m.PutFn(ctx, o)
}

func (m *MockTemplateOriginRepository) PutIfAbsent(ctx context.Context, o domain.TemplateOrigin) (bool, error) {
	if m.PutIfAbsentFn == nil {
		panic("MockTemplateOriginRepository.PutIfAbsentFn not set")
	}
	return m.PutIfAbsentFn(ctx, o)
}

func (m *MockTemplateOriginRepository) List(ctx context.Context, id domain.ArtefactID) ([]domain.TemplateOrigin, error) {
	if m.ListFn == nil {
		panic("MockTemplateOriginRepository.ListFn not set")
	}
	return m.ListFn(ctx, id)
}

func (m *MockTemplateOriginRepository) Delete(ctx context.Context, id domain.ArtefactID, page string) error {
	if m.DeleteFn == nil {
		panic("MockTemplateOriginRepository.DeleteFn not set")
	}
	return m.DeleteFn(ctx, id, page)
}

func (m *MockTemplateOriginRepository) Copy(ctx context.Context, from, to domain.ArtefactID, at time.Time) error {
	if m.CopyFn == nil {
		panic("MockTemplateOriginRepository.CopyFn not set")
	}
	return m.CopyFn(ctx, from, to, at)
}

func (m *MockTemplateOriginRepository) ListExamplesWithoutOrigin(ctx context.Context, after domain.ArtefactID, limit int) ([]templateoriginrepo.ExampleWithoutOrigin, error) {
	if m.ListExamplesWithoutOriginFn == nil {
		panic("MockTemplateOriginRepository.ListExamplesWithoutOriginFn not set")
	}
	return m.ListExamplesWithoutOriginFn(ctx, after, limit)
}
