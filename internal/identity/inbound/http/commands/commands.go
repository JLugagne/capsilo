// Package commands holds write-side HTTP handlers for identity (auth, PATs, OAuth 2.1).
package commands

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
	"github.com/JLugagne/capsilo/internal/identity/inbound/http/converters"
	"github.com/JLugagne/capsilo/internal/identity/inbound/http/shared"
	"github.com/JLugagne/capsilo/internal/pkg/authctx"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	"github.com/JLugagne/capsilo/internal/pkg/logger"
	"github.com/JLugagne/capsilo/internal/pkg/ratelimit"
	"github.com/JLugagne/capsilo/internal/pkg/renderhost"
	v1 "github.com/JLugagne/capsilo/pkg/identity/http/v1"
	"github.com/gorilla/mux"
)

const (
	oidcFlowCookieName    = "capsilo_oidc_flow"
	samlFlowCookieName    = "capsilo_saml_flow"
	oidcFlowTTL           = 5 * time.Minute
	samlFlowTTL           = 10 * time.Minute
	oauthCSRFTTL          = 10 * time.Minute
	oauthRegMaxBodyBytes  = 16 << 10
	oauthFormMaxBodyBytes = 64 << 10
	samlACSMaxBodyBytes   = 512 << 10
	oauthRegLimitPerMin   = 20
	samlLoginLimitPerMin  = 30
	maxPATExpiryDays      = 3650
)

// App is the narrow command surface needed by identity write handlers.
type App interface {
	authuc.AuthCommands
	authuc.AuthQueries
	authuc.PATCommands
	authuc.OAuthCommands
	authuc.OAuthQueries
}

// Config configures cookie security and public URLs.
type Config struct {
	AppOrigin        string
	RenderHost       renderhost.Host
	CookieSecure     bool
	CSRFKey          []byte
	TrustedProxyHops int
}

type svc struct {
	app            App
	cfg            Config
	csrfKey        []byte
	oidcFlowKey    []byte
	samlFlowKey    []byte
	oauthRegLimit  *ratelimit.Limiter
	samlLoginLimit *ratelimit.Limiter
}

func deriveSubkey(master []byte, label string) []byte {
	if len(master) >= 32 {
		if key, err := crypto.DeriveSubkey(master, label); err == nil {
			return key
		}
	}
	if len(master) > 0 {
		mac := hmac.New(sha256.New, master)
		_, _ = mac.Write([]byte(label))
		return mac.Sum(nil)
	}
	fallback := make([]byte, 32)
	_, _ = rand.Read(fallback)
	return fallback
}

// SetupPublicRouter mounts unauthenticated auth & OAuth endpoints on root.
func SetupPublicRouter(root *mux.Router, app App, cfg Config) {
	s := svc{
		app:            app,
		cfg:            cfg,
		csrfKey:        deriveSubkey(cfg.CSRFKey, "capsilo-oauth-csrf-v1"),
		oidcFlowKey:    deriveSubkey(cfg.CSRFKey, "capsilo-oidc-flow-v1"),
		samlFlowKey:    deriveSubkey(cfg.CSRFKey, "capsilo-saml-flow-v1"),
		oauthRegLimit:  ratelimit.New(oauthRegLimitPerMin, time.Minute),
		samlLoginLimit: ratelimit.New(samlLoginLimitPerMin, time.Minute),
	}
	root.HandleFunc("/auth/dev/login", s.devLogin).Methods(http.MethodPost)
	root.HandleFunc("/auth/logout", s.logout).Methods(http.MethodPost)
	root.HandleFunc("/auth/oidc/login", s.oidcLogin).Methods(http.MethodGet)
	root.HandleFunc("/auth/oidc/callback", s.oidcCallback).Methods(http.MethodGet)
	root.HandleFunc("/auth/saml/login", s.samlLogin).Methods(http.MethodGet)
	root.HandleFunc("/auth/saml/acs", s.samlACS).Methods(http.MethodPost)

	// OAuth 2.1 for MCP clients.
	root.HandleFunc("/oauth/register", s.oauthRegister).Methods(http.MethodPost)
	root.HandleFunc("/oauth/authorize", s.oauthAuthorizeGet).Methods(http.MethodGet)
	root.HandleFunc("/oauth/authorize", s.oauthAuthorizePost).Methods(http.MethodPost)
	root.HandleFunc("/oauth/token", s.oauthToken).Methods(http.MethodPost)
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

// SetupProtectedRouter mounts authenticated identity write routes on api (/api/v1).
func SetupProtectedRouter(api *mux.Router, app App, cfg Config) {
	s := svc{app: app, cfg: cfg}
	api.HandleFunc("/pats", requireSession(shared.WithActor(s.createPAT))).Methods(http.MethodPost)
	api.HandleFunc("/pats/{id}", requireSession(shared.WithActor(s.revokePAT))).Methods(http.MethodDelete)
}

func (s svc) devLogin(w http.ResponseWriter, r *http.Request) {
	if !s.checkPublicPostOrigin(w, r) {
		return
	}
	var req v1.DevLoginRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	res, err := s.app.DevLogin(r.Context(), req.Email, req.DisplayName, req.Groups)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	maxAge := int(time.Until(res.ExpiresAt).Seconds())
	shared.SetSessionCookie(w, res.SessionToken, maxAge, s.cfg.CookieSecure)
	httpjson.Respond(w, r, http.StatusOK, converters.ToPublicUser(res.User))
}

func (s svc) logout(w http.ResponseWriter, r *http.Request) {
	if !s.checkPublicPostOrigin(w, r) {
		return
	}
	if c, err := r.Cookie(shared.SessionCookieName); err == nil && c.Value != "" {
		_ = s.app.Logout(r.Context(), c.Value)
	}
	shared.ClearSessionCookie(w, s.cfg.CookieSecure)
	w.WriteHeader(http.StatusNoContent)
}

func (s svc) oidcLogin(w http.ResponseWriter, r *http.Request) {
	state, err := crypto.RandomToken(24)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	verifier, err := crypto.RandomToken(32)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	nonce, err := crypto.RandomToken(24)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	nextURL := sanitizeNextURL(r.URL.Query().Get("next"))
	authURL, err := s.app.StartOIDC(state, verifier, nonce)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	expStr := strconv.FormatInt(time.Now().Add(oidcFlowTTL).Unix(), 10)
	payload := expStr + "|" + state + "|" + verifier + "|" + nonce + "|" + nextURL
	http.SetCookie(w, &http.Cookie{ // #nosec G124 -- Secure flag is true in HTTPS production and configurable for local HTTP dev
		Name:     oidcFlowCookieName,
		Value:    s.signOIDCFlow(payload),
		Path:     "/auth/oidc",
		MaxAge:   int(oidcFlowTTL.Seconds()),
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (s svc) oidcCallback(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(oidcFlowCookieName)
	if err != nil {
		shared.WriteDomainError(w, r, domain.ErrUnauthorized)
		return
	}
	http.SetCookie(w, &http.Cookie{ // #nosec G124 -- Secure flag is true in HTTPS production and configurable for local HTTP dev
		Name: oidcFlowCookieName, Value: "", Path: "/auth/oidc", MaxAge: -1, HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode,
	})
	payload, ok := s.verifyOIDCFlow(c.Value)
	if !ok {
		shared.WriteDomainError(w, r, domain.ErrUnauthorized)
		return
	}
	parts := strings.SplitN(payload, "|", 5)
	if len(parts) != 5 {
		shared.WriteDomainError(w, r, domain.ErrUnauthorized)
		return
	}
	expUnix, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || time.Now().Unix() > expUnix {
		shared.WriteDomainError(w, r, domain.ErrUnauthorized)
		return
	}
	expectedState, verifier, nonce, nextURL := parts[1], parts[2], parts[3], sanitizeNextURL(parts[4])
	if !crypto.ConstantTimeEqual(r.URL.Query().Get("state"), expectedState) {
		shared.WriteDomainError(w, r, domain.ErrUnauthorized)
		return
	}
	res, err := s.app.CompleteOIDC(r.Context(), r.URL.Query().Get("code"), verifier, nonce)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	shared.SetSessionCookie(w, res.SessionToken, int(time.Until(res.ExpiresAt).Seconds()), s.cfg.CookieSecure)
	http.Redirect(w, r, nextURL, http.StatusFound) // #nosec G710 -- nextURL is sanitized to a local relative path
}

func (s svc) signOIDCFlow(payload string) string {
	encoded := url.QueryEscape(payload)
	mac := hmac.New(sha256.New, s.oidcFlowKey)
	_, _ = mac.Write([]byte(encoded))
	return hex.EncodeToString(mac.Sum(nil)) + "." + encoded
}

func (s svc) verifyOIDCFlow(raw string) (string, bool) {
	macHex, encoded, ok := strings.Cut(raw, ".")
	if !ok || len(macHex) != sha256.Size*2 || encoded == "" {
		return "", false
	}
	got, err := hex.DecodeString(macHex)
	if err != nil {
		return "", false
	}
	mac := hmac.New(sha256.New, s.oidcFlowKey)
	_, _ = mac.Write([]byte(encoded))
	if !hmac.Equal(got, mac.Sum(nil)) {
		return "", false
	}
	decoded, err := url.QueryUnescape(encoded)
	if err != nil {
		return "", false
	}
	return decoded, true
}

func (s svc) samlFlowSameSite() http.SameSite {
	if s.cfg.CookieSecure {
		return http.SameSiteNoneMode
	}
	return http.SameSiteLaxMode
}

func (s svc) signSAMLFlow(relayHash string, exp time.Time) string {
	expStr := strconv.FormatInt(exp.Unix(), 10)
	mac := hmac.New(sha256.New, s.samlFlowKey)
	_, _ = mac.Write([]byte(expStr + "|" + relayHash))
	return expStr + "." + relayHash + "." + hex.EncodeToString(mac.Sum(nil))
}

func (s svc) verifySAMLFlow(raw, relayToken string, now time.Time) bool {
	if relayToken == "" {
		return false
	}
	parts := strings.Split(strings.TrimSpace(raw), ".")
	if len(parts) != 3 || parts[0] == "" || len(parts[1]) != sha256.Size*2 || len(parts[2]) != sha256.Size*2 {
		return false
	}
	expUnix, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || now.Unix() > expUnix {
		return false
	}
	gotMAC, err := hex.DecodeString(parts[2])
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, s.samlFlowKey)
	_, _ = mac.Write([]byte(parts[0] + "|" + parts[1]))
	if !hmac.Equal(gotMAC, mac.Sum(nil)) {
		return false
	}
	return crypto.ConstantTimeEqual(parts[1], crypto.SHA256Hex(relayToken))
}

func (s svc) samlLogin(w http.ResponseWriter, r *http.Request) {
	if s.samlLoginLimit != nil {
		if ok, retry := s.samlLoginLimit.Allow(ratelimit.ClientIP(r, s.cfg.TrustedProxyHops)); !ok {
			secs := max(int(retry.Round(time.Second)/time.Second), 1)
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			httpjson.Error(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "too many SAML login attempts, retry later")
			return
		}
	}
	nextURL := sanitizeNextURL(r.URL.Query().Get("next"))
	redirectURL, err := s.app.StartSAML(nextURL)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	if u, parseErr := url.Parse(redirectURL); parseErr == nil {
		if relayToken := strings.TrimSpace(u.Query().Get("RelayState")); relayToken != "" {
			http.SetCookie(w, &http.Cookie{ // #nosec G124 -- Secure flag is true in HTTPS production and configurable for local HTTP dev
				Name:     samlFlowCookieName,
				Value:    s.signSAMLFlow(crypto.SHA256Hex(relayToken), time.Now().Add(samlFlowTTL)),
				Path:     "/auth/saml/acs",
				MaxAge:   int(samlFlowTTL.Seconds()),
				HttpOnly: true,
				Secure:   s.cfg.CookieSecure,
				SameSite: s.samlFlowSameSite(),
			})
		}
	}
	http.Redirect(w, r, redirectURL, http.StatusFound) // #nosec G710 -- redirectURL comes from verified SAML IdP metadata
}

func (s svc) samlACS(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, samlACSMaxBodyBytes)
	c, err := r.Cookie(samlFlowCookieName)
	http.SetCookie(w, &http.Cookie{ // #nosec G124 -- Secure flag is true in HTTPS production and configurable for local HTTP dev
		Name:     samlFlowCookieName,
		Value:    "",
		Path:     "/auth/saml/acs",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: s.samlFlowSameSite(),
	})
	if err != nil || c.Value == "" {
		shared.WriteDomainError(w, r, domain.ErrUnauthorized)
		return
	}
	if err := r.ParseForm(); err != nil {
		shared.WriteDomainError(w, r, httpjson.ErrBadRequest)
		return
	}
	if !s.verifySAMLFlow(c.Value, strings.TrimSpace(r.FormValue("RelayState")), time.Now()) {
		shared.WriteDomainError(w, r, domain.ErrUnauthorized)
		return
	}
	res, relayState, err := s.app.CompleteSAML(r.Context(), r)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	shared.SetSessionCookie(w, res.SessionToken, int(time.Until(res.ExpiresAt).Seconds()), s.cfg.CookieSecure)
	http.Redirect(w, r, sanitizeNextURL(relayState), http.StatusFound) // #nosec G710 -- relayState is sanitized to a local relative path
}

func (s svc) createPAT(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	var req v1.CreatePATRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	var exp *time.Duration
	if req.ExpiresInDays != nil {
		if *req.ExpiresInDays < 1 || *req.ExpiresInDays > maxPATExpiryDays {
			shared.WriteDomainError(w, r, domain.ErrInvalidExpiry)
			return
		}
		d := time.Duration(*req.ExpiresInDays) * 24 * time.Hour
		exp = &d
	}
	created, err := s.app.CreatePAT(r.Context(), actor, req.Name, req.Scopes, exp)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpjson.Respond(w, r, http.StatusCreated, v1.CreatePATResponse{
		PAT:   converters.ToPublicPAT(created.PAT),
		Token: created.RawToken,
	})
}

func (s svc) revokePAT(w http.ResponseWriter, r *http.Request, actor *domain.Actor) {
	id, err := domain.ParsePATID(mux.Vars(r)["id"])
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	if err := s.app.RevokePAT(r.Context(), actor, id); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s svc) rejectSandboxOrigin(w http.ResponseWriter, r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if strings.EqualFold(origin, "null") {
		httpjson.Error(w, r, http.StatusForbidden, "SANDBOX_ORIGIN_FORBIDDEN", "sandboxed opaque origin cannot access OAuth endpoint")
		return true
	}
	if origin != "" {
		if u, err := url.Parse(origin); err == nil && u.Host != "" && s.cfg.RenderHost.Domain() != "" && s.cfg.RenderHost.IsUnderDomain(u.Host) {
			httpjson.Error(w, r, http.StatusForbidden, "ARTEFACT_ORIGIN_FORBIDDEN", "artefact origins cannot access OAuth endpoint")
			return true
		}
	}
	return false
}

func (s svc) oauthRegister(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Cache-Control", "no-store")
	if s.rejectSandboxOrigin(w, r) {
		return
	}
	if s.oauthRegLimit != nil {
		if ok, retry := s.oauthRegLimit.Allow(ratelimit.ClientIP(r, s.cfg.TrustedProxyHops)); !ok {
			secs := max(int(retry.Round(time.Second)/time.Second), 1)
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			httpjson.Error(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "too many oauth client registrations, retry later")
			return
		}
	}
	var req v1.OAuthRegisterRequest
	if err := httpjson.DecodeLimit(w, r, &req, oauthRegMaxBodyBytes); err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	client, err := s.app.RegisterClient(r.Context(), req.ClientName, req.RedirectURIs)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusCreated, v1.OAuthRegisterResponse{
		ClientID:                client.ClientID(),
		ClientName:              client.Name(),
		RedirectURIs:            client.RedirectURIs(),
		TokenEndpointAuthMethod: "none",
		GrantTypes:              []string{"authorization_code"},
		ResponseTypes:           []string{"code"},
	})
}

var consentTmpl = template.Must(template.New("consent").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Authorize MCP Client</title>
<style>body{font-family:system-ui,sans-serif;background:#0f172a;color:#e2e8f0;display:flex;align-items:center;justify-content:center;min-height:100vh;margin:0}
.card{background:#1e293b;border:1px solid #334155;border-radius:12px;padding:28px;max-width:440px;width:90%}
button{background:#3b82f6;color:#fff;border:0;border-radius:8px;padding:10px 18px;font-weight:600;cursor:pointer;width:100%}
.meta{color:#94a3b8;font-size:14px;margin:12px 0 16px}
.details{background:#0f172a;border:1px solid #334155;border-radius:8px;padding:10px 12px;font-size:13px;margin:0 0 18px;word-break:break-all}
.details div+div{margin-top:6px}</style></head>
<body><div class="card"><h2>Authorize {{.ClientName}}</h2>
<p class="meta">Signed in as <strong>{{.Email}}</strong>. Allow this MCP client to access your Capsilo workspace with your permissions and groups?</p>
<div class="details"><div><strong>Scope:</strong> <code>{{.GrantedScope}}</code></div><div><strong>Redirect:</strong> <code>{{.RedirectTarget}}</code></div></div>
<form method="POST" action="/oauth/authorize">
<input type="hidden" name="csrf_token" value="{{.CSRFToken}}">
<input type="hidden" name="client_id" value="{{.ClientID}}">
<input type="hidden" name="redirect_uri" value="{{.RedirectURI}}">
<input type="hidden" name="code_challenge" value="{{.CodeChallenge}}">
<input type="hidden" name="code_challenge_method" value="{{.CodeChallengeMethod}}">
<input type="hidden" name="scope" value="{{.Scope}}">
<input type="hidden" name="state" value="{{.State}}">
<button type="submit">Approve access</button>
</form></div></body></html>`))

func redirectFormActionTarget(redirectURI string) (cspSource, display string, ok bool) {
	u, err := url.Parse(redirectURI)
	if err != nil || u.Scheme == "" {
		return "", "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "http" || scheme == "https" {
		if u.Host == "" || strings.ContainsAny(u.Host, " \t\r\n;") {
			return "", "", false
		}
		origin := scheme + "://" + u.Host
		return origin, origin, true
	}
	if strings.ContainsAny(scheme, " \t\r\n;") {
		return "", "", false
	}
	return scheme + ":", scheme + "://" + u.Host, true
}

func (s svc) oauthAuthorizeGet(w http.ResponseWriter, r *http.Request) {
	u, sessToken, err := s.sessionUser(r)
	if err != nil {
		next := "/oauth/authorize?" + r.URL.RawQuery
		http.Redirect(w, r, "/?next="+url.QueryEscape(next), http.StatusFound)
		return
	}
	q := r.URL.Query()
	client, err := s.app.GetClient(r.Context(), q.Get("client_id"))
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	redirectURI := q.Get("redirect_uri")
	if !client.AllowsRedirectURI(redirectURI) {
		shared.WriteDomainError(w, r, domain.ErrInvalidRedirectURI)
		return
	}
	challenge := q.Get("code_challenge")
	method := q.Get("code_challenge_method")
	if method != "S256" || len(challenge) < 43 || len(challenge) > 128 {
		shared.WriteDomainError(w, r, domain.ErrInvalidPKCE)
		return
	}
	scopeRaw := q.Get("scope")
	normScopes, err := domain.NormalizeScopes(strings.Fields(scopeRaw), []string{domain.ScopeMCP})
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	for _, sc := range normScopes {
		if sc != domain.ScopeMCP {
			shared.WriteDomainError(w, r, domain.ErrInvalidScope)
			return
		}
	}
	formTarget, displayTarget, ok := redirectFormActionTarget(redirectURI)
	if !ok {
		shared.WriteDomainError(w, r, domain.ErrInvalidRedirectURI)
		return
	}
	csrfTok := s.signOAuthCSRF(
		sessToken,
		client.ClientID(),
		redirectURI,
		challenge,
		method,
		scopeRaw,
		q.Get("state"),
		time.Now().Add(oauthCSRFTTL),
	)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self' "+formTarget+"; frame-ancestors 'none'")
	_ = consentTmpl.Execute(w, map[string]string{
		"ClientName":          client.Name(),
		"Email":               u.Email(),
		"GrantedScope":        strings.Join(normScopes, " "),
		"RedirectTarget":      displayTarget,
		"CSRFToken":           csrfTok,
		"ClientID":            client.ClientID(),
		"RedirectURI":         redirectURI,
		"CodeChallenge":       challenge,
		"CodeChallengeMethod": method,
		"Scope":               scopeRaw,
		"State":               q.Get("state"),
	})
}

func (s svc) oauthAuthorizePost(w http.ResponseWriter, r *http.Request) {
	if !s.checkPublicPostOrigin(w, r) {
		return
	}
	u, sessToken, err := s.sessionUser(r)
	if err != nil {
		shared.WriteDomainError(w, r, domain.ErrUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, oauthFormMaxBodyBytes)
	if err := r.ParseForm(); err != nil {
		shared.WriteDomainError(w, r, httpjson.ErrBadRequest)
		return
	}
	clientID := r.FormValue("client_id")
	redirectURI := r.FormValue("redirect_uri")
	challenge := r.FormValue("code_challenge")
	method := r.FormValue("code_challenge_method")
	scopeRaw := r.FormValue("scope")
	state := r.FormValue("state")
	if !s.verifyOAuthCSRF(r.FormValue("csrf_token"), sessToken, clientID, redirectURI, challenge, method, scopeRaw, state, time.Now()) {
		httpjson.Error(w, r, http.StatusForbidden, "CSRF_INVALID", "invalid or expired authorization form token")
		return
	}
	scopes := strings.Fields(scopeRaw)

	actor := &domain.Actor{UserID: u.ID(), Email: u.Email(), Groups: u.Groups()}
	code, err := s.app.Authorize(r.Context(), actor, clientID, redirectURI, challenge, method, scopes)
	if err != nil {
		shared.WriteDomainError(w, r, err)
		return
	}
	target, err := url.Parse(redirectURI)
	if err != nil {
		shared.WriteDomainError(w, r, domain.ErrInvalidRedirectURI)
		return
	}
	params := target.Query()
	params.Set("code", code)
	if state != "" {
		params.Set("state", state)
	}
	target.RawQuery = params.Encode()
	http.Redirect(w, r, target.String(), http.StatusFound) // #nosec G710 -- redirectURI is verified against registered OAuth client allowlist
}

func writeOAuthError(w http.ResponseWriter, r *http.Request, status int, errCode, desc string) {
	w.Header().Set("Cache-Control", "no-store")
	httpjson.Respond(w, r, status, map[string]string{
		"error":             errCode,
		"error_description": desc,
	})
}

func (s svc) oauthToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Cache-Control", "no-store")
	if s.rejectSandboxOrigin(w, r) {
		return
	}
	var grantType, clientID, redirectURI, code, codeVerifier string
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		var body map[string]string
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, oauthFormMaxBodyBytes)).Decode(&body); err != nil {
			writeOAuthError(w, r, http.StatusBadRequest, "invalid_request", "malformed token request")
			return
		}
		grantType = body["grant_type"]
		clientID = body["client_id"]
		redirectURI = body["redirect_uri"]
		code = body["code"]
		codeVerifier = body["code_verifier"]
	} else {
		r.Body = http.MaxBytesReader(w, r.Body, oauthFormMaxBodyBytes)
		if err := r.ParseForm(); err != nil {
			writeOAuthError(w, r, http.StatusBadRequest, "invalid_request", "malformed form")
			return
		}
		grantType = r.FormValue("grant_type")
		clientID = r.FormValue("client_id")
		redirectURI = r.FormValue("redirect_uri")
		code = r.FormValue("code")
		codeVerifier = r.FormValue("code_verifier")
	}
	if grantType != "authorization_code" {
		writeOAuthError(w, r, http.StatusBadRequest, "unsupported_grant_type", "only authorization_code is supported")
		return
	}
	res, err := s.app.ExchangeCode(r.Context(), clientID, redirectURI, code, codeVerifier)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidAuthCode) || errors.Is(err, domain.ErrInvalidPKCE) || errors.Is(err, domain.ErrInvalidRedirectURI) {
			writeOAuthError(w, r, http.StatusBadRequest, "invalid_grant", "invalid or expired authorization grant")
			return
		}
		logger.FromContext(r.Context()).ErrorContext(r.Context(), "identity: oauth token exchange failed", "error", err)
		writeOAuthError(w, r, http.StatusInternalServerError, "server_error", "internal server error")
		return
	}
	httpjson.Respond(w, r, http.StatusOK, v1.OAuthTokenResponse{
		AccessToken: res.AccessToken,
		TokenType:   res.TokenType,
		ExpiresIn:   res.ExpiresIn,
		Scope:       res.Scope,
	})
}

func (s svc) sessionUser(r *http.Request) (*domain.User, string, error) {
	c, err := r.Cookie(shared.SessionCookieName)
	if err != nil || c.Value == "" {
		return nil, "", domain.ErrUnauthorized
	}
	u, err := s.app.AuthenticateSession(r.Context(), c.Value)
	if err != nil {
		return nil, "", err
	}
	return u, c.Value, nil
}

func (s svc) checkPublicPostOrigin(w http.ResponseWriter, r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if strings.EqualFold(origin, "null") {
		httpjson.Error(w, r, http.StatusForbidden, "SANDBOX_ORIGIN_FORBIDDEN", "sandboxed opaque origin cannot access auth endpoint")
		return false
	}
	if origin != "" {
		if u, err := url.Parse(origin); err == nil && u.Host != "" && s.cfg.RenderHost.Domain() != "" && s.cfg.RenderHost.IsUnderDomain(u.Host) {
			httpjson.Error(w, r, http.StatusForbidden, "ARTEFACT_ORIGIN_FORBIDDEN", "artefact origins cannot access auth endpoint")
			return false
		}
		if s.cfg.AppOrigin != "" && !isAllowedAppOrigin(origin, s.cfg.AppOrigin) {
			httpjson.Error(w, r, http.StatusForbidden, "INVALID_ORIGIN", "cross-origin auth request forbidden")
			return false
		}
	}
	if sfs := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); sfs != "" && !strings.EqualFold(sfs, "same-origin") && !strings.EqualFold(sfs, "none") {
		httpjson.Error(w, r, http.StatusForbidden, "CROSS_SITE_FORBIDDEN", "cross-site auth request forbidden")
		return false
	}
	return true
}

func isAllowedAppOrigin(origin, appOrigin string) bool {
	o := strings.TrimRight(strings.TrimSpace(origin), "/")
	if o == "" || strings.EqualFold(o, "null") {
		return false
	}
	base := strings.TrimRight(strings.TrimSpace(appOrigin), "/")
	if strings.EqualFold(o, base) {
		return true
	}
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

func (s svc) signOAuthCSRF(sessToken, clientID, redirectURI, challenge, method, scope, state string, exp time.Time) string {
	expStr := strconv.FormatInt(exp.Unix(), 10)
	mac := s.oauthCSRFMAC(expStr, sessToken, clientID, redirectURI, challenge, method, scope, state)
	return expStr + "." + hex.EncodeToString(mac)
}

func (s svc) verifyOAuthCSRF(token, sessToken, clientID, redirectURI, challenge, method, scope, state string, now time.Time) bool {
	expStr, macHex, ok := strings.Cut(strings.TrimSpace(token), ".")
	if !ok || expStr == "" || len(macHex) != sha256.Size*2 {
		return false
	}
	expUnix, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || now.Unix() > expUnix {
		return false
	}
	gotMAC, err := hex.DecodeString(macHex)
	if err != nil {
		return false
	}
	wantMAC := s.oauthCSRFMAC(expStr, sessToken, clientID, redirectURI, challenge, method, scope, state)
	return hmac.Equal(gotMAC, wantMAC)
}

func (s svc) oauthCSRFMAC(expStr, sessToken, clientID, redirectURI, challenge, method, scope, state string) []byte {
	mac := hmac.New(sha256.New, s.csrfKey)
	for _, field := range []string{expStr, crypto.SHA256Hex(sessToken), clientID, redirectURI, challenge, method, scope, state} {
		_, _ = mac.Write([]byte(strconv.Itoa(len(field))))
		_, _ = mac.Write([]byte{':'})
		_, _ = mac.Write([]byte(field))
		_, _ = mac.Write([]byte{'\n'})
	}
	return mac.Sum(nil)
}

func sanitizeNextURL(raw string) string {
	if raw == "" || raw[0] != '/' || (len(raw) > 1 && (raw[1] == '/' || raw[1] == '\\')) {
		return "/"
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == '\\' || c < 0x20 || c == 0x7f {
			return "/"
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil {
		return "/"
	}
	if !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") {
		return "/"
	}
	return raw
}
