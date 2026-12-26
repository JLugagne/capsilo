// Package identityadapter is the anti-corruption bridge from artefacts to identity.
package identityadapter

import (
	"context"
	"errors"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/identityport"
	idomain "github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
)

type Adapter struct {
	authQueries authuc.AuthQueries
	renderCmds  authuc.RenderAuthCommands
}

var _ identityport.Identity = (*Adapter)(nil)

func New(authQueries authuc.AuthQueries, renderCmds authuc.RenderAuthCommands) *Adapter {
	return &Adapter{authQueries: authQueries, renderCmds: renderCmds}
}

func (a *Adapter) FindUserByEmail(ctx context.Context, email string) (identityport.UserInfo, error) {
	u, err := a.authQueries.FindUserByEmail(ctx, email)
	if errors.Is(err, idomain.ErrNotFound) {
		return identityport.UserInfo{}, domain.ErrUserNotFound
	}
	if err != nil {
		return identityport.UserInfo{}, err
	}
	return identityport.UserInfo{
		ID:          domain.UserID(u.ID()),
		Email:       u.Email(),
		DisplayName: u.DisplayName(),
		Groups:      u.Groups(),
	}, nil
}

func (a *Adapter) FindUserByID(ctx context.Context, id domain.UserID) (identityport.UserInfo, error) {
	uid, err := idomain.ParseUserID(string(id))
	if err != nil {
		return identityport.UserInfo{}, domain.ErrUserNotFound
	}
	u, err := a.authQueries.FindUserByID(ctx, uid)
	if errors.Is(err, idomain.ErrNotFound) {
		return identityport.UserInfo{}, domain.ErrUserNotFound
	}
	if err != nil {
		return identityport.UserInfo{}, err
	}
	return identityport.UserInfo{
		ID:          domain.UserID(u.ID()),
		Email:       u.Email(),
		DisplayName: u.DisplayName(),
		Groups:      u.Groups(),
	}, nil
}

func (a *Adapter) SearchDirectory(ctx context.Context, query string, limit int) ([]identityport.UserInfo, error) {
	users, err := a.authQueries.SearchDirectory(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	out := make([]identityport.UserInfo, 0, len(users))
	for _, u := range users {
		out = append(out, identityport.UserInfo{
			ID:          domain.UserID(u.ID()),
			Email:       u.Email(),
			DisplayName: u.DisplayName(),
			Groups:      u.Groups(),
		})
	}
	return out, nil
}

func (a *Adapter) IssueRenderTicket(ctx context.Context, userID domain.UserID, artefactID domain.ArtefactID, role, ownRole domain.Role) (string, time.Time, error) {
	uid, err := idomain.ParseUserID(string(userID))
	if err != nil {
		return "", time.Time{}, domain.ErrUnauthorized
	}
	return a.renderCmds.IssueRenderTicket(ctx, uid, string(artefactID), string(role), ownRoleName(ownRole))
}

func (a *Adapter) IssuePreviewTicket(ctx context.Context, userID domain.UserID, artefactID domain.ArtefactID, ownRole domain.Role) (string, time.Time, error) {
	uid, err := idomain.ParseUserID(string(userID))
	if err != nil {
		return "", time.Time{}, domain.ErrUnauthorized
	}
	return a.renderCmds.IssuePreviewTicket(ctx, uid, string(artefactID), ownRoleName(ownRole))
}

func ownRoleName(r domain.Role) string {
	if r == domain.RoleNone {
		return "none"
	}
	return string(r)
}

func (a *Adapter) IssuePinnedRenderTicket(ctx context.Context, userID domain.UserID, artefactID domain.ArtefactID, versionNum int, ownRole domain.Role) (string, time.Time, error) {
	uid, err := idomain.ParseUserID(string(userID))
	if err != nil {
		return "", time.Time{}, domain.ErrUnauthorized
	}
	return a.renderCmds.IssuePinnedRenderTicket(ctx, uid, string(artefactID), versionNum, ownRoleName(ownRole))
}
