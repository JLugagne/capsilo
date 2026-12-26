// Package policyrepotest provides a function-field mock of policyrepo.PolicyRepository.
package policyrepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/policyrepo"
)

type MockPolicyRepository struct {
	GetFn              func(ctx context.Context) (domain.PublicAccessPolicy, error)
	SetFn              func(ctx context.Context, p domain.PublicAccessPolicy, now time.Time) error
	CountPublicLinksFn func(ctx context.Context, now time.Time) (map[domain.AccessLevel]int64, error)
}

var _ policyrepo.PolicyRepository = (*MockPolicyRepository)(nil)

func (m *MockPolicyRepository) Get(ctx context.Context) (domain.PublicAccessPolicy, error) {
	if m.GetFn == nil {
		panic("MockPolicyRepository.GetFn not set")
	}
	return m.GetFn(ctx)
}

func (m *MockPolicyRepository) Set(ctx context.Context, p domain.PublicAccessPolicy, now time.Time) error {
	if m.SetFn == nil {
		panic("MockPolicyRepository.SetFn not set")
	}
	return m.SetFn(ctx, p, now)
}

func (m *MockPolicyRepository) CountPublicLinks(ctx context.Context, now time.Time) (map[domain.AccessLevel]int64, error) {
	if m.CountPublicLinksFn == nil {
		panic("MockPolicyRepository.CountPublicLinksFn not set")
	}
	return m.CountPublicLinksFn(ctx, now)
}
