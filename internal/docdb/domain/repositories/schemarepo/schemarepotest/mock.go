// Package schemarepotest provides function-based test doubles for schemarepo.
package schemarepotest

import (
	"context"

	"github.com/JLugagne/capsilo/internal/docdb/domain"
	"github.com/JLugagne/capsilo/internal/docdb/domain/repositories/schemarepo"
)

type MockSchemaRepository struct {
	CreateFn                          func(ctx context.Context, info *domain.SchemaInfo) error
	FindByArtefactIDFn                func(ctx context.Context, artefactID string) (*domain.SchemaInfo, error)
	UpdateQuotaFn                     func(ctx context.Context, info *domain.SchemaInfo) error
	UpdateRulesFn                     func(ctx context.Context, info *domain.SchemaInfo) error
	DeleteFn                          func(ctx context.Context, artefactID string) error
	ListEncryptedPasswordsForUpdateFn func(ctx context.Context) ([]schemarepo.EncryptedPasswordRow, error)
	UpdateEncryptedPasswordFn         func(ctx context.Context, artefactID, encryptedPassword string) error
	UsageFn                           func(ctx context.Context) ([]domain.SchemaUsage, error)
	UsedBytesFn                       func(ctx context.Context, artefactIDs []string) (map[string]int64, error)
}

func (m *MockSchemaRepository) Usage(ctx context.Context) ([]domain.SchemaUsage, error) {
	if m.UsageFn == nil {
		panic("MockSchemaRepository.UsageFn not set")
	}
	return m.UsageFn(ctx)
}

var _ schemarepo.SchemaRepository = (*MockSchemaRepository)(nil)

func (m *MockSchemaRepository) Create(ctx context.Context, info *domain.SchemaInfo) error {
	if m.CreateFn == nil {
		panic("MockSchemaRepository.CreateFn not set")
	}
	return m.CreateFn(ctx, info)
}

func (m *MockSchemaRepository) FindByArtefactID(ctx context.Context, artefactID string) (*domain.SchemaInfo, error) {
	if m.FindByArtefactIDFn == nil {
		panic("MockSchemaRepository.FindByArtefactIDFn not set")
	}
	return m.FindByArtefactIDFn(ctx, artefactID)
}

func (m *MockSchemaRepository) UpdateQuota(ctx context.Context, info *domain.SchemaInfo) error {
	if m.UpdateQuotaFn == nil {
		panic("MockSchemaRepository.UpdateQuotaFn not set")
	}
	return m.UpdateQuotaFn(ctx, info)
}

func (m *MockSchemaRepository) Delete(ctx context.Context, artefactID string) error {
	if m.DeleteFn == nil {
		panic("MockSchemaRepository.DeleteFn not set")
	}
	return m.DeleteFn(ctx, artefactID)
}

func (m *MockSchemaRepository) UpdateRules(ctx context.Context, info *domain.SchemaInfo) error {
	if m.UpdateRulesFn == nil {
		panic("MockSchemaRepository.UpdateRulesFn not set")
	}
	return m.UpdateRulesFn(ctx, info)
}

func (m *MockSchemaRepository) ListEncryptedPasswordsForUpdate(ctx context.Context) ([]schemarepo.EncryptedPasswordRow, error) {
	if m.ListEncryptedPasswordsForUpdateFn == nil {
		panic("MockSchemaRepository.ListEncryptedPasswordsForUpdateFn not set")
	}
	return m.ListEncryptedPasswordsForUpdateFn(ctx)
}

func (m *MockSchemaRepository) UpdateEncryptedPassword(ctx context.Context, artefactID, encryptedPassword string) error {
	if m.UpdateEncryptedPasswordFn == nil {
		panic("MockSchemaRepository.UpdateEncryptedPasswordFn not set")
	}
	return m.UpdateEncryptedPasswordFn(ctx, artefactID, encryptedPassword)
}

func (m *MockSchemaRepository) UsedBytes(ctx context.Context, artefactIDs []string) (map[string]int64, error) {
	if m.UsedBytesFn == nil {
		panic("MockSchemaRepository.UsedBytesFn not set")
	}
	return m.UsedBytesFn(ctx, artefactIDs)
}
