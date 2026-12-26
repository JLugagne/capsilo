// Package v1 defines the public HTTP v1 JSON contracts for the identity context.
package v1

type User struct {
	ID          string   `json:"id"`
	Provider    string   `json:"provider"`
	Email       string   `json:"email"`
	DisplayName string   `json:"display_name"`
	Groups      []string `json:"groups"`
	CreatedAt   string   `json:"created_at"`
	// IsAdmin is set on /api/v1/me for browser sessions of admin group members.
	IsAdmin bool `json:"is_admin,omitempty"`
}

type AuthProvidersResponse struct {
	OIDC     bool `json:"oidc"`
	SAML     bool `json:"saml"`
	DevLogin bool `json:"dev_login"`
}

type DevLoginRequest struct {
	Email       string   `json:"email"`
	DisplayName string   `json:"display_name"`
	Groups      []string `json:"groups"`
}

type CreatePATRequest struct {
	Name          string   `json:"name"`
	Scopes        []string `json:"scopes,omitempty"`
	ExpiresInDays *int     `json:"expires_in_days,omitempty"`
}

type PAT struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Prefix     string   `json:"prefix"`
	Scopes     []string `json:"scopes"`
	ExpiresAt  *string  `json:"expires_at,omitempty"`
	LastUsedAt *string  `json:"last_used_at,omitempty"`
	RevokedAt  *string  `json:"revoked_at,omitempty"`
	CreatedAt  string   `json:"created_at"`
}

type CreatePATResponse struct {
	PAT   PAT    `json:"pat"`
	Token string `json:"token"`
}

type OAuthRegisterRequest struct {
	ClientName   string   `json:"client_name"`
	RedirectURIs []string `json:"redirect_uris"`
}

type OAuthRegisterResponse struct {
	ClientID                string   `json:"client_id"`
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
}

type OAuthTokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
	Scope       string `json:"scope,omitempty"`
}

// SecurityEvent is one entry of the caller's security activity. Details are plain text
// that clients must render as text, never as HTML.
type SecurityEvent struct {
	ID        string            `json:"id"`
	Action    string            `json:"action"`
	Details   map[string]string `json:"details"`
	CreatedAt string            `json:"created_at"`
}

// SecurityEventPage lists events newest first; pass NextBefore as ?before= for the
// next page.
type SecurityEventPage struct {
	Items      []SecurityEvent `json:"items"`
	NextBefore string          `json:"next_before,omitempty"`
}
