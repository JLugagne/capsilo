// Package bundlertest provides function-based test doubles for bundler.
package bundlertest

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/bundler"
)

type MockBundler struct {
	BuildFn func(ctx context.Context, files []domain.ArtefactFile, entries []string, maxOutputBytes int64) ([]domain.ArtefactFile, error)
}

var _ bundler.Bundler = (*MockBundler)(nil)

func (m *MockBundler) Build(ctx context.Context, files []domain.ArtefactFile, entries []string, maxOutputBytes int64) ([]domain.ArtefactFile, error) {
	if m.BuildFn == nil {
		panic("MockBundler.BuildFn not set")
	}
	return m.BuildFn(ctx, files, entries, maxOutputBytes)
}
