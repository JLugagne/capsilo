package domain

import (
	"net/url"
	"slices"
	"strings"
	"time"
)

// Session represents a browser control-plane session (host-only cookie on app.<domain>).
type Session struct {
	id        SessionID
	userID    UserID
	tokenHash string
	expiresAt time.Time
	createdAt time.Time
}

func NewSession(userID UserID, tokenHash string, expiresAt, now time.Time) *Session {
	return &Session{
		id:        SessionID(NewID()),
		userID:    userID,
		tokenHash: tokenHash,
		expiresAt: expiresAt,
		createdAt: now,
	}
}

func ReconstituteSession(id SessionID, userID UserID, tokenHash string, expiresAt, createdAt time.Time) *Session {
	return &Session{id: id, userID: userID, tokenHash: tokenHash, expiresAt: expiresAt, createdAt: createdAt}
}

func (s *Session) ID() SessionID        { return s.id }
func (s *Session) UserID() UserID       { return s.userID }
func (s *Session) TokenHash() string    { return s.tokenHash }
func (s *Session) ExpiresAt() time.Time { return s.expiresAt }
func (s *Session) CreatedAt() time.Time { return s.createdAt }
func (s *Session) IsExpired(now time.Time) bool {
	return !now.Before(s.expiresAt)
}

// PersonalAccessToken allows MCP/API clients to authenticate with a revocable bearer token.
type PersonalAccessToken struct {
	id         PATID
	userID     UserID
	name       string
	prefix     string
	tokenHash  string
	scopes     []string
	expiresAt  *time.Time
	lastUsedAt *time.Time
	revokedAt  *time.Time
	createdAt  time.Time
}

// Allowed token scopes for PATs and OAuth 2.1 access tokens.
const (
	ScopeMCP = "mcp"
	ScopeAPI = "api"
)

// NormalizeScopes validates and deduplicates requested scopes against the allowlist.
// When scopes is empty, defaults are returned.
func NormalizeScopes(scopes, defaults []string) ([]string, error) {
	if len(scopes) == 0 {
		return slices.Clone(defaults), nil
	}
	out := make([]string, 0, len(scopes))
	for _, raw := range scopes {
		s := strings.ToLower(strings.TrimSpace(raw))
		switch s {
		case ScopeMCP, ScopeAPI:
			if !slices.Contains(out, s) {
				out = append(out, s)
			}
		default:
			return nil, ErrInvalidScope
		}
	}
	if len(out) == 0 {
		return slices.Clone(defaults), nil
	}
	return out, nil
}

func NewPersonalAccessToken(userID UserID, name, prefix, tokenHash string, scopes []string, expiresAt *time.Time, now time.Time) (*PersonalAccessToken, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return nil, ErrInvalidName
	}
	normScopes, err := NormalizeScopes(scopes, []string{ScopeMCP, ScopeAPI})
	if err != nil {
		return nil, err
	}
	return &PersonalAccessToken{
		id:        PATID(NewID()),
		userID:    userID,
		name:      name,
		prefix:    prefix,
		tokenHash: tokenHash,
		scopes:    normScopes,
		expiresAt: expiresAt,
		createdAt: now,
	}, nil
}

func ReconstitutePersonalAccessToken(
	id PATID,
	userID UserID,
	name, prefix, tokenHash string,
	scopes []string,
	expiresAt, lastUsedAt, revokedAt *time.Time,
	createdAt time.Time,
) *PersonalAccessToken {
	return &PersonalAccessToken{
		id: id, userID: userID, name: name, prefix: prefix, tokenHash: tokenHash,
		scopes: slices.Clone(scopes), expiresAt: expiresAt, lastUsedAt: lastUsedAt,
		revokedAt: revokedAt, createdAt: createdAt,
	}
}

func (p *PersonalAccessToken) ID() PATID              { return p.id }
func (p *PersonalAccessToken) UserID() UserID         { return p.userID }
func (p *PersonalAccessToken) Name() string           { return p.name }
func (p *PersonalAccessToken) Prefix() string         { return p.prefix }
func (p *PersonalAccessToken) TokenHash() string      { return p.tokenHash }
func (p *PersonalAccessToken) Scopes() []string       { return slices.Clone(p.scopes) }
func (p *PersonalAccessToken) ExpiresAt() *time.Time  { return p.expiresAt }
func (p *PersonalAccessToken) LastUsedAt() *time.Time { return p.lastUsedAt }
func (p *PersonalAccessToken) RevokedAt() *time.Time  { return p.revokedAt }
func (p *PersonalAccessToken) CreatedAt() time.Time   { return p.createdAt }

func (p *PersonalAccessToken) IsActive(now time.Time) bool {
	if p.revokedAt != nil {
		return false
	}
	if p.expiresAt != nil && !now.Before(*p.expiresAt) {
		return false
	}
	return true
}

func (p *PersonalAccessToken) Revoke(now time.Time) {
	if p.revokedAt == nil {
		t := now
		p.revokedAt = &t
	}
}

// RenderTicket is a single-use short-lived ticket minted by the backend to establish
// an isolated artefact tab session on render.<domain>/a/<artefact-id>/.
type RenderTicket struct {
	id              TicketID
	tokenHash       string
	userID          UserID
	userEmail       string
	userDisplayName string
	userGroups      []string
	artefactID      string
	role            string
	ownRole         string
	versionNum      int
	expiresAt       time.Time
	usedAt          *time.Time
	createdAt       time.Time
}

func NewRenderTicket(tokenHash string, userID UserID, artefactID, role string, expiresAt, now time.Time) (*RenderTicket, error) {
	if !isValidRole(role) {
		return nil, ErrInvalidRole
	}
	if strings.TrimSpace(artefactID) == "" {
		return nil, ErrInvalidID
	}
	return &RenderTicket{
		id:         TicketID(NewID()),
		tokenHash:  tokenHash,
		userID:     userID,
		userGroups: []string{},
		artefactID: artefactID,
		role:       role,
		expiresAt:  expiresAt,
		createdAt:  now,
	}, nil
}

func ReconstituteRenderTicket(id TicketID, tokenHash string, userID UserID, artefactID, role string, expiresAt time.Time, usedAt *time.Time, createdAt time.Time) *RenderTicket {
	return &RenderTicket{
		id: id, tokenHash: tokenHash, userID: userID, userGroups: []string{}, artefactID: artefactID,
		role: role, expiresAt: expiresAt, usedAt: usedAt, createdAt: createdAt,
	}
}

func (t *RenderTicket) SetUserSnapshot(email, displayName string, groups []string) {
	t.userEmail = strings.TrimSpace(email)
	t.userDisplayName = strings.TrimSpace(displayName)
	if groups == nil {
		t.userGroups = []string{}
	} else {
		t.userGroups = slices.Clone(groups)
	}
}

func (t *RenderTicket) ID() TicketID            { return t.id }
func (t *RenderTicket) TokenHash() string       { return t.tokenHash }
func (t *RenderTicket) UserID() UserID          { return t.userID }
func (t *RenderTicket) UserEmail() string       { return t.userEmail }
func (t *RenderTicket) UserDisplayName() string { return t.userDisplayName }
func (t *RenderTicket) UserGroups() []string    { return slices.Clone(t.userGroups) }
func (t *RenderTicket) ArtefactID() string      { return t.artefactID }
func (t *RenderTicket) Role() string            { return t.role }
func (t *RenderTicket) ExpiresAt() time.Time    { return t.expiresAt }
func (t *RenderTicket) UsedAt() *time.Time      { return t.usedAt }
func (t *RenderTicket) CreatedAt() time.Time    { return t.createdAt }
func (t *RenderTicket) VersionNum() int         { return t.versionNum }

// SetOwnRole records the role the user holds without public access ("none" included).
// It returns ErrInvalidRole for anything else.
func (t *RenderTicket) SetOwnRole(role string) error {
	if role != "none" && !isValidRole(role) {
		return ErrInvalidRole
	}
	t.ownRole = role
	return nil
}

// OwnRole is the role the user holds without public access, empty when not recorded
// (preview tickets): a session above it only holds its role through the public link.
func (t *RenderTicket) OwnRole() string { return t.ownRole }

// RestoreOwnRole sets the persisted own role when rehydrating a ticket.
func (t *RenderTicket) RestoreOwnRole(role string) { t.ownRole = role }

// PinVersion binds the ticket to one artefact version (0 keeps the current one). A pinned
// ticket is always role read, whatever role it was issued with.
func (t *RenderTicket) PinVersion(versionNum int) {
	if versionNum <= 0 {
		return
	}
	t.versionNum = versionNum
	t.role = "read"
}

func (t *RenderTicket) IsValidFor(artefactID string, now time.Time) bool {
	return t.usedAt == nil && t.artefactID == artefactID && now.Before(t.expiresAt)
}

// RenderSession binds an artefact subdomain asset cookie and a tab-scoped sessionStorage
// bearer token strictly to ONE artefact and ONE effective role.
type RenderSession struct {
	id              RenderSessionID
	userID          UserID
	userEmail       string
	userDisplayName string
	userGroups      []string
	artefactID      string
	role            string
	ownRole         string
	versionNum      int
	anonBinding     string
	cookieHash      string
	tabTokenHash    string
	expiresAt       time.Time
	createdAt       time.Time
}

// NewAnonymousRenderSession opens a session without a user, admitted by the public link
// password: role read or contribute only, never pinned, bound to the password binding.
func NewAnonymousRenderSession(artefactID, role, binding, cookieHash, tabTokenHash string, expiresAt, now time.Time) (*RenderSession, error) {
	if role != "read" && role != "contribute" {
		return nil, ErrInvalidRole
	}
	if strings.TrimSpace(binding) == "" {
		return nil, ErrInvalidID
	}
	s, err := NewRenderSession("", artefactID, role, cookieHash, tabTokenHash, expiresAt, now)
	if err != nil {
		return nil, err
	}
	s.anonBinding = binding
	return s, nil
}

func NewRenderSession(userID UserID, artefactID, role, cookieHash, tabTokenHash string, expiresAt, now time.Time) (*RenderSession, error) {
	if !isValidRole(role) {
		return nil, ErrInvalidRole
	}
	if strings.TrimSpace(artefactID) == "" {
		return nil, ErrInvalidID
	}
	return &RenderSession{
		id:           RenderSessionID(NewID()),
		userID:       userID,
		userGroups:   []string{},
		artefactID:   artefactID,
		role:         role,
		cookieHash:   cookieHash,
		tabTokenHash: tabTokenHash,
		expiresAt:    expiresAt,
		createdAt:    now,
	}, nil
}

func ReconstituteRenderSession(id RenderSessionID, userID UserID, artefactID, role, cookieHash, tabTokenHash string, expiresAt, createdAt time.Time) *RenderSession {
	return &RenderSession{
		id: id, userID: userID, userGroups: []string{}, artefactID: artefactID, role: role,
		cookieHash: cookieHash, tabTokenHash: tabTokenHash, expiresAt: expiresAt, createdAt: createdAt,
	}
}

func (s *RenderSession) SetUserSnapshot(email, displayName string, groups []string) {
	s.userEmail = strings.TrimSpace(email)
	s.userDisplayName = strings.TrimSpace(displayName)
	if groups == nil {
		s.userGroups = []string{}
	} else {
		s.userGroups = slices.Clone(groups)
	}
}

func (s *RenderSession) ID() RenderSessionID     { return s.id }
func (s *RenderSession) UserID() UserID          { return s.userID }
func (s *RenderSession) UserEmail() string       { return s.userEmail }
func (s *RenderSession) UserDisplayName() string { return s.userDisplayName }
func (s *RenderSession) UserGroups() []string    { return slices.Clone(s.userGroups) }
func (s *RenderSession) ArtefactID() string      { return s.artefactID }
func (s *RenderSession) Role() string            { return s.role }
func (s *RenderSession) CookieHash() string      { return s.cookieHash }
func (s *RenderSession) TabTokenHash() string    { return s.tabTokenHash }
func (s *RenderSession) ExpiresAt() time.Time    { return s.expiresAt }
func (s *RenderSession) CreatedAt() time.Time    { return s.createdAt }

// VersionNum is the pinned artefact version this session renders, 0 for the current one.
func (s *RenderSession) VersionNum() int { return s.versionNum }

// AnonBinding is the public link password binding of an anonymous session, empty for
// sessions of signed-in users.
func (s *RenderSession) AnonBinding() string { return s.anonBinding }

// RestoreAnonBinding sets the persisted binding when rehydrating a session.
func (s *RenderSession) RestoreAnonBinding(binding string) { s.anonBinding = binding }

// OwnRole is the role the user holds without public access, copied from the ticket
// (empty when not recorded). The renderer re-checks the public link for a session whose
// role is above it.
func (s *RenderSession) OwnRole() string { return s.ownRole }

// RestoreOwnRole sets the own role from the ticket or the persisted session.
func (s *RenderSession) RestoreOwnRole(role string) { s.ownRole = role }

// PinVersion binds the session to one artefact version (0 keeps the current one). A
// pinned session is always role read: DocumentDB and shared document writes are refused.
func (s *RenderSession) PinVersion(versionNum int) {
	if versionNum <= 0 {
		return
	}
	s.versionNum = versionNum
	s.role = "read"
}
func (s *RenderSession) IsValidFor(artefactID string, now time.Time) bool {
	return s.artefactID == artefactID && now.Before(s.expiresAt)
}

func isValidRole(r string) bool {
	switch r {
	case "read", "contribute", "editor", "owner":
		return true
	default:
		return false
	}
}

// OAuthClient is a dynamically registered MCP OAuth 2.1 public client.
type OAuthClient struct {
	clientID     string
	name         string
	redirectURIs []string
	createdAt    time.Time
}

const (
	MaxOAuthClientNameLen = 128
	MaxOAuthRedirectURIs  = 10
	MaxOAuthRedirectLen   = 2048
)

func NewOAuthClient(clientID, name string, redirectURIs []string, now time.Time) (*OAuthClient, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "MCP Client"
	}
	if len(name) > MaxOAuthClientNameLen {
		return nil, ErrInvalidName
	}
	if len(redirectURIs) == 0 || len(redirectURIs) > MaxOAuthRedirectURIs {
		return nil, ErrInvalidRedirectURI
	}
	clean := make([]string, 0, len(redirectURIs))
	for _, raw := range redirectURIs {
		if len(raw) > MaxOAuthRedirectLen || !isSafeRedirectURI(raw) {
			return nil, ErrInvalidRedirectURI
		}
		clean = append(clean, raw)
	}
	return &OAuthClient{
		clientID:     clientID,
		name:         name,
		redirectURIs: clean,
		createdAt:    now,
	}, nil
}

func ReconstituteOAuthClient(clientID, name string, redirectURIs []string, createdAt time.Time) *OAuthClient {
	return &OAuthClient{clientID: clientID, name: name, redirectURIs: slices.Clone(redirectURIs), createdAt: createdAt}
}

func (c *OAuthClient) ClientID() string       { return c.clientID }
func (c *OAuthClient) Name() string           { return c.name }
func (c *OAuthClient) RedirectURIs() []string { return slices.Clone(c.redirectURIs) }
func (c *OAuthClient) CreatedAt() time.Time   { return c.createdAt }
func (c *OAuthClient) AllowsRedirectURI(uri string) bool {
	return slices.Contains(c.redirectURIs, uri)
}

func isSafeRedirectURI(raw string) bool {
	if raw == "" || strings.ContainsAny(raw, " \t\r\n") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Fragment != "" || u.User != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return u.Host != ""
	case "http":
		// RFC 8252 permits loopback http redirect URIs for native/MCP clients.
		host := u.Hostname()
		return host == "localhost" || host == "127.0.0.1" || host == "::1"
	case "javascript", "data", "vbscript", "file", "blob", "about", "filesystem":
		return false
	default:
		// RFC 8252 permits custom URI schemes for native clients.
		return true
	}
}

// OAuthAuthCode is a single-use PKCE S256 authorization code.
type OAuthAuthCode struct {
	codeHash      string
	clientID      string
	userID        UserID
	redirectURI   string
	codeChallenge string
	scopes        []string
	expiresAt     time.Time
	usedAt        *time.Time
	createdAt     time.Time
}

func NewOAuthAuthCode(codeHash, clientID string, userID UserID, redirectURI, codeChallenge string, scopes []string, expiresAt, now time.Time) (*OAuthAuthCode, error) {
	if len(codeChallenge) < 43 || len(codeChallenge) > 128 {
		return nil, ErrInvalidPKCE
	}
	return &OAuthAuthCode{
		codeHash:      codeHash,
		clientID:      clientID,
		userID:        userID,
		redirectURI:   redirectURI,
		codeChallenge: codeChallenge,
		scopes:        slices.Clone(scopes),
		expiresAt:     expiresAt,
		createdAt:     now,
	}, nil
}

func ReconstituteOAuthAuthCode(codeHash, clientID string, userID UserID, redirectURI, codeChallenge string, scopes []string, expiresAt time.Time, usedAt *time.Time, createdAt time.Time) *OAuthAuthCode {
	return &OAuthAuthCode{
		codeHash: codeHash, clientID: clientID, userID: userID, redirectURI: redirectURI,
		codeChallenge: codeChallenge, scopes: slices.Clone(scopes), expiresAt: expiresAt,
		usedAt: usedAt, createdAt: createdAt,
	}
}

func (c *OAuthAuthCode) CodeHash() string      { return c.codeHash }
func (c *OAuthAuthCode) ClientID() string      { return c.clientID }
func (c *OAuthAuthCode) UserID() UserID        { return c.userID }
func (c *OAuthAuthCode) RedirectURI() string   { return c.redirectURI }
func (c *OAuthAuthCode) CodeChallenge() string { return c.codeChallenge }
func (c *OAuthAuthCode) Scopes() []string      { return slices.Clone(c.scopes) }
func (c *OAuthAuthCode) ExpiresAt() time.Time  { return c.expiresAt }
func (c *OAuthAuthCode) UsedAt() *time.Time    { return c.usedAt }
func (c *OAuthAuthCode) CreatedAt() time.Time  { return c.createdAt }
func (c *OAuthAuthCode) IsUsable(clientID, redirectURI string, now time.Time) bool {
	return c.usedAt == nil && c.clientID == clientID && c.redirectURI == redirectURI && now.Before(c.expiresAt)
}

// OAuthAccessToken is a bearer token issued via OAuth 2.1 for MCP clients.
type OAuthAccessToken struct {
	tokenHash string
	clientID  string
	userID    UserID
	scopes    []string
	expiresAt time.Time
	revokedAt *time.Time
	createdAt time.Time
}

func NewOAuthAccessToken(tokenHash, clientID string, userID UserID, scopes []string, expiresAt, now time.Time) *OAuthAccessToken {
	return &OAuthAccessToken{
		tokenHash: tokenHash, clientID: clientID, userID: userID,
		scopes: slices.Clone(scopes), expiresAt: expiresAt, createdAt: now,
	}
}

func ReconstituteOAuthAccessToken(tokenHash, clientID string, userID UserID, scopes []string, expiresAt time.Time, revokedAt *time.Time, createdAt time.Time) *OAuthAccessToken {
	return &OAuthAccessToken{
		tokenHash: tokenHash, clientID: clientID, userID: userID,
		scopes: slices.Clone(scopes), expiresAt: expiresAt, revokedAt: revokedAt, createdAt: createdAt,
	}
}

func (t *OAuthAccessToken) TokenHash() string     { return t.tokenHash }
func (t *OAuthAccessToken) ClientID() string      { return t.clientID }
func (t *OAuthAccessToken) UserID() UserID        { return t.userID }
func (t *OAuthAccessToken) Scopes() []string      { return slices.Clone(t.scopes) }
func (t *OAuthAccessToken) ExpiresAt() time.Time  { return t.expiresAt }
func (t *OAuthAccessToken) RevokedAt() *time.Time { return t.revokedAt }
func (t *OAuthAccessToken) CreatedAt() time.Time  { return t.createdAt }
func (t *OAuthAccessToken) IsActive(now time.Time) bool {
	return t.revokedAt == nil && now.Before(t.expiresAt)
}

// PreviewTicketTTL is the lifetime of a preview ticket: long enough for an agent to
// start a headless browser, short enough to stay a one-off capability. Preview tickets
// are ordinary single-use render tickets with the read role.
const PreviewTicketTTL = 5 * time.Minute
