// Package templaterepo declares the port storing administrator-managed and
// user-published templates and the enabled switch of every template, built-ins included. Backend pod only: the
// renderer role has no access to these tables.
package templaterepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

// TemplateRepository stores templates. User templates whose source artefact is in the
// trash are hidden from ListCustom and GetCustom; purging the source deletes them.
type TemplateRepository interface {
	// ListCustom returns administrator and user templates with file paths and sizes but
	// no content, and never their source artefact.
	ListCustom(ctx context.Context) ([]domain.TemplateEntry, error)
	// GetCustom returns a custom template with its files, or domain.ErrTemplateNotFound.
	GetCustom(ctx context.Context, key string) (domain.Template, error)
	// CreateCustom stores an administrator template; domain.ErrTemplateExists when the
	// key is taken.
	CreateCustom(ctx context.Context, t domain.Template, createdBy domain.UserID, now time.Time) error
	// Publish stores a user template (org or group scope) with its publication;
	// domain.ErrTemplateExists when the key is taken.
	Publish(ctx context.Context, t domain.Template, pub domain.TemplatePublication) error
	// ListPublished returns the user templates published from one artefact, newest
	// first, with file paths and sizes but no content.
	ListPublished(ctx context.Context, source domain.ArtefactID) ([]domain.TemplateEntry, error)
	// Unpublish deletes a user template published from source and its enabled switch;
	// domain.ErrTemplateNotFound when key is not one of them.
	Unpublish(ctx context.Context, key string, source domain.ArtefactID) error
	// CountPublishedBy counts the user templates an owner published.
	CountPublishedBy(ctx context.Context, owner domain.UserID) (int, error)
	// ReplaceFiles swaps the files, kind, entry file and DocumentDB default of an existing
	// template, keeping its key, label, description and enabled switch. With a nil source
	// it targets an administrator template; otherwise a user template published from
	// source. updated_at becomes at; published_at is kept. domain.ErrTemplateNotFound otherwise.
	ReplaceFiles(ctx context.Context, t domain.Template, source *domain.ArtefactID, at time.Time) error
	// DeleteCustom also forgets the enabled switch; domain.ErrTemplateNotFound if absent.
	DeleteCustom(ctx context.Context, key string) error
	// Disabled returns the keys switched off by an administrator.
	Disabled(ctx context.Context) (map[string]bool, error)
	SetEnabled(ctx context.Context, key string, enabled bool, now time.Time) error
}
