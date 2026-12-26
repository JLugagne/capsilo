// Package uowtest provides function-based test doubles for artefacts uow.
package uowtest

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/commentrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/examplerepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/folderrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/originrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/quotarepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/templateoriginrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
)

type MockRepositories struct {
	FoldersFn         func() folderrepo.FolderRepository
	ArtefactsFn       func() artefactrepo.ArtefactRepository
	CommentsFn        func() commentrepo.CommentRepository
	SharesFn          func() sharerepo.ShareRepository
	FilesFn           func() filestore.FileStore
	SearchFn          func() searchrepo.SearchRepository
	ExamplesFn        func() examplerepo.ExampleRepository
	OriginsFn         func() originrepo.OriginRepository
	QuotasFn          func() quotarepo.QuotaRepository
	TemplateOriginsFn func() templateoriginrepo.TemplateOriginRepository
}

var _ uow.Repositories = (*MockRepositories)(nil)

func (m *MockRepositories) Folders() folderrepo.FolderRepository {
	if m.FoldersFn == nil {
		panic("MockRepositories.FoldersFn not set")
	}
	return m.FoldersFn()
}

func (m *MockRepositories) Artefacts() artefactrepo.ArtefactRepository {
	if m.ArtefactsFn == nil {
		panic("MockRepositories.ArtefactsFn not set")
	}
	return m.ArtefactsFn()
}

func (m *MockRepositories) Comments() commentrepo.CommentRepository {
	if m.CommentsFn == nil {
		panic("MockRepositories.CommentsFn not set")
	}
	return m.CommentsFn()
}

func (m *MockRepositories) Shares() sharerepo.ShareRepository {
	if m.SharesFn == nil {
		panic("MockRepositories.SharesFn not set")
	}
	return m.SharesFn()
}

func (m *MockRepositories) Files() filestore.FileStore {
	if m.FilesFn == nil {
		panic("MockRepositories.FilesFn not set")
	}
	return m.FilesFn()
}

func (m *MockRepositories) Search() searchrepo.SearchRepository {
	if m.SearchFn == nil {
		panic("MockRepositories.SearchFn not set")
	}
	return m.SearchFn()
}

func (m *MockRepositories) Examples() examplerepo.ExampleRepository {
	if m.ExamplesFn == nil {
		panic("MockRepositories.ExamplesFn not set")
	}
	return m.ExamplesFn()
}

func (m *MockRepositories) Origins() originrepo.OriginRepository {
	if m.OriginsFn == nil {
		panic("MockRepositories.OriginsFn not set")
	}
	return m.OriginsFn()
}

func (m *MockRepositories) Quotas() quotarepo.QuotaRepository {
	if m.QuotasFn == nil {
		panic("MockRepositories.QuotasFn not set")
	}
	return m.QuotasFn()
}

func (m *MockRepositories) TemplateOrigins() templateoriginrepo.TemplateOriginRepository {
	if m.TemplateOriginsFn == nil {
		panic("MockRepositories.TemplateOriginsFn not set")
	}
	return m.TemplateOriginsFn()
}

type MockUnitOfWork struct {
	DoFn func(ctx context.Context, fn func(ctx context.Context, r uow.Repositories) error) error
}

var _ uow.UnitOfWork = (*MockUnitOfWork)(nil)

func (m *MockUnitOfWork) Do(ctx context.Context, fn func(ctx context.Context, r uow.Repositories) error) error {
	if m.DoFn == nil {
		panic("MockUnitOfWork.DoFn not set")
	}
	return m.DoFn(ctx, fn)
}
