// Package identityport declares the renderer's anti-corruption port to identity.
package identityport

import (
	"context"
	"time"
)

// Session is a render session bound to one artefact. VersionNum > 0 pins it to that
// version, and such a session is always role read. A session without UserID is an
// anonymous one opened by the public link password: AnonBinding is the binding of the
// password it was opened with. OwnRole is the role a signed-in user holds without public
// access ("none" included, empty when not recorded): a session whose Role is above it
// only holds that role through the public link.
type Session struct {
	UserID      string
	Email       string
	DisplayName string
	Groups      []string
	ArtefactID  string
	Role        string
	VersionNum  int
	AnonBinding string
	OwnRole     string
	ExpiresAt   time.Time
}

type ExchangedTokens struct {
	Session     Session
	CookieToken string
	TabToken    string
}

type Identity interface {
	ExchangeTicket(ctx context.Context, rawTicket, artefactID string) (ExchangedTokens, error)
	ValidateCookie(ctx context.Context, rawCookie, artefactID string) (Session, error)
	ValidateTabToken(ctx context.Context, rawTabToken, artefactID string) (Session, error)
	// OpenAnonymousSession opens a session without a user (role read or contribute)
	// bound to the public link password binding.
	OpenAnonymousSession(ctx context.Context, artefactID, role, binding string) (ExchangedTokens, error)
}
