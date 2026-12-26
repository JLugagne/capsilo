package artefactuc

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

// ExportInput names what to export: Page is a page slug ("" for the default page) and
// Version a version number (0 for the current one).
type ExportInput struct {
	Format  string
	Page    string
	Version int
}

// ExportRecord is an export written to the event log, with the download name to use.
type ExportRecord struct {
	Format   domain.ExportFormat
	Page     string
	Version  int
	FileName string
}

// ExportFile is a file the server built, with its record.
type ExportFile struct {
	ExportRecord
	Content []byte
}

// ExportCommands serve PDF/PPTX exports to signed-in users with read access or more.
// Every call answers domain.ErrActorRequired without a user, domain.ErrArtefactNotFound
// without read access (never revealing a private artefact, and with no administrator
// bypass), domain.ErrVersionNotFound or domain.ErrPageNotFound for an unknown version or
// page, and records the export in the artefact event log (export.pdf / export.pptx).
type ExportCommands interface {
	// RecordExport records an export the browser is about to build inside the artefact
	// frame; domain.ErrInvalidExportFormat for anything but pdf and pptx.
	RecordExport(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in ExportInput) (ExportRecord, error)
	// ExportPresentation builds the editable PowerPoint deck of a presentation page from
	// its slides.json; domain.ErrPPTXUnavailable for any other page. Format is ignored.
	ExportPresentation(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in ExportInput) (ExportFile, error)
}
