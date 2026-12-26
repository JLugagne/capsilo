// Package crdtrepotest provides a function-based test double for crdtrepo.
package crdtrepotest

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/crdtrepo"
)

type MockCRDTRepository struct {
	LoadFn      func(ctx context.Context, artefactID domain.ArtefactID, name string, since int64) (domain.CRDTState, error)
	AppendFn    func(ctx context.Context, artefactID domain.ArtefactID, name string, update []byte) (domain.CRDTState, error)
	CompactFn   func(ctx context.Context, artefactID domain.ArtefactID, name string, snapshot []byte, uptoSeq int64) error
	GetUpdateFn func(ctx context.Context, artefactID domain.ArtefactID, name string, seq int64) ([]byte, error)
}

var _ crdtrepo.CRDTRepository = (*MockCRDTRepository)(nil)

func (m *MockCRDTRepository) Load(ctx context.Context, artefactID domain.ArtefactID, name string, since int64) (domain.CRDTState, error) {
	if m.LoadFn == nil {
		panic("MockCRDTRepository.LoadFn not set")
	}
	return m.LoadFn(ctx, artefactID, name, since)
}

func (m *MockCRDTRepository) Append(ctx context.Context, artefactID domain.ArtefactID, name string, update []byte) (domain.CRDTState, error) {
	if m.AppendFn == nil {
		panic("MockCRDTRepository.AppendFn not set")
	}
	return m.AppendFn(ctx, artefactID, name, update)
}

func (m *MockCRDTRepository) Compact(ctx context.Context, artefactID domain.ArtefactID, name string, snapshot []byte, uptoSeq int64) error {
	if m.CompactFn == nil {
		panic("MockCRDTRepository.CompactFn not set")
	}
	return m.CompactFn(ctx, artefactID, name, snapshot, uptoSeq)
}

func (m *MockCRDTRepository) GetUpdate(ctx context.Context, artefactID domain.ArtefactID, name string, seq int64) ([]byte, error) {
	if m.GetUpdateFn == nil {
		panic("MockCRDTRepository.GetUpdateFn not set")
	}
	return m.GetUpdateFn(ctx, artefactID, name, seq)
}
