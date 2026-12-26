// Package controlporttest provides function-field mocks of the controlport bridges.
package controlporttest

import (
	"context"

	"github.com/JLugagne/capsilo/internal/admin/domain"
	"github.com/JLugagne/capsilo/internal/admin/domain/controlport"
)

type MockPolicy struct {
	GetFn    func(ctx context.Context) (domain.PublicAccessPolicy, error)
	SetFn    func(ctx context.Context, p domain.PublicAccessPolicy) (domain.PublicAccessPolicy, error)
	ImpactFn func(ctx context.Context, mode string) (domain.PublicAccessImpact, error)
}

func (m *MockPolicy) Impact(ctx context.Context, mode string) (domain.PublicAccessImpact, error) {
	if m.ImpactFn == nil {
		panic("MockPolicy.ImpactFn not set")
	}
	return m.ImpactFn(ctx, mode)
}

var _ controlport.Policy = (*MockPolicy)(nil)

func (m *MockPolicy) Get(ctx context.Context) (domain.PublicAccessPolicy, error) {
	if m.GetFn == nil {
		panic("MockPolicy.GetFn not set")
	}
	return m.GetFn(ctx)
}

func (m *MockPolicy) Set(ctx context.Context, p domain.PublicAccessPolicy) (domain.PublicAccessPolicy, error) {
	if m.SetFn == nil {
		panic("MockPolicy.SetFn not set")
	}
	return m.SetFn(ctx, p)
}

type MockQuotas struct {
	DefaultQuotaFn func() int64
	StorageFn      func(ctx context.Context, ids []string) (map[string]domain.StorageFigures, error)
	SetFn          func(ctx context.Context, userID string, maxBytes int64) error
	DeleteFn       func(ctx context.Context, userID string) error
}

var _ controlport.Quotas = (*MockQuotas)(nil)

func (m *MockQuotas) DefaultQuota() int64 {
	if m.DefaultQuotaFn == nil {
		panic("MockQuotas.DefaultQuotaFn not set")
	}
	return m.DefaultQuotaFn()
}

func (m *MockQuotas) Storage(ctx context.Context, ids []string) (map[string]domain.StorageFigures, error) {
	if m.StorageFn == nil {
		panic("MockQuotas.StorageFn not set")
	}
	return m.StorageFn(ctx, ids)
}

func (m *MockQuotas) Set(ctx context.Context, userID string, maxBytes int64) error {
	if m.SetFn == nil {
		panic("MockQuotas.SetFn not set")
	}
	return m.SetFn(ctx, userID, maxBytes)
}

func (m *MockQuotas) Delete(ctx context.Context, userID string) error {
	if m.DeleteFn == nil {
		panic("MockQuotas.DeleteFn not set")
	}
	return m.DeleteFn(ctx, userID)
}

type MockDirectory struct {
	ListFn func(ctx context.Context, query, cursor string, limit int) ([]domain.DirectoryUser, string, error)
	FindFn func(ctx context.Context, id string) (domain.DirectoryUser, error)
}

var _ controlport.Directory = (*MockDirectory)(nil)

func (m *MockDirectory) List(ctx context.Context, query, cursor string, limit int) ([]domain.DirectoryUser, string, error) {
	if m.ListFn == nil {
		panic("MockDirectory.ListFn not set")
	}
	return m.ListFn(ctx, query, cursor, limit)
}

func (m *MockDirectory) Find(ctx context.Context, id string) (domain.DirectoryUser, error) {
	if m.FindFn == nil {
		panic("MockDirectory.FindFn not set")
	}
	return m.FindFn(ctx, id)
}
