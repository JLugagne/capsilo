// Package oidcadapter implements the identity sso.OIDCProvider port using go-oidc and oauth2.
package oidcadapter

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain/sso"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const oidcHTTPTimeout = 10 * time.Second

// Config holds OIDC provider settings (compatible with Pocket ID, Keycloak, Authentik,
// Authelia, Zitadel, Microsoft Entra ID, Okta, Dex, and any standard OIDC IdP).
type Config struct {
	IssuerURL    string
	ClientID     string
	ClientSecret string
	RedirectURL  string
	GroupsClaim  string
	Scopes       []string
}

type provider struct {
	oidcProv    *oidc.Provider
	oauth2Cfg   oauth2.Config
	verifier    *oidc.IDTokenVerifier
	httpClient  *http.Client
	groupsClaim string
}

// New initializes OIDC discovery and returns an sso.OIDCProvider.
func New(ctx context.Context, cfg Config) (sso.OIDCProvider, error) {
	httpClient := &http.Client{Timeout: oidcHTTPTimeout}
	discCtx := oidc.ClientContext(ctx, httpClient)
	issuer := strings.TrimSpace(cfg.IssuerURL)
	p, err := oidc.NewProvider(discCtx, issuer)
	if err != nil {
		// Authentik issuers carry a trailing slash; retry once with/without trailing slash if discovery mismatched.
		alt := strings.TrimRight(issuer, "/")
		if alt == issuer {
			alt = issuer + "/"
		}
		if p2, err2 := oidc.NewProvider(discCtx, alt); err2 == nil {
			p = p2
		} else {
			return nil, fmt.Errorf("oidcadapter: discover %q: %w", cfg.IssuerURL, err)
		}
	}
	scopes := normalizeScopes(cfg.Scopes)
	if len(scopes) == 0 {
		scopes = []string{oidc.ScopeOpenID, "profile", "email"}
	}
	groupsClaim := strings.TrimSpace(cfg.GroupsClaim)
	if groupsClaim == "" {
		groupsClaim = "groups"
	}
	clientSecret := strings.TrimSpace(cfg.ClientSecret)
	endpoint := p.Endpoint()
	if clientSecret == "" {
		// Public PKCE client: send client_id in the form body without an Authorization: Basic header.
		endpoint.AuthStyle = oauth2.AuthStyleInParams
	}
	return &provider{
		oidcProv: p,
		oauth2Cfg: oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: clientSecret,
			RedirectURL:  cfg.RedirectURL,
			Endpoint:     endpoint,
			Scopes:       scopes,
		},
		verifier:    p.Verifier(&oidc.Config{ClientID: cfg.ClientID}),
		httpClient:  httpClient,
		groupsClaim: groupsClaim,
	}, nil
}

func normalizeScopes(in []string) []string {
	var out []string
	seen := make(map[string]struct{})
	for _, entry := range in {
		for _, tok := range strings.FieldsFunc(entry, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
			if tok == "" {
				continue
			}
			if _, ok := seen[tok]; ok {
				continue
			}
			seen[tok] = struct{}{}
			out = append(out, tok)
		}
	}
	return out
}

func (p *provider) AuthCodeURL(state, codeVerifier, nonce string) string {
	opts := []oauth2.AuthCodeOption{oauth2.S256ChallengeOption(codeVerifier)}
	if nonce != "" {
		opts = append(opts, oidc.Nonce(nonce))
	}
	return p.oauth2Cfg.AuthCodeURL(state, opts...)
}

func (p *provider) Exchange(ctx context.Context, code, codeVerifier, expectedNonce string) (sso.ExternalIdentity, error) {
	if expectedNonce == "" {
		return sso.ExternalIdentity{}, errors.New("oidcadapter: missing expected nonce")
	}
	if p.httpClient != nil {
		ctx = oidc.ClientContext(ctx, p.httpClient)
	}
	tok, err := p.oauth2Cfg.Exchange(ctx, code, oauth2.VerifierOption(codeVerifier))
	if err != nil {
		return sso.ExternalIdentity{}, fmt.Errorf("oidcadapter: exchange: %w", err)
	}
	rawIDToken, ok := tok.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return sso.ExternalIdentity{}, errors.New("oidcadapter: missing id_token")
	}
	idToken, err := p.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return sso.ExternalIdentity{}, fmt.Errorf("oidcadapter: verify id_token: %w", err)
	}
	if !crypto.ConstantTimeEqual(idToken.Nonce, expectedNonce) {
		return sso.ExternalIdentity{}, errors.New("oidcadapter: id_token nonce mismatch")
	}
	var claims map[string]any
	if err := idToken.Claims(&claims); err != nil {
		return sso.ExternalIdentity{}, fmt.Errorf("oidcadapter: claims: %w", err)
	}
	emailVerified, hasEmailVerified := claims["email_verified"].(bool)
	if hasEmailVerified && !emailVerified {
		return sso.ExternalIdentity{}, errors.New("oidcadapter: email is not verified")
	}

	email := trimmedString(claims, "email")
	name := extractDisplayName(claims)
	groups := extractStringSlice(lookupClaim(claims, p.groupsClaim))

	// Many IdPs (including Authentik depending on Property Mappings) expose groups or email
	// via the /userinfo endpoint rather than embedding them in id_token.
	// Per OIDC Core §5.3.4, UserInfo sub MUST match id_token sub before trusting claims.
	if email == "" || name == "" || len(groups) == 0 {
		if ui, uiErr := p.oidcProv.UserInfo(ctx, oauth2.StaticTokenSource(tok)); uiErr == nil && ui.Subject == idToken.Subject {
			var uiClaims map[string]any
			if err := ui.Claims(&uiClaims); err == nil {
				emailFromUI := false
				if email == "" {
					if v := trimmedString(uiClaims, "email"); v != "" {
						email = v
						emailFromUI = true
					}
				}
				if !hasEmailVerified && emailFromUI {
					if verified, present := uiClaims["email_verified"].(bool); present && !verified {
						return sso.ExternalIdentity{}, errors.New("oidcadapter: email is not verified")
					}
				}
				if name == "" {
					name = extractDisplayName(uiClaims)
				}
				if len(groups) == 0 {
					groups = extractStringSlice(lookupClaim(uiClaims, p.groupsClaim))
				}
			}
		}
	}

	return sso.ExternalIdentity{
		Provider:    "oidc",
		ExternalSub: idToken.Subject,
		Email:       email,
		DisplayName: name,
		Groups:      groups,
	}, nil
}

// lookupClaim retrieves a claim by exact top-level key first (preserving flat dotted
// claim names such as "https://example.com/groups" or "urn:zitadel:iam:org:project:roles"),
// and falls back to walking nested map[string]any segments when path contains ".".
func lookupClaim(claims map[string]any, path string) any {
	if claims == nil || path == "" {
		return nil
	}
	if v, ok := claims[path]; ok {
		return v
	}
	if !strings.Contains(path, ".") {
		return nil
	}
	var cur any = claims
	for _, seg := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		next, exists := m[seg]
		if !exists {
			return nil
		}
		cur = next
	}
	return cur
}

func trimmedString(claims map[string]any, key string) string {
	s, ok := claims[key].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func extractDisplayName(claims map[string]any) string {
	if s := trimmedString(claims, "name"); s != "" {
		return s
	}
	if full := strings.TrimSpace(trimmedString(claims, "given_name") + " " + trimmedString(claims, "family_name")); full != "" {
		return full
	}
	if s := trimmedString(claims, "preferred_username"); s != "" {
		return s
	}
	return trimmedString(claims, "nickname")
}

func extractStringSlice(v any) []string {
	var raw []string
	switch val := v.(type) {
	case []string:
		raw = val
	case []any:
		raw = make([]string, 0, len(val))
		for _, item := range val {
			switch entry := item.(type) {
			case string:
				raw = append(raw, entry)
			case map[string]any:
				if s := trimmedString(entry, "name"); s != "" {
					raw = append(raw, s)
				} else if s := trimmedString(entry, "id"); s != "" {
					raw = append(raw, s)
				}
			}
		}
	case map[string]any:
		raw = make([]string, 0, len(val))
		for k := range val {
			if s := strings.TrimSpace(k); s != "" {
				raw = append(raw, s)
			}
		}
		sort.Strings(raw)
	case string:
		raw = []string{val}
	default:
		return nil
	}

	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, item := range raw {
		s := strings.TrimSpace(item)
		if s == "" {
			continue
		}
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
