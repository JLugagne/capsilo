package domain

import (
	"encoding/json"
	"strings"
	"unicode"
)

// ExportFormat is a file format an artefact page can be exported to.
type ExportFormat string

const (
	ExportPDF  ExportFormat = "pdf"
	ExportPPTX ExportFormat = "pptx"
)

const (
	EventExportPDF  EventAction = "export.pdf"
	EventExportPPTX EventAction = "export.pptx"
)

const exportNameMaxRunes = 100

var (
	ErrInvalidExportFormat = Wrap(ErrValidation, "INVALID_EXPORT_FORMAT", "export format must be pdf or pptx")
	// ErrPPTXUnavailable is answered for an editable PowerPoint export of a page that is not
	// a slides.json presentation; HTML decks are exported by the browser instead.
	ErrPPTXUnavailable = Wrap(ErrNotFound, "PPTX_UNAVAILABLE", "this page has no slides.json presentation to export as an editable deck")
)

// ParseExportFormat accepts exactly "pdf" or "pptx" (ErrInvalidExportFormat otherwise).
func ParseExportFormat(raw string) (ExportFormat, error) {
	switch ExportFormat(raw) {
	case ExportPDF, ExportPPTX:
		return ExportFormat(raw), nil
	}
	return "", ErrInvalidExportFormat
}

// EventAction is the event log action recording an export to f.
func (f ExportFormat) EventAction() EventAction {
	if f == ExportPPTX {
		return EventExportPPTX
	}
	return EventExportPDF
}

// ExportFileName is the download name of an export: the artefact title, then the page
// title when the artefact has several pages, with characters that are unsafe in file
// names replaced, capped at 100 characters and never empty.
func ExportFileName(title, pageTitle string, multiPage bool, f ExportFormat) string {
	name := title
	if multiPage && strings.TrimSpace(pageTitle) != "" && pageTitle != title {
		name = title + " - " + pageTitle
	}
	var b strings.Builder
	space := false
	n := 0
	for _, r := range strings.TrimSpace(name) {
		if n == exportNameMaxRunes {
			break
		}
		switch {
		case r == '�' || unicode.IsControl(r) || isBidiControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) || unicode.IsSpace(r):
			if !space && b.Len() > 0 {
				b.WriteByte(' ')
				n++
			}
			space = true
		default:
			b.WriteRune(r)
			space = false
			n++
		}
	}
	base := strings.Trim(strings.TrimSpace(b.String()), ".")
	if base == "" {
		base = "artefact"
	}
	return base + "." + string(f)
}

// DecodePresentationDeck reads slides.json the way the generated slide player does: an
// unreadable or empty deck becomes a single title slide named after title.
func DecodePresentationDeck(title string, slidesJSON []byte) PresentationDeck {
	var deck PresentationDeck
	if err := json.Unmarshal(slidesJSON, &deck); err != nil || len(deck.Slides) == 0 {
		return PresentationDeck{
			Theme: "midnight",
			Slides: []PresentationSlide{{
				ID:       "s1",
				Layout:   "title",
				Title:    title,
				Subtitle: "Presentation",
			}},
		}
	}
	return deck
}
