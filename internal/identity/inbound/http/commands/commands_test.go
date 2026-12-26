package commands_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
	"github.com/JLugagne/capsilo/internal/identity/inbound/http/commands"
	"github.com/JLugagne/capsilo/internal/identity/inbound/http/shared"
	"github.com/JLugagne/capsilo/internal/pkg/renderhost"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubApp struct {
	authuc.AuthCommands
	authuc.AuthQueries
	authuc.PATCommands
	authuc.OAuthCommands
	authuc.OAuthQueries

	user           *domain.User
	client         *domain.OAuthClient
	lastSAMLRelay  string
	authorizeCalls int
	logoutCalls    int
	exchangeErr    error
}

func (s *stubApp) AuthenticateSession(_ context.Context, raw string) (*domain.User, error) {
	if raw == "sess-tok-1" && s.user != nil {
		return s.user, nil
	}
	return nil, domain.ErrUnauthorized
}

func (s *stubApp) GetClient(_ context.Context, id string) (*domain.OAuthClient, error) {
	if s.client != nil && s.client.ClientID() == id {
		return s.client, nil
	}
	return nil, domain.ErrOAuthClientNotFound
}

func (s *stubApp) Authorize(_ context.Context, _ *domain.Actor, _, _, _, _ string, _ []string) (string, error) {
	s.authorizeCalls++
	return "auth-code-1", nil
}

func (s *stubApp) Logout(_ context.Context, _ string) error {
	s.logoutCalls++
	return nil
}

func (s *stubApp) ExchangeCode(_ context.Context, _, _, _, _ string) (authuc.OAuthTokenResult, error) {
	return authuc.OAuthTokenResult{}, s.exchangeErr
}

func (s *stubApp) StartOIDC(_, _, _ string) (string, error) {
	return "https://idp.example.com/authorize", nil
}

func (s *stubApp) StartSAML(relayState string) (string, error) {
	s.lastSAMLRelay = relayState
	return "https://idp.example.com/saml?RelayState=relay-tok-1", nil
}

func (s *stubApp) CompleteSAML(_ context.Context, r *http.Request) (authuc.LoginResult, string, error) {
	next := r.FormValue("NextOverride")
	if next == "" {
		next = r.FormValue("RelayState")
	}
	return authuc.LoginResult{
		User:         s.user,
		SessionToken: "new-sess",
		ExpiresAt:    time.Now().Add(time.Hour),
	}, next, nil
}

func newTestRouter(t *testing.T) (*mux.Router, *stubApp) {
	t.Helper()
	now := time.Now()
	u := domain.ReconstituteUser(domain.UserID(domain.NewID()), "oidc", "sub-1", "alice@example.com", "Alice", nil, now, now)
	cl, err := domain.NewOAuthClient("client-1", "Test MCP", []string{"http://127.0.0.1:4321/cb"}, now)
	require.NoError(t, err)
	rh, err := renderhost.Parse("https", "u.example.net")
	require.NoError(t, err)

	app := &stubApp{user: u, client: cl}
	r := mux.NewRouter()
	commands.SetupPublicRouter(r, app, commands.Config{
		AppOrigin:    "https://app.example.com",
		RenderHost:   rh,
		CookieSecure: true,
		CSRFKey:      []byte("0123456789abcdef0123456789abcdef"),
	})
	return r, app
}

var csrfInputRe = regexp.MustCompile(`name="csrf_token"\s+value="([^"]+)"`)

func TestOAuthAuthorizeRequiresCSRFTokenAndSameOrigin(t *testing.T) {
	r, app := newTestRouter(t)
	sessCookie := &http.Cookie{Name: shared.SessionCookieName, Value: "sess-tok-1"}

	baseForm := func() url.Values {
		return url.Values{
			"client_id":             {app.client.ClientID()},
			"redirect_uri":          {"http://127.0.0.1:4321/cb"},
			"code_challenge":        {"challenge-1234567890123456789012345678901234567890"},
			"code_challenge_method": {"S256"},
			"scope":                 {"mcp"},
			"state":                 {"st-1"},
		}
	}

	// 1. Direct POST without CSRF token must be rejected with 403.
	req := httptest.NewRequest(http.MethodPost, "/oauth/authorize", strings.NewReader(baseForm().Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://app.example.com")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.AddCookie(sessCookie)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, 0, app.authorizeCalls)

	// 2. GET /oauth/authorize must render a hidden csrf_token, show scope+redirect, set dynamic form-action CSP, and Cache-Control: no-store.
	getReq := httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+baseForm().Encode(), nil)
	getReq.AddCookie(sessCookie)
	getRec := httptest.NewRecorder()
	r.ServeHTTP(getRec, getReq)
	require.Equal(t, http.StatusOK, getRec.Code)
	assert.Contains(t, getRec.Header().Get("Cache-Control"), "no-store")
	assert.Contains(t, getRec.Header().Get("Content-Security-Policy"), "form-action 'self' http://127.0.0.1:4321")
	assert.Contains(t, getRec.Body.String(), "<code>mcp</code>")
	assert.Contains(t, getRec.Body.String(), "http://127.0.0.1:4321")
	m := csrfInputRe.FindStringSubmatch(getRec.Body.String())
	require.Len(t, m, 2, "consent page must include hidden csrf_token input")
	csrfToken := m[1]

	// 2b. Requesting api scope on GET /oauth/authorize must be rejected with 400.
	apiForm := baseForm()
	apiForm.Set("scope", "mcp api")
	apiReq := httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+apiForm.Encode(), nil)
	apiReq.AddCookie(sessCookie)
	apiRec := httptest.NewRecorder()
	r.ServeHTTP(apiRec, apiReq)
	assert.Equal(t, http.StatusBadRequest, apiRec.Code)

	// 3. Same-site or foreign origin must be rejected even with a valid CSRF token.
	for _, tc := range []struct {
		name      string
		origin    string
		fetchSite string
	}{
		{"same-site sibling subdomain", "https://other.example.com", "same-site"},
		{"cross-site", "https://evil.example", "cross-site"},
		{"opaque null origin", "null", "cross-site"},
		{"artefact origin", "https://01234567-89ab-7cde-8f01-23456789abcd.u.example.net", "cross-site"},
		{"same-site fetch header", "https://app.example.com", "same-site"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := baseForm()
			f.Set("csrf_token", csrfToken)
			pReq := httptest.NewRequest(http.MethodPost, "/oauth/authorize", strings.NewReader(f.Encode()))
			pReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			pReq.Header.Set("Origin", tc.origin)
			pReq.Header.Set("Sec-Fetch-Site", tc.fetchSite)
			pReq.AddCookie(sessCookie)
			pRec := httptest.NewRecorder()
			r.ServeHTTP(pRec, pReq)
			assert.Equal(t, http.StatusForbidden, pRec.Code)
		})
	}
	assert.Equal(t, 0, app.authorizeCalls)

	// 4. Tampered parameter (changed state) with original CSRF token must be rejected.
	tampered := baseForm()
	tampered.Set("csrf_token", csrfToken)
	tampered.Set("state", "st-tampered")
	tReq := httptest.NewRequest(http.MethodPost, "/oauth/authorize", strings.NewReader(tampered.Encode()))
	tReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tReq.Header.Set("Origin", "https://app.example.com")
	tReq.Header.Set("Sec-Fetch-Site", "same-origin")
	tReq.AddCookie(sessCookie)
	tRec := httptest.NewRecorder()
	r.ServeHTTP(tRec, tReq)
	assert.Equal(t, http.StatusForbidden, tRec.Code)
	assert.Equal(t, 0, app.authorizeCalls)

	// 5. Valid CSRF token + same-origin succeeds.
	okForm := baseForm()
	okForm.Set("csrf_token", csrfToken)
	okReq := httptest.NewRequest(http.MethodPost, "/oauth/authorize", strings.NewReader(okForm.Encode()))
	okReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	okReq.Header.Set("Origin", "https://app.example.com")
	okReq.Header.Set("Sec-Fetch-Site", "same-origin")
	okReq.AddCookie(sessCookie)
	okRec := httptest.NewRecorder()
	r.ServeHTTP(okRec, okReq)
	require.Equal(t, http.StatusFound, okRec.Code)
	assert.Equal(t, 1, app.authorizeCalls)
	assert.Contains(t, okRec.Header().Get("Location"), "code=auth-code-1")
}

func TestLogoutBlocksNonSameOriginRequests(t *testing.T) {
	r, app := newTestRouter(t)
	sessCookie := &http.Cookie{Name: shared.SessionCookieName, Value: "sess-tok-1"}

	for _, tc := range []struct {
		name      string
		origin    string
		fetchSite string
	}{
		{"same-site sibling", "https://other.example.com", "same-site"},
		{"null origin", "null", "cross-site"},
		{"artefact origin", "https://01234567-89ab-7cde-8f01-23456789abcd.u.example.net", "cross-site"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("Sec-Fetch-Site", tc.fetchSite)
			req.AddCookie(sessCookie)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusForbidden, rec.Code)
		})
	}
	assert.Equal(t, 0, app.logoutCalls)

	// Legitimate same-origin logout succeeds.
	req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	req.Header.Set("Origin", "https://app.example.com")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.AddCookie(sessCookie)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Equal(t, 1, app.logoutCalls)
}

func TestSanitizeNextURLBlocksBackslashAndControlOpenRedirects(t *testing.T) {
	r, app := newTestRouter(t)

	malicious := []string{
		`/\evil.com`,
		`/\evil.com/path`,
		`//evil.com`,
		`///evil.com`,
		"/\t/evil.com",
		"/\r\nLocation: https://evil.com",
		"https://evil.com",
		"javascript:alert(1)",
		`/foo\bar`,
	}
	for _, bad := range malicious {
		t.Run("saml_login_"+bad, func(t *testing.T) {
			app.lastSAMLRelay = ""
			req := httptest.NewRequest(http.MethodGet, "/auth/saml/login?next="+url.QueryEscape(bad), nil)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			require.Equal(t, http.StatusFound, rec.Code)
			assert.Equal(t, "/", app.lastSAMLRelay, "malicious next %q must collapse to /", bad)
		})
		t.Run("saml_acs_"+bad, func(t *testing.T) {
			loginReq := httptest.NewRequest(http.MethodGet, "/auth/saml/login", nil)
			loginRec := httptest.NewRecorder()
			r.ServeHTTP(loginRec, loginReq)
			require.Equal(t, http.StatusFound, loginRec.Code)
			var flowCookie *http.Cookie
			for _, c := range loginRec.Result().Cookies() {
				if c.Name == "capsilo_saml_flow" {
					flowCookie = c
				}
			}
			require.NotNil(t, flowCookie)

			f := url.Values{"RelayState": {"relay-tok-1"}, "NextOverride": {bad}}
			req := httptest.NewRequest(http.MethodPost, "/auth/saml/acs", strings.NewReader(f.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.AddCookie(flowCookie)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			require.Equal(t, http.StatusFound, rec.Code)
			assert.Equal(t, "/", rec.Header().Get("Location"), "malicious RelayState %q must redirect to /", bad)
		})
	}

	// Safe relative app paths remain preserved.
	safe := "/a/01234567-89ab-7cde-8f01-23456789abcd?v=2"
	req := httptest.NewRequest(http.MethodGet, "/auth/saml/login?next="+url.QueryEscape(safe), nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, safe, app.lastSAMLRelay)
}

func TestOIDCFlowCookieRejectsUnsignedOrTamperedValues(t *testing.T) {
	r, _ := newTestRouter(t)

	// Tossed unsigned cookie from a sibling subdomain must be rejected with 401.
	req := httptest.NewRequest(http.MethodGet, "/auth/oidc/callback?state=st&code=c", nil)
	req.AddCookie(&http.Cookie{Name: "capsilo_oidc_flow", Value: url.QueryEscape("st|ver|nonce|/")})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestOAuthClientRedirectURIAndScopeValidation(t *testing.T) {
	now := time.Now()
	for _, bad := range []string{
		"https:///evil.com",
		"https:evil",
		"https://evil.com/cb#frag",
		"https://user:pass@evil.com/cb",
		"blob:https://evil.com/123",
		"about:blank",
		"filesystem:https://evil.com/cb",
		"javascript:alert(1)",
	} {
		_, err := domain.NewOAuthClient("c1", "Test", []string{bad}, now)
		assert.ErrorIs(t, err, domain.ErrInvalidRedirectURI, "must reject %q", bad)
	}
	_, err := domain.NewOAuthClient("c1", strings.Repeat("a", 200), []string{"https://ok.example/cb"}, now)
	assert.ErrorIs(t, err, domain.ErrInvalidName)

	_, err = domain.NormalizeScopes([]string{"admin"}, []string{domain.ScopeMCP})
	assert.ErrorIs(t, err, domain.ErrInvalidScope)
}

func TestOAuthTokenNeverLeaksInternalErrors(t *testing.T) {
	r, app := newTestRouter(t)

	// Unexpected DB/driver errors return generic 500 without leaking details.
	app.exchangeErr = errors.New("FATAL: password authentication failed for user oa_admin")
	form := url.Values{"grant_type": {"authorization_code"}, "code": {"x"}, "code_verifier": {"y"}}
	req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.NotContains(t, rec.Body.String(), "oa_admin")
	assert.NotContains(t, rec.Body.String(), "FATAL")

	// Known OAuth grant errors return RFC 6749 400 invalid_grant with a generic message.
	app.exchangeErr = domain.ErrInvalidPKCE
	req2 := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	assert.Equal(t, http.StatusBadRequest, rec2.Code)
	assert.Contains(t, rec2.Body.String(), `"error":"invalid_grant"`)
	assert.Equal(t, "same-origin", rec2.Header().Get("Cross-Origin-Resource-Policy"))
}

func TestSAMLACSRequiresBrowserFlowCookie(t *testing.T) {
	r, _ := newTestRouter(t)

	// Missing cookie -> 401.
	f := url.Values{"RelayState": {"relay-tok-1"}}
	req := httptest.NewRequest(http.MethodPost, "/auth/saml/acs", strings.NewReader(f.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// Valid cookie from samlLogin -> mismatched RelayState rejected with 401.
	loginReq := httptest.NewRequest(http.MethodGet, "/auth/saml/login", nil)
	loginRec := httptest.NewRecorder()
	r.ServeHTTP(loginRec, loginReq)
	var flowCookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == "capsilo_saml_flow" {
			flowCookie = c
		}
	}
	require.NotNil(t, flowCookie)
	assert.True(t, flowCookie.HttpOnly)
	assert.True(t, flowCookie.Secure)
	assert.Equal(t, http.SameSiteNoneMode, flowCookie.SameSite)

	badForm := url.Values{"RelayState": {"different-relay-tok"}}
	req2 := httptest.NewRequest(http.MethodPost, "/auth/saml/acs", strings.NewReader(badForm.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.AddCookie(flowCookie)
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	assert.Equal(t, http.StatusUnauthorized, rec2.Code)
}

func TestOAuthRegisterAndTokenRejectSandboxOrigins(t *testing.T) {
	r, _ := newTestRouter(t)
	for _, path := range []string{"/oauth/register", "/oauth/token"} {
		for _, origin := range []string{"null", "https://01234567-89ab-7cde-8f01-23456789abcd.u.example.net"} {
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", origin)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusForbidden, rec.Code, "%s must reject origin %s", path, origin)
			assert.Equal(t, "same-origin", rec.Header().Get("Cross-Origin-Resource-Policy"))
		}
	}
}
