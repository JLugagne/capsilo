// Package uploadgrantrepotest provides function-based test doubles for uploadgrantrepo.
package uploadgrantrepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/uploadgrantrepo"
)

type MockUploadGrantRepository struct {
	CreateFn     func(ctx context.Context, g *domain.UploadGrant) error
	FindActiveFn func(ctx context.Context, tokenHash string, now time.Time) (*domain.UploadGrant, error)
	ConsumeFn    func(ctx context.Context, tokenHash string, now time.Time) (*domain.UploadGrant, error)
}

var _ uploadgrantrepo.UploadGrantRepository = (*MockUploadGrantRepository)(nil)

func (m *MockUploadGrantRepository) Create(ctx context.Context, g *domain.UploadGrant) error {
	if m.CreateFn == nil {
		panic("MockUploadGrantRepository.CreateFn not set")
	}
	return m.CreateFn(ctx, g)
}

func (m *MockUploadGrantRepository) FindActive(ctx context.Context, tokenHash string, now time.Time) (*domain.UploadGrant, error) {
	if m.FindActiveFn == nil {
		panic("MockUploadGrantRepository.FindActiveFn not set")
	}
	return m.FindActiveFn(ctx, tokenHash, now)
}

func (m *MockUploadGrantRepository) Consume(ctx context.Context, tokenHash string, now time.Time) (*domain.UploadGrant, error) {
	if m.ConsumeFn == nil {
		panic("MockUploadGrantRepository.ConsumeFn not set")
	}
	return m.ConsumeFn(ctx, tokenHash, now)
}
