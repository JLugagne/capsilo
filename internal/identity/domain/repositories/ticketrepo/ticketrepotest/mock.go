// Package ticketrepotest provides function-based test doubles for ticketrepo.
package ticketrepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/ticketrepo"
)

type MockTicketRepository struct {
	CreateTicketFn                    func(ctx context.Context, ticket *domain.RenderTicket) error
	ConsumeTicketFn                   func(ctx context.Context, tokenHash, artefactID string, now time.Time) (*domain.RenderTicket, error)
	CreateRenderSessionFn             func(ctx context.Context, sess *domain.RenderSession) error
	FindRenderSessionByCookieHashFn   func(ctx context.Context, cookieHash, artefactID string) (*domain.RenderSession, error)
	FindRenderSessionByTabTokenHashFn func(ctx context.Context, tabTokenHash, artefactID string) (*domain.RenderSession, error)
}

var _ ticketrepo.TicketRepository = (*MockTicketRepository)(nil)

func (m *MockTicketRepository) CreateTicket(ctx context.Context, ticket *domain.RenderTicket) error {
	if m.CreateTicketFn == nil {
		panic("MockTicketRepository.CreateTicketFn not set")
	}
	return m.CreateTicketFn(ctx, ticket)
}

func (m *MockTicketRepository) ConsumeTicket(ctx context.Context, tokenHash, artefactID string, now time.Time) (*domain.RenderTicket, error) {
	if m.ConsumeTicketFn == nil {
		panic("MockTicketRepository.ConsumeTicketFn not set")
	}
	return m.ConsumeTicketFn(ctx, tokenHash, artefactID, now)
}

func (m *MockTicketRepository) CreateRenderSession(ctx context.Context, sess *domain.RenderSession) error {
	if m.CreateRenderSessionFn == nil {
		panic("MockTicketRepository.CreateRenderSessionFn not set")
	}
	return m.CreateRenderSessionFn(ctx, sess)
}

func (m *MockTicketRepository) FindRenderSessionByCookieHash(ctx context.Context, cookieHash, artefactID string) (*domain.RenderSession, error) {
	if m.FindRenderSessionByCookieHashFn == nil {
		panic("MockTicketRepository.FindRenderSessionByCookieHashFn not set")
	}
	return m.FindRenderSessionByCookieHashFn(ctx, cookieHash, artefactID)
}

func (m *MockTicketRepository) FindRenderSessionByTabTokenHash(ctx context.Context, tabTokenHash, artefactID string) (*domain.RenderSession, error) {
	if m.FindRenderSessionByTabTokenHashFn == nil {
		panic("MockTicketRepository.FindRenderSessionByTabTokenHashFn not set")
	}
	return m.FindRenderSessionByTabTokenHashFn(ctx, tabTokenHash, artefactID)
}
