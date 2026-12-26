// Package statsporttest provides function-field mocks of the statsport interfaces.
package statsporttest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/admin/domain"
	"github.com/JLugagne/capsilo/internal/admin/domain/statsport"
)

type MockUsers struct {
	UserStatsFn           func(ctx context.Context, activeSince time.Time) (domain.UserStats, error)
	SecurityEventCountsFn func(ctx context.Context, since time.Time) (map[string]int64, error)
}

var _ statsport.Users = (*MockUsers)(nil)

func (m *MockUsers) UserStats(ctx context.Context, activeSince time.Time) (domain.UserStats, error) {
	if m.UserStatsFn == nil {
		panic("MockUsers.UserStatsFn not set")
	}
	return m.UserStatsFn(ctx, activeSince)
}

func (m *MockUsers) SecurityEventCounts(ctx context.Context, since time.Time) (map[string]int64, error) {
	if m.SecurityEventCountsFn == nil {
		panic("MockUsers.SecurityEventCountsFn not set")
	}
	return m.SecurityEventCountsFn(ctx, since)
}

type MockArtefacts struct {
	ArtefactAggregatesFn func(ctx context.Context) (domain.ArtefactAggregates, error)
}

var _ statsport.Artefacts = (*MockArtefacts)(nil)

func (m *MockArtefacts) ArtefactAggregates(ctx context.Context) (domain.ArtefactAggregates, error) {
	if m.ArtefactAggregatesFn == nil {
		panic("MockArtefacts.ArtefactAggregatesFn not set")
	}
	return m.ArtefactAggregatesFn(ctx)
}

type MockDocDBs struct {
	DocDBStatsFn func(ctx context.Context) (domain.DocDBStats, error)
}

var _ statsport.DocDBs = (*MockDocDBs)(nil)

func (m *MockDocDBs) DocDBStats(ctx context.Context) (domain.DocDBStats, error) {
	if m.DocDBStatsFn == nil {
		panic("MockDocDBs.DocDBStatsFn not set")
	}
	return m.DocDBStatsFn(ctx)
}
