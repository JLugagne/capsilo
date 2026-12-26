// Package samladapter implements the identity sso.SAMLProvider port using crewjam/saml.
package samladapter

import (
	"context"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain/sso"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
	"github.com/crewjam/saml"
	"github.com/crewjam/saml/samlsp"
)

const (
	defaultSAMLRequestTTL = 10 * time.Minute
	samlHTTPTimeout       = 10 * time.Second
	samlMaxFormBytes      = 512 << 10
)

// Config holds SAML 2.0 Service Provider settings.
type Config struct {
	EntityID        string
	ACSURL          string
	IDPMetadataURL  string
	CertPath        string
	KeyPath         string
	GroupsAttribute string
	EmailAttribute  string
	NameAttribute   string
	StateStore      StateStore
	RequestTTL      time.Duration
}

type provider struct {
	sp              *saml.ServiceProvider
	store           StateStore
	requestTTL      time.Duration
	now             func() time.Time
	groupsAttribute string
	emailAttribute  string
	nameAttribute   string
}

// New initializes the SAML 2.0 Service Provider from IdP metadata and SP certificate.
func New(ctx context.Context, cfg Config) (sso.SAMLProvider, error) {
	keyPair, err := tls.LoadX509KeyPair(cfg.CertPath, cfg.KeyPath)
	if err != nil {
		return nil, fmt.Errorf("samladapter: load keypair: %w", err)
	}
	cert, err := x509.ParseCertificate(keyPair.Certificate[0])
	if err != nil {
		return nil, fmt.Errorf("samladapter: parse cert: %w", err)
	}
	rsaKey, ok := keyPair.PrivateKey.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("samladapter: private key must be RSA")
	}
	idpURL, err := url.Parse(cfg.IDPMetadataURL)
	if err != nil {
		return nil, fmt.Errorf("samladapter: parse idp metadata url: %w", err)
	}
	acsURL, err := url.Parse(cfg.ACSURL)
	if err != nil {
		return nil, fmt.Errorf("samladapter: parse acs url: %w", err)
	}
	httpClient := &http.Client{Timeout: samlHTTPTimeout}
	idpMeta, err := samlsp.FetchMetadata(ctx, httpClient, *idpURL)
	if err != nil {
		return nil, fmt.Errorf("samladapter: fetch idp metadata: %w", err)
	}

	store := cfg.StateStore
	if store == nil {
		store = NewMemoryStateStore(nil)
	}
	reqTTL := cfg.RequestTTL
	if reqTTL <= 0 {
		reqTTL = defaultSAMLRequestTTL
	}

	sp := &saml.ServiceProvider{
		EntityID:          cfg.EntityID,
		Key:               rsaKey,
		Certificate:       cert,
		AcsURL:            *acsURL,
		IDPMetadata:       idpMeta,
		AllowIDPInitiated: false,
		ReplayCache:       store,
	}
	return newProviderWithSP(sp, store, reqTTL, cfg.GroupsAttribute, cfg.EmailAttribute, cfg.NameAttribute, time.Now), nil
}

func newProviderWithSP(sp *saml.ServiceProvider, store StateStore, reqTTL time.Duration, groupsAttr, emailAttr, nameAttr string, now func() time.Time) *provider {
	if store == nil {
		store = NewMemoryStateStore(now)
	}
	sp.AllowIDPInitiated = false
	sp.ReplayCache = store
	if reqTTL <= 0 {
		reqTTL = defaultSAMLRequestTTL
	}
	if now == nil {
		now = time.Now
	}
	if groupsAttr == "" {
		groupsAttr = "groups"
	}
	if emailAttr == "" {
		emailAttr = "email"
	}
	if nameAttr == "" {
		nameAttr = "displayName"
	}
	return &provider{
		sp:              sp,
		store:           store,
		requestTTL:      reqTTL,
		now:             now,
		groupsAttribute: groupsAttr,
		emailAttribute:  emailAttr,
		nameAttribute:   nameAttr,
	}
}

func (p *provider) MetadataXML() ([]byte, error) {
	return xml.MarshalIndent(p.sp.Metadata(), "", "  ")
}

func (p *provider) AuthRedirectURL(nextURL string) (string, error) {
	idpSSO := p.sp.GetSSOBindingLocation(saml.HTTPRedirectBinding)
	authReq, err := p.sp.MakeAuthenticationRequest(idpSSO, saml.HTTPRedirectBinding, saml.HTTPPostBinding)
	if err != nil {
		return "", fmt.Errorf("samladapter: make authn request: %w", err)
	}
	relayToken, err := crypto.RandomToken(32)
	if err != nil {
		return "", fmt.Errorf("samladapter: generate relay token: %w", err)
	}
	saveCtx, cancel := context.WithTimeout(context.Background(), pgReplayOpTimeout)
	defer cancel()
	if err := p.store.SaveRequest(saveCtx, crypto.SHA256Hex(relayToken), authReq.ID, nextURL, p.now().Add(p.requestTTL)); err != nil {
		return "", err
	}
	u, err := authReq.Redirect(relayToken, p.sp)
	if err != nil {
		return "", fmt.Errorf("samladapter: redirect url: %w", err)
	}
	return u.String(), nil
}

func (p *provider) ParseResponse(r *http.Request) (sso.ExternalIdentity, string, error) {
	if r.Form == nil && r.Body != nil {
		r.Body = http.MaxBytesReader(nil, r.Body, samlMaxFormBytes)
	}
	if err := r.ParseForm(); err != nil {
		return sso.ExternalIdentity{}, "", fmt.Errorf("samladapter: parse form: %w", err)
	}
	relayToken := strings.TrimSpace(r.Form.Get("RelayState"))
	if relayToken == "" {
		return sso.ExternalIdentity{}, "", ErrSAMLRequestNotFound
	}
	requestID, nextURL, err := p.store.ConsumeRequest(r.Context(), crypto.SHA256Hex(relayToken), p.now())
	if err != nil {
		return sso.ExternalIdentity{}, "", err
	}
	assertion, err := p.sp.ParseResponse(r, []string{requestID})
	if err != nil {
		return sso.ExternalIdentity{}, "", fmt.Errorf("samladapter: verify response: %w", err)
	}

	sub := ""
	if assertion.Subject != nil && assertion.Subject.NameID != nil {
		sub = assertion.Subject.NameID.Value
	}
	var email, emailFallback, name, nameFallback string
	var groups []string
	for _, stmt := range assertion.AttributeStatements {
		for _, attr := range stmt.Attributes {
			switch attr.Name {
			case p.emailAttribute:
				if len(attr.Values) > 0 && email == "" {
					email = attr.Values[0].Value
				}
			case "mail", "http://schemas.xmlsoap.org/ws/2005/05/identity/claims/emailaddress":
				if len(attr.Values) > 0 && emailFallback == "" {
					emailFallback = attr.Values[0].Value
				}
			case p.nameAttribute:
				if len(attr.Values) > 0 && name == "" {
					name = attr.Values[0].Value
				}
			case "cn", "http://schemas.xmlsoap.org/ws/2005/05/identity/claims/name":
				if len(attr.Values) > 0 && nameFallback == "" {
					nameFallback = attr.Values[0].Value
				}
			case p.groupsAttribute:
				for _, v := range attr.Values {
					if v.Value != "" {
						groups = append(groups, v.Value)
					}
				}
			}
		}
	}
	if email == "" {
		email = emailFallback
	}
	if name == "" {
		name = nameFallback
	}
	if email == "" && sub != "" {
		email = sub
	}
	return sso.ExternalIdentity{
		Provider:    "saml",
		ExternalSub: sub,
		Email:       email,
		DisplayName: name,
		Groups:      groups,
	}, nextURL, nil
}
