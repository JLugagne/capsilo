// Package originrepotest provides a function-field mock of originrepo.OriginRepository.
package originrepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/originrepo"
)

type MockOriginRepository struct {
	SetArtefactOriginFn   func(ctx context.Context, id domain.ArtefactID, o domain.Origin, at time.Time) error
	SetProjectFn          func(ctx context.Context, id domain.ArtefactID, project string, at time.Time) error
	FindArtefactOriginsFn func(ctx context.Context, ids []domain.ArtefactID) (map[domain.ArtefactID]domain.Origin, error)
	SetVersionOriginFn    func(ctx context.Context, artefactID domain.ArtefactID, versionID domain.VersionID, o domain.Origin) error
	FindVersionOriginsFn  func(ctx context.Context, artefactID domain.ArtefactID) (map[domain.VersionID]domain.Origin, error)
}

var _ originrepo.OriginRepository = (*MockOriginRepository)(nil)

func (m *MockOriginRepository) SetArtefactOrigin(ctx context.Context, id domain.ArtefactID, o domain.Origin, at time.Time) error {
	if m.SetArtefactOriginFn == nil {
		panic("MockOriginRepository.SetArtefactOriginFn not set")
	}
	return m.SetArtefactOriginFn(ctx, id, o, at)
}

func (m *MockOriginRepository) SetProject(ctx context.Context, id domain.ArtefactID, project string, at time.Time) error {
	if m.SetProjectFn == nil {
		panic("MockOriginRepository.SetProjectFn not set")
	}
	return m.SetProjectFn(ctx, id, project, at)
}

func (m *MockOriginRepository) FindArtefactOrigins(ctx context.Context, ids []domain.ArtefactID) (map[domain.ArtefactID]domain.Origin, error) {
	if m.FindArtefactOriginsFn == nil {
		panic("MockOriginRepository.FindArtefactOriginsFn not set")
	}
	return m.FindArtefactOriginsFn(ctx, ids)
}

func (m *MockOriginRepository) SetVersionOrigin(ctx context.Context, artefactID domain.ArtefactID, versionID domain.VersionID, o domain.Origin) error {
	if m.SetVersionOriginFn == nil {
		panic("MockOriginRepository.SetVersionOriginFn not set")
	}
	return m.SetVersionOriginFn(ctx, artefactID, versionID, o)
}

func (m *MockOriginRepository) FindVersionOrigins(ctx context.Context, artefactID domain.ArtefactID) (map[domain.VersionID]domain.Origin, error) {
	if m.FindVersionOriginsFn == nil {
		panic("MockOriginRepository.FindVersionOriginsFn not set")
	}
	return m.FindVersionOriginsFn(ctx, artefactID)
}
