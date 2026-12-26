// Package uow declares the unit of work spanning artefact, folder, share, and file writes.
package uow

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/commentrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/examplerepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/folderrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/originrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/quotarepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/templateoriginrepo"
)

// Repositories exposes transaction-bound repositories.
type Repositories interface {
	Folders() folderrepo.FolderRepository
	Artefacts() artefactrepo.ArtefactRepository
	Comments() commentrepo.CommentRepository
	Shares() sharerepo.ShareRepository
	Files() filestore.FileStore
	Search() searchrepo.SearchRepository
	Examples() examplerepo.ExampleRepository
	Origins() originrepo.OriginRepository
	Quotas() quotarepo.QuotaRepository
	TemplateOrigins() templateoriginrepo.TemplateOriginRepository
}

// UnitOfWork executes fn inside a single database transaction.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context, r Repositories) error) error
}
