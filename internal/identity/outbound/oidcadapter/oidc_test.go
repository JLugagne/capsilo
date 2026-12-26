package oidcadapter_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/outbound/oidcadapter"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOIDCAuthentikFlowPKCEAndUserInfoGroups(t *testing.T) {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: privKey},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "k1"),
	)
	require.NoError(t, err)

	jwk := jose.JSONWebKey{Key: &privKey.PublicKey, KeyID: "k1", Algorithm: string(jose.RS256), Use: "sig"}

	const (
		clientID     = "authentik-app-id"
		clientSecret = "authentik-app-secret"
	)

	var (
		expectedChallenge string
		groupsInIDToken   bool
		srvURL            string
	)

	mux := http.NewServeMux()
	// Authentik serves OIDC under /application/o/<slug>/ WITH a trailing slash in issuer!
	mux.HandleFunc("/application/o/capsilo/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		issuer := srvURL + "/application/o/capsilo/"
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                issuer,
			"authorization_endpoint":                srvURL + "/application/o/authorize/",
			"token_endpoint":                        srvURL + "/application/o/token/",
			"userinfo_endpoint":                     srvURL + "/application/o/userinfo/",
			"jwks_uri":                              srvURL + "/application/o/capsilo/jwks/",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/application/o/capsilo/jwks/", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{jwk}})
	})
	mux.HandleFunc("/application/o/token/", func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		verifier := r.FormValue("code_verifier")
		require.Equal(t, expectedChallenge, crypto.SHA256Base64URL(verifier), "PKCE S256 verifier mismatch")

		now := time.Now().UTC()
		claims := map[string]any{
			"iss":   srvURL + "/application/o/capsilo/",
			"sub":   "ak-user-123",
			"aud":   clientID,
			"nonce": "nonce-123",
			"iat":   now.Unix(),
			"exp":   now.Add(time.Hour).Unix(),
		}
		if groupsInIDToken {
			claims["email"] = "alice@authentik.local"
			claims["name"] = "Alice"
			claims["groups"] = []string{"authentik Admins", "engineering"}
		}
		rawClaims, _ := json.Marshal(claims)
		jwsObj, signErr := signer.Sign(rawClaims)
		require.NoError(t, signErr)
		compact, serErr := jwsObj.CompactSerialize()
		require.NoError(t, serErr)

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "ak-access-token",
			"token_type":   "Bearer",
			"expires_in":   3600,
			"id_token":     compact,
		})
	})
	mux.HandleFunc("/application/o/userinfo/", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer ak-access-token", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"sub":                "ak-user-123",
			"email":              "alice@authentik.local",
			"preferred_username": "alice",
			"groups":             []string{"authentik Admins", "platform"},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()
	srvURL = srv.URL

	// Pass issuer WITHOUT trailing slash to verify automatic Authentik trailing-slash fallback!
	prov, err := oidcadapter.New(context.Background(), oidcadapter.Config{
		IssuerURL:    srvURL + "/application/o/capsilo",
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  "https://app.example.com/auth/oidc/callback",
		GroupsClaim:  "groups",
		Scopes:       []string{"openid,profile,email"},
	})
	require.NoError(t, err)

	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	expectedChallenge = crypto.SHA256Base64URL(verifier)
	authURL := prov.AuthCodeURL("st-1", verifier, "nonce-123")
	assert.Contains(t, authURL, "code_challenge="+expectedChallenge)
	assert.Contains(t, authURL, "code_challenge_method=S256")
	assert.Contains(t, authURL, "nonce=nonce-123")
	assert.True(t, strings.Contains(authURL, "scope=openid+profile+email"))

	// Case 1: Groups & email ONLY in /userinfo (Authentik default when not mapped into id_token).
	groupsInIDToken = false
	ext, err := prov.Exchange(context.Background(), "code-1", verifier, "nonce-123")
	require.NoError(t, err)
	assert.Equal(t, "oidc", ext.Provider)
	assert.Equal(t, "ak-user-123", ext.ExternalSub)
	assert.Equal(t, "alice@authentik.local", ext.Email)
	assert.Equal(t, "alice", ext.DisplayName)
	assert.Equal(t, []string{"authentik Admins", "platform"}, ext.Groups)

	// Case 2: Groups & email embedded directly in id_token.
	groupsInIDToken = true
	ext2, err := prov.Exchange(context.Background(), "code-2", verifier, "nonce-123")
	require.NoError(t, err)
	assert.Equal(t, "Alice", ext2.DisplayName)
	assert.Equal(t, []string{"authentik Admins", "engineering"}, ext2.Groups)

	// Case 3: Wrong nonce MUST be rejected.
	_, err = prov.Exchange(context.Background(), "code-3", verifier, "wrong-nonce")
	assert.Error(t, err, "mismatched OIDC nonce must fail")
}

type mockOIDCOptions struct {
	issuerPath      string
	clientID        string
	expectedNonce   string
	idTokenClaims   func(base map[string]any)
	userInfoClaims  map[string]any
	onTokenRequest  func(r *http.Request)
	issuerWithSlash bool
}

type mockOIDCServer struct {
	srv     *httptest.Server
	issuer  string
	signer  jose.Signer
	opts    mockOIDCOptions
	lastVer string
}

func newMockOIDCServer(t *testing.T, opts mockOIDCOptions) *mockOIDCServer {
	t.Helper()
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: privKey},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "k1"),
	)
	require.NoError(t, err)
	jwk := jose.JSONWebKey{Key: &privKey.PublicKey, KeyID: "k1", Algorithm: string(jose.RS256), Use: "sig"}

	m := &mockOIDCServer{signer: signer, opts: opts}
	mux := http.NewServeMux()
	basePath := strings.TrimRight(opts.issuerPath, "/")
	mux.HandleFunc(basePath+"/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                m.issuer,
			"authorization_endpoint":                m.srv.URL + basePath + "/auth",
			"token_endpoint":                        m.srv.URL + basePath + "/token",
			"userinfo_endpoint":                     m.srv.URL + basePath + "/userinfo",
			"jwks_uri":                              m.srv.URL + basePath + "/jwks",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc(basePath+"/jwks", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{jwk}})
	})
	mux.HandleFunc(basePath+"/token", func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		m.lastVer = r.FormValue("code_verifier")
		if opts.onTokenRequest != nil {
			opts.onTokenRequest(r)
		}
		now := time.Now().UTC()
		claims := map[string]any{
			"iss":   m.issuer,
			"sub":   "user-sub-1",
			"aud":   opts.clientID,
			"nonce": opts.expectedNonce,
			"iat":   now.Unix(),
			"exp":   now.Add(time.Hour).Unix(),
		}
		if opts.idTokenClaims != nil {
			opts.idTokenClaims(claims)
		}
		rawClaims, err := json.Marshal(claims)
		require.NoError(t, err)
		jwsObj, err := signer.Sign(rawClaims)
		require.NoError(t, err)
		compact, err := jwsObj.CompactSerialize()
		require.NoError(t, err)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "mock-access-token",
			"token_type":   "Bearer",
			"expires_in":   3600,
			"id_token":     compact,
		})
	})
	mux.HandleFunc(basePath+"/userinfo", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		ui := opts.userInfoClaims
		if ui == nil {
			ui = map[string]any{"sub": "user-sub-1"}
		}
		_ = json.NewEncoder(w).Encode(ui)
	})

	m.srv = httptest.NewServer(mux)
	t.Cleanup(m.srv.Close)
	m.issuer = m.srv.URL + basePath
	if opts.issuerWithSlash {
		m.issuer += "/"
	}
	return m
}

func TestOIDCPocketIDPublicAndConfidentialClient(t *testing.T) {
	const (
		verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
		nonce    = "pocket-nonce"
	)

	t.Run("public PKCE client with given_name family_name and omitted email_verified", func(t *testing.T) {
		var sawAuthHeader string
		var sawClientID string
		var sawClientSecret string
		mock := newMockOIDCServer(t, mockOIDCOptions{
			issuerPath:    "/",
			clientID:      "pocket-public-id",
			expectedNonce: nonce,
			idTokenClaims: func(c map[string]any) {
				c["sub"] = "pocket-u1"
				c["email"] = "jane@pocket.local"
				c["given_name"] = "Jane"
				c["family_name"] = "Doe"
				c["groups"] = []string{"makers", "admins"}
				// email_verified intentionally omitted
			},
			onTokenRequest: func(r *http.Request) {
				sawAuthHeader = r.Header.Get("Authorization")
				sawClientID = r.FormValue("client_id")
				sawClientSecret = r.FormValue("client_secret")
				assert.Equal(t, crypto.SHA256Base64URL(verifier), crypto.SHA256Base64URL(r.FormValue("code_verifier")))
			},
		})

		prov, err := oidcadapter.New(context.Background(), oidcadapter.Config{
			IssuerURL:    mock.issuer,
			ClientID:     "pocket-public-id",
			ClientSecret: "", // public PKCE client
			RedirectURL:  "https://app.example.com/auth/oidc/callback",
		})
		require.NoError(t, err)

		ext, err := prov.Exchange(context.Background(), "code-1", verifier, nonce)
		require.NoError(t, err)
		assert.Empty(t, sawAuthHeader, "public client must not send Basic Authorization header")
		assert.Equal(t, "pocket-public-id", sawClientID)
		assert.Empty(t, sawClientSecret)
		assert.Equal(t, "pocket-u1", ext.ExternalSub)
		assert.Equal(t, "jane@pocket.local", ext.Email)
		assert.Equal(t, "Jane Doe", ext.DisplayName)
		assert.Equal(t, []string{"makers", "admins"}, ext.Groups)
	})

	t.Run("confidential client with nickname fallback", func(t *testing.T) {
		var sawAuthHeader string
		mock := newMockOIDCServer(t, mockOIDCOptions{
			issuerPath:    "/",
			clientID:      "pocket-conf-id",
			expectedNonce: nonce,
			idTokenClaims: func(c map[string]any) {
				c["sub"] = "pocket-u2"
				c["email"] = "nick@pocket.local"
				c["nickname"] = "nicky"
				c["groups"] = []string{"design"}
			},
			onTokenRequest: func(r *http.Request) {
				sawAuthHeader = r.Header.Get("Authorization")
			},
		})

		prov, err := oidcadapter.New(context.Background(), oidcadapter.Config{
			IssuerURL:    mock.issuer,
			ClientID:     "pocket-conf-id",
			ClientSecret: "pocket-secret",
			RedirectURL:  "https://app.example.com/auth/oidc/callback",
		})
		require.NoError(t, err)

		ext, err := prov.Exchange(context.Background(), "code-2", verifier, nonce)
		require.NoError(t, err)
		assert.NotEmpty(t, sawAuthHeader)
		assert.Equal(t, "nicky", ext.DisplayName)
		assert.Equal(t, []string{"design"}, ext.Groups)
	})

	t.Run("whitespace-only client secret treated as public client", func(t *testing.T) {
		var sawAuthHeader string
		mock := newMockOIDCServer(t, mockOIDCOptions{
			issuerPath:    "/",
			clientID:      "pocket-ws-id",
			expectedNonce: nonce,
			idTokenClaims: func(c map[string]any) {
				c["email"] = "solo@pocket.local"
				c["given_name"] = "Solo"
				c["groups"] = []string{"solo"}
			},
			onTokenRequest: func(r *http.Request) {
				sawAuthHeader = r.Header.Get("Authorization")
			},
		})

		prov, err := oidcadapter.New(context.Background(), oidcadapter.Config{
			IssuerURL:    mock.issuer,
			ClientID:     "pocket-ws-id",
			ClientSecret: "   ",
			RedirectURL:  "https://app.example.com/auth/oidc/callback",
		})
		require.NoError(t, err)

		ext, err := prov.Exchange(context.Background(), "code-3", verifier, nonce)
		require.NoError(t, err)
		assert.Empty(t, sawAuthHeader)
		assert.Equal(t, "Solo", ext.DisplayName)
	})
}

func TestOIDCKeycloakNestedClaimsAndPreferredUsername(t *testing.T) {
	const (
		verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
		nonce    = "kc-nonce"
	)

	t.Run("realm_access.roles nested dot-path", func(t *testing.T) {
		mock := newMockOIDCServer(t, mockOIDCOptions{
			issuerPath:    "/realms/master",
			clientID:      "capsilo",
			expectedNonce: nonce,
			idTokenClaims: func(c map[string]any) {
				c["email"] = "jdoe@kc.local"
				c["email_verified"] = true
				c["preferred_username"] = "jdoe"
				c["realm_access"] = map[string]any{
					"roles": []any{"admin", "dev", "admin", "   ", ""},
				}
			},
		})

		prov, err := oidcadapter.New(context.Background(), oidcadapter.Config{
			IssuerURL:    mock.issuer,
			ClientID:     "capsilo",
			ClientSecret: "kc-secret",
			RedirectURL:  "https://app.example.com/auth/oidc/callback",
			GroupsClaim:  "realm_access.roles",
		})
		require.NoError(t, err)

		ext, err := prov.Exchange(context.Background(), "code-1", verifier, nonce)
		require.NoError(t, err)
		assert.Equal(t, "jdoe@kc.local", ext.Email)
		assert.Equal(t, "jdoe", ext.DisplayName)
		assert.Equal(t, []string{"admin", "dev"}, ext.Groups)
	})

	t.Run("resource_access client roles nested 3 levels and userinfo fallback", func(t *testing.T) {
		mock := newMockOIDCServer(t, mockOIDCOptions{
			issuerPath:    "/realms/corp",
			clientID:      "capsilo",
			expectedNonce: nonce,
			idTokenClaims: func(c map[string]any) {
				c["email"] = "bob@kc.local"
			},
			userInfoClaims: map[string]any{
				"sub":         "user-sub-1",
				"given_name":  "Bob",
				"family_name": "Smith",
				"resource_access": map[string]any{
					"capsilo": map[string]any{
						"roles": []string{"oa-editor", "oa-viewer"},
					},
				},
			},
		})

		prov, err := oidcadapter.New(context.Background(), oidcadapter.Config{
			IssuerURL:    mock.issuer,
			ClientID:     "capsilo",
			ClientSecret: "kc-secret",
			RedirectURL:  "https://app.example.com/auth/oidc/callback",
			GroupsClaim:  "resource_access.capsilo.roles",
		})
		require.NoError(t, err)

		ext, err := prov.Exchange(context.Background(), "code-2", verifier, nonce)
		require.NoError(t, err)
		assert.Equal(t, "Bob Smith", ext.DisplayName)
		assert.Equal(t, []string{"oa-editor", "oa-viewer"}, ext.Groups)
	})

	t.Run("exact top-level dotted claim takes precedence over nested walk", func(t *testing.T) {
		mock := newMockOIDCServer(t, mockOIDCOptions{
			issuerPath:    "/realms/flat",
			clientID:      "capsilo",
			expectedNonce: nonce,
			idTokenClaims: func(c map[string]any) {
				c["email"] = "flat@example.com"
				c["name"] = "Flat User"
				c["https://example.com/groups"] = []string{"top-level-group"}
				c["https://example"] = map[string]any{"com/groups": []string{"nested-group"}}
			},
		})

		prov, err := oidcadapter.New(context.Background(), oidcadapter.Config{
			IssuerURL:    mock.issuer,
			ClientID:     "capsilo",
			ClientSecret: "secret",
			RedirectURL:  "https://app.example.com/auth/oidc/callback",
			GroupsClaim:  "https://example.com/groups",
		})
		require.NoError(t, err)

		ext, err := prov.Exchange(context.Background(), "code-3", verifier, nonce)
		require.NoError(t, err)
		assert.Equal(t, []string{"top-level-group"}, ext.Groups)
	})
}

func TestOIDCZitadelRolesMapKeys(t *testing.T) {
	const (
		verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
		nonce    = "zt-nonce"
	)

	mock := newMockOIDCServer(t, mockOIDCOptions{
		issuerPath:    "/",
		clientID:      "zitadel-client",
		expectedNonce: nonce,
		idTokenClaims: func(c map[string]any) {
			c["email"] = "alice@zitadel.local"
			c["name"] = "Alice Z"
			c["urn:zitadel:iam:org:project:roles"] = map[string]any{
				"viewer": map[string]any{"123456": "org.local"},
				"admin":  map[string]any{"123456": "org.local"},
				"editor": map[string]any{"123456": "org.local"},
				"   ":    map[string]any{},
			}
		},
	})

	prov, err := oidcadapter.New(context.Background(), oidcadapter.Config{
		IssuerURL:    mock.issuer,
		ClientID:     "zitadel-client",
		ClientSecret: "zt-secret",
		RedirectURL:  "https://app.example.com/auth/oidc/callback",
		GroupsClaim:  "urn:zitadel:iam:org:project:roles",
	})
	require.NoError(t, err)

	ext, err := prov.Exchange(context.Background(), "code-1", verifier, nonce)
	require.NoError(t, err)
	assert.Equal(t, []string{"admin", "editor", "viewer"}, ext.Groups)
}

func TestOIDCEmailVerifiedRejection(t *testing.T) {
	const (
		verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
		nonce    = "ev-nonce"
	)

	t.Run("rejects email_verified false in id_token", func(t *testing.T) {
		mock := newMockOIDCServer(t, mockOIDCOptions{
			issuerPath:    "/",
			clientID:      "c1",
			expectedNonce: nonce,
			idTokenClaims: func(c map[string]any) {
				c["email"] = "unverified@example.com"
				c["email_verified"] = false
			},
		})
		prov, err := oidcadapter.New(context.Background(), oidcadapter.Config{
			IssuerURL:    mock.issuer,
			ClientID:     "c1",
			ClientSecret: "s1",
			RedirectURL:  "https://app.example.com/auth/oidc/callback",
		})
		require.NoError(t, err)

		_, err = prov.Exchange(context.Background(), "code-1", verifier, nonce)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "email is not verified")
	})

	t.Run("rejects email_verified false in userinfo when email comes from userinfo", func(t *testing.T) {
		mock := newMockOIDCServer(t, mockOIDCOptions{
			issuerPath:    "/",
			clientID:      "c2",
			expectedNonce: nonce,
			idTokenClaims: func(c map[string]any) {
				// email and email_verified omitted from id_token
			},
			userInfoClaims: map[string]any{
				"sub":            "user-sub-1",
				"email":          "unverified@example.com",
				"email_verified": false,
				"name":           "Unverified",
			},
		})
		prov, err := oidcadapter.New(context.Background(), oidcadapter.Config{
			IssuerURL:    mock.issuer,
			ClientID:     "c2",
			ClientSecret: "s2",
			RedirectURL:  "https://app.example.com/auth/oidc/callback",
		})
		require.NoError(t, err)

		_, err = prov.Exchange(context.Background(), "code-2", verifier, nonce)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "email is not verified")
	})

	t.Run("allows omitted email_verified in userinfo", func(t *testing.T) {
		mock := newMockOIDCServer(t, mockOIDCOptions{
			issuerPath:    "/",
			clientID:      "c3",
			expectedNonce: nonce,
			idTokenClaims: func(c map[string]any) {},
			userInfoClaims: map[string]any{
				"sub":    "user-sub-1",
				"email":  "ok@example.com",
				"name":   "OK User",
				"groups": []string{"team"},
			},
		})
		prov, err := oidcadapter.New(context.Background(), oidcadapter.Config{
			IssuerURL:    mock.issuer,
			ClientID:     "c3",
			ClientSecret: "s3",
			RedirectURL:  "https://app.example.com/auth/oidc/callback",
		})
		require.NoError(t, err)

		ext, err := prov.Exchange(context.Background(), "code-3", verifier, nonce)
		require.NoError(t, err)
		assert.Equal(t, "ok@example.com", ext.Email)
		assert.Equal(t, []string{"team"}, ext.Groups)
	})

	t.Run("ignores userinfo when sub does not match id_token sub", func(t *testing.T) {
		mock := newMockOIDCServer(t, mockOIDCOptions{
			issuerPath:    "/",
			clientID:      "c4",
			expectedNonce: nonce,
			idTokenClaims: func(c map[string]any) {
				c["sub"] = "user-sub-1"
				c["name"] = "Token User"
			},
			userInfoClaims: map[string]any{
				"sub":            "attacker-sub",
				"email":          "evil@example.com",
				"email_verified": false,
				"groups":         []string{"admins"},
			},
		})
		prov, err := oidcadapter.New(context.Background(), oidcadapter.Config{
			IssuerURL:    mock.issuer,
			ClientID:     "c4",
			ClientSecret: "s4",
			RedirectURL:  "https://app.example.com/auth/oidc/callback",
		})
		require.NoError(t, err)

		ext, err := prov.Exchange(context.Background(), "code-4", verifier, nonce)
		require.NoError(t, err)
		assert.Empty(t, ext.Email)
		assert.Empty(t, ext.Groups)
		assert.Equal(t, "Token User", ext.DisplayName)
	})
}

func TestOIDCGroupObjectsSingleStringAndMissingNonce(t *testing.T) {
	const (
		verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
		nonce    = "grp-nonce"
	)

	t.Run("array of group objects with name and id fallback and deduplication", func(t *testing.T) {
		mock := newMockOIDCServer(t, mockOIDCOptions{
			issuerPath:    "/",
			clientID:      "c-obj",
			expectedNonce: nonce,
			idTokenClaims: func(c map[string]any) {
				c["email"] = "ops@example.com"
				c["name"] = "Ops"
				c["groups"] = []any{
					map[string]any{"name": "ops"},
					map[string]any{"id": "grp-2"},
					map[string]any{"name": "ops"},
					map[string]any{"name": "  ", "id": "grp-3"},
					map[string]any{},
					"platform",
				}
			},
		})
		prov, err := oidcadapter.New(context.Background(), oidcadapter.Config{
			IssuerURL:    mock.issuer,
			ClientID:     "c-obj",
			ClientSecret: "s-obj",
			RedirectURL:  "https://app.example.com/auth/oidc/callback",
		})
		require.NoError(t, err)

		ext, err := prov.Exchange(context.Background(), "code-1", verifier, nonce)
		require.NoError(t, err)
		assert.Equal(t, []string{"ops", "grp-2", "grp-3", "platform"}, ext.Groups)
	})

	t.Run("single string group claim", func(t *testing.T) {
		mock := newMockOIDCServer(t, mockOIDCOptions{
			issuerPath:    "/",
			clientID:      "c-str",
			expectedNonce: nonce,
			idTokenClaims: func(c map[string]any) {
				c["email"] = "single@example.com"
				c["name"] = "Single"
				c["groups"] = "  engineering  "
			},
		})
		prov, err := oidcadapter.New(context.Background(), oidcadapter.Config{
			IssuerURL:    mock.issuer,
			ClientID:     "c-str",
			ClientSecret: "s-str",
			RedirectURL:  "https://app.example.com/auth/oidc/callback",
		})
		require.NoError(t, err)

		ext, err := prov.Exchange(context.Background(), "code-2", verifier, nonce)
		require.NoError(t, err)
		assert.Equal(t, []string{"engineering"}, ext.Groups)
	})

	t.Run("rejects empty expectedNonce", func(t *testing.T) {
		mock := newMockOIDCServer(t, mockOIDCOptions{
			issuerPath:    "/",
			clientID:      "c-nonce",
			expectedNonce: nonce,
		})
		prov, err := oidcadapter.New(context.Background(), oidcadapter.Config{
			IssuerURL:    mock.issuer,
			ClientID:     "c-nonce",
			ClientSecret: "s-nonce",
			RedirectURL:  "https://app.example.com/auth/oidc/callback",
		})
		require.NoError(t, err)

		_, err = prov.Exchange(context.Background(), "code-3", verifier, "")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing expected nonce")
	})
}
