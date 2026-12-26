// Package bundler declares the outbound port that turns the TSX/JSX/TS sources of a
// version into browser JavaScript at publish time.
package bundler

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

// Bundler compiles source text only: it never executes artefact code, never reads the
// disk or the network, and resolves imports exclusively among the given files and the
// platform's runtime libraries.
type Bundler interface {
	// Build bundles every entry (a path of files) to domain.BuildOutputPath(entry) and
	// returns the derived files with Content and GeneratedFrom set (path and size
	// validation is the caller's job). It returns a domain BUILD_FAILED error with the
	// diagnostics (file:line:col) when the sources do not compile, import something
	// forbidden, exceed maxOutputBytes in total, or the build outlives ctx.
	Build(ctx context.Context, files []domain.ArtefactFile, entries []string, maxOutputBytes int64) ([]domain.ArtefactFile, error)
}
