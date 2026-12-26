// Package examplerepo declares the persistence port of per-user template examples:
// the once-only automatic seeding marker and the template each example artefact was
// created from. Backend pod only: the renderer role has no access to these tables.
package examplerepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

type ExampleRepository interface {
	// ClaimSeed records that the automatic seeding of userID happened and reports
	// whether this call recorded it. It is atomic: among concurrent callers, across
	// pods, exactly one ever gets true for a user.
	ClaimSeed(ctx context.Context, userID domain.UserID, at time.Time) (bool, error)
	// LockFolder serialises, across pods, the find-or-create of the Examples folder of
	// userID until the enclosing transaction ends. Call it inside a transaction.
	LockFolder(ctx context.Context, userID domain.UserID) error
	// Record maps an example artefact of userID to the template it was created from.
	// It must run in the transaction creating the artefact: it serialises per user and
	// template across pods and returns domain.ErrExampleExists, recording nothing, when
	// userID already has another live example of templateKey.
	Record(ctx context.Context, userID domain.UserID, templateKey string, artefactID domain.ArtefactID, at time.Time) error
	// LiveTemplateKeys returns the keys of the templates userID has a live example of:
	// trashed artefacts are ignored and purged ones are forgotten.
	LiveTemplateKeys(ctx context.Context, userID domain.UserID) (map[string]bool, error)
	// HasRootExamples reports whether a live example of userID sits outside any
	// folder, as happens when its folder was deleted.
	HasRootExamples(ctx context.Context, userID domain.UserID) (bool, error)
	// AdoptRootExamples moves the live examples of userID that sit outside any folder
	// into folderID, which must belong to userID, and returns how many moved.
	AdoptRootExamples(ctx context.Context, userID domain.UserID, folderID domain.FolderID) (int, error)
}
