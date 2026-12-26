// Package identityporttest provides function-based test doubles for identityport.
package identityporttest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/identityport"
)

type MockIdentity struct {
	FindUserByEmailFn    func(ctx context.Context, email string) (identityport.UserInfo, error)
	FindUserByIDFn       func(ctx context.Context, id domain.UserID) (identityport.UserInfo, error)
	SearchDirectoryFn    func(ctx context.Context, query string, limit int) ([]identityport.UserInfo, error)
	IssueRenderTicketFn  func(ctx context.Context, userID domain.UserID, artefactID domain.ArtefactID, role, ownRole domain.Role) (string, time.Time, error)
	IssuePreviewTicketFn func(ctx context.Context, userID domain.UserID, artefactID domain.ArtefactID, ownRole domain.Role) (string, time.Time, error)
	IssuePinnedTicketFn  func(ctx context.Context, userID domain.UserID, artefactID domain.ArtefactID, versionNum int, ownRole domain.Role) (string, time.Time, error)
}

var _ identityport.Identity = (*MockIdentity)(nil)

func (m *MockIdentity) FindUserByEmail(ctx context.Context, email string) (identityport.UserInfo, error) {
	if m.FindUserByEmailFn == nil {
		panic("MockIdentity.FindUserByEmailFn not set")
	}
	return m.FindUserByEmailFn(ctx, email)
}

func (m *MockIdentity) FindUserByID(ctx context.Context, id domain.UserID) (identityport.UserInfo, error) {
	if m.FindUserByIDFn == nil {
		panic("MockIdentity.FindUserByIDFn not set")
	}
	return m.FindUserByIDFn(ctx, id)
}

func (m *MockIdentity) SearchDirectory(ctx context.Context, query string, limit int) ([]identityport.UserInfo, error) {
	if m.SearchDirectoryFn == nil {
		panic("MockIdentity.SearchDirectoryFn not set")
	}
	return m.SearchDirectoryFn(ctx, query, limit)
}

func (m *MockIdentity) IssueRenderTicket(ctx context.Context, userID domain.UserID, artefactID domain.ArtefactID, role, ownRole domain.Role) (string, time.Time, error) {
	if m.IssueRenderTicketFn == nil {
		panic("MockIdentity.IssueRenderTicketFn not set")
	}
	return m.IssueRenderTicketFn(ctx, userID, artefactID, role, ownRole)
}

func (m *MockIdentity) IssuePreviewTicket(ctx context.Context, userID domain.UserID, artefactID domain.ArtefactID, ownRole domain.Role) (string, time.Time, error) {
	if m.IssuePreviewTicketFn == nil {
		panic("MockIdentity.IssuePreviewTicketFn not set")
	}
	return m.IssuePreviewTicketFn(ctx, userID, artefactID, ownRole)
}

func (m *MockIdentity) IssuePinnedRenderTicket(ctx context.Context, userID domain.UserID, artefactID domain.ArtefactID, versionNum int, ownRole domain.Role) (string, time.Time, error) {
	if m.IssuePinnedTicketFn == nil {
		panic("MockIdentity.IssuePinnedTicketFn not set")
	}
	return m.IssuePinnedTicketFn(ctx, userID, artefactID, versionNum, ownRole)
}
