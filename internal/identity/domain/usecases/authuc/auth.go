// Package authuc declares the inbound use-case ports for the identity context.
package authuc

import (
	"context"
	"net/http"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
)

// LoginResult is returned after a successful SSO or dev login.
type LoginResult struct {
	User         *domain.User
	SessionToken string
	ExpiresAt    time.Time
}

// CreatedPAT contains the persisted PAT metadata and the one-time raw secret.
type CreatedPAT struct {
	PAT      *domain.PersonalAccessToken
	RawToken string
}

// RenderSessionTokens holds the host-only cookie token and tab-scoped sessionStorage token.
type RenderSessionTokens struct {
	Session     *domain.RenderSession
	CookieToken string
	TabToken    string
}

// OAuthTokenResult is returned by OAuth 2.1 /oauth/token.
type OAuthTokenResult struct {
	AccessToken string
	TokenType   string
	ExpiresIn   int64
	Scope       string
}

// AuthCommands mutate authentication state (login, logout, SSO exchange).
type AuthCommands interface {
	LoginWithExternal(ctx context.Context, provider, externalSub, email, displayName string, groups []string) (LoginResult, error)
	DevLogin(ctx context.Context, email, displayName string, groups []string) (LoginResult, error)
	Logout(ctx context.Context, rawSessionToken string) error

	StartOIDC(state, codeVerifier, nonce string) (string, error)
	CompleteOIDC(ctx context.Context, code, codeVerifier, expectedNonce string) (LoginResult, error)

	SAMLMetadata() ([]byte, error)
	StartSAML(relayState string) (string, error)
	CompleteSAML(ctx context.Context, r *http.Request) (LoginResult, string, error)
}

// AuthQueries authenticate incoming sessions and bearer tokens.
type AuthQueries interface {
	AuthenticateSession(ctx context.Context, rawSessionToken string) (*domain.User, error)
	AuthenticateBearer(ctx context.Context, rawBearer string) (*domain.User, string, []string, error)
	FindUserByID(ctx context.Context, id domain.UserID) (*domain.User, error)
	FindUserByEmail(ctx context.Context, email string) (*domain.User, error)
	// SearchDirectory returns users matching query (case-insensitive substring on email or
	// display name), at most limit rows.
	SearchDirectory(ctx context.Context, query string, limit int) ([]*domain.User, error)
}

// InstanceStatsQueries serves aggregates to the admin context; it returns counts only.
type InstanceStatsQueries interface {
	UserCounts(ctx context.Context, activeSince time.Time) (domain.UserCounts, error)
	// SecurityEventCounts counts security events of all users per action since the
	// given time (never user ids or details).
	SecurityEventCounts(ctx context.Context, since time.Time) (map[domain.SecurityAction]int64, error)
}

// UserPage is one page of the user directory; NextCursor is empty on the last page.
type UserPage struct {
	Users      []*domain.User
	NextCursor string
}

// UserDirectoryAdmin lists users for the admin context, which must authorise the caller
// first (backend pod only). Administrators see email and display name, never groups,
// sessions or tokens.
type UserDirectoryAdmin interface {
	// ListUsers pages users matching query (case-insensitive substring on email or
	// display name; empty matches everyone) ordered by email. cursor is the NextCursor of
	// the previous page; a malformed one answers domain.ErrInvalidID.
	ListUsers(ctx context.Context, query, cursor string, limit int) (UserPage, error)
	// FindUserByID answers domain.ErrUserNotFound for an unknown user.
	FindUserByID(ctx context.Context, id domain.UserID) (*domain.User, error)
}

// SecurityEventPage is one page of the caller's security events, newest first;
// NextBefore is the cursor of the next page, empty on the last one.
type SecurityEventPage struct {
	Events     []domain.SecurityEvent
	NextBefore string
}

// SecurityEventQueries list the caller's own security events (no one else's, admins
// included).
type SecurityEventQueries interface {
	// ListSecurityEvents returns events older than the before event id (newest when
	// empty); domain.ErrInvalidID for a malformed cursor.
	ListSecurityEvents(ctx context.Context, actor *domain.Actor, before string, limit int) (SecurityEventPage, error)
}

// PATCommands and PATQueries manage user Personal Access Tokens.
type PATCommands interface {
	CreatePAT(ctx context.Context, actor *domain.Actor, name string, scopes []string, expiresIn *time.Duration) (CreatedPAT, error)
	RevokePAT(ctx context.Context, actor *domain.Actor, id domain.PATID) error
}

type PATQueries interface {
	ListPATs(ctx context.Context, actor *domain.Actor) ([]*domain.PersonalAccessToken, error)
}

// OAuthCommands implement the OAuth 2.1 + PKCE server for MCP clients.
type OAuthCommands interface {
	RegisterClient(ctx context.Context, name string, redirectURIs []string) (*domain.OAuthClient, error)
	Authorize(ctx context.Context, actor *domain.Actor, clientID, redirectURI, codeChallenge, codeChallengeMethod string, scopes []string) (string, error)
	ExchangeCode(ctx context.Context, clientID, redirectURI, code, codeVerifier string) (OAuthTokenResult, error)
}

type OAuthQueries interface {
	GetClient(ctx context.Context, clientID string) (*domain.OAuthClient, error)
}

// RenderAuthCommands and RenderAuthQueries handle single-use render tickets
// and artefact-scoped / tab-scoped render sessions.
type RenderAuthCommands interface {
	// IssueRenderTicket mints a single-use render ticket at role. ownRole ("none", "read",
	// "contribute", "editor" or "owner") is what the user holds without public access: a
	// session whose role is above it is re-checked against the public link on every use.
	// It returns domain.ErrInvalidRole for an unknown role or ownRole.
	IssueRenderTicket(ctx context.Context, userID domain.UserID, artefactID, role, ownRole string) (string, time.Time, error)
	// IssuePreviewTicket mints a single-use read-only ticket valid for domain.PreviewTicketTTL.
	// ownRole is as for IssueRenderTicket.
	IssuePreviewTicket(ctx context.Context, userID domain.UserID, artefactID, ownRole string) (string, time.Time, error)
	// IssuePinnedRenderTicket mints a single-use read-only ticket whose session serves only
	// versionNum (> 0, domain.ErrInvalidID otherwise).
	// ownRole is as for IssueRenderTicket.
	IssuePinnedRenderTicket(ctx context.Context, userID domain.UserID, artefactID string, versionNum int, ownRole string) (string, time.Time, error)
	ExchangeRenderTicket(ctx context.Context, rawTicket, artefactID string) (RenderSessionTokens, error)
	// OpenAnonymousRenderSession opens a session without a user for a visitor who passed
	// the public link password (role read or contribute, binding non-empty; otherwise
	// domain.ErrInvalidRole or domain.ErrInvalidID). The caller re-checks the binding
	// and the public access on every use of the session.
	OpenAnonymousRenderSession(ctx context.Context, artefactID, role, binding string) (RenderSessionTokens, error)
}

type RenderAuthQueries interface {
	ValidateRenderCookie(ctx context.Context, rawCookie, artefactID string) (*domain.RenderSession, error)
	ValidateRenderTabToken(ctx context.Context, rawTabToken, artefactID string) (*domain.RenderSession, error)
}
