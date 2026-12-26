// Package folderrepo declares the outbound persistence port for folders.
package folderrepo

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

// FolderRepository persists user-owned folders.
// FindByIDForOwner returns domain.ErrFolderNotFound when missing or not owned by ownerID (anti-IDOR).
type FolderRepository interface {
	Create(ctx context.Context, f *domain.Folder) error
	Update(ctx context.Context, f *domain.Folder) error
	Delete(ctx context.Context, id domain.FolderID, ownerID domain.UserID) error
	FindByIDForOwner(ctx context.Context, id domain.FolderID, ownerID domain.UserID) (*domain.Folder, error)
	ListByOwner(ctx context.Context, ownerID domain.UserID) ([]*domain.Folder, error)
}
