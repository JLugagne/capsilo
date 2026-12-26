// Package changepubtest provides function-based test doubles for changepub.
package changepubtest

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/changepub"
)

type MockPublisher struct {
	PublishChangeFn func(ctx context.Context, evt changepub.Change) error
}

var _ changepub.Publisher = (*MockPublisher)(nil)

func (m *MockPublisher) PublishChange(ctx context.Context, evt changepub.Change) error {
	if m.PublishChangeFn == nil {
		panic("MockPublisher.PublishChangeFn not set")
	}
	return m.PublishChangeFn(ctx, evt)
}

type MockSubscriber struct {
	ListenFn func(ctx context.Context, handle changepub.Handler) error
}

var _ changepub.Subscriber = (*MockSubscriber)(nil)

func (m *MockSubscriber) Listen(ctx context.Context, handle changepub.Handler) error {
	if m.ListenFn == nil {
		panic("MockSubscriber.ListenFn not set")
	}
	return m.ListenFn(ctx, handle)
}
