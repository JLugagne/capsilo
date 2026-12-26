// Package identityport declares the anti-corruption port from artefacts to identity.
package identityport

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

// UserInfo is the minimal user identity resolved for sharing.
type UserInfo struct {
	ID          domain.UserID
	Email       string
	DisplayName string
	Groups      []string
}

// Identity resolves users for sharing and mints isolated render tickets.
type Identity interface {
	FindUserByEmail(ctx context.Context, email string) (UserInfo, error)
	FindUserByID(ctx context.Context, id domain.UserID) (UserInfo, error)
	// SearchDirectory returns users matching query (case-insensitive substring on email or
	// display name), at most limit rows.
	SearchDirectory(ctx context.Context, query string, limit int) ([]UserInfo, error)
	// IssueRenderTicket mints a single-use render ticket at role. ownRole is the role the
	// user holds without public access (domain.OwnRole, RoleNone included): when it is
	// below role, the session only lasts while the public link stays open to it.
	IssueRenderTicket(ctx context.Context, userID domain.UserID, artefactID domain.ArtefactID, role, ownRole domain.Role) (string, time.Time, error)
	// IssuePreviewTicket mints a single-use, read-only, longer-lived render ticket.
	// ownRole is the caller's role without public access (RoleNone when access comes only
	// from an open public link) so closing/protecting the link ends stranger preview sessions.
	IssuePreviewTicket(ctx context.Context, userID domain.UserID, artefactID domain.ArtefactID, ownRole domain.Role) (string, time.Time, error)
	// IssuePinnedRenderTicket mints a single-use read-only render ticket bound to
	// versionNum; ownRole is as for IssueRenderTicket.
	IssuePinnedRenderTicket(ctx context.Context, userID domain.UserID, artefactID domain.ArtefactID, versionNum int, ownRole domain.Role) (string, time.Time, error)
}
