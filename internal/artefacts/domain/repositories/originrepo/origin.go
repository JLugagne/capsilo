// Package originrepo declares the persistence port of artefact and version origins.
// Origins live in tables the renderer role can never read: they run on the backend pod.
package originrepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

type OriginRepository interface {
	// SetArtefactOrigin replaces the origin of an artefact, project included.
	SetArtefactOrigin(ctx context.Context, id domain.ArtefactID, o domain.Origin, at time.Time) error
	// SetProject changes only the project label of an artefact (empty clears it),
	// creating the origin row when the artefact has none.
	SetProject(ctx context.Context, id domain.ArtefactID, project string, at time.Time) error
	// FindArtefactOrigins returns the origins of the given artefacts; artefacts without
	// one are absent from the map.
	FindArtefactOrigins(ctx context.Context, ids []domain.ArtefactID) (map[domain.ArtefactID]domain.Origin, error)
	// SetVersionOrigin records the origin of a freshly created version.
	SetVersionOrigin(ctx context.Context, artefactID domain.ArtefactID, versionID domain.VersionID, o domain.Origin) error
	// FindVersionOrigins returns the origins of every version of an artefact by version ID.
	FindVersionOrigins(ctx context.Context, artefactID domain.ArtefactID) (map[domain.VersionID]domain.Origin, error)
}
