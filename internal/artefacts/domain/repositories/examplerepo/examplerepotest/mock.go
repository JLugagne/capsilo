// Package examplerepotest provides a function-field mock of examplerepo.ExampleRepository.
package examplerepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/examplerepo"
)

type MockExampleRepository struct {
	ClaimSeedFn         func(ctx context.Context, userID domain.UserID, at time.Time) (bool, error)
	LockFolderFn        func(ctx context.Context, userID domain.UserID) error
	RecordFn            func(ctx context.Context, userID domain.UserID, templateKey string, artefactID domain.ArtefactID, at time.Time) error
	LiveTemplateKeysFn  func(ctx context.Context, userID domain.UserID) (map[string]bool, error)
	HasRootExamplesFn   func(ctx context.Context, userID domain.UserID) (bool, error)
	AdoptRootExamplesFn func(ctx context.Context, userID domain.UserID, folderID domain.FolderID) (int, error)
}

var _ examplerepo.ExampleRepository = (*MockExampleRepository)(nil)

func (m *MockExampleRepository) ClaimSeed(ctx context.Context, userID domain.UserID, at time.Time) (bool, error) {
	if m.ClaimSeedFn == nil {
		panic("MockExampleRepository.ClaimSeedFn not set")
	}
	return m.ClaimSeedFn(ctx, userID, at)
}

func (m *MockExampleRepository) LockFolder(ctx context.Context, userID domain.UserID) error {
	if m.LockFolderFn == nil {
		panic("MockExampleRepository.LockFolderFn not set")
	}
	return m.LockFolderFn(ctx, userID)
}

func (m *MockExampleRepository) Record(ctx context.Context, userID domain.UserID, templateKey string, artefactID domain.ArtefactID, at time.Time) error {
	if m.RecordFn == nil {
		panic("MockExampleRepository.RecordFn not set")
	}
	return m.RecordFn(ctx, userID, templateKey, artefactID, at)
}

func (m *MockExampleRepository) LiveTemplateKeys(ctx context.Context, userID domain.UserID) (map[string]bool, error) {
	if m.LiveTemplateKeysFn == nil {
		panic("MockExampleRepository.LiveTemplateKeysFn not set")
	}
	return m.LiveTemplateKeysFn(ctx, userID)
}

func (m *MockExampleRepository) HasRootExamples(ctx context.Context, userID domain.UserID) (bool, error) {
	if m.HasRootExamplesFn == nil {
		panic("MockExampleRepository.HasRootExamplesFn not set")
	}
	return m.HasRootExamplesFn(ctx, userID)
}

func (m *MockExampleRepository) AdoptRootExamples(ctx context.Context, userID domain.UserID, folderID domain.FolderID) (int, error) {
	if m.AdoptRootExamplesFn == nil {
		panic("MockExampleRepository.AdoptRootExamplesFn not set")
	}
	return m.AdoptRootExamplesFn(ctx, userID, folderID)
}
