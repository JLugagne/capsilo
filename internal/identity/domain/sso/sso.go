// Package sso declares outbound ports for OIDC and SAML 2.0 identity providers.
package sso

import (
	"context"
	"net/http"
)

// ExternalIdentity is the normalized identity returned by OIDC or SAML.
type ExternalIdentity struct {
	Provider    string
	ExternalSub string
	Email       string
	DisplayName string
	Groups      []string
}

// OIDCProvider encapsulates OAuth2/OIDC auth URL generation and callback exchange.
type OIDCProvider interface {
	AuthCodeURL(state, codeVerifier, nonce string) string
	Exchange(ctx context.Context, code, codeVerifier, expectedNonce string) (ExternalIdentity, error)
}

// SAMLProvider encapsulates SAML 2.0 SP metadata, AuthnRequest redirect, and ACS parsing.
type SAMLProvider interface {
	MetadataXML() ([]byte, error)
	AuthRedirectURL(relayState string) (string, error)
	ParseResponse(r *http.Request) (ExternalIdentity, string, error)
}
