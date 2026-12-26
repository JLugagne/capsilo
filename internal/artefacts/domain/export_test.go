package domain_test

import (
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseExportFormatAcceptsOnlyPDFAndPPTX(t *testing.T) {
	for _, ok := range []string{"pdf", "pptx"} {
		f, err := domain.ParseExportFormat(ok)
		require.NoError(t, err)
		assert.Equal(t, domain.ExportFormat(ok), f)
	}
	for _, bad := range []string{"", "PDF", " pdf", "docx", "pdf;", "../pdf"} {
		_, err := domain.ParseExportFormat(bad)
		assert.ErrorIs(t, err, domain.ErrInvalidExportFormat, bad)
		assert.ErrorIs(t, err, domain.ErrValidation, bad)
	}
	assert.Equal(t, domain.EventExportPDF, domain.ExportPDF.EventAction())
	assert.Equal(t, domain.EventExportPPTX, domain.ExportPPTX.EventAction())
	assert.ErrorIs(t, domain.ErrPPTXUnavailable, domain.ErrNotFound)
}

func TestExportFileNameIsSafeAndNeverEmpty(t *testing.T) {
	assert.Equal(t, "Roadmap Q4.pdf", domain.ExportFileName("Roadmap Q4", "Main", false, domain.ExportPDF))
	assert.Equal(t, "Roadmap Q4 - Intro.pptx", domain.ExportFileName("Roadmap Q4", "Intro", true, domain.ExportPPTX))
	assert.Equal(t, "a b c d.pdf", domain.ExportFileName(`a/b\c:"d"`, "", false, domain.ExportPDF))
	assert.Equal(t, "Revue — 東京 🚀.pdf", domain.ExportFileName("Revue — 東京 🚀", "", false, domain.ExportPDF))
	assert.Equal(t, "artefact.pdf", domain.ExportFileName(" ..  ", "", false, domain.ExportPDF))
	assert.Equal(t, "evil.pdf", domain.ExportFileName("evil\u202e", "", false, domain.ExportPDF))
	assert.Equal(t, "line break.pdf", domain.ExportFileName("line\r\nbreak", "", false, domain.ExportPDF))
	long := domain.ExportFileName(strings.Repeat("x", 300), "", false, domain.ExportPDF)
	assert.Equal(t, 100+len(".pdf"), len([]rune(long)))
}

func TestDecodePresentationDeckFallsBackToATitleSlide(t *testing.T) {
	d := domain.DecodePresentationDeck("Launch", []byte(`{"theme":"light","slides":[{"title":"A"},{"title":"B"}]}`))
	assert.Equal(t, "light", d.Theme)
	assert.Len(t, d.Slides, 2)
	for _, raw := range []string{"", "{", `{"slides":[]}`} {
		d := domain.DecodePresentationDeck("Launch", []byte(raw))
		require.Len(t, d.Slides, 1, raw)
		assert.Equal(t, "Launch", d.Slides[0].Title)
		assert.Equal(t, "title", d.Slides[0].Layout)
	}
}

func TestSlideParagraphsKeepsStructureAndDropsActiveContent(t *testing.T) {
	got := domain.SlideParagraphs(`<p>Intro <strong>bold</strong> and <em>it</em> with <code>x()</code></p>
<ul><li>One</li><li>Two<ul><li>Nested</li></ul></li></ul>
<ol><li>First</li></ol>
<script>alert(1)</script><style>p{}</style><img src="x" onerror="alert(1)">
<p>Line<br>break</p><h2>Heading</h2><pre>a  b
c</pre>`)

	texts := make([]string, 0, len(got))
	for _, p := range got {
		texts = append(texts, p.Text())
	}
	assert.Equal(t, []string{"Intro bold and it with x()", "One", "Two", "Nested", "First", "Line\nbreak", "Heading", "a  b\nc"}, texts)

	intro := got[0]
	require.Len(t, intro.Runs, 6)
	assert.True(t, intro.Runs[1].Bold)
	assert.True(t, intro.Runs[3].Italic)
	assert.True(t, intro.Runs[5].Code)

	assert.True(t, got[1].Bullet)
	assert.Equal(t, 0, got[1].Level)
	assert.Equal(t, 1, got[3].Level)
	assert.True(t, got[4].Ordered)
	assert.False(t, got[0].Bullet)
	assert.True(t, got[6].Runs[0].Bold, "headings are bold")
	assert.True(t, got[7].Runs[0].Code, "pre is code")

	for _, p := range got {
		assert.NotContains(t, p.Text(), "alert")
		assert.NotContains(t, p.Text(), "p{}")
	}
}

func TestSlideParagraphsHandlesPlainAndEmptyInput(t *testing.T) {
	assert.Empty(t, domain.SlideParagraphs("   "))
	got := domain.SlideParagraphs("just   text &amp; more")
	require.Len(t, got, 1)
	assert.Equal(t, "just text & more", got[0].Text())
	many := strings.Repeat("<p>x</p>", 500)
	assert.Len(t, domain.SlideParagraphs(many), 200)
}

func TestBuildPresentationHTMLExportsThroughThePlatform(t *testing.T) {
	html := string(domain.BuildPresentationHTML("Deck", []byte(`{"slides":[{"title":"One","notes":"n1"},{"title":"Two"}]}`)))
	assert.Contains(t, html, `'<section class="slide print-slide layout-'`, "every slide is a section.slide the export engine captures")
	assert.Contains(t, html, `data-notes="' + esc(s.notes) + '"`, "speaker notes travel with each slide")
	assert.Contains(t, html, "sdk.export('pdf')")
	assert.NotContains(t, html, "window.print()", "the sandbox blocks printing")
}
