// Package identity is the composition root of the identity bounded context.
package identity

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/app"
	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/sso"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
	httpinbound "github.com/JLugagne/capsilo/internal/identity/inbound/http"
	"github.com/JLugagne/capsilo/internal/identity/outbound/oidcadapter"
	"github.com/JLugagne/capsilo/internal/identity/outbound/pgadapter"
	"github.com/JLugagne/capsilo/internal/identity/outbound/samladapter"
	"github.com/JLugagne/capsilo/internal/pkg/config"
	"github.com/JLugagne/capsilo/internal/pkg/postgres"
	"github.com/JLugagne/capsilo/internal/pkg/renderhost"
	"github.com/gorilla/mux"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Deps are the shared resources wired into the identity context (backend / all-in-one).
type Deps struct {
	Ctx        context.Context
	Router     *mux.Router
	Pool       *pgxpool.Pool
	AuthConfig config.AuthConfig
	AppOrigin  string
	// RenderHost is the artefact domain; requests from any artefact origin are refused.
	RenderHost       renderhost.Host
	CookieSecure     bool
	TrustedProxyHops int
	MasterKey        []byte
	Log              *slog.Logger
	OIDCOverride     sso.OIDCProvider
	SAMLOverride     sso.SAMLProvider
}

// Module exposes identity ports and HTTP guards to other contexts.
type Module struct {
	app        *app.App
	pool       *pgxpool.Pool
	appOrigin  string
	renderHost renderhost.Host
	admins     domain.AdminGroups
}

func (m *Module) AuthQueries() authuc.AuthQueries               { return m.app }
func (m *Module) RenderAuthCommands() authuc.RenderAuthCommands { return m.app }
func (m *Module) RenderAuthQueries() authuc.RenderAuthQueries   { return m.app }

// InstanceStatsQueries serves user aggregates to the admin context.
func (m *Module) InstanceStatsQueries() authuc.InstanceStatsQueries { return m.app }

// UserDirectory lists users for the admin context (backend only).
func (m *Module) UserDirectory() authuc.UserDirectoryAdmin { return m.app }

// RunSecurityEventPurger deletes security events past their retention now and then
// every interval until ctx ends. Backend pod only.
func (m *Module) RunSecurityEventPurger(ctx context.Context, every time.Duration, log *slog.Logger) error {
	if every <= 0 {
		every = time.Hour
	}
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		if n, err := m.app.PurgeExpiredSecurityEvents(ctx); err != nil && log != nil && ctx.Err() == nil {
			log.ErrorContext(ctx, "security event purge failed", "error", err)
		} else if n > 0 && log != nil {
			log.InfoContext(ctx, "security events purged", "purged", n)
		}
		if m.pool != nil {
			if n, err := pgadapter.PurgeExpiredAuthRows(ctx, m.pool, time.Now().UTC()); err != nil && log != nil && ctx.Err() == nil {
				log.ErrorContext(ctx, "expired auth rows purge failed", "error", err)
			} else if n > 0 && log != nil {
				log.InfoContext(ctx, "expired auth rows purged", "purged", n)
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// RequireUser returns middleware accepting session cookie or Bearer token.
func (m *Module) RequireUser(next http.Handler) http.Handler {
	return httpinbound.RequireUser(m.app, m.appOrigin, m.renderHost, m.admins)(next)
}

// OptionalUser returns middleware for routes open to anonymous visitors too: same
// origin guards as RequireUser, a principal only when valid credentials are present.
func (m *Module) OptionalUser(next http.Handler) http.Handler {
	return httpinbound.OptionalUser(m.app, m.appOrigin, m.renderHost)(next)
}

// RequireAdmin returns middleware admitting only cookie sessions of members of
// auth.admin_groups (never PATs or OAuth tokens). Admin routes still get no access to
// content: they must only expose aggregates and instance-level settings.
func (m *Module) RequireAdmin(next http.Handler) http.Handler {
	return httpinbound.RequireAdmin(m.app, m.appOrigin, m.renderHost, m.admins)(next)
}

// RequireBearer returns middleware accepting Bearer OAuth 2.1 / PAT tokens (for MCP).
func (m *Module) RequireBearer(next http.Handler) http.Handler {
	return httpinbound.RequireBearer(m.app, m.appOrigin, m.renderHost)(next)
}

// Migrate applies identity SQL migrations idempotently.
func Migrate(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	return postgres.Migrate(ctx, pool, pgadapter.Migrations(), "identity", log)
}

// New wires the full identity context for the backend pod.
func New(d Deps) (*Module, error) {
	if d.RenderHost.Domain() == "" {
		return nil, errors.New("identity: RenderHost (artefact domain) is required")
	}
	if err := Migrate(d.Ctx, d.Pool, d.Log); err != nil {
		return nil, err
	}

	oidcProv := d.OIDCOverride
	if oidcProv == nil && d.AuthConfig.OIDC.Enabled {
		p, err := oidcadapter.New(d.Ctx, oidcadapter.Config{
			IssuerURL:    d.AuthConfig.OIDC.IssuerURL,
			ClientID:     d.AuthConfig.OIDC.ClientID,
			ClientSecret: d.AuthConfig.OIDC.ClientSecret,
			RedirectURL:  d.AuthConfig.OIDC.RedirectURL,
			GroupsClaim:  d.AuthConfig.OIDC.GroupsClaim,
			Scopes:       d.AuthConfig.OIDC.Scopes,
		})
		if err != nil {
			return nil, err
		}
		oidcProv = p
	}

	samlProv := d.SAMLOverride
	if samlProv == nil && d.AuthConfig.SAML.Enabled {
		p, err := samladapter.New(d.Ctx, samladapter.Config{
			EntityID:        d.AuthConfig.SAML.EntityID,
			ACSURL:          d.AuthConfig.SAML.ACSURL,
			IDPMetadataURL:  d.AuthConfig.SAML.IDPMetadataURL,
			CertPath:        d.AuthConfig.SAML.CertPath,
			KeyPath:         d.AuthConfig.SAML.KeyPath,
			GroupsAttribute: d.AuthConfig.SAML.GroupsAttribute,
			EmailAttribute:  d.AuthConfig.SAML.EmailAttribute,
			NameAttribute:   d.AuthConfig.SAML.NameAttribute,
			StateStore:      samladapter.NewPGStateStore(d.Pool),
		})
		if err != nil {
			return nil, err
		}
		samlProv = p
	}

	application := app.New(app.Deps{
		Users:           pgadapter.NewUserRepository(d.Pool),
		Sessions:        pgadapter.NewSessionRepository(d.Pool),
		PATs:            pgadapter.NewPATRepository(d.Pool),
		OAuth:           pgadapter.NewOAuthRepository(d.Pool),
		Tickets:         pgadapter.NewTicketRepository(d.Pool),
		SecurityEvents:  pgadapter.NewSecurityEventRepository(d.Pool),
		OIDC:            oidcProv,
		SAML:            samlProv,
		DevLoginEnabled: d.AuthConfig.DevLoginEnabled,
		SessionTTL:      d.AuthConfig.SessionTTL,
		TicketTTL:       d.AuthConfig.TicketTTL,
		RenderTokenTTL:  d.AuthConfig.RenderTokenTTL,
		OAuthAccessTTL:  d.AuthConfig.OAuthAccessTTL,
	})

	admins := domain.NewAdminGroups(d.AuthConfig.AdminGroups)
	if d.Router != nil {
		api := d.Router.PathPrefix("/api/v1").Subrouter()
		httpinbound.SetupRouter(d.Router, api, application, httpinbound.Config{
			AppOrigin:        d.AppOrigin,
			RenderHost:       d.RenderHost,
			CookieSecure:     d.CookieSecure,
			TrustedProxyHops: d.TrustedProxyHops,
			CSRFKey:          d.MasterKey,
			OIDCEnabled:      oidcProv != nil,
			SAMLEnabled:      samlProv != nil,
			DevEnabled:       d.AuthConfig.DevLoginEnabled,
			AdminGroups:      admins,
		})
	}
	return &Module{app: application, pool: d.Pool, appOrigin: d.AppOrigin, renderHost: d.RenderHost, admins: admins}, nil
}

// NewRenderOnlyModule wires ONLY the render ticket / render session ports using
// the limited-privilege frontend Postgres pool (no access to users, sessions, PATs, or OAuth).
func NewRenderOnlyModule(pool *pgxpool.Pool, renderTokenTTL time.Duration) *Module {
	application := app.New(app.Deps{
		Tickets:        pgadapter.NewTicketRepository(pool),
		RenderTokenTTL: renderTokenTTL,
	})
	return &Module{app: application}
}
