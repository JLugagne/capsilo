// Package ssotest provides function-based test doubles for sso ports.
package ssotest

import (
	"context"
	"net/http"

	"github.com/JLugagne/capsilo/internal/identity/domain/sso"
)

type MockOIDCProvider struct {
	AuthCodeURLFn func(state, codeVerifier, nonce string) string
	ExchangeFn    func(ctx context.Context, code, codeVerifier, expectedNonce string) (sso.ExternalIdentity, error)
}

var _ sso.OIDCProvider = (*MockOIDCProvider)(nil)

func (m *MockOIDCProvider) AuthCodeURL(state, codeVerifier, nonce string) string {
	if m.AuthCodeURLFn == nil {
		panic("MockOIDCProvider.AuthCodeURLFn not set")
	}
	return m.AuthCodeURLFn(state, codeVerifier, nonce)
}

func (m *MockOIDCProvider) Exchange(ctx context.Context, code, codeVerifier, expectedNonce string) (sso.ExternalIdentity, error) {
	if m.ExchangeFn == nil {
		panic("MockOIDCProvider.ExchangeFn not set")
	}
	return m.ExchangeFn(ctx, code, codeVerifier, expectedNonce)
}

type MockSAMLProvider struct {
	MetadataXMLFn     func() ([]byte, error)
	AuthRedirectURLFn func(relayState string) (string, error)
	ParseResponseFn   func(r *http.Request) (sso.ExternalIdentity, string, error)
}

var _ sso.SAMLProvider = (*MockSAMLProvider)(nil)

func (m *MockSAMLProvider) MetadataXML() ([]byte, error) {
	if m.MetadataXMLFn == nil {
		panic("MockSAMLProvider.MetadataXMLFn not set")
	}
	return m.MetadataXMLFn()
}

func (m *MockSAMLProvider) AuthRedirectURL(relayState string) (string, error) {
	if m.AuthRedirectURLFn == nil {
		panic("MockSAMLProvider.AuthRedirectURLFn not set")
	}
	return m.AuthRedirectURLFn(relayState)
}

func (m *MockSAMLProvider) ParseResponse(r *http.Request) (sso.ExternalIdentity, string, error) {
	if m.ParseResponseFn == nil {
		panic("MockSAMLProvider.ParseResponseFn not set")
	}
	return m.ParseResponseFn(r)
}
