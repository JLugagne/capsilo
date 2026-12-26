// Package queries holds read-side HTTP handlers for identity.
package queries

import (
	"net/http"
	"strconv"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
	"github.com/JLugagne/capsilo/internal/identity/inbound/http/converters"
	"github.com/JLugagne/capsilo/internal/identity/inbound/http/shared"
	"github.com/JLugagne/capsilo/internal/pkg/authctx"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	v1 "github.com/JLugagne/capsilo/pkg/identity/http/v1"
	"github.com/gorilla/mux"
)

// App is the narrow query surface needed by identity read handlers.
type App interface {
	authuc.AuthCommands
	authuc.AuthQueries
	authuc.PATQueries
	authuc.SecurityEventQueries
}

// Config configures public discovery metadata.
type Config struct {
	AppOrigin   string
	OIDCEnabled bool
	SAMLEnabled bool
	DevEnabled  bool
}

type svc struct {
	app App
	cfg Config
}

// SetupPublicRouter mounts public discovery and SAML metadata routes.
func SetupPublicRouter(root *mux.Router, app App, cfg Config) {
	s := svc{app: app, cfg: cfg}
	root.HandleFunc("/auth/providers", s.providers).Methods(http.MethodGet)
	root.HandleFunc("/auth/saml/metadata", s.samlMetadata).Methods(http.MethodGet)
	root.HandleFunc("/.well-known/oauth-protected-resource", s.oauthProtectedResource).Methods(http.MethodGet)
	root.HandleFunc("/.well-known/oauth-authorization-server", s.oauthAuthorizationServer).Methods(http.MethodGet)
}

func requireSession(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := authctx.FromContext(r.Context())
		if !ok || p.AuthMethod != "session" {
			httpjson.Error(w, r, http.StatusForbidden, "SESSION_REQUIRED", "PAT management requires a browser session, not a token")
			return
		}
		next(w, r)
	}
}

// SetupProtectedRouter mounts authenticated read routes on api (/api/v1).
func SetupProtectedRouter(api *mux.Router, app App, cfg Config) {
	s := svc{app: app, cfg: cfg}
	api.HandleFunc("/me", shared.WithActor(s.me)).Methods(http.MethodGet)
	api.HandleFunc("/pats", requireSession(shared.WithActor(s.listPATs))).Methods(http.MethodGet)
	api.HandleFunc("/me/security-events", shared.WithActor(s.listSecurityEvents)).Methods(http.MethodGet)
}

func (s svc) providers(w http.ResponseWriter, r *http.Request) {
	httpjson.Respond(w, r, http.StatusOK, v1.AuthProvidersResponse{
		OIDC:     s.cfg.OIDCEnabled,
		SAML:     s.cfg.SAMLEnabled,
		DevLogin: s.cfg.DevEnabled,
	})
}

func (s svc) samlMetadata(w http.ResponseWriter, r *http.Request) {
	xmlBytes, err := s.app.SAMLMetadata()
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/samlmetadata+xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(xmlBytes)
}

func (s svc) oauthProtectedResource(w http.ResponseWriter, r *http.Request) {
	httpjson.Respond(w, r, http.StatusOK, map[string]any{
		"resource":                 s.cfg.AppOrigin + "/mcp",
		"authorization_servers":    []string{s.cfg.AppOrigin},
		"bearer_methods_supported": []string{"header"},
		"scopes_supported":         []string{"mcp"},
	})
}

func (s svc) oauthAuthorizationServer(w http.ResponseWriter, r *http.Request) {
	httpjson.Respond(w, r, http.StatusOK, map[string]any{
		"issuer":                                s.cfg.AppOrigin,
		"authorization_endpoint":                s.cfg.AppOrigin + "/oauth/authorize",
		"token_endpoint":                        s.cfg.AppOrigin + "/oauth/token",
		"registration_endpoint":                 s.cfg.AppOrigin + "/oauth/register",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none"},
		"scopes_supported":                      []string{"mcp"},
	})
}

func (s svc) me(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	u, err := s.app.FindUserByID(r.Context(), actor.UserID)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := converters.ToPublicUser(u)
	if p, ok := authctx.FromContext(r.Context()); ok {
		out.IsAdmin = p.Admin
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) listPATs(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	pats, err := s.app.ListPATs(r.Context(), actor)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	out := make([]v1.PAT, 0, len(pats))
	for _, p := range pats {
		out = append(out, converters.ToPublicPAT(p))
	}
	httpjson.Respond(w, r, http.StatusOK, out)
}

func (s svc) listSecurityEvents(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	limit := 0
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			httpjson.Error(w, r, http.StatusBadRequest, "INVALID_LIMIT", "limit must be an integer")
			return
		}
		limit = n
	}
	page, err := s.app.ListSecurityEvents(r.Context(), actor, q.Get("before"), limit)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicSecurityEventPage(page))
}
