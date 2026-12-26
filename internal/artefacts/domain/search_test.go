package domain_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseSearchQuery(t *testing.T) {
	q, err := domain.ParseSearchQuery("  café crème \n")
	require.NoError(t, err)
	assert.Equal(t, "café crème", q)

	q, err = domain.ParseSearchQuery("a\x00b")
	require.NoError(t, err)
	assert.Equal(t, "ab", q, "NUL bytes never reach PostgreSQL")

	q, err = domain.ParseSearchQuery("ok\xff\xfe")
	require.NoError(t, err)
	assert.True(t, utf8.ValidString(q))

	for _, bad := range []string{"", "   ", "x", "é", strings.Repeat("é", domain.SearchQueryMaxRunes+1)} {
		_, err := domain.ParseSearchQuery(bad)
		assert.ErrorIs(t, err, domain.ErrInvalidSearchQuery, "%q", bad)
	}
	_, err = domain.ParseSearchQuery(strings.Repeat("é", domain.SearchQueryMaxRunes))
	assert.NoError(t, err, "the limit counts characters, not bytes")
}

func TestSearchLimitAndCursor(t *testing.T) {
	assert.Equal(t, domain.SearchDefaultLimit, domain.ClampSearchLimit(0))
	assert.Equal(t, domain.SearchDefaultLimit, domain.ClampSearchLimit(-3))
	assert.Equal(t, 7, domain.ClampSearchLimit(7))
	assert.Equal(t, domain.SearchMaxLimit, domain.ClampSearchLimit(10_000))

	off, err := domain.DecodeSearchCursor("")
	require.NoError(t, err)
	assert.Zero(t, off)
	off, err = domain.DecodeSearchCursor(domain.EncodeSearchCursor(40))
	require.NoError(t, err)
	assert.Equal(t, 40, off)
	for _, bad := range []string{"%%%", "MTA", domain.EncodeSearchCursor(-1), domain.EncodeSearchCursor(domain.SearchMaxOffset + 1)} {
		_, err := domain.DecodeSearchCursor(bad)
		assert.ErrorIs(t, err, domain.ErrInvalidSearchCursor, "%q", bad)
	}
}

func TestSearchableTextKeepsOnlyText(t *testing.T) {
	files := []domain.ArtefactFile{
		{Path: "z.md", MIMEType: "text/markdown", Content: []byte("# Notes")},
		{Path: "app.js", MIMEType: "application/javascript", Content: []byte("const answer = 42;")},
		{Path: "app.js.map", MIMEType: "application/json", Content: []byte(`{"mappings":"AAAA"}`)},
		{Path: "artefact.json", MIMEType: "application/json", Content: []byte(`{"docdb":{"rules":{"default":"open"}}}`)},
		{Path: "pages/sub/artefact.json", MIMEType: "application/json", Content: []byte(`{"docdb":{"rules":{"default":"secret_page_manifest"}}}`)},
		{Path: "pages/sub/app.tsx", MIMEType: "text/tsx", Content: []byte("export const secretTSX = 'tsx-token';")},
		{Path: "comp.jsx", MIMEType: "text/jsx", Content: []byte("export const secretJSX = 'jsx-token';")},
		{Path: "util.ts", MIMEType: "text/typescript", Content: []byte("export const secretTS = 'ts-token';")},
		{Path: "raw.tsx", MIMEType: "text/plain", Content: []byte("plain-tsx-ext")},
		{Path: "logo.png", MIMEType: "image/png", Content: []byte("\x89PNG pixels")},
		{Path: "font.woff2", MIMEType: "font/woff2", Content: []byte("wOF2 glyphs")},
		{Path: "lib.wasm", MIMEType: "application/wasm", Content: []byte("\x00asm module")},
		{Path: "icon.svg", MIMEType: "image/svg+xml", Content: []byte(`<svg><text x="1">Chart legend</text></svg>`)},
		{Path: "main.html", MIMEType: "text/html", Content: []byte(`<h1 class="x">Entry title</h1><img src=x onerror="steal()"><script>let s = "in script";</script>`)},
		{Path: "data.csv", MIMEType: "text/csv", Content: []byte("a,b\nc\x00d,\xffe")},
	}
	text := domain.SearchableText(files, "main.html")

	assert.True(t, strings.HasPrefix(text, "Entry title"), "the entry file comes first: %q", text)
	for _, want := range []string{"# Notes", "const answer = 42;", "Chart legend", `let s = "in script";`, "a,b"} {
		assert.Contains(t, text, want)
	}
	for _, unwanted := range []string{"mappings", "docdb", "secret_page_manifest", "tsx-token", "jsx-token", "ts-token", "plain-tsx-ext", "pixels", "glyphs", "module", "<h1", "class=", "onerror", "steal", "\x00"} {
		assert.NotContains(t, text, unwanted)
	}
	assert.True(t, utf8.ValidString(text))
}

func TestSearchableTextIsCapped(t *testing.T) {
	big := strings.Repeat("é", domain.SearchContentMaxBytes)
	text := domain.SearchableText([]domain.ArtefactFile{
		{Path: "a.txt", MIMEType: "text/plain", Content: []byte("x" + big)},
		{Path: "b.txt", MIMEType: "text/plain", Content: []byte("never reached")},
	}, "index.html")
	assert.LessOrEqual(t, len(text), domain.SearchContentMaxBytes)
	assert.True(t, utf8.ValidString(text), "the cut never splits a character")
	assert.NotContains(t, text, "never reached")
	assert.Empty(t, domain.SearchableText(nil, "index.html"))
}

func TestSplitHeadline(t *testing.T) {
	const start, stop = "oaHLsNONCE123", "oaHLeNONCE123"
	segs := domain.SplitHeadline("<b>x</b>\n\n  "+start+"Café"+stop+" and "+start+"crème"+stop+" "+start+"brûlée"+stop+" end", start, stop)
	assert.Equal(t, []domain.SnippetSegment{
		{Text: "<b>x</b> "},
		{Text: "Café", Match: true},
		{Text: " and "},
		{Text: "crème", Match: true},
		{Text: " "},
		{Text: "brûlée", Match: true},
		{Text: " end"},
	}, segs, "markup stays literal text, whitespace is collapsed")

	assert.Equal(t, []domain.SnippetSegment{{Text: "dangling", Match: true}}, domain.SplitHeadline(start+"dangling", start, stop))
	assert.Equal(t, []domain.SnippetSegment{{Text: "stray"}}, domain.SplitHeadline("stray"+stop, start, stop))
	assert.Empty(t, domain.SplitHeadline("   ", start, stop))

	long := domain.SplitHeadline(strings.Repeat("word ", 500), start, stop)
	require.Len(t, long, 1)
	assert.LessOrEqual(t, utf8.RuneCountInString(long[0].Text), domain.SearchSnippetMaxRunes+1)
	assert.True(t, strings.HasSuffix(long[0].Text, "…"))
}
