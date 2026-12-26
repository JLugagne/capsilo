// Package app implements the identity bounded context's use cases.
package app

import (
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/oauthrepo"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/patrepo"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/securityeventrepo"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/sessionrepo"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/ticketrepo"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/userrepo"
	"github.com/JLugagne/capsilo/internal/identity/domain/sso"
)

// Deps holds all collaborators and policy parameters for the identity App.
type Deps struct {
	Users    userrepo.UserRepository
	Sessions sessionrepo.SessionRepository
	PATs     patrepo.PATRepository
	OAuth    oauthrepo.OAuthRepository
	Tickets  ticketrepo.TicketRepository
	// SecurityEvents is nil on the restricted frontend pod; nil records nothing.
	SecurityEvents  securityeventrepo.SecurityEventRepository
	OIDC            sso.OIDCProvider
	SAML            sso.SAMLProvider
	DevLoginEnabled bool
	SessionTTL      time.Duration
	TicketTTL       time.Duration
	RenderTokenTTL  time.Duration
	OAuthAccessTTL  time.Duration
	Now             func() time.Time
}

// App implements every identity use-case port.
type App struct {
	users           userrepo.UserRepository
	sessions        sessionrepo.SessionRepository
	pats            patrepo.PATRepository
	oauth           oauthrepo.OAuthRepository
	tickets         ticketrepo.TicketRepository
	securityEvents  securityeventrepo.SecurityEventRepository
	oidc            sso.OIDCProvider
	saml            sso.SAMLProvider
	devLoginEnabled bool
	sessionTTL      time.Duration
	ticketTTL       time.Duration
	renderTokenTTL  time.Duration
	oauthAccessTTL  time.Duration
	now             func() time.Time
}

func New(d Deps) *App {
	now := d.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	sessionTTL := d.SessionTTL
	if sessionTTL <= 0 {
		sessionTTL = 24 * time.Hour
	}
	ticketTTL := d.TicketTTL
	if ticketTTL <= 0 {
		ticketTTL = 30 * time.Second
	}
	renderTokenTTL := d.RenderTokenTTL
	if renderTokenTTL <= 0 {
		renderTokenTTL = 2 * time.Hour
	}
	oauthTTL := d.OAuthAccessTTL
	if oauthTTL <= 0 {
		oauthTTL = time.Hour
	}
	return &App{
		users:           d.Users,
		sessions:        d.Sessions,
		pats:            d.PATs,
		oauth:           d.OAuth,
		tickets:         d.Tickets,
		securityEvents:  d.SecurityEvents,
		oidc:            d.OIDC,
		saml:            d.SAML,
		devLoginEnabled: d.DevLoginEnabled,
		sessionTTL:      sessionTTL,
		ticketTTL:       ticketTTL,
		renderTokenTTL:  renderTokenTTL,
		oauthAccessTTL:  oauthTTL,
		now:             now,
	}
}

func requireActor(actor *domain.Actor) error {
	if actor == nil || actor.UserID == "" {
		return domain.ErrActorRequired
	}
	return nil
}
