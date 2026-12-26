// Package searchrepotest provides a function-field mock of searchrepo.SearchRepository.
package searchrepotest

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo"
)

type MockSearchRepository struct {
	IndexFn           func(ctx context.Context, id domain.ArtefactID, content string) error
	IndexMissingFn    func(ctx context.Context, id domain.ArtefactID, content string) error
	RefreshMetadataFn func(ctx context.Context, id domain.ArtefactID) error
	ListUnindexedFn   func(ctx context.Context, after domain.ArtefactID, limit int) ([]searchrepo.Unindexed, error)
	SearchFn          func(ctx context.Context, q searchrepo.Query) ([]searchrepo.Hit, error)
}

var _ searchrepo.SearchRepository = (*MockSearchRepository)(nil)

func (m *MockSearchRepository) Index(ctx context.Context, id domain.ArtefactID, content string) error {
	if m.IndexFn == nil {
		panic("MockSearchRepository.IndexFn not set")
	}
	return m.IndexFn(ctx, id, content)
}

func (m *MockSearchRepository) IndexMissing(ctx context.Context, id domain.ArtefactID, content string) error {
	if m.IndexMissingFn == nil {
		panic("MockSearchRepository.IndexMissingFn not set")
	}
	return m.IndexMissingFn(ctx, id, content)
}

func (m *MockSearchRepository) RefreshMetadata(ctx context.Context, id domain.ArtefactID) error {
	if m.RefreshMetadataFn == nil {
		panic("MockSearchRepository.RefreshMetadataFn not set")
	}
	return m.RefreshMetadataFn(ctx, id)
}

func (m *MockSearchRepository) ListUnindexed(ctx context.Context, after domain.ArtefactID, limit int) ([]searchrepo.Unindexed, error) {
	if m.ListUnindexedFn == nil {
		panic("MockSearchRepository.ListUnindexedFn not set")
	}
	return m.ListUnindexedFn(ctx, after, limit)
}

func (m *MockSearchRepository) Search(ctx context.Context, q searchrepo.Query) ([]searchrepo.Hit, error) {
	if m.SearchFn == nil {
		panic("MockSearchRepository.SearchFn not set")
	}
	return m.SearchFn(ctx, q)
}
