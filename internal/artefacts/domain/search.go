package domain

import (
	"bytes"
	"encoding/base64"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

const (
	// SearchContentMaxBytes caps the indexed text of one artefact version (snippets
	// are cut from it, so it is also the largest text ever highlighted).
	SearchContentMaxBytes = 200 << 10
	// SearchQueryMinRunes and SearchQueryMaxRunes bound a trimmed search query.
	SearchQueryMinRunes = 2
	SearchQueryMaxRunes = 200
	// SearchDefaultLimit and SearchMaxLimit bound one page of search results.
	SearchDefaultLimit = 20
	SearchMaxLimit     = 50
	// SearchMaxOffset stops pagination deep in the ranking, where results are noise
	// and every page still ranks every match.
	SearchMaxOffset = 1000
	// SearchSnippetMaxRunes caps the text of one snippet.
	SearchSnippetMaxRunes = 400
)

var (
	ErrInvalidSearchQuery  = Wrap(ErrValidation, "INVALID_SEARCH_QUERY", "search queries are 2 to 200 characters")
	ErrInvalidSearchCursor = Wrap(ErrValidation, "INVALID_SEARCH_CURSOR", "invalid search cursor")
)

// SnippetSegment is a piece of a search snippet. Match marks the words that matched
// the query. Text is plain text: clients render it as text, never as HTML.
type SnippetSegment struct {
	Text  string
	Match bool
}

// ParseSearchQuery trims a raw query and checks its length (ErrInvalidSearchQuery).
func ParseSearchQuery(raw string) (string, error) {
	q := strings.TrimSpace(strings.ToValidUTF8(raw, ""))
	q = strings.ReplaceAll(q, "\x00", "")
	n := utf8.RuneCountInString(q)
	if n < SearchQueryMinRunes || n > SearchQueryMaxRunes {
		return "", ErrInvalidSearchQuery
	}
	return q, nil
}

// ClampSearchLimit maps a missing or non-positive limit to SearchDefaultLimit and caps
// it at SearchMaxLimit.
func ClampSearchLimit(limit int) int {
	switch {
	case limit <= 0:
		return SearchDefaultLimit
	case limit > SearchMaxLimit:
		return SearchMaxLimit
	default:
		return limit
	}
}

// EncodeSearchCursor returns the opaque cursor of the page starting at offset.
func EncodeSearchCursor(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte("o" + strconv.Itoa(offset)))
}

// DecodeSearchCursor returns the offset of a cursor from EncodeSearchCursor; an empty
// cursor is the first page. Malformed or too deep cursors are ErrInvalidSearchCursor.
func DecodeSearchCursor(cursor string) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || len(raw) < 2 || raw[0] != 'o' {
		return 0, ErrInvalidSearchCursor
	}
	n, err := strconv.Atoi(string(raw[1:]))
	if err != nil || n < 0 || n > SearchMaxOffset {
		return 0, ErrInvalidSearchCursor
	}
	return n, nil
}

var searchableMIMEs = map[string]bool{
	"application/javascript":    true,
	"application/json":          true,
	"application/manifest+json": true,
	"application/xml":           true,
	"image/svg+xml":             true,
}

func isManifestPath(p string) bool {
	if p == ManifestPath {
		return true
	}
	if strings.HasPrefix(p, "pages/") && strings.HasSuffix(p, "/"+ManifestPath) {
		slug := strings.TrimSuffix(strings.TrimPrefix(p, "pages/"), "/"+ManifestPath)
		return slug != "" && !strings.Contains(slug, "/")
	}
	return false
}

var excludedSearchExts = map[string]bool{
	".map": true,
	".tsx": true,
	".jsx": true,
	".ts":  true,
}

var excludedSearchMIMEs = map[string]bool{
	"text/tsx":        true,
	"text/jsx":        true,
	"text/typescript": true,
}

func isSearchable(f ArtefactFile) bool {
	mime, _, _ := strings.Cut(f.MIMEType, ";")
	mime = strings.TrimSpace(strings.ToLower(mime))
	if isManifestPath(f.Path) || f.GeneratedFrom != "" || excludedSearchExts[strings.ToLower(path.Ext(f.Path))] || excludedSearchMIMEs[mime] {
		return false
	}
	return strings.HasPrefix(mime, "text/") || searchableMIMEs[mime]
}

func isMarkup(mimeType string) bool {
	switch mimeType {
	case "text/html", "image/svg+xml", "application/xml", "text/xml":
		return true
	}
	return false
}

// SearchableText extracts the text indexed for full-text search from the files of a
// version: text files only (HTML, CSS, JS, JSON, SVG, Markdown, CSV...), the entry
// file first, markup reduced to its text. Binaries, source maps and artefact.json are
// skipped. The result is valid UTF-8 without NUL bytes, at most SearchContentMaxBytes.
func SearchableText(files []ArtefactFile, entryFile string) string {
	ordered := slices.Clone(files)
	slices.SortStableFunc(ordered, func(x, y ArtefactFile) int {
		switch {
		case x.Path == entryFile && y.Path != entryFile:
			return -1
		case y.Path == entryFile && x.Path != entryFile:
			return 1
		}
		return strings.Compare(x.Path, y.Path)
	})
	var b strings.Builder
	for _, f := range ordered {
		if !isSearchable(f) {
			continue
		}
		text := string(f.Content)
		if isMarkup(f.MIMEType) {
			text = markupText(f.Content)
		}
		text = strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(text, " "), "\x00", " "))
		if text == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(text)
		if b.Len() >= SearchContentMaxBytes {
			break
		}
	}
	return truncateUTF8(b.String(), SearchContentMaxBytes)
}

func markupText(content []byte) string {
	z := html.NewTokenizer(bytes.NewReader(content))
	var b strings.Builder
	for {
		switch z.Next() {
		case html.ErrorToken:
			return b.String()
		case html.TextToken:
			if t := strings.TrimSpace(string(z.Text())); t != "" {
				b.WriteString(t)
				b.WriteByte('\n')
			}
		}
		if b.Len() >= SearchContentMaxBytes {
			return b.String()
		}
	}
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// SplitHeadline turns a ts_headline result delimited by the start and stop markers
// into snippet segments with collapsed whitespace, capped at SearchSnippetMaxRunes.
// The markers must be unguessable by authors (a per-query nonce), so content can
// never forge a highlight.
func SplitHeadline(headline, start, stop string) []SnippetSegment {
	headline = strings.Join(strings.Fields(headline), " ")
	var out []SnippetSegment
	budget := SearchSnippetMaxRunes
	add := func(text string, match bool) {
		if text == "" || budget <= 0 {
			return
		}
		if n := utf8.RuneCountInString(text); n > budget {
			text = string([]rune(text)[:budget]) + "…"
			budget = 0
		} else {
			budget -= n
		}
		if len(out) > 0 && out[len(out)-1].Match == match {
			out[len(out)-1].Text += text
			return
		}
		out = append(out, SnippetSegment{Text: text, Match: match})
	}
	rest := headline
	for rest != "" {
		i := strings.Index(rest, start)
		if i < 0 {
			add(strings.ReplaceAll(rest, stop, ""), false)
			break
		}
		add(strings.ReplaceAll(rest[:i], stop, ""), false)
		rest = rest[i+len(start):]
		j := strings.Index(rest, stop)
		if j < 0 {
			add(strings.ReplaceAll(rest, start, ""), true)
			break
		}
		add(strings.ReplaceAll(rest[:j], start, ""), true)
		rest = rest[j+len(stop):]
	}
	return out
}
