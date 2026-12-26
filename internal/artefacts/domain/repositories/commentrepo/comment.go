// Package commentrepo declares the outbound persistence port for artefact comments.
package commentrepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

// CommentRepository persists authenticated user comments on artefacts.
type CommentRepository interface {
	Create(ctx context.Context, c *domain.Comment) error
	FindByID(ctx context.Context, artefactID domain.ArtefactID, id domain.CommentID) (*domain.Comment, error)
	ListByArtefact(ctx context.Context, artefactID domain.ArtefactID) ([]*domain.Comment, error)
	// ListByArtefacts returns all comments across the given artefacts ordered by created_at ASC.
	ListByArtefacts(ctx context.Context, artefactIDs []domain.ArtefactID) ([]*domain.Comment, error)
	Update(ctx context.Context, c *domain.Comment) error
	// UpdateStatus persists a change request transition only when its stored status equals
	// expectedStatus, returning domain.ErrRequestStateConflict when the row exists with a
	// different status or domain.ErrCommentNotFound when absent.
	UpdateStatus(ctx context.Context, c *domain.Comment, expectedStatus domain.RequestStatus) error
	Delete(ctx context.Context, artefactID domain.ArtefactID, id domain.CommentID) error
	// SetReaction adds (on) or removes userID's emoji reaction on a comment; both are idempotent.
	SetReaction(ctx context.Context, commentID domain.CommentID, userID domain.UserID, emoji string, on bool, now time.Time) error
	// Reactions summarizes every reaction on the artefact's comments for viewer.
	Reactions(ctx context.Context, artefactID domain.ArtefactID, viewer domain.UserID) (map[domain.CommentID][]domain.ReactionSummary, error)
}
