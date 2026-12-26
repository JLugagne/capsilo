// Package webhookpubtest provides a function-based test double for webhookpub.
package webhookpubtest

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/webhookpub"
)

type MockSender struct {
	SendFn func(ctx context.Context, url string, body []byte) error
}

var _ webhookpub.Sender = (*MockSender)(nil)

func (m *MockSender) Send(ctx context.Context, url string, body []byte) error {
	if m.SendFn == nil {
		panic("MockSender.SendFn not set")
	}
	return m.SendFn(ctx, url, body)
}
