// Package commentrepotest provides function-based test doubles for commentrepo.
package commentrepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/commentrepo"
)

type MockCommentRepository struct {
	CreateFn          func(ctx context.Context, c *domain.Comment) error
	FindByIDFn        func(ctx context.Context, artefactID domain.ArtefactID, id domain.CommentID) (*domain.Comment, error)
	ListByArtefactFn  func(ctx context.Context, artefactID domain.ArtefactID) ([]*domain.Comment, error)
	ListByArtefactsFn func(ctx context.Context, artefactIDs []domain.ArtefactID) ([]*domain.Comment, error)
	UpdateFn          func(ctx context.Context, c *domain.Comment) error
	UpdateStatusFn    func(ctx context.Context, c *domain.Comment, expectedStatus domain.RequestStatus) error
	DeleteFn          func(ctx context.Context, artefactID domain.ArtefactID, id domain.CommentID) error
	SetReactionFn     func(ctx context.Context, commentID domain.CommentID, userID domain.UserID, emoji string, on bool, now time.Time) error
	ReactionsFn       func(ctx context.Context, artefactID domain.ArtefactID, viewer domain.UserID) (map[domain.CommentID][]domain.ReactionSummary, error)
}

var _ commentrepo.CommentRepository = (*MockCommentRepository)(nil)

func (m *MockCommentRepository) Create(ctx context.Context, c *domain.Comment) error {
	if m.CreateFn == nil {
		panic("MockCommentRepository.CreateFn not set")
	}
	return m.CreateFn(ctx, c)
}

func (m *MockCommentRepository) FindByID(ctx context.Context, artefactID domain.ArtefactID, id domain.CommentID) (*domain.Comment, error) {
	if m.FindByIDFn == nil {
		panic("MockCommentRepository.FindByIDFn not set")
	}
	return m.FindByIDFn(ctx, artefactID, id)
}

func (m *MockCommentRepository) ListByArtefact(ctx context.Context, artefactID domain.ArtefactID) ([]*domain.Comment, error) {
	if m.ListByArtefactFn == nil {
		panic("MockCommentRepository.ListByArtefactFn not set")
	}
	return m.ListByArtefactFn(ctx, artefactID)
}

func (m *MockCommentRepository) ListByArtefacts(ctx context.Context, artefactIDs []domain.ArtefactID) ([]*domain.Comment, error) {
	if m.ListByArtefactsFn == nil {
		panic("MockCommentRepository.ListByArtefactsFn not set")
	}
	return m.ListByArtefactsFn(ctx, artefactIDs)
}

func (m *MockCommentRepository) Update(ctx context.Context, c *domain.Comment) error {
	if m.UpdateFn == nil {
		panic("MockCommentRepository.UpdateFn not set")
	}
	return m.UpdateFn(ctx, c)
}

func (m *MockCommentRepository) UpdateStatus(ctx context.Context, c *domain.Comment, expectedStatus domain.RequestStatus) error {
	if m.UpdateStatusFn == nil {
		panic("MockCommentRepository.UpdateStatusFn not set")
	}
	return m.UpdateStatusFn(ctx, c, expectedStatus)
}

func (m *MockCommentRepository) Delete(ctx context.Context, artefactID domain.ArtefactID, id domain.CommentID) error {
	if m.DeleteFn == nil {
		panic("MockCommentRepository.DeleteFn not set")
	}
	return m.DeleteFn(ctx, artefactID, id)
}

func (m *MockCommentRepository) SetReaction(ctx context.Context, commentID domain.CommentID, userID domain.UserID, emoji string, on bool, now time.Time) error {
	if m.SetReactionFn == nil {
		panic("MockCommentRepository.SetReactionFn not set")
	}
	return m.SetReactionFn(ctx, commentID, userID, emoji, on, now)
}

func (m *MockCommentRepository) Reactions(ctx context.Context, artefactID domain.ArtefactID, viewer domain.UserID) (map[domain.CommentID][]domain.ReactionSummary, error) {
	if m.ReactionsFn == nil {
		panic("MockCommentRepository.ReactionsFn not set")
	}
	return m.ReactionsFn(ctx, artefactID, viewer)
}
