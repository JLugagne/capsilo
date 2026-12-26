package samladapter

import (
	"bytes"
	"compress/flate"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/xml"
	"html"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/crewjam/saml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mustSelfSignedCert(t *testing.T, cn string) (*rsa.PrivateKey, *x509.Certificate) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	return key, cert
}

func makeSignedSAMLPost(t *testing.T, idp *saml.IdentityProvider, sp *saml.ServiceProvider, requestID, assertionID, relayState string) *http.Request {
	t.Helper()
	spMeta := sp.Metadata()
	req := &saml.IdpAuthnRequest{
		IDP:                     idp,
		HTTPRequest:             httptest.NewRequest(http.MethodGet, idp.SSOURL.String(), nil),
		Request:                 saml.AuthnRequest{ID: requestID},
		RelayState:              relayState,
		ACSEndpoint:             &saml.IndexedEndpoint{Binding: saml.HTTPPostBinding, Location: sp.AcsURL.String()},
		ServiceProviderMetadata: spMeta,
		SPSSODescriptor:         &spMeta.SPSSODescriptors[0],
		Now:                     time.Now().UTC(),
	}
	assertion := &saml.Assertion{
		ID:           assertionID,
		IssueInstant: time.Now().UTC(),
		Version:      "2.0",
		Issuer:       saml.Issuer{Format: "urn:oasis:names:tc:SAML:2.0:nameid-format:entity", Value: idp.MetadataURL.String()},
		Subject: &saml.Subject{
			NameID: &saml.NameID{
				Format: "urn:oasis:names:tc:SAML:1.1:nameid-format:emailAddress",
				Value:  "alice@example.com",
			},
			SubjectConfirmations: []saml.SubjectConfirmation{{
				Method: "urn:oasis:names:tc:SAML:2.0:cm:bearer",
				SubjectConfirmationData: &saml.SubjectConfirmationData{
					InResponseTo: requestID,
					NotOnOrAfter: time.Now().UTC().Add(5 * time.Minute),
					Recipient:    sp.AcsURL.String(),
				},
			}},
		},
		Conditions: &saml.Conditions{
			NotBefore:    time.Now().UTC().Add(-time.Minute),
			NotOnOrAfter: time.Now().UTC().Add(5 * time.Minute),
			AudienceRestrictions: []saml.AudienceRestriction{{
				Audience: saml.Audience{Value: sp.EntityID},
			}},
		},
		AuthnStatements: []saml.AuthnStatement{{
			AuthnInstant: time.Now().UTC(),
			SessionIndex: "sess-1",
		}},
		AttributeStatements: []saml.AttributeStatement{{
			Attributes: []saml.Attribute{
				{Name: "email", Values: []saml.AttributeValue{{Value: "alice@example.com"}}},
				{Name: "displayName", Values: []saml.AttributeValue{{Value: "Alice"}}},
				{Name: "groups", Values: []saml.AttributeValue{{Value: "engineering"}}},
			},
		}},
	}
	req.Assertion = assertion
	require.NoError(t, req.MakeAssertionEl())
	rec := httptest.NewRecorder()
	require.NoError(t, req.WriteResponse(rec))
	m := regexp.MustCompile(`name="SAMLResponse"\s+value="([^"]+)"`).FindStringSubmatch(rec.Body.String())
	require.Len(t, m, 2, "WriteResponse must emit SAMLResponse input")

	form := url.Values{
		"SAMLResponse": {html.UnescapeString(m[1])},
		"RelayState":   {relayState},
	}
	httpReq := httptest.NewRequest(http.MethodPost, sp.AcsURL.String(), strings.NewReader(form.Encode()))
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return httpReq
}

func decodeAuthnRequestID(t *testing.T, redirectURL string) (requestID, relayState string) {
	t.Helper()
	u, err := url.Parse(redirectURL)
	require.NoError(t, err)
	raw, err := base64.StdEncoding.DecodeString(u.Query().Get("SAMLRequest"))
	require.NoError(t, err)
	inflated, err := io.ReadAll(flate.NewReader(bytes.NewReader(raw)))
	require.NoError(t, err)
	var ar saml.AuthnRequest
	require.NoError(t, xml.Unmarshal(inflated, &ar))
	return ar.ID, u.Query().Get("RelayState")
}

func TestSAMLTracksInResponseToAndBlocksAssertionReplay(t *testing.T) {
	spKey, spCert := mustSelfSignedCert(t, "sp.example.com")
	idpKey, idpCert := mustSelfSignedCert(t, "idp.example.com")

	idpMetaURL, _ := url.Parse("https://idp.example.com/metadata")
	idpSSOURL, _ := url.Parse("https://idp.example.com/sso")
	acsURL, _ := url.Parse("https://app.example.com/auth/saml/acs")

	idp := &saml.IdentityProvider{
		Key:         idpKey,
		Certificate: idpCert,
		MetadataURL: *idpMetaURL,
		SSOURL:      *idpSSOURL,
	}

	sp := &saml.ServiceProvider{
		EntityID:    "https://app.example.com/auth/saml/metadata",
		Key:         spKey,
		Certificate: spCert,
		AcsURL:      *acsURL,
		IDPMetadata: idp.Metadata(),
	}
	store := NewMemoryStateStore(time.Now)
	p := newProviderWithSP(sp, store, 5*time.Minute, "groups", "email", "displayName", time.Now)

	// 1. Happy path: AuthRedirectURL stores AuthnRequest.ID under an opaque RelayState token,
	//    and ParseResponse accepts the matching signed SAMLResponse and recovers nextURL.
	redir, err := p.AuthRedirectURL("/a/test-artefact")
	require.NoError(t, err)
	reqID, relayToken := decodeAuthnRequestID(t, redir)
	require.NotEmpty(t, reqID)
	require.NotEmpty(t, relayToken)
	assert.NotEqual(t, "/a/test-artefact", relayToken, "RelayState must be an opaque token, not raw nextURL")

	postReq := makeSignedSAMLPost(t, idp, sp, reqID, "id-assert-1", relayToken)
	ext, nextURL, err := p.ParseResponse(postReq)
	if err != nil {
		var ire *saml.InvalidResponseError
		if ok := assert.ErrorAs(t, err, &ire); ok {
			t.Logf("PrivateErr: %v", ire.PrivateErr)
		}
	}
	require.NoError(t, err)
	assert.Equal(t, "alice@example.com", ext.Email)
	assert.Equal(t, "Alice", ext.DisplayName)
	assert.Equal(t, []string{"engineering"}, ext.Groups)
	assert.Equal(t, "/a/test-artefact", nextURL)

	// 2. Replaying the same SAMLResponse + RelayState fails (single-use RelayState).
	replayReq := makeSignedSAMLPost(t, idp, sp, reqID, "id-assert-1", relayToken)
	_, _, err = p.ParseResponse(replayReq)
	assert.ErrorIs(t, err, ErrSAMLRequestNotFound)

	// 3. Mismatched InResponseTo fails even with a fresh valid RelayState.
	redir2, err := p.AuthRedirectURL("/")
	require.NoError(t, err)
	_, relayToken2 := decodeAuthnRequestID(t, redir2)
	wrongIDReq := makeSignedSAMLPost(t, idp, sp, "id-wrong-request", "id-assert-2", relayToken2)
	_, _, err = p.ParseResponse(wrongIDReq)
	assert.Error(t, err, "mismatched InResponseTo must be rejected")

	// 4. Replaying an already-consumed assertion ID against a fresh request fails via ReplayCache.
	redir3, err := p.AuthRedirectURL("/")
	require.NoError(t, err)
	reqID3, relayToken3 := decodeAuthnRequestID(t, redir3)
	reusedAssertReq := makeSignedSAMLPost(t, idp, sp, reqID3, "id-assert-1", relayToken3)
	_, _, err = p.ParseResponse(reusedAssertReq)
	require.Error(t, err, "replayed assertion ID must be rejected by ReplayCache")
	assert.ErrorIs(t, err, saml.ErrAssertionReplayed)

	// 5. Custom groups_attribute does NOT merge unrelated memberOf groups.
	pCustom := newProviderWithSP(sp, store, 5*time.Minute, "oa_groups", "email", "displayName", time.Now)
	redir4, err := pCustom.AuthRedirectURL("/")
	require.NoError(t, err)
	reqID4, relayToken4 := decodeAuthnRequestID(t, redir4)
	reqCustom := makeSignedSAMLPost(t, idp, sp, reqID4, "id-assert-4", relayToken4)
	extCustom, _, err := pCustom.ParseResponse(reqCustom)
	require.NoError(t, err)
	assert.Empty(t, extCustom.Groups, "unconfigured attribute names must not be merged into groups")
}
