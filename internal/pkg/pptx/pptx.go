// Package pptx writes editable PowerPoint (Office Open XML) presentations with the
// standard library only: real title and text boxes, bullet lists and speaker notes, on
// 16:9 slides. It does not embed images, fonts, charts or animations.
package pptx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

// ContentType is the media type of a .pptx file.
const ContentType = "application/vnd.openxmlformats-officedocument.presentationml.presentation"

// MaxSlides bounds one deck.
const MaxSlides = 500

// maxUncompressedOOXMLBytes caps total uncompressed XML written into a .pptx archive.
const maxUncompressedOOXMLBytes = 64 << 20

var (
	ErrNoSlides      = errors.New("pptx: a deck needs at least one slide")
	ErrTooManySlides = errors.New("pptx: too many slides")
	ErrDeckTooLarge  = errors.New("pptx: deck exceeds maximum uncompressed XML size")
)

// Layout places the text of a slide.
type Layout string

const (
	// LayoutTitle centres the title and subtitle, with the body below.
	LayoutTitle Layout = "title"
	// LayoutContent puts the title at the top and the body under it.
	LayoutContent Layout = "content"
	// LayoutTwoColumn splits the body between Body (left) and Right.
	LayoutTwoColumn Layout = "two-column"
	// LayoutQuote shows the body as a large quote, the subtitle as its attribution.
	LayoutQuote Layout = "quote"
)

// Run is styled text; Break is a line break and carries no text.
type Run struct {
	Text   string
	Bold   bool
	Italic bool
	Code   bool
	Break  bool
}

// Paragraph is one paragraph; Level (0..4) indents bullets.
type Paragraph struct {
	Runs    []Run
	Bullet  bool
	Ordered bool
	Level   int
}

// Slide is one slide. Notes become the speaker notes, one paragraph per line.
type Slide struct {
	Layout   Layout
	Title    string
	Subtitle string
	Body     []Paragraph
	Right    []Paragraph
	Notes    string
}

// Theme colours are 6-digit hex RGB values without '#'; invalid or empty values fall
// back to a dark theme.
type Theme struct {
	Background string
	Text       string
	Muted      string
	Accent     string
}

// Deck is a whole presentation. Created stamps the document properties and the zip
// entries; zero leaves the properties out.
type Deck struct {
	Title   string
	Theme   Theme
	Slides  []Slide
	Created time.Time
}

const (
	slideCX = 12192000
	slideCY = 6858000
	marginX = 685800
	nsA     = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsR     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	nsP     = "http://schemas.openxmlformats.org/presentationml/2006/main"
	nsRel   = "http://schemas.openxmlformats.org/package/2006/relationships"
	relBase = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
	xmlHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	pNS     = `xmlns:a="` + nsA + `" xmlns:r="` + nsR + `" xmlns:p="` + nsP + `"`
)

var hexColorRe = regexp.MustCompile(`^[0-9A-Fa-f]{6}$`)

var defaultTheme = Theme{Background: "11131A", Text: "F4F4F5", Muted: "A1A1AA", Accent: "6366F1"}

// Write encodes d as a .pptx archive into w. It fails with ErrNoSlides, ErrTooManySlides
// or the writer's error; text is escaped and characters XML cannot carry are replaced.
func Write(w io.Writer, d Deck) error {
	if len(d.Slides) == 0 {
		return ErrNoSlides
	}
	if len(d.Slides) > MaxSlides {
		return ErrTooManySlides
	}
	th := normalizeTheme(d.Theme)
	z := zip.NewWriter(w)
	stamp := d.Created
	if stamp.IsZero() {
		stamp = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	var totalWritten int64
	put := func(name, body string) error {
		totalWritten += int64(len(body))
		if totalWritten > maxUncompressedOOXMLBytes {
			return ErrDeckTooLarge
		}
		f, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: stamp})
		if err != nil {
			return err
		}
		_, err = io.WriteString(f, body)
		return err
	}
	staticParts := []struct{ name, body string }{
		{"[Content_Types].xml", contentTypes(d.Slides)},
		{"_rels/.rels", rootRels},
		{"docProps/core.xml", coreProps(d)},
		{"docProps/app.xml", appProps(d.Slides)},
		{"ppt/presentation.xml", presentation(d.Slides)},
		{"ppt/_rels/presentation.xml.rels", presentationRels(d.Slides)},
		{"ppt/presProps.xml", xmlHead + `<p:presentationPr ` + pNS + `/>`},
		{"ppt/viewProps.xml", xmlHead + `<p:viewPr ` + pNS + `/>`},
		{"ppt/tableStyles.xml", xmlHead + `<a:tblStyleLst xmlns:a="` + nsA + `" def="{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"/>`},
		{"ppt/theme/theme1.xml", theme("Capsilo", th)},
		{"ppt/theme/theme2.xml", theme("Capsilo Notes", defaultLightTheme)},
		{"ppt/slideMasters/slideMaster1.xml", slideMaster},
		{"ppt/slideMasters/_rels/slideMaster1.xml.rels", rels(rel{"rId1", "slideLayout", "../slideLayouts/slideLayout1.xml"}, rel{"rId2", "theme", "../theme/theme1.xml"})},
		{"ppt/slideLayouts/slideLayout1.xml", slideLayout},
		{"ppt/slideLayouts/_rels/slideLayout1.xml.rels", rels(rel{"rId1", "slideMaster", "../slideMasters/slideMaster1.xml"})},
		{"ppt/notesMasters/notesMaster1.xml", notesMaster},
		{"ppt/notesMasters/_rels/notesMaster1.xml.rels", rels(rel{"rId1", "theme", "../theme/theme2.xml"})},
	}
	for _, p := range staticParts {
		if err := put(p.name, p.body); err != nil {
			return err
		}
	}
	// Stream each slide directly into the zip writer instead of materialising all slide XML in memory.
	for i, s := range d.Slides {
		n := i + 1
		slideRels := []rel{{"rId1", "slideLayout", "../slideLayouts/slideLayout1.xml"}}
		if hasNotes(s) {
			slideRels = append(slideRels, rel{"rId2", "notesSlide", fmt.Sprintf("../notesSlides/notesSlide%d.xml", n)})
			if err := put(fmt.Sprintf("ppt/notesSlides/notesSlide%d.xml", n), notesSlide(s.Notes)); err != nil {
				return err
			}
			if err := put(fmt.Sprintf("ppt/notesSlides/_rels/notesSlide%d.xml.rels", n), rels(
				rel{"rId1", "notesMaster", "../notesMasters/notesMaster1.xml"},
				rel{"rId2", "slide", fmt.Sprintf("../slides/slide%d.xml", n)},
			)); err != nil {
				return err
			}
		}
		if err := put(fmt.Sprintf("ppt/slides/slide%d.xml", n), slideXML(s, th)); err != nil {
			return err
		}
		if err := put(fmt.Sprintf("ppt/slides/_rels/slide%d.xml.rels", n), rels(slideRels...)); err != nil {
			return err
		}
	}
	return z.Close()
}

// Bytes is Write into memory.
func Bytes(d Deck) ([]byte, error) {
	var buf bytes.Buffer
	if err := Write(&buf, d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func normalizeTheme(t Theme) Theme {
	pick := func(v, def string) string {
		v = strings.TrimPrefix(strings.TrimSpace(v), "#")
		if hexColorRe.MatchString(v) {
			return strings.ToUpper(v)
		}
		return def
	}
	return Theme{
		Background: pick(t.Background, defaultTheme.Background),
		Text:       pick(t.Text, defaultTheme.Text),
		Muted:      pick(t.Muted, defaultTheme.Muted),
		Accent:     pick(t.Accent, defaultTheme.Accent),
	}
}

func hasNotes(s Slide) bool { return strings.TrimSpace(s.Notes) != "" }

func esc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

type rel struct{ id, kind, target string }

func rels(list ...rel) string {
	var b strings.Builder
	b.WriteString(xmlHead + `<Relationships xmlns="` + nsRel + `">`)
	for _, r := range list {
		fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s%s" Target="%s"/>`, r.id, relBase, r.kind, r.target)
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}

const rootRels = xmlHead + `<Relationships xmlns="` + nsRel + `">` +
	`<Relationship Id="rId1" Type="` + relBase + `officeDocument" Target="ppt/presentation.xml"/>` +
	`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>` +
	`<Relationship Id="rId3" Type="` + relBase + `extended-properties" Target="docProps/app.xml"/>` +
	`</Relationships>`

func contentTypes(slides []Slide) string {
	const pml = "application/vnd.openxmlformats-officedocument.presentationml."
	var b strings.Builder
	b.WriteString(xmlHead + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	b.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`)
	b.WriteString(`<Default Extension="xml" ContentType="application/xml"/>`)
	override := func(part, ct string) {
		fmt.Fprintf(&b, `<Override PartName="%s" ContentType="%s"/>`, part, ct)
	}
	override("/ppt/presentation.xml", pml+"presentation.main+xml")
	override("/ppt/presProps.xml", pml+"presProps+xml")
	override("/ppt/viewProps.xml", pml+"viewProps+xml")
	override("/ppt/tableStyles.xml", pml+"tableStyles+xml")
	override("/ppt/slideMasters/slideMaster1.xml", pml+"slideMaster+xml")
	override("/ppt/slideLayouts/slideLayout1.xml", pml+"slideLayout+xml")
	override("/ppt/notesMasters/notesMaster1.xml", pml+"notesMaster+xml")
	override("/ppt/theme/theme1.xml", "application/vnd.openxmlformats-officedocument.theme+xml")
	override("/ppt/theme/theme2.xml", "application/vnd.openxmlformats-officedocument.theme+xml")
	for i, s := range slides {
		override(fmt.Sprintf("/ppt/slides/slide%d.xml", i+1), pml+"slide+xml")
		if hasNotes(s) {
			override(fmt.Sprintf("/ppt/notesSlides/notesSlide%d.xml", i+1), pml+"notesSlide+xml")
		}
	}
	override("/docProps/core.xml", "application/vnd.openxmlformats-package.core-properties+xml")
	override("/docProps/app.xml", "application/vnd.openxmlformats-officedocument.extended-properties+xml")
	b.WriteString(`</Types>`)
	return b.String()
}

func coreProps(d Deck) string {
	var b strings.Builder
	b.WriteString(xmlHead + `<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:dcmitype="http://purl.org/dc/dcmitype/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">`)
	b.WriteString(`<dc:title>` + esc(oneLine(d.Title)) + `</dc:title><dc:creator>Capsilo</dc:creator>`)
	if !d.Created.IsZero() {
		ts := d.Created.UTC().Format(time.RFC3339)
		b.WriteString(`<dcterms:created xsi:type="dcterms:W3CDTF">` + ts + `</dcterms:created>`)
		b.WriteString(`<dcterms:modified xsi:type="dcterms:W3CDTF">` + ts + `</dcterms:modified>`)
	}
	b.WriteString(`</cp:coreProperties>`)
	return b.String()
}

func appProps(slides []Slide) string {
	notes := 0
	for _, s := range slides {
		if hasNotes(s) {
			notes++
		}
	}
	return fmt.Sprintf(xmlHead+`<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties" xmlns:vt="http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes"><Application>Capsilo</Application><PresentationFormat>Widescreen</PresentationFormat><Slides>%d</Slides><Notes>%d</Notes></Properties>`, len(slides), notes)
}

func presentation(slides []Slide) string {
	var b strings.Builder
	b.WriteString(xmlHead + `<p:presentation ` + pNS + ` saveSubsetFonts="1">`)
	b.WriteString(`<p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>`)
	b.WriteString(`<p:notesMasterIdLst><p:notesMasterId r:id="rId2"/></p:notesMasterIdLst>`)
	b.WriteString(`<p:sldIdLst>`)
	for i := range slides {
		fmt.Fprintf(&b, `<p:sldId id="%d" r:id="rId%d"/>`, 256+i, 10+i)
	}
	b.WriteString(`</p:sldIdLst>`)
	fmt.Fprintf(&b, `<p:sldSz cx="%d" cy="%d"/><p:notesSz cx="6858000" cy="9144000"/>`, slideCX, slideCY)
	b.WriteString(`</p:presentation>`)
	return b.String()
}

func presentationRels(slides []Slide) string {
	list := []rel{
		{"rId1", "slideMaster", "slideMasters/slideMaster1.xml"},
		{"rId2", "notesMaster", "notesMasters/notesMaster1.xml"},
		{"rId3", "presProps", "presProps.xml"},
		{"rId4", "viewProps", "viewProps.xml"},
		{"rId5", "theme", "theme/theme1.xml"},
		{"rId6", "tableStyles", "tableStyles.xml"},
	}
	for i := range slides {
		list = append(list, rel{fmt.Sprintf("rId%d", 10+i), "slide", fmt.Sprintf("slides/slide%d.xml", i+1)})
	}
	return rels(list...)
}

type box struct{ x, y, cx, cy int }

type textStyle struct {
	size   int
	color  string
	bold   bool
	italic bool
	align  string
	anchor string
}

func slideXML(s Slide, th Theme) string {
	var b strings.Builder
	b.WriteString(xmlHead + `<p:sld ` + pNS + `><p:cSld>`)
	fmt.Fprintf(&b, `<p:bg><p:bgPr><a:solidFill><a:srgbClr val="%s"/></a:solidFill><a:effectLst/></p:bgPr></p:bg>`, th.Background)
	b.WriteString(`<p:spTree>` + groupProps)
	id := 2
	title := oneLine(s.Title)
	subtitle := oneLine(s.Subtitle)
	width := slideCX - 2*marginX
	switch s.Layout {
	case LayoutTitle:
		writeTitle(&b, &id, title, box{marginX, 1900000, width, 1500000}, textStyle{size: 4800, color: th.Text, bold: true, align: "ctr", anchor: "b"})
		if subtitle != "" {
			writeText(&b, &id, "Subtitle", plain(subtitle), box{marginX, 3500000, width, 800000}, textStyle{size: 2400, color: th.Muted, align: "ctr", anchor: "t"})
		}
		if len(s.Body) > 0 {
			writeText(&b, &id, "Content", s.Body, box{marginX, 4400000, width, 1900000}, textStyle{size: 2000, color: th.Text, align: "ctr", anchor: "t"})
		}
	case LayoutQuote:
		body := s.Body
		if len(body) == 0 && title != "" {
			body = plain(title)
		} else if title != "" {
			writeTitle(&b, &id, title, box{marginX, 457200, width, 900000}, textStyle{size: 3200, color: th.Text, bold: true, anchor: "b"})
		}
		writeText(&b, &id, "Quote", body, box{marginX + 457200, 1600000, width - 914400, 3200000}, textStyle{size: 3200, color: th.Text, italic: true, anchor: "ctr"})
		if subtitle != "" {
			writeText(&b, &id, "Attribution", plain("— "+subtitle), box{marginX + 457200, 4900000, width - 914400, 700000}, textStyle{size: 2000, color: th.Muted, anchor: "t"})
		}
	default:
		top := 457200
		if title != "" {
			writeTitle(&b, &id, title, box{marginX, top, width, 1000000}, textStyle{size: 3600, color: th.Text, bold: true, anchor: "b"})
			top += 1100000
		}
		if subtitle != "" {
			writeText(&b, &id, "Subtitle", plain(subtitle), box{marginX, top, width, 600000}, textStyle{size: 2000, color: th.Muted, anchor: "t"})
			top += 650000
		}
		height := slideCY - 457200 - top
		if s.Layout == LayoutTwoColumn {
			half := (width - 457200) / 2
			writeText(&b, &id, "Left column", s.Body, box{marginX, top, half, height}, textStyle{size: 2000, color: th.Text, anchor: "t"})
			writeText(&b, &id, "Right column", s.Right, box{marginX + half + 457200, top, half, height}, textStyle{size: 2000, color: th.Text, anchor: "t"})
		} else {
			writeText(&b, &id, "Content", append(append([]Paragraph(nil), s.Body...), s.Right...), box{marginX, top, width, height}, textStyle{size: 2400, color: th.Text, anchor: "t"})
		}
	}
	b.WriteString(`</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`)
	return b.String()
}

const groupProps = `<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>` +
	`<p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>`

func plain(s string) []Paragraph {
	return []Paragraph{{Runs: []Run{{Text: s}}}}
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func writeTitle(b *strings.Builder, id *int, title string, at box, st textStyle) {
	if title == "" {
		return
	}
	fmt.Fprintf(b, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Title %d"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr>`, *id, *id-1)
	writeXfrm(b, at, false)
	writeBody(b, plain(title), st)
	b.WriteString(`</p:sp>`)
	*id++
}

func writeText(b *strings.Builder, id *int, name string, paras []Paragraph, at box, st textStyle) {
	if len(paras) == 0 {
		return
	}
	fmt.Fprintf(b, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s %d"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr>`, *id, name, *id-1)
	writeXfrm(b, at, true)
	writeBody(b, paras, st)
	b.WriteString(`</p:sp>`)
	*id++
}

func writeXfrm(b *strings.Builder, at box, geometry bool) {
	fmt.Fprintf(b, `<p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm>`, at.x, at.y, at.cx, at.cy)
	if geometry {
		b.WriteString(`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/>`)
	}
	b.WriteString(`</p:spPr>`)
}

func writeBody(b *strings.Builder, paras []Paragraph, st textStyle) {
	fmt.Fprintf(b, `<p:txBody><a:bodyPr wrap="square" rtlCol="0" anchor="%s"><a:normAutofit/></a:bodyPr><a:lstStyle/>`, st.anchor)
	for _, p := range paras {
		writeParagraph(b, p, st)
	}
	b.WriteString(`</p:txBody>`)
}

func writeParagraph(b *strings.Builder, p Paragraph, st textStyle) {
	b.WriteString(`<a:p>`)
	algn := ""
	if st.align != "" && !p.Bullet {
		algn = ` algn="` + st.align + `"`
	}
	if p.Bullet {
		level := min(max(p.Level, 0), 4)
		marL := 342900 * (level + 1)
		fmt.Fprintf(b, `<a:pPr marL="%d" lvl="%d" indent="-342900"><a:spcBef><a:spcPts val="600"/></a:spcBef>`, marL, level)
		if p.Ordered {
			b.WriteString(`<a:buFont typeface="+mj-lt"/><a:buAutoNum type="arabicPeriod"/>`)
		} else {
			b.WriteString(`<a:buFont typeface="Arial"/><a:buChar char="•"/>`)
		}
		b.WriteString(`</a:pPr>`)
	} else {
		fmt.Fprintf(b, `<a:pPr marL="0" indent="0"%s><a:spcBef><a:spcPts val="600"/></a:spcBef><a:buNone/></a:pPr>`, algn)
	}
	for _, r := range p.Runs {
		if r.Break {
			b.WriteString(`<a:br>`)
			writeRunProps(b, Run{}, st)
			b.WriteString(`</a:br>`)
			continue
		}
		if r.Text == "" {
			continue
		}
		b.WriteString(`<a:r>`)
		writeRunProps(b, r, st)
		b.WriteString(`<a:t>` + esc(r.Text) + `</a:t></a:r>`)
	}
	fmt.Fprintf(b, `<a:endParaRPr lang="en-US" sz="%d" dirty="0"/>`, st.size)
	b.WriteString(`</a:p>`)
}

func writeRunProps(b *strings.Builder, r Run, st textStyle) {
	fmt.Fprintf(b, `<a:rPr lang="en-US" sz="%d"`, st.size)
	if r.Bold || st.bold {
		b.WriteString(` b="1"`)
	}
	if r.Italic || st.italic {
		b.WriteString(` i="1"`)
	}
	fmt.Fprintf(b, ` dirty="0"><a:solidFill><a:srgbClr val="%s"/></a:solidFill>`, st.color)
	switch {
	case r.Code:
		b.WriteString(`<a:latin typeface="Consolas"/><a:cs typeface="Consolas"/>`)
	case st.bold && st.size >= 3200:
		b.WriteString(`<a:latin typeface="+mj-lt"/><a:ea typeface="+mj-ea"/><a:cs typeface="+mj-cs"/>`)
	default:
		b.WriteString(`<a:latin typeface="+mn-lt"/><a:ea typeface="+mn-ea"/><a:cs typeface="+mn-cs"/>`)
	}
	b.WriteString(`</a:rPr>`)
}

func notesSlide(notes string) string {
	var b strings.Builder
	b.WriteString(xmlHead + `<p:notes ` + pNS + `><p:cSld><p:spTree>` + groupProps)
	b.WriteString(`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Slide Image Placeholder 1"/><p:cNvSpPr><a:spLocks noGrp="1" noRot="1" noChangeAspect="1"/></p:cNvSpPr><p:nvPr><p:ph type="sldImg"/></p:nvPr></p:nvSpPr><p:spPr/></p:sp>`)
	b.WriteString(`<p:sp><p:nvSpPr><p:cNvPr id="3" name="Notes Placeholder 2"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/>`)
	for _, line := range strings.Split(strings.ReplaceAll(strings.TrimSpace(notes), "\r\n", "\n"), "\n") {
		if line = strings.TrimSpace(line); line == "" {
			b.WriteString(`<a:p><a:endParaRPr lang="en-US" dirty="0"/></a:p>`)
			continue
		}
		b.WriteString(`<a:p><a:r><a:rPr lang="en-US" dirty="0"/><a:t>` + esc(line) + `</a:t></a:r></a:p>`)
	}
	b.WriteString(`</p:txBody></p:sp></p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:notes>`)
	return b.String()
}

const clrMap = `<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>`

const placeholderTitle = `<p:sp><p:nvSpPr><p:cNvPr id="2" name="Title Placeholder 1"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr>` +
	`<p:spPr><a:xfrm><a:off x="685800" y="457200"/><a:ext cx="10820400" cy="1000000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr>` +
	`<p:txBody><a:bodyPr anchor="b"><a:normAutofit/></a:bodyPr><a:lstStyle/><a:p><a:r><a:rPr lang="en-US"/><a:t>Title</a:t></a:r></a:p></p:txBody></p:sp>`

const placeholderBody = `<p:sp><p:nvSpPr><p:cNvPr id="3" name="Text Placeholder 2"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr>` +
	`<p:spPr><a:xfrm><a:off x="685800" y="1557200"/><a:ext cx="10820400" cy="4843600"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr>` +
	`<p:txBody><a:bodyPr><a:normAutofit/></a:bodyPr><a:lstStyle/><a:p><a:pPr lvl="0"/><a:r><a:rPr lang="en-US"/><a:t>Text</a:t></a:r></a:p></p:txBody></p:sp>`

const slideMaster = xmlHead + `<p:sldMaster ` + pNS + `><p:cSld><p:bg><p:bgRef idx="1001"><a:schemeClr val="bg1"/></p:bgRef></p:bg><p:spTree>` + groupProps +
	placeholderTitle + placeholderBody + `</p:spTree></p:cSld>` + clrMap +
	`<p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/></p:sldLayoutIdLst>` +
	`<p:txStyles>` +
	`<p:titleStyle><a:lvl1pPr algn="l" defTabSz="914400" rtl="0" eaLnBrk="1" latinLnBrk="0" hangingPunct="1"><a:spcBef><a:spcPct val="0"/></a:spcBef><a:buNone/><a:defRPr sz="3600" kern="1200"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mj-lt"/><a:ea typeface="+mj-ea"/><a:cs typeface="+mj-cs"/></a:defRPr></a:lvl1pPr></p:titleStyle>` +
	`<p:bodyStyle>` + bodyLevels + `</p:bodyStyle>` +
	`<p:otherStyle><a:defPPr><a:defRPr lang="en-US"/></a:defPPr><a:lvl1pPr marL="0" algn="l" defTabSz="914400" rtl="0" eaLnBrk="1" latinLnBrk="0" hangingPunct="1"><a:defRPr sz="1800" kern="1200"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mn-lt"/><a:ea typeface="+mn-ea"/><a:cs typeface="+mn-cs"/></a:defRPr></a:lvl1pPr></p:otherStyle>` +
	`</p:txStyles></p:sldMaster>`

const bodyLevels = `<a:lvl1pPr marL="342900" indent="-342900" algn="l" defTabSz="914400" rtl="0" eaLnBrk="1" latinLnBrk="0" hangingPunct="1"><a:spcBef><a:spcPts val="600"/></a:spcBef><a:buFont typeface="Arial"/><a:buChar char="•"/><a:defRPr sz="2000" kern="1200"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mn-lt"/><a:ea typeface="+mn-ea"/><a:cs typeface="+mn-cs"/></a:defRPr></a:lvl1pPr>` +
	`<a:lvl2pPr marL="685800" indent="-342900" algn="l" defTabSz="914400" rtl="0" eaLnBrk="1" latinLnBrk="0" hangingPunct="1"><a:spcBef><a:spcPts val="600"/></a:spcBef><a:buFont typeface="Arial"/><a:buChar char="•"/><a:defRPr sz="1800" kern="1200"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mn-lt"/><a:ea typeface="+mn-ea"/><a:cs typeface="+mn-cs"/></a:defRPr></a:lvl2pPr>` +
	`<a:lvl3pPr marL="1028700" indent="-342900" algn="l" defTabSz="914400" rtl="0" eaLnBrk="1" latinLnBrk="0" hangingPunct="1"><a:spcBef><a:spcPts val="600"/></a:spcBef><a:buFont typeface="Arial"/><a:buChar char="•"/><a:defRPr sz="1600" kern="1200"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mn-lt"/><a:ea typeface="+mn-ea"/><a:cs typeface="+mn-cs"/></a:defRPr></a:lvl3pPr>`

const slideLayout = xmlHead + `<p:sldLayout ` + pNS + ` type="obj" preserve="1"><p:cSld name="Title and Content"><p:spTree>` + groupProps +
	`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Title 1"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr lang="en-US"/><a:t>Title</a:t></a:r></a:p></p:txBody></p:sp>` +
	`<p:sp><p:nvSpPr><p:cNvPr id="3" name="Content Placeholder 2"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph idx="1"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:pPr lvl="0"/><a:r><a:rPr lang="en-US"/><a:t>Text</a:t></a:r></a:p></p:txBody></p:sp>` +
	`</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`

const notesMaster = xmlHead + `<p:notesMaster ` + pNS + `><p:cSld><p:bg><p:bgRef idx="1001"><a:schemeClr val="bg1"/></p:bgRef></p:bg><p:spTree>` + groupProps +
	`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Slide Image Placeholder 1"/><p:cNvSpPr><a:spLocks noGrp="1" noRot="1" noChangeAspect="1"/></p:cNvSpPr><p:nvPr><p:ph type="sldImg" idx="2"/></p:nvPr></p:nvSpPr>` +
	`<p:spPr><a:xfrm><a:off x="381000" y="685800"/><a:ext cx="6096000" cy="3429000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/><a:ln w="12700"><a:solidFill><a:prstClr val="black"/></a:solidFill></a:ln></p:spPr></p:sp>` +
	`<p:sp><p:nvSpPr><p:cNvPr id="3" name="Notes Placeholder 2"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="body" sz="quarter" idx="3"/></p:nvPr></p:nvSpPr>` +
	`<p:spPr><a:xfrm><a:off x="685800" y="4343400"/><a:ext cx="5486400" cy="4114800"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr>` +
	`<p:txBody><a:bodyPr vert="horz" lIns="91440" tIns="45720" rIns="91440" bIns="45720" rtlCol="0"/><a:lstStyle/><a:p><a:pPr lvl="0"/><a:r><a:rPr lang="en-US"/><a:t>Notes</a:t></a:r></a:p></p:txBody></p:sp>` +
	`</p:spTree></p:cSld>` + clrMap +
	`<p:notesStyle><a:lvl1pPr marL="0" algn="l" defTabSz="914400" rtl="0" eaLnBrk="1" latinLnBrk="0" hangingPunct="1"><a:defRPr sz="1200" kern="1200"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mn-lt"/><a:ea typeface="+mn-ea"/><a:cs typeface="+mn-cs"/></a:defRPr></a:lvl1pPr></p:notesStyle>` +
	`</p:notesMaster>`

var defaultLightTheme = Theme{Background: "FFFFFF", Text: "000000", Muted: "44546A", Accent: "4472C4"}

func theme(name string, th Theme) string {
	var b strings.Builder
	b.WriteString(xmlHead + `<a:theme xmlns:a="` + nsA + `" name="` + esc(name) + `"><a:themeElements>`)
	fmt.Fprintf(&b, `<a:clrScheme name="%s">`, esc(name))
	fmt.Fprintf(&b, `<a:dk1><a:srgbClr val="%s"/></a:dk1><a:lt1><a:srgbClr val="%s"/></a:lt1>`, th.Text, th.Background)
	fmt.Fprintf(&b, `<a:dk2><a:srgbClr val="%s"/></a:dk2><a:lt2><a:srgbClr val="%s"/></a:lt2>`, th.Muted, th.Background)
	fmt.Fprintf(&b, `<a:accent1><a:srgbClr val="%s"/></a:accent1>`, th.Accent)
	b.WriteString(`<a:accent2><a:srgbClr val="ED7D31"/></a:accent2><a:accent3><a:srgbClr val="A5A5A5"/></a:accent3><a:accent4><a:srgbClr val="FFC000"/></a:accent4><a:accent5><a:srgbClr val="5B9BD5"/></a:accent5><a:accent6><a:srgbClr val="70AD47"/></a:accent6>`)
	fmt.Fprintf(&b, `<a:hlink><a:srgbClr val="%s"/></a:hlink><a:folHlink><a:srgbClr val="954F72"/></a:folHlink></a:clrScheme>`, th.Accent)
	b.WriteString(`<a:fontScheme name="Office"><a:majorFont><a:latin typeface="Calibri Light"/><a:ea typeface=""/><a:cs typeface=""/></a:majorFont><a:minorFont><a:latin typeface="Calibri"/><a:ea typeface=""/><a:cs typeface=""/></a:minorFont></a:fontScheme>`)
	b.WriteString(`<a:fmtScheme name="Office">`)
	b.WriteString(`<a:fillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:solidFill><a:schemeClr val="phClr"><a:tint val="50000"/></a:schemeClr></a:solidFill><a:solidFill><a:schemeClr val="phClr"><a:shade val="80000"/></a:schemeClr></a:solidFill></a:fillStyleLst>`)
	b.WriteString(`<a:lnStyleLst><a:ln w="6350" cap="flat" cmpd="sng" algn="ctr"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:prstDash val="solid"/><a:miter lim="800000"/></a:ln><a:ln w="12700" cap="flat" cmpd="sng" algn="ctr"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:prstDash val="solid"/><a:miter lim="800000"/></a:ln><a:ln w="19050" cap="flat" cmpd="sng" algn="ctr"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:prstDash val="solid"/><a:miter lim="800000"/></a:ln></a:lnStyleLst>`)
	b.WriteString(`<a:effectStyleLst><a:effectStyle><a:effectLst/></a:effectStyle><a:effectStyle><a:effectLst/></a:effectStyle><a:effectStyle><a:effectLst/></a:effectStyle></a:effectStyleLst>`)
	b.WriteString(`<a:bgFillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:solidFill><a:schemeClr val="phClr"><a:tint val="95000"/></a:schemeClr></a:solidFill><a:solidFill><a:schemeClr val="phClr"><a:shade val="90000"/></a:schemeClr></a:solidFill></a:bgFillStyleLst>`)
	b.WriteString(`</a:fmtScheme></a:themeElements><a:objectDefaults/><a:extraClrSchemeLst/></a:theme>`)
	return b.String()
}
