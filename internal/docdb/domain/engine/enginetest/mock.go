// Package enginetest provides function-based test doubles for engine ports.
package enginetest

import (
	"context"
	"encoding/json"

	"github.com/JLugagne/capsilo/internal/docdb/domain"
	"github.com/JLugagne/capsilo/internal/docdb/domain/engine"
)

type MockAdminEngine struct {
	ProvisionSchemaFn func(ctx context.Context, schemaName, roleName, password string, maxSizeBytes int64) error
	UpdateQuotaFn     func(ctx context.Context, schemaName string, maxSizeBytes int64) error
	DropSchemaFn      func(ctx context.Context, schemaName, roleName string) error
}

var _ engine.AdminEngine = (*MockAdminEngine)(nil)

func (m *MockAdminEngine) ProvisionSchema(ctx context.Context, schemaName, roleName, password string, maxSizeBytes int64) error {
	if m.ProvisionSchemaFn == nil {
		panic("MockAdminEngine.ProvisionSchemaFn not set")
	}
	return m.ProvisionSchemaFn(ctx, schemaName, roleName, password, maxSizeBytes)
}

func (m *MockAdminEngine) UpdateQuota(ctx context.Context, schemaName string, maxSizeBytes int64) error {
	if m.UpdateQuotaFn == nil {
		panic("MockAdminEngine.UpdateQuotaFn not set")
	}
	return m.UpdateQuotaFn(ctx, schemaName, maxSizeBytes)
}

func (m *MockAdminEngine) DropSchema(ctx context.Context, schemaName, roleName string) error {
	if m.DropSchemaFn == nil {
		panic("MockAdminEngine.DropSchemaFn not set")
	}
	return m.DropSchemaFn(ctx, schemaName, roleName)
}

type MockDocumentEngine struct {
	StatsFn     func(ctx context.Context, creds engine.Credentials) (domain.Stats, error)
	ListFn      func(ctx context.Context, creds engine.Credentials, collection string, opts engine.ListOptions, access domain.Access) ([]domain.Document, error)
	QueryFn     func(ctx context.Context, creds engine.Credentials, collection string, spec domain.QuerySpec, access domain.Access) (domain.QueryResult, error)
	GetFn       func(ctx context.Context, creds engine.Credentials, collection, id string, access domain.Access) (domain.Document, error)
	PutFn       func(ctx context.Context, creds engine.Credentials, collection, id string, data json.RawMessage, expectedVersion *int, access domain.Access) (domain.Document, error)
	DeleteFn    func(ctx context.Context, creds engine.Credentials, collection, id string, access domain.Access) error
	EvictPoolFn func(artefactID string)
}

var _ engine.DocumentEngine = (*MockDocumentEngine)(nil)

func (m *MockDocumentEngine) Stats(ctx context.Context, creds engine.Credentials) (domain.Stats, error) {
	if m.StatsFn == nil {
		panic("MockDocumentEngine.StatsFn not set")
	}
	return m.StatsFn(ctx, creds)
}

func (m *MockDocumentEngine) List(ctx context.Context, creds engine.Credentials, collection string, opts engine.ListOptions, access domain.Access) ([]domain.Document, error) {
	if m.ListFn == nil {
		panic("MockDocumentEngine.ListFn not set")
	}
	return m.ListFn(ctx, creds, collection, opts, access)
}

func (m *MockDocumentEngine) Query(ctx context.Context, creds engine.Credentials, collection string, spec domain.QuerySpec, access domain.Access) (domain.QueryResult, error) {
	if m.QueryFn == nil {
		panic("MockDocumentEngine.QueryFn not set")
	}
	return m.QueryFn(ctx, creds, collection, spec, access)
}

func (m *MockDocumentEngine) Get(ctx context.Context, creds engine.Credentials, collection, id string, access domain.Access) (domain.Document, error) {
	if m.GetFn == nil {
		panic("MockDocumentEngine.GetFn not set")
	}
	return m.GetFn(ctx, creds, collection, id, access)
}

func (m *MockDocumentEngine) Put(ctx context.Context, creds engine.Credentials, collection, id string, data json.RawMessage, expectedVersion *int, access domain.Access) (domain.Document, error) {
	if m.PutFn == nil {
		panic("MockDocumentEngine.PutFn not set")
	}
	return m.PutFn(ctx, creds, collection, id, data, expectedVersion, access)
}

func (m *MockDocumentEngine) Delete(ctx context.Context, creds engine.Credentials, collection, id string, access domain.Access) error {
	if m.DeleteFn == nil {
		panic("MockDocumentEngine.DeleteFn not set")
	}
	return m.DeleteFn(ctx, creds, collection, id, access)
}

func (m *MockDocumentEngine) EvictPool(artefactID string) {
	if m.EvictPoolFn == nil {
		return
	}
	m.EvictPoolFn(artefactID)
}
