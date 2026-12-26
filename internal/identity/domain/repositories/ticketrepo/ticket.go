// Package ticketrepo declares the outbound persistence port for single-use
// render tickets and artefact-scoped render sessions.
package ticketrepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
)

// TicketRepository persists render tickets and isolated render sessions.
type TicketRepository interface {
	CreateTicket(ctx context.Context, ticket *domain.RenderTicket) error
	// ConsumeTicket atomically marks an unused, unexpired ticket matching tokenHash+artefactID as used.
	// Returns domain.ErrTicketInvalid if missing, already used, expired, or mismatched.
	ConsumeTicket(ctx context.Context, tokenHash, artefactID string, now time.Time) (*domain.RenderTicket, error)

	CreateRenderSession(ctx context.Context, sess *domain.RenderSession) error
	FindRenderSessionByCookieHash(ctx context.Context, cookieHash, artefactID string) (*domain.RenderSession, error)
	FindRenderSessionByTabTokenHash(ctx context.Context, tabTokenHash, artefactID string) (*domain.RenderSession, error)
}
