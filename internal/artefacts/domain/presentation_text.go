package domain

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const (
	slideMaxListLevel        = 4
	slideMaxParagraphs       = 200
	slideMaxRunsPerParagraph = 128
)

// SlideRun is a piece of slide text with one style; Break is a line break inside the
// paragraph and carries no text.
type SlideRun struct {
	Text   string
	Bold   bool
	Italic bool
	Code   bool
	Break  bool
}

// SlideParagraph is one paragraph of slide text. Level is the list depth (0 for the
// first level), only meaningful for bullets.
type SlideParagraph struct {
	Runs    []SlideRun
	Bullet  bool
	Ordered bool
	Level   int
}

// Text is the paragraph without styles, line breaks as "\n".
func (p SlideParagraph) Text() string {
	var b strings.Builder
	for _, r := range p.Runs {
		if r.Break {
			b.WriteByte('\n')
			continue
		}
		b.WriteString(r.Text)
	}
	return b.String()
}

// SlideParagraphs turns the HTML of a slides.json field (bodyHtml, rightHtml) into plain
// paragraphs for an editable export: block elements and list items start paragraphs,
// <strong>, <em> and <code> keep their style, scripts, styles and embedded media are
// dropped. Never fails: text outside any element is kept as is. At most 200 paragraphs.
func SlideParagraphs(fragment string) []SlideParagraph {
	if strings.TrimSpace(fragment) == "" {
		return nil
	}
	ctx := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := html.ParseFragment(strings.NewReader(fragment), ctx)
	if err != nil {
		return []SlideParagraph{{Runs: []SlideRun{{Text: collapseSpaces(fragment)}}}}
	}
	w := &slideTextWalker{}
	for _, n := range nodes {
		w.walk(n, slideStyle{})
	}
	w.flush()
	return w.out
}

type slideStyle struct {
	bold, italic, code, pre bool
}

type slideList struct {
	ordered bool
}

type slideTextWalker struct {
	out   []SlideParagraph
	cur   *SlideParagraph
	lists []slideList
}

func (w *slideTextWalker) start(p SlideParagraph) {
	w.flush()
	w.cur = &p
}

func (w *slideTextWalker) flush() {
	if w.cur == nil {
		return
	}
	p := *w.cur
	w.cur = nil
	for len(p.Runs) > 0 && (p.Runs[len(p.Runs)-1].Break || strings.TrimSpace(p.Runs[len(p.Runs)-1].Text) == "" && !p.Runs[len(p.Runs)-1].Code) {
		p.Runs = p.Runs[:len(p.Runs)-1]
	}
	if len(p.Runs) == 0 || len(w.out) >= slideMaxParagraphs {
		return
	}
	p.Runs[0].Text = strings.TrimLeft(p.Runs[0].Text, " ")
	last := len(p.Runs) - 1
	p.Runs[last].Text = strings.TrimRight(p.Runs[last].Text, " ")
	w.out = append(w.out, p)
}

func (w *slideTextWalker) paragraph() *SlideParagraph {
	if w.cur == nil {
		w.cur = &SlideParagraph{}
	}
	return w.cur
}

func (w *slideTextWalker) text(s string, st slideStyle) {
	if !st.pre {
		s = collapseSpaces(s)
		if s == "" {
			return
		}
		p := w.paragraph()
		if len(p.Runs) == 0 || p.Runs[len(p.Runs)-1].Break || strings.HasSuffix(p.Runs[len(p.Runs)-1].Text, " ") {
			s = strings.TrimLeft(s, " ")
		}
		if s == "" {
			return
		}
		w.appendRun(SlideRun{Text: s, Bold: st.bold, Italic: st.italic, Code: st.code})
		return
	}
	for i, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if i > 0 {
			w.appendRun(SlideRun{Break: true})
		}
		if line != "" {
			w.appendRun(SlideRun{Text: line, Bold: st.bold, Italic: st.italic, Code: true})
		}
	}
}

func (w *slideTextWalker) appendRun(r SlideRun) {
	p := w.paragraph()
	if n := len(p.Runs); n > 0 && !r.Break && !p.Runs[n-1].Break {
		prev := &p.Runs[n-1]
		if prev.Bold == r.Bold && prev.Italic == r.Italic && prev.Code == r.Code {
			prev.Text += r.Text
			return
		}
	}
	// Cap runs per paragraph to bound OOXML expansion on adversarial alternating inline tags.
	if len(p.Runs) >= slideMaxRunsPerParagraph {
		if !r.Break {
			last := &p.Runs[len(p.Runs)-1]
			if !last.Break {
				last.Text += r.Text
			}
		}
		return
	}
	p.Runs = append(p.Runs, r)
}

func (w *slideTextWalker) walk(n *html.Node, st slideStyle) {
	switch n.Type {
	case html.TextNode:
		w.text(n.Data, st)
		return
	case html.ElementNode:
	default:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			w.walk(c, st)
		}
		return
	}
	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Template, atom.Noscript, atom.Svg, atom.Math, atom.Iframe, atom.Object, atom.Video, atom.Audio, atom.Canvas, atom.Img, atom.Head, atom.Title:
		return
	case atom.Br:
		w.appendRun(SlideRun{Break: true})
		return
	case atom.Strong, atom.B:
		st.bold = true
	case atom.Em, atom.I, atom.Cite:
		st.italic = true
	case atom.Code, atom.Kbd, atom.Samp:
		st.code = true
	case atom.Pre:
		st.pre = true
		st.code = true
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Th:
		st.bold = true
	}
	switch n.DataAtom {
	case atom.Ul, atom.Ol:
		w.flush()
		w.lists = append(w.lists, slideList{ordered: n.DataAtom == atom.Ol})
		w.children(n, st)
		w.lists = w.lists[:len(w.lists)-1]
		w.flush()
		return
	case atom.Li:
		level := len(w.lists) - 1
		ordered := level >= 0 && w.lists[level].ordered
		w.start(SlideParagraph{Bullet: true, Ordered: ordered, Level: min(max(level, 0), slideMaxListLevel)})
		w.children(n, st)
		w.flush()
		return
	case atom.Td, atom.Th:
		if p := w.cur; p != nil && len(p.Runs) > 0 {
			w.appendRun(SlideRun{Text: " | "})
		}
		w.children(n, st)
		return
	}
	if isSlideBlock(n.DataAtom) {
		w.flush()
		w.children(n, st)
		w.flush()
		return
	}
	w.children(n, st)
}

func (w *slideTextWalker) children(n *html.Node, st slideStyle) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		w.walk(c, st)
	}
}

func isSlideBlock(a atom.Atom) bool {
	switch a {
	case atom.P, atom.Div, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Blockquote, atom.Pre,
		atom.Section, atom.Article, atom.Header, atom.Footer, atom.Aside, atom.Nav, atom.Main, atom.Figure,
		atom.Figcaption, atom.Table, atom.Tr, atom.Dl, atom.Dt, atom.Dd, atom.Hr, atom.Details, atom.Summary,
		atom.Address, atom.Form, atom.Fieldset:
		return true
	}
	return false
}

func collapseSpaces(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' || r == ' ' {
			if !space {
				b.WriteByte(' ')
			}
			space = true
			continue
		}
		b.WriteRune(r)
		space = false
	}
	return b.String()
}
