// Package http is the identity context's HTTP inbound adapter and auth middleware.
package http

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
	"github.com/JLugagne/capsilo/internal/identity/inbound/http/commands"
	"github.com/JLugagne/capsilo/internal/identity/inbound/http/queries"
	"github.com/JLugagne/capsilo/internal/identity/inbound/http/shared"
	"github.com/JLugagne/capsilo/internal/pkg/authctx"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	"github.com/JLugagne/capsilo/internal/pkg/renderhost"
	"github.com/gorilla/mux"
)

// App is satisfied by *app.App.
type App interface {
	commands.App
	queries.App
}

// Config configures identity HTTP routes and middlewares.
type Config struct {
	AppOrigin        string
	RenderHost       renderhost.Host
	CookieSecure     bool
	TrustedProxyHops int
	CSRFKey          []byte
	OIDCEnabled      bool
	SAMLEnabled      bool
	DevEnabled       bool
	AdminGroups      domain.AdminGroups
}

// SetupRouter mounts public auth/OAuth routes on root and protected routes under /api/v1.
func SetupRouter(root *mux.Router, api *mux.Router, a App, cfg Config) {
	commands.SetupPublicRouter(root, a, commands.Config{
		AppOrigin:        cfg.AppOrigin,
		RenderHost:       cfg.RenderHost,
		CookieSecure:     cfg.CookieSecure,
		TrustedProxyHops: cfg.TrustedProxyHops,
		CSRFKey:          cfg.CSRFKey,
	})
	queries.SetupPublicRouter(root, a, queries.Config{
		AppOrigin:   cfg.AppOrigin,
		OIDCEnabled: cfg.OIDCEnabled,
		SAMLEnabled: cfg.SAMLEnabled,
		DevEnabled:  cfg.DevEnabled,
	})

	protected := api.NewRoute().Subrouter()
	protected.Use(mux.MiddlewareFunc(RequireUser(a, cfg.AppOrigin, cfg.RenderHost, cfg.AdminGroups)))
	commands.SetupProtectedRouter(protected, a, commands.Config{
		AppOrigin:    cfg.AppOrigin,
		CookieSecure: cfg.CookieSecure,
	})
	queries.SetupProtectedRouter(protected, a, queries.Config{
		AppOrigin:   cfg.AppOrigin,
		OIDCEnabled: cfg.OIDCEnabled,
		SAMLEnabled: cfg.SAMLEnabled,
		DevEnabled:  cfg.DevEnabled,
	})
}

// isAllowedDashboardOrigin checks whether an Origin header matches appOrigin
// (or its localhost equivalent when appOrigin uses *.localhost in local dev).
// Explicitly rejects "null" (opaque sandboxed iframe origins).
func isAllowedDashboardOrigin(origin, appOrigin string) bool {
	o := strings.TrimRight(strings.TrimSpace(origin), "/")
	if o == "" || strings.EqualFold(o, "null") {
		return false
	}
	base := strings.TrimRight(strings.TrimSpace(appOrigin), "/")
	if strings.EqualFold(o, base) {
		return true
	}
	// Allow localhost:<port> when appOrigin is app.localhost:<port> (Docker Compose dev).
	if bu, err := url.Parse(base); err == nil && strings.HasSuffix(strings.ToLower(bu.Hostname()), ".localhost") {
		alt := bu.Scheme + "://localhost"
		if p := bu.Port(); p != "" {
			alt += ":" + p
		}
		if strings.EqualFold(o, alt) {
			return true
		}
	}
	return false
}

// isArtefactOrigin reports whether an Origin header belongs to the artefact domain
// (any <uuid>.<artefact domain>, or the bare domain).
func isArtefactOrigin(origin string, renderHost renderhost.Host) bool {
	u, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || u.Host == "" {
		return false
	}
	return renderHost.IsUnderDomain(u.Host)
}

// rejectSandboxOrigins refuses opaque origins (Origin: null) and every artefact origin,
// whatever credentials the request carries. Reports whether the request was rejected.
func rejectSandboxOrigins(w http.ResponseWriter, r *http.Request, renderHost renderhost.Host, what string) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if strings.EqualFold(origin, "null") {
		httpjson.Error(w, r, http.StatusForbidden, "SANDBOX_ORIGIN_FORBIDDEN", "sandboxed opaque origin cannot access "+what)
		return true
	}
	if isArtefactOrigin(origin, renderHost) {
		httpjson.Error(w, r, http.StatusForbidden, "ARTEFACT_ORIGIN_FORBIDDEN", "artefact origins cannot access "+what)
		return true
	}
	return false
}

// RequireUser authenticates via Bearer token (PAT / OAuth 2.1) or control-plane session cookie.
// Strictly blocks opaque origins (Origin: null), every artefact origin (<uuid>.<artefact
// domain>) and cross-site cookie requests, so artefacts can NEVER call /api/v1/*.
// Sessions of members of admins are flagged authctx.Principal.Admin; tokens never are.
func RequireUser(q authuc.AuthQueries, appOrigin string, renderHost renderhost.Host, admins domain.AdminGroups) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")

			origin := strings.TrimSpace(r.Header.Get("Origin"))
			if rejectSandboxOrigins(w, r, renderHost, "control-plane API") {
				return
			}

			if raw, ok := bearerToken(r); ok {
				u, method, scopes, err := q.AuthenticateBearer(r.Context(), raw)
				if err != nil {
					httpjson.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "invalid bearer token")
					return
				}
				if !slices.Contains(scopes, domain.ScopeAPI) {
					httpjson.Error(w, r, http.StatusForbidden, "INSUFFICIENT_SCOPE", "token lacks required api scope")
					return
				}
				ctx := authctx.WithPrincipal(r.Context(), authctx.Principal{
					UserID:      string(u.ID()),
					Email:       u.Email(),
					DisplayName: u.DisplayName(),
					Groups:      u.Groups(),
					Scopes:      scopes,
					AuthMethod:  method,
				})
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			// Cookie-authenticated control-plane requests MUST be same-origin (never cross-site / same-site / sandboxed).
			if sfs := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); sfs != "" && !strings.EqualFold(sfs, "same-origin") && !strings.EqualFold(sfs, "none") {
				httpjson.Error(w, r, http.StatusForbidden, "CROSS_SITE_FORBIDDEN", "cross-site cookie access is forbidden")
				return
			}
			if origin != "" && appOrigin != "" && !isAllowedDashboardOrigin(origin, appOrigin) {
				httpjson.Error(w, r, http.StatusForbidden, "INVALID_ORIGIN", "origin not allowed for control-plane API")
				return
			}

			c, err := r.Cookie(shared.SessionCookieName)
			if err != nil || c.Value == "" {
				httpjson.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
				return
			}
			u, err := q.AuthenticateSession(r.Context(), c.Value)
			if err != nil {
				httpjson.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "invalid or expired session")
				return
			}
			ctx := authctx.WithPrincipal(r.Context(), authctx.Principal{
				UserID:      string(u.ID()),
				Email:       u.Email(),
				DisplayName: u.DisplayName(),
				Groups:      u.Groups(),
				AuthMethod:  "session",
				Admin:       admins.Grants(u.Groups()),
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// OptionalUser is RequireUser for routes that also serve anonymous visitors, with the
// same origin guards and CORP same-origin: Origin: null and artefact origins are refused
// whatever the credentials, and every request without a bearer token (cookie or
// anonymous) must be same-site and from the app origin. A valid bearer token or session
// cookie yields a principal; an invalid bearer token is a 401, while a missing or stale
// session cookie leaves the request anonymous, with no principal.
func OptionalUser(q authuc.AuthQueries, appOrigin string, renderHost renderhost.Host) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
			if rejectSandboxOrigins(w, r, renderHost, "this API") {
				return
			}
			if raw, ok := bearerToken(r); ok {
				u, method, scopes, err := q.AuthenticateBearer(r.Context(), raw)
				if err != nil {
					httpjson.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "invalid bearer token")
					return
				}
				if !slices.Contains(scopes, domain.ScopeAPI) {
					httpjson.Error(w, r, http.StatusForbidden, "INSUFFICIENT_SCOPE", "token lacks required api scope")
					return
				}
				next.ServeHTTP(w, r.WithContext(authctx.WithPrincipal(r.Context(), authctx.Principal{
					UserID:      string(u.ID()),
					Email:       u.Email(),
					DisplayName: u.DisplayName(),
					Groups:      u.Groups(),
					Scopes:      scopes,
					AuthMethod:  method,
				})))
				return
			}
			if sfs := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); sfs != "" && !strings.EqualFold(sfs, "same-origin") && !strings.EqualFold(sfs, "none") {
				httpjson.Error(w, r, http.StatusForbidden, "CROSS_SITE_FORBIDDEN", "cross-site access is forbidden")
				return
			}
			if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" && appOrigin != "" && !isAllowedDashboardOrigin(origin, appOrigin) {
				httpjson.Error(w, r, http.StatusForbidden, "INVALID_ORIGIN", "origin not allowed for this API")
				return
			}
			if c, err := r.Cookie(shared.SessionCookieName); err == nil && c.Value != "" {
				if u, err := q.AuthenticateSession(r.Context(), c.Value); err == nil {
					next.ServeHTTP(w, r.WithContext(authctx.WithPrincipal(r.Context(), authctx.Principal{
						UserID:      string(u.ID()),
						Email:       u.Email(),
						DisplayName: u.DisplayName(),
						Groups:      u.Groups(),
						AuthMethod:  "session",
					})))
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireAdmin runs RequireUser, then admits only admin cookie sessions: PATs and OAuth
// tokens are refused even for admins, so a leaked token never carries admin power.
func RequireAdmin(q authuc.AuthQueries, appOrigin string, renderHost renderhost.Host, admins domain.AdminGroups) func(http.Handler) http.Handler {
	user := RequireUser(q, appOrigin, renderHost, admins)
	return func(next http.Handler) http.Handler {
		return user(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			p, ok := authctx.FromContext(r.Context())
			switch {
			case !ok:
				httpjson.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
			case p.AuthMethod != "session":
				httpjson.Error(w, r, http.StatusForbidden, "ADMIN_SESSION_REQUIRED", "administration requires a browser session, not a token")
			case !p.Admin:
				httpjson.Error(w, r, http.StatusForbidden, "ADMIN_REQUIRED", "administrator group membership required")
			default:
				next.ServeHTTP(w, r)
			}
		}))
	}
}

// RequireBearer authenticates MCP clients via Bearer OAuth 2.1 token or PAT,
// emitting RFC 9728 WWW-Authenticate resource_metadata on 401.
func RequireBearer(q authuc.AuthQueries, appOrigin string, renderHost renderhost.Host) func(http.Handler) http.Handler {
	challenge := fmt.Sprintf(`Bearer resource_metadata="%s/.well-known/oauth-protected-resource"`, appOrigin)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
			if rejectSandboxOrigins(w, r, renderHost, "MCP") {
				return
			}
			raw, ok := bearerToken(r)
			if !ok {
				w.Header().Set("WWW-Authenticate", challenge)
				httpjson.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "bearer token required")
				return
			}
			u, method, scopes, err := q.AuthenticateBearer(r.Context(), raw)
			if err != nil {
				w.Header().Set("WWW-Authenticate", challenge)
				httpjson.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "invalid or expired bearer token")
				return
			}
			if !slices.Contains(scopes, domain.ScopeMCP) {
				httpjson.Error(w, r, http.StatusForbidden, "INSUFFICIENT_SCOPE", "token lacks required mcp scope")
				return
			}
			ctx := authctx.WithPrincipal(r.Context(), authctx.Principal{
				UserID:      string(u.ID()),
				Email:       u.Email(),
				DisplayName: u.DisplayName(),
				Groups:      u.Groups(),
				Scopes:      scopes,
				AuthMethod:  method,
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func bearerToken(r *http.Request) (string, bool) {
	hdr := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(hdr) < 8 || !strings.EqualFold(hdr[:7], "Bearer ") {
		return "", false
	}
	tok := strings.TrimSpace(hdr[7:])
	return tok, tok != ""
}
