// Package filestoretest provides function-based test doubles for filestore.
package filestoretest

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore"
)

type MockFileStore struct {
	PutVersionFilesFn    func(ctx context.Context, versionID domain.VersionID, files []domain.ArtefactFile) error
	ListVersionFilesFn   func(ctx context.Context, versionID domain.VersionID) ([]domain.ArtefactFile, error)
	GetVersionFileFn     func(ctx context.Context, versionID domain.VersionID, filePath string) (domain.ArtefactFile, error)
	DeleteVersionFilesFn func(ctx context.Context, versionIDs []domain.VersionID) error
}

var _ filestore.FileStore = (*MockFileStore)(nil)

func (m *MockFileStore) PutVersionFiles(ctx context.Context, versionID domain.VersionID, files []domain.ArtefactFile) error {
	if m.PutVersionFilesFn == nil {
		panic("MockFileStore.PutVersionFilesFn not set")
	}
	return m.PutVersionFilesFn(ctx, versionID, files)
}

func (m *MockFileStore) ListVersionFiles(ctx context.Context, versionID domain.VersionID) ([]domain.ArtefactFile, error) {
	if m.ListVersionFilesFn == nil {
		panic("MockFileStore.ListVersionFilesFn not set")
	}
	return m.ListVersionFilesFn(ctx, versionID)
}

func (m *MockFileStore) GetVersionFile(ctx context.Context, versionID domain.VersionID, filePath string) (domain.ArtefactFile, error) {
	if m.GetVersionFileFn == nil {
		panic("MockFileStore.GetVersionFileFn not set")
	}
	return m.GetVersionFileFn(ctx, versionID, filePath)
}

func (m *MockFileStore) DeleteVersionFiles(ctx context.Context, versionIDs []domain.VersionID) error {
	if m.DeleteVersionFilesFn == nil {
		panic("MockFileStore.DeleteVersionFilesFn not set")
	}
	return m.DeleteVersionFilesFn(ctx, versionIDs)
}
