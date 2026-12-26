// Package versionpubtest provides function-based test doubles for versionpub.
package versionpubtest

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/versionpub"
)

type MockPublisher struct {
	PublishVersionFn func(ctx context.Context, evt versionpub.VersionEvent) error
}

var _ versionpub.Publisher = (*MockPublisher)(nil)

func (m *MockPublisher) PublishVersion(ctx context.Context, evt versionpub.VersionEvent) error {
	if m.PublishVersionFn == nil {
		panic("MockPublisher.PublishVersionFn not set")
	}
	return m.PublishVersionFn(ctx, evt)
}
