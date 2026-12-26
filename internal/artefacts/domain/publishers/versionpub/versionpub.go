// Package versionpub declares the outbound notification port for artefact version updates.
package versionpub

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

// VersionEvent notifies connected renderers/WebSockets that an artefact has a new version.
type VersionEvent struct {
	ArtefactID domain.ArtefactID `json:"artefact_id"`
	VersionNum int               `json:"version"`
}

// Publisher broadcasts VersionEvents across pods (e.g., via PostgreSQL LISTEN/NOTIFY).
type Publisher interface {
	PublishVersion(ctx context.Context, evt VersionEvent) error
}
