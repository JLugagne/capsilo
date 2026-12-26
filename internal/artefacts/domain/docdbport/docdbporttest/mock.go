// Package docdbporttest provides function-based test doubles for docdbport.
package docdbporttest

import (
	"context"
	"encoding/json"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport"
)

type MockDocDB struct {
	ProvisionFn      func(ctx context.Context, artefactID domain.ArtefactID, maxSizeBytes *int64) (int64, error)
	UpdateQuotaFn    func(ctx context.Context, artefactID domain.ArtefactID, maxSizeBytes int64) (int64, error)
	DropFn           func(ctx context.Context, artefactID domain.ArtefactID) error
	GetRulesFn       func(ctx context.Context, artefactID domain.ArtefactID) (docdbport.Rules, error)
	SetRulesFn       func(ctx context.Context, artefactID domain.ArtefactID, rules docdbport.Rules) (docdbport.Rules, error)
	StatsFn          func(ctx context.Context, artefactID domain.ArtefactID) (docdbport.Stats, error)
	UsedBytesFn      func(ctx context.Context, ids []domain.ArtefactID) (map[domain.ArtefactID]int64, error)
	ListDocumentsFn  func(ctx context.Context, artefactID domain.ArtefactID, collection string, opts docdbport.ListOptions, caller docdbport.Caller) ([]docdbport.Document, error)
	QueryDocumentsFn func(ctx context.Context, artefactID domain.ArtefactID, collection string, spec docdbport.QuerySpec, caller docdbport.Caller) (docdbport.QueryResult, error)
	GetDocumentFn    func(ctx context.Context, artefactID domain.ArtefactID, collection, id string, caller docdbport.Caller) (docdbport.Document, error)
	PutDocumentFn    func(ctx context.Context, artefactID domain.ArtefactID, collection, id string, data json.RawMessage, expectedVersion *int, caller docdbport.Caller) (docdbport.Document, error)
	DeleteDocumentFn func(ctx context.Context, artefactID domain.ArtefactID, collection, id string, caller docdbport.Caller) error
}

var _ docdbport.DocDB = (*MockDocDB)(nil)

func (m *MockDocDB) Provision(ctx context.Context, artefactID domain.ArtefactID, maxSizeBytes *int64) (int64, error) {
	if m.ProvisionFn == nil {
		panic("MockDocDB.ProvisionFn not set")
	}
	return m.ProvisionFn(ctx, artefactID, maxSizeBytes)
}

func (m *MockDocDB) UpdateQuota(ctx context.Context, artefactID domain.ArtefactID, maxSizeBytes int64) (int64, error) {
	if m.UpdateQuotaFn == nil {
		panic("MockDocDB.UpdateQuotaFn not set")
	}
	return m.UpdateQuotaFn(ctx, artefactID, maxSizeBytes)
}

func (m *MockDocDB) Drop(ctx context.Context, artefactID domain.ArtefactID) error {
	if m.DropFn == nil {
		panic("MockDocDB.DropFn not set")
	}
	return m.DropFn(ctx, artefactID)
}

func (m *MockDocDB) Stats(ctx context.Context, artefactID domain.ArtefactID) (docdbport.Stats, error) {
	if m.StatsFn == nil {
		panic("MockDocDB.StatsFn not set")
	}
	return m.StatsFn(ctx, artefactID)
}

func (m *MockDocDB) ListDocuments(ctx context.Context, artefactID domain.ArtefactID, collection string, opts docdbport.ListOptions, caller docdbport.Caller) ([]docdbport.Document, error) {
	if m.ListDocumentsFn == nil {
		panic("MockDocDB.ListDocumentsFn not set")
	}
	return m.ListDocumentsFn(ctx, artefactID, collection, opts, caller)
}

func (m *MockDocDB) QueryDocuments(ctx context.Context, artefactID domain.ArtefactID, collection string, spec docdbport.QuerySpec, caller docdbport.Caller) (docdbport.QueryResult, error) {
	if m.QueryDocumentsFn == nil {
		panic("MockDocDB.QueryDocumentsFn not set")
	}
	return m.QueryDocumentsFn(ctx, artefactID, collection, spec, caller)
}

func (m *MockDocDB) GetDocument(ctx context.Context, artefactID domain.ArtefactID, collection, id string, caller docdbport.Caller) (docdbport.Document, error) {
	if m.GetDocumentFn == nil {
		panic("MockDocDB.GetDocumentFn not set")
	}
	return m.GetDocumentFn(ctx, artefactID, collection, id, caller)
}

func (m *MockDocDB) PutDocument(ctx context.Context, artefactID domain.ArtefactID, collection, id string, data json.RawMessage, expectedVersion *int, caller docdbport.Caller) (docdbport.Document, error) {
	if m.PutDocumentFn == nil {
		panic("MockDocDB.PutDocumentFn not set")
	}
	return m.PutDocumentFn(ctx, artefactID, collection, id, data, expectedVersion, caller)
}

func (m *MockDocDB) DeleteDocument(ctx context.Context, artefactID domain.ArtefactID, collection, id string, caller docdbport.Caller) error {
	if m.DeleteDocumentFn == nil {
		panic("MockDocDB.DeleteDocumentFn not set")
	}
	return m.DeleteDocumentFn(ctx, artefactID, collection, id, caller)
}

func (m *MockDocDB) GetRules(ctx context.Context, artefactID domain.ArtefactID) (docdbport.Rules, error) {
	if m.GetRulesFn == nil {
		panic("MockDocDB.GetRulesFn not set")
	}
	return m.GetRulesFn(ctx, artefactID)
}

func (m *MockDocDB) SetRules(ctx context.Context, artefactID domain.ArtefactID, rules docdbport.Rules) (docdbport.Rules, error) {
	if m.SetRulesFn == nil {
		panic("MockDocDB.SetRulesFn not set")
	}
	return m.SetRulesFn(ctx, artefactID, rules)
}

func (m *MockDocDB) UsedBytes(ctx context.Context, ids []domain.ArtefactID) (map[domain.ArtefactID]int64, error) {
	if m.UsedBytesFn == nil {
		panic("MockDocDB.UsedBytesFn not set")
	}
	return m.UsedBytesFn(ctx, ids)
}
