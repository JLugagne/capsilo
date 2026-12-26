// Package artefactrepo declares the outbound persistence port for artefacts and versions.
package artefactrepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

// SharedItem pairs a shared Artefact with the caller's highest granted Role.
type SharedItem struct {
	Artefact *domain.Artefact
	Role     domain.Role
}

// ArtefactRepository persists artefacts and version metadata.
//
// Every lookup and listing ignores trashed artefacts, except the trash-specific methods.
// Trash methods return domain.ErrArtefactNotFound when no matching entry exists.
type ArtefactRepository interface {
	Create(ctx context.Context, a *domain.Artefact) error
	Update(ctx context.Context, a *domain.Artefact) error
	// Delete removes the artefact row for good, trashed or not.
	Delete(ctx context.Context, id domain.ArtefactID) error
	FindByID(ctx context.Context, id domain.ArtefactID) (*domain.Artefact, error)
	// Trash soft-deletes a live artefact at the given time and cuts its public access.
	Trash(ctx context.Context, id domain.ArtefactID, at time.Time) error
	// Restore brings back an owner's artefact trashed after notBefore; public access stays none.
	Restore(ctx context.Context, id domain.ArtefactID, ownerID domain.UserID, notBefore, now time.Time) error
	// FindTrashed returns an owner's artefact trashed after notBefore.
	FindTrashed(ctx context.Context, id domain.ArtefactID, ownerID domain.UserID, notBefore time.Time) (*domain.Artefact, error)
	// ListTrashed lists an owner's artefacts trashed after notBefore, most recent first.
	ListTrashed(ctx context.Context, ownerID domain.UserID, notBefore time.Time) ([]*domain.Artefact, error)
	// ListTrashedBefore lists at most limit artefacts trashed before the cutoff, oldest first.
	ListTrashedBefore(ctx context.Context, before time.Time, limit int) ([]*domain.Artefact, error)
	// ListPublicWriteExpiring lists live artefacts whose anonymous contribute access
	// lapses between from and to.
	ListPublicWriteExpiring(ctx context.Context, from, to time.Time, limit int) ([]*domain.Artefact, error)
	ListOwned(ctx context.Context, ownerID domain.UserID, folderID *domain.FolderID, rootOnly bool) ([]*domain.Artefact, error)
	ListPublicOwned(ctx context.Context, ownerID domain.UserID) ([]*domain.Artefact, error)
	ListSharedWith(ctx context.Context, userID domain.UserID, groups []string) ([]SharedItem, error)
	DetachFolder(ctx context.Context, folderID domain.FolderID, ownerID domain.UserID) error

	CreateVersion(ctx context.Context, v *domain.ArtefactVersion) error
	FindVersion(ctx context.Context, artefactID domain.ArtefactID, versionNum int) (*domain.ArtefactVersion, error)
	ListVersions(ctx context.Context, artefactID domain.ArtefactID) ([]*domain.ArtefactVersion, error)
	// SetVersionLabel stores an already normalized label (empty clears it) and returns the
	// updated version, or domain.ErrVersionNotFound.
	SetVersionLabel(ctx context.Context, artefactID domain.ArtefactID, versionNum int, label string) (*domain.ArtefactVersion, error)

	// SetPublicPassword stores the argon2id hash of a live artefact's public link
	// password; an empty hash removes it. domain.ErrArtefactNotFound otherwise.
	SetPublicPassword(ctx context.Context, id domain.ArtefactID, hash string) error
	// SetFileRules stores the visitor file bucket rules of a live artefact (Update never
	// writes them); domain.ErrArtefactNotFound otherwise.
	SetFileRules(ctx context.Context, id domain.ArtefactID, rules domain.FileRules) error
	// FindPublicPassword returns the stored hash, empty when the link has no password.
	FindPublicPassword(ctx context.Context, id domain.ArtefactID) (string, error)

	// SetSlug stores an already normalized slug on a live artefact; an empty slug removes
	// it. domain.ErrSlugTaken when another live artefact uses it, domain.ErrArtefactNotFound
	// when the artefact is unknown or trashed.
	SetSlug(ctx context.Context, id domain.ArtefactID, slug string) error
	// FindBySlug returns the live artefact using slug, or domain.ErrArtefactNotFound.
	FindBySlug(ctx context.Context, slug string) (*domain.Artefact, error)
}
