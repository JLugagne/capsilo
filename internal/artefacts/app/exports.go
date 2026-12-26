package app

import (
	"context"
	"errors"
	"path"
	"strconv"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/pkg/pptx"
)

var presentationThemes = map[string]pptx.Theme{
	"midnight": {Background: "11131A", Text: "F4F4F5", Muted: "A1A1AA", Accent: "6366F1"},
	"light":    {Background: "FFFFFF", Text: "18181B", Muted: "52525B", Accent: "4F46E5"},
	"emerald":  {Background: "064E3B", Text: "ECFDF5", Muted: "A7F3D0", Accent: "34D399"},
	"slate":    {Background: "1E293B", Text: "F8FAFC", Muted: "94A3B8", Accent: "38BDF8"},
}

func (a *App) RecordExport(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in artefactuc.ExportInput) (artefactuc.ExportRecord, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleRead)
	if err != nil {
		return artefactuc.ExportRecord{}, err
	}
	format, err := domain.ParseExportFormat(in.Format)
	if err != nil {
		return artefactuc.ExportRecord{}, err
	}
	ver, page, multiPage, err := a.exportTarget(ctx, art, in)
	if err != nil {
		return artefactuc.ExportRecord{}, err
	}
	rec := artefactuc.ExportRecord{
		Format:   format,
		Page:     page.Slug,
		Version:  ver.VersionNum(),
		FileName: domain.ExportFileName(art.Title(), page.Title, multiPage, format),
	}
	a.recordExportEvent(ctx, art.ID(), actor, rec, "browser")
	return rec, nil
}

func (a *App) ExportPresentation(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in artefactuc.ExportInput) (artefactuc.ExportFile, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleRead)
	if err != nil {
		return artefactuc.ExportFile{}, err
	}
	ver, page, multiPage, err := a.exportTarget(ctx, art, in)
	if err != nil {
		return artefactuc.ExportFile{}, err
	}
	if page.Kind != domain.KindPresentation {
		return artefactuc.ExportFile{}, domain.ErrPPTXUnavailable
	}
	f, err := a.files.GetVersionFile(ctx, ver.ID(), path.Join(page.Dir, "slides.json"))
	if errors.Is(err, domain.ErrFileNotFound) {
		return artefactuc.ExportFile{}, domain.ErrPPTXUnavailable
	}
	if err != nil {
		return artefactuc.ExportFile{}, err
	}
	title := art.Title()
	if multiPage && page.Title != "" {
		title = page.Title
	}
	content, err := pptx.Bytes(presentationDeck(title, domain.DecodePresentationDeck(title, f.Content), a.now()))
	if err != nil {
		return artefactuc.ExportFile{}, errors.Join(errors.New("artefacts: build pptx"), err)
	}
	rec := artefactuc.ExportRecord{
		Format:   domain.ExportPPTX,
		Page:     page.Slug,
		Version:  ver.VersionNum(),
		FileName: domain.ExportFileName(art.Title(), page.Title, multiPage, domain.ExportPPTX),
	}
	a.recordExportEvent(ctx, art.ID(), actor, rec, "editable")
	return artefactuc.ExportFile{ExportRecord: rec, Content: content}, nil
}

func (a *App) exportTarget(ctx context.Context, art *domain.Artefact, in artefactuc.ExportInput) (*domain.ArtefactVersion, domain.Page, bool, error) {
	vNum := art.CurrentVersion()
	if in.Version < 0 {
		return nil, domain.Page{}, false, domain.ErrVersionNotFound
	}
	if in.Version > 0 {
		vNum = in.Version
	}
	ver, err := a.artefacts.FindVersion(ctx, art.ID(), vNum)
	if err != nil {
		return nil, domain.Page{}, false, err
	}
	pages := domain.ResolvePages(art, ver.Pages())
	if len(pages) == 0 {
		return nil, domain.Page{}, false, domain.ErrPageNotFound
	}
	if in.Page == "" {
		page := pages[0]
		for _, p := range pages {
			if p.IsRoot() {
				page = p
			}
		}
		return ver, page, len(pages) > 1, nil
	}
	page, ok := domain.FindPage(pages, in.Page)
	if !ok {
		return nil, domain.Page{}, false, domain.ErrPageNotFound
	}
	return ver, page, len(pages) > 1, nil
}

func (a *App) recordExportEvent(ctx context.Context, id domain.ArtefactID, actor *domain.Actor, rec artefactuc.ExportRecord, mode string) {
	a.recordEvent(ctx, id, actor, rec.Format.EventAction(), map[string]string{
		"page":    rec.Page,
		"version": strconv.Itoa(rec.Version),
		"mode":    mode,
	})
}

func presentationDeck(title string, deck domain.PresentationDeck, now time.Time) pptx.Deck {
	th, ok := presentationThemes[deck.Theme]
	if !ok {
		th = presentationThemes["midnight"]
	}
	out := pptx.Deck{Title: title, Theme: th, Created: now}
	for _, s := range deck.Slides {
		if len(out.Slides) == pptx.MaxSlides {
			break
		}
		out.Slides = append(out.Slides, pptx.Slide{
			Layout:   slideLayout(s.Layout),
			Title:    s.Title,
			Subtitle: s.Subtitle,
			Body:     slideParagraphs(s.BodyHTML),
			Right:    slideParagraphs(s.RightHTML),
			Notes:    s.Notes,
		})
	}
	return out
}

func slideLayout(layout string) pptx.Layout {
	switch layout {
	case "title":
		return pptx.LayoutTitle
	case "quote":
		return pptx.LayoutQuote
	case "two-column", "image":
		return pptx.LayoutTwoColumn
	}
	return pptx.LayoutContent
}

func slideParagraphs(fragment string) []pptx.Paragraph {
	src := domain.SlideParagraphs(fragment)
	out := make([]pptx.Paragraph, 0, len(src))
	for _, p := range src {
		runs := make([]pptx.Run, 0, len(p.Runs))
		for _, r := range p.Runs {
			runs = append(runs, pptx.Run{Text: r.Text, Bold: r.Bold, Italic: r.Italic, Code: r.Code, Break: r.Break})
		}
		out = append(out, pptx.Paragraph{Runs: runs, Bullet: p.Bullet, Ordered: p.Ordered, Level: p.Level})
	}
	return out
}
