package pptx_test

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/pkg/pptx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sampleDeck() pptx.Deck {
	return pptx.Deck{
		Title:   `Q4 <Review> & "Plans"`,
		Created: time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC),
		Theme:   pptx.Theme{Background: "#ffffff", Text: "18181b", Muted: "52525B", Accent: "4F46E5"},
		Slides: []pptx.Slide{
			{Layout: pptx.LayoutTitle, Title: `Revenue <b>&</b> "growth"`, Subtitle: "Équipe — 東京 🚀", Notes: "Open with the hook.\nThen the numbers <fast> & clear."},
			{Layout: pptx.LayoutContent, Title: "Agenda", Body: []pptx.Paragraph{
				{Runs: []pptx.Run{{Text: "Plain intro with "}, {Text: "bold", Bold: true}, {Text: " and "}, {Text: "code()", Code: true}}},
				{Bullet: true, Runs: []pptx.Run{{Text: "First point"}}},
				{Bullet: true, Level: 1, Runs: []pptx.Run{{Text: "Nested <tag>"}, {Break: true}, {Text: "second line"}}},
				{Bullet: true, Ordered: true, Runs: []pptx.Run{{Text: "Step one"}}},
			}},
			{Layout: pptx.LayoutTwoColumn, Title: "Compare", Body: []pptx.Paragraph{{Runs: []pptx.Run{{Text: "Left side"}}}}, Right: []pptx.Paragraph{{Runs: []pptx.Run{{Text: "Right side"}}}}},
			{Layout: pptx.LayoutQuote, Body: []pptx.Paragraph{{Runs: []pptx.Run{{Text: "Simplicity is prerequisite for reliability.", Italic: true}}}}, Subtitle: "Dijkstra"},
		},
	}
}

func readZip(t *testing.T, raw []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	require.NoError(t, err)
	out := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		require.NoError(t, err)
		body, err := io.ReadAll(rc)
		require.NoError(t, err)
		require.NoError(t, rc.Close())
		out[f.Name] = string(body)
	}
	return out
}

func texts(t *testing.T, doc string) []string {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(doc))
	var out []string
	inText := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return out
		}
		require.NoError(t, err)
		switch v := tok.(type) {
		case xml.StartElement:
			inText = v.Name.Local == "t"
		case xml.EndElement:
			inText = false
		case xml.CharData:
			if inText {
				out = append(out, string(v))
			}
		}
	}
}

func TestWriteProducesAWellFormedPackage(t *testing.T) {
	raw, err := pptx.Bytes(sampleDeck())
	require.NoError(t, err)
	assert.Equal(t, []byte("PK"), raw[:2])

	files := readZip(t, raw)
	for name, body := range files {
		dec := xml.NewDecoder(strings.NewReader(body))
		for {
			_, err := dec.Token()
			if errors.Is(err, io.EOF) {
				break
			}
			require.NoError(t, err, "%s must be well-formed XML", name)
		}
	}
	for _, part := range []string{
		"[Content_Types].xml", "_rels/.rels", "docProps/core.xml", "docProps/app.xml",
		"ppt/presentation.xml", "ppt/_rels/presentation.xml.rels", "ppt/slideMasters/slideMaster1.xml",
		"ppt/slideLayouts/slideLayout1.xml", "ppt/notesMasters/notesMaster1.xml", "ppt/theme/theme1.xml", "ppt/theme/theme2.xml",
	} {
		assert.Contains(t, files, part)
	}
}

func TestWriteHasOneSlidePartPerSlide(t *testing.T) {
	deck := sampleDeck()
	raw, err := pptx.Bytes(deck)
	require.NoError(t, err)
	files := readZip(t, raw)

	slideRe := regexp.MustCompile(`^ppt/slides/slide\d+\.xml$`)
	count := 0
	for name := range files {
		if slideRe.MatchString(name) {
			count++
		}
	}
	assert.Equal(t, len(deck.Slides), count)
	assert.Equal(t, len(deck.Slides), strings.Count(files["ppt/presentation.xml"], "<p:sldId "))
	assert.Equal(t, len(deck.Slides), strings.Count(files["[Content_Types].xml"], "presentationml.slide+xml"))
	assert.Equal(t, len(deck.Slides), strings.Count(files["ppt/_rels/presentation.xml.rels"], "/relationships/slide\""))
	assert.Contains(t, files["docProps/app.xml"], "<Slides>4</Slides>")
}

func TestWriteKeepsTextEditableAndEscaped(t *testing.T) {
	raw, err := pptx.Bytes(sampleDeck())
	require.NoError(t, err)
	files := readZip(t, raw)

	first := texts(t, files["ppt/slides/slide1.xml"])
	assert.Contains(t, first, `Revenue <b>&</b> "growth"`)
	assert.Contains(t, first, "Équipe — 東京 🚀")
	assert.NotContains(t, files["ppt/slides/slide1.xml"], "<b>&</b>", "markup in text is escaped, never injected")
	assert.Contains(t, files["ppt/slides/slide1.xml"], `<p:ph type="title"/>`, "titles are real title placeholders")

	second := texts(t, files["ppt/slides/slide2.xml"])
	assert.Equal(t, []string{"Agenda", "Plain intro with ", "bold", " and ", "code()", "First point", "Nested <tag>", "second line", "Step one"}, second)
	assert.Contains(t, files["ppt/slides/slide2.xml"], `<a:buChar char="•"/>`)
	assert.Contains(t, files["ppt/slides/slide2.xml"], `<a:buAutoNum type="arabicPeriod"/>`)
	assert.Contains(t, files["ppt/slides/slide2.xml"], `lvl="1"`)
	assert.Contains(t, files["ppt/slides/slide2.xml"], `<a:br>`)
	assert.Contains(t, files["ppt/slides/slide2.xml"], `<a:latin typeface="Consolas"/>`)

	assert.Equal(t, []string{"Compare", "Left side", "Right side"}, texts(t, files["ppt/slides/slide3.xml"]))
	assert.Equal(t, []string{"Simplicity is prerequisite for reliability.", "— Dijkstra"}, texts(t, files["ppt/slides/slide4.xml"]))
	var core struct {
		Title string `xml:"title"`
	}
	require.NoError(t, xml.Unmarshal([]byte(files["docProps/core.xml"]), &core))
	assert.Equal(t, `Q4 <Review> & "Plans"`, core.Title)
	assert.Contains(t, files["ppt/slides/slide1.xml"], `<a:srgbClr val="FFFFFF"/>`, "theme colours are normalised")
}

func TestWriteAddsNotesOnlyWhereThereAreNotes(t *testing.T) {
	raw, err := pptx.Bytes(sampleDeck())
	require.NoError(t, err)
	files := readZip(t, raw)

	assert.Equal(t, []string{"Open with the hook.", "Then the numbers <fast> & clear."}, texts(t, files["ppt/notesSlides/notesSlide1.xml"]))
	assert.Contains(t, files["ppt/slides/_rels/slide1.xml.rels"], "../notesSlides/notesSlide1.xml")
	assert.NotContains(t, files, "ppt/notesSlides/notesSlide2.xml")
	assert.NotContains(t, files["ppt/slides/_rels/slide2.xml.rels"], "notesSlide")
	assert.Equal(t, 1, strings.Count(files["[Content_Types].xml"], "notesSlide+xml"))
}

func TestWriteReplacesCharactersXMLCannotCarry(t *testing.T) {
	raw, err := pptx.Bytes(pptx.Deck{Slides: []pptx.Slide{{Title: "bell\x07 and nul\x00 end"}}})
	require.NoError(t, err)
	files := readZip(t, raw)
	got := texts(t, files["ppt/slides/slide1.xml"])
	require.Len(t, got, 1)
	assert.NotContains(t, got[0], "\x07")
	assert.NotContains(t, got[0], "\x00")
	assert.Contains(t, got[0], "end")
}

func TestWriteRefusesEmptyAndOversizedDecks(t *testing.T) {
	_, err := pptx.Bytes(pptx.Deck{})
	assert.ErrorIs(t, err, pptx.ErrNoSlides)
	_, err = pptx.Bytes(pptx.Deck{Slides: make([]pptx.Slide, pptx.MaxSlides+1)})
	assert.ErrorIs(t, err, pptx.ErrTooManySlides)
}

func TestWriteIsDeterministic(t *testing.T) {
	a, err := pptx.Bytes(sampleDeck())
	require.NoError(t, err)
	b, err := pptx.Bytes(sampleDeck())
	require.NoError(t, err)
	assert.Equal(t, a, b)
}
