package domain_test

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func textFile(path, mime, content string) domain.ArtefactFile {
	return domain.ArtefactFile{Path: path, MIMEType: mime, Content: []byte(content), SizeBytes: int64(len(content)), SHA256: sha256Hex(content)}
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestNormalizeVersionLabel(t *testing.T) {
	ok := map[string]string{
		"  Release 1  ":                "Release 1",
		"":                             "",
		"<img src=x onerror=alert(1)>": "<img src=x onerror=alert(1)>",
		strings.Repeat("é", 80):        strings.Repeat("é", 80),
	}
	for in, want := range ok {
		got, err := domain.NormalizeVersionLabel(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, got)
	}
	for _, bad := range []string{strings.Repeat("a", 81), "line\nbreak", "tab\there", "rtl\u202eoverride", "nul\x00", "\xff"} {
		_, err := domain.NormalizeVersionLabel(bad)
		require.ErrorIs(t, err, domain.ErrInvalidVersionLabel, bad)
		require.ErrorIs(t, err, domain.ErrValidation)
	}
}

func TestDiffVersionFilesStatuses(t *testing.T) {
	from := []domain.ArtefactFile{
		textFile("index.html", "text/html", "<h1>Hello</h1>\n<p>one</p>\n"),
		textFile("removed.css", "text/css", "body{}\n"),
		textFile("same.js", "application/javascript", "console.log(1)\n"),
		{Path: "logo.png", MIMEType: "image/png", Content: []byte{0x89, 'P', 'N', 'G', 1}, SHA256: "a"},
	}
	to := []domain.ArtefactFile{
		textFile("index.html", "text/html", "<h1>Hello</h1>\n<p>two</p>\n"),
		textFile("added.md", "text/markdown", "# New\n"),
		textFile("same.js", "application/javascript", "console.log(1)\n"),
		{Path: "logo.png", MIMEType: "image/png", Content: []byte{0x89, 'P', 'N', 'G', 2}, SHA256: "b"},
	}
	d := domain.DiffVersionFiles(1, from, 2, to)
	assert.Equal(t, 1, d.From)
	assert.Equal(t, 2, d.To)
	assert.Equal(t, 1, d.Unchanged)
	assert.False(t, d.Truncated)
	require.Len(t, d.Files, 4)

	byPath := map[string]domain.FileDiff{}
	for _, f := range d.Files {
		byPath[f.Path] = f
	}
	assert.Equal(t, []string{"added.md", "index.html", "logo.png", "removed.css"}, []string{d.Files[0].Path, d.Files[1].Path, d.Files[2].Path, d.Files[3].Path})

	added := byPath["added.md"]
	assert.Equal(t, domain.FileAdded, added.Status)
	assert.Equal(t, 1, added.Additions)
	require.Len(t, added.Hunks, 1)
	assert.Equal(t, []domain.DiffLine{{Kind: domain.DiffAdd, Text: "# New"}}, added.Hunks[0].Lines)
	assert.Equal(t, 0, added.Hunks[0].FromLine)

	removed := byPath["removed.css"]
	assert.Equal(t, domain.FileRemoved, removed.Status)
	assert.Equal(t, 1, removed.Deletions)

	mod := byPath["index.html"]
	assert.Equal(t, domain.FileModified, mod.Status)
	assert.Equal(t, 1, mod.Additions)
	assert.Equal(t, 1, mod.Deletions)
	require.Len(t, mod.Hunks, 1)
	assert.Equal(t, []domain.DiffLine{
		{Kind: domain.DiffContext, Text: "<h1>Hello</h1>"},
		{Kind: domain.DiffDelete, Text: "<p>one</p>"},
		{Kind: domain.DiffAdd, Text: "<p>two</p>"},
	}, mod.Hunks[0].Lines)
	assert.Equal(t, 1, mod.Hunks[0].FromLine)
	assert.Equal(t, 2, mod.Hunks[0].FromCount)
	assert.Equal(t, 2, mod.Hunks[0].ToCount)

	bin := byPath["logo.png"]
	assert.Equal(t, domain.FileBinaryChanged, bin.Status)
	assert.True(t, bin.Binary)
	assert.Empty(t, bin.Hunks)
}

func TestDiffVersionFilesKeepsMarkupAsRawText(t *testing.T) {
	payload := `<img src=x onerror="alert(document.cookie)"><script>alert(1)</script>`
	d := domain.DiffVersionFiles(1, []domain.ArtefactFile{textFile("index.html", "text/html", "safe\n")}, 2,
		[]domain.ArtefactFile{textFile("index.html", "text/html", payload+"\n")})
	require.Len(t, d.Files, 1)
	require.Len(t, d.Files[0].Hunks, 1)
	assert.Contains(t, d.Files[0].Hunks[0].Lines, domain.DiffLine{Kind: domain.DiffAdd, Text: payload})
}

func TestDiffVersionFilesTextWithNULIsBinary(t *testing.T) {
	d := domain.DiffVersionFiles(1, []domain.ArtefactFile{textFile("a.txt", "text/plain", "a\x00b")}, 2,
		[]domain.ArtefactFile{textFile("a.txt", "text/plain", "a\x00c")})
	require.Len(t, d.Files, 1)
	assert.Equal(t, domain.FileBinaryChanged, d.Files[0].Status)
}

func TestDiffVersionFilesCaps(t *testing.T) {
	var before, after strings.Builder
	for i := range domain.DiffMaxLines + 500 {
		before.WriteString("old line ")
		before.WriteString(strings.Repeat("x", i%7))
		before.WriteString("\n")
		after.WriteString("new line\n")
	}
	d := domain.DiffVersionFiles(1, []domain.ArtefactFile{textFile("big.txt", "text/plain", before.String())}, 2,
		[]domain.ArtefactFile{textFile("big.txt", "text/plain", after.String())})
	assert.True(t, d.Truncated)
	require.Len(t, d.Files, 1)
	assert.True(t, d.Files[0].Truncated)
	lines := 0
	for _, h := range d.Files[0].Hunks {
		lines += len(h.Lines)
	}
	assert.LessOrEqual(t, lines, domain.DiffMaxLines)
	assert.Equal(t, domain.DiffMaxLines+500, d.Files[0].Additions)

	huge := strings.Repeat("y", domain.DiffMaxFileBytes+1)
	d = domain.DiffVersionFiles(1, []domain.ArtefactFile{textFile("min.js", "application/javascript", "a")}, 2,
		[]domain.ArtefactFile{textFile("min.js", "application/javascript", huge)})
	require.Len(t, d.Files, 1)
	assert.True(t, d.Files[0].TooLarge)
	assert.True(t, d.Truncated)
	assert.Empty(t, d.Files[0].Hunks)

	long := strings.Repeat("z", domain.DiffMaxLineBytes*2)
	d = domain.DiffVersionFiles(1, []domain.ArtefactFile{textFile("l.txt", "text/plain", "a\n")}, 2,
		[]domain.ArtefactFile{textFile("l.txt", "text/plain", long+"\n")})
	require.Len(t, d.Files, 1)
	assert.True(t, d.Files[0].Truncated)
	for _, h := range d.Files[0].Hunks {
		for _, l := range h.Lines {
			assert.LessOrEqual(t, len(l.Text), domain.DiffMaxLineBytes)
		}
	}
}
