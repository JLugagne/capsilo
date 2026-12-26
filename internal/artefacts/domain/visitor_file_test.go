package domain_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ftyp(major string, compat ...string) []byte {
	box := []byte{0, 0, 0, byte(16 + 4*len(compat))}
	box = append(box, "ftyp"+major+"\x00\x00\x00\x00"...)
	for _, c := range compat {
		box = append(box, c...)
	}
	return append(box, make([]byte, 32)...)
}

func TestSniffVisitorFileAcceptsTheAllowlist(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		file string
		want string
	}{
		{"png", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), "a.bin", "image/png"},
		{"jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0x10, 'J', 'F', 'I', 'F'}, "a", "image/jpeg"},
		{"gif", []byte("GIF89a\x01\x00\x01\x00"), "a.gif", "image/gif"},
		{"webp", []byte("RIFF\x24\x00\x00\x00WEBPVP8 "), "a", "image/webp"},
		{"wav", []byte("RIFF\x24\x00\x00\x00WAVEfmt "), "a", "audio/wav"},
		{"avif", ftyp("avif", "mif1"), "a", "image/avif"},
		{"avif sequence", ftyp("avis", "msf1"), "a", "image/avif"},
		{"pdf", []byte("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n"), "a.pdf", "application/pdf"},
		{"mp3 id3", []byte("ID3\x04\x00\x00\x00\x00\x00\x00"), "a", "audio/mpeg"},
		{"mp3 frame", []byte{0xFF, 0xFB, 0x90, 0x64, 0, 0}, "a", "audio/mpeg"},
		{"ogg audio", []byte("OggS\x00\x02\x00\x00\x01vorbis"), "a", "audio/ogg"},
		{"ogg video", []byte("OggS\x00\x02\x00\x00\x80theora"), "a", "video/ogg"},
		{"webm video", append([]byte{0x1A, 0x45, 0xDF, 0xA3}, "webm....V_VP9"...), "a", "video/webm"},
		{"webm audio", append([]byte{0x1A, 0x45, 0xDF, 0xA3}, "webm....A_OPUS"...), "a", "audio/webm"},
		{"mp4", ftyp("isom", "iso2", "mp41"), "a", "video/mp4"},
		{"m4a", ftyp("M4A ", "isom"), "a", "audio/mp4"},
		{"text", []byte("hello\nworld\t!\r\n"), "notes.txt", "text/plain; charset=utf-8"},
		{"text with bom", []byte("\xef\xbb\xbfbonjour à tous"), "notes", "text/plain; charset=utf-8"},
		{"csv", []byte("a,b\n1,2\n"), "data.CSV", "text/csv; charset=utf-8"},
		{"json by name", []byte(`{"a":[1,2]}`), "data.json", "application/json"},
		{"json by content", []byte(`[1, 2, 3]`), "data", "application/json"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := domain.SniffVisitorFile(c.data, c.file)
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
		})
	}
}

func TestSniffVisitorFileRefusesActiveAndUnknownContent(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	cases := map[string]struct {
		data []byte
		file string
	}{
		"svg":                      {[]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), "a.svg"},
		"svg with xml prolog":      {[]byte(`<?xml version="1.0"?><svg/>`), "a.png"},
		"html":                     {[]byte("<!doctype html><p>x"), "a.txt"},
		"html after whitespace":    {[]byte("\n\n  <html><body>x"), "a.txt"},
		"html inside text":         {[]byte("hello <script>alert(1)</script>"), "a.txt"},
		"xml":                      {[]byte(`<?xml version="1.0"?><a/>`), "a.xml"},
		"leading angle bracket":    {[]byte("<custom-element>"), "a.txt"},
		"javascript url":           {[]byte("javascript:alert(1)"), "a.txt"},
		"shebang script":           {[]byte("#!/bin/sh\nrm -rf /"), "a.txt"},
		"png polyglot":             {append(append([]byte{}, png...), "<html><script>alert(1)</script>"...), "a.png"},
		"gif polyglot":             {[]byte("GIF89a/*<svg onload=alert(1)>*/=1;"), "a.gif"},
		"pdf polyglot":             {[]byte("%PDF-1.4 <script>x</script>"), "a.pdf"},
		"ico":                      {[]byte{0, 0, 1, 0, 1, 0, 16, 16}, "a.ico"},
		"bmp":                      {[]byte("BM\x36\x00\x00\x00\x00\x00"), "a.bmp"},
		"heic":                     {ftyp("heic", "mif1"), "a.heic"},
		"quicktime":                {ftyp("qt  "), "a.mov"},
		"zip":                      {[]byte("PK\x03\x04\x14\x00\x00\x00"), "a.zip"},
		"elf":                      {[]byte("\x7fELF\x02\x01\x01\x00"), "a"},
		"invalid utf8":             {[]byte("caf\xe9 au lait"), "a.txt"},
		"control characters":       {[]byte("abc\x00def"), "a.txt"},
		"escape sequence":          {[]byte("abc\x1b[31mred"), "a.txt"},
		"json that does not parse": {[]byte(`{"a":`), "a.json"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := domain.SniffVisitorFile(c.data, c.file)
			assert.ErrorIs(t, err, domain.ErrUnsupportedFileType)
		})
	}
	_, err := domain.SniffVisitorFile(nil, "a.txt")
	assert.ErrorIs(t, err, domain.ErrEmptyVisitorFile)
}

func TestSniffVisitorFileIgnoresTheClaimedExtensionForBinaries(t *testing.T) {
	got, err := domain.SniffVisitorFile([]byte("%PDF-1.7\n"), "photo.png")
	require.NoError(t, err)
	assert.Equal(t, "application/pdf", got, "the bytes decide, never the name")
	got, err = domain.SniffVisitorFile([]byte("plain words"), "page.html")
	require.NoError(t, err)
	assert.Equal(t, "text/plain; charset=utf-8", got)
}

func TestNewVisitorFileValidatesSizeBucketAndType(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	art := domain.ArtefactID("0b0c3f43-5a8e-4f2c-9d7e-1f2a3b4c5d6e")
	f, err := domain.NewVisitorFile(art, "home--photos", "../../etc/passwd.txt", "u1", "Alice\u202e", []byte("hello"), 16, now)
	require.NoError(t, err)
	assert.Equal(t, "home", f.Page)
	assert.Equal(t, ".._.._etc_passwd.txt", f.Name)
	assert.Equal(t, "Alice", f.CreatedByName)
	assert.Equal(t, int64(5), f.Size)
	assert.Equal(t, "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824", f.SHA256)
	assert.Equal(t, now, f.CreatedAt)
	assert.False(t, f.Inline())

	_, err = domain.NewVisitorFile(art, "photos", "a.txt", "u1", "", bytes.Repeat([]byte("a"), 17), 16, now)
	assert.ErrorIs(t, err, domain.ErrVisitorFileTooLarge)
	_, err = domain.NewVisitorFile(art, "photos", "a.txt", "u1", "", nil, 16, now)
	assert.ErrorIs(t, err, domain.ErrEmptyVisitorFile)
	_, err = domain.NewVisitorFile(art, "../photos", "a.txt", "u1", "", []byte("a"), 16, now)
	assert.ErrorIs(t, err, domain.ErrInvalidBucket)
	_, err = domain.NewVisitorFile(art, "photos", "a.svg", "u1", "", []byte("<svg/>"), 16, now)
	assert.ErrorIs(t, err, domain.ErrUnsupportedFileType)
	f, err = domain.NewVisitorFile(art, "photos", "a.png", "u1", "", []byte("\x89PNG\r\n\x1a\n"), 0, now)
	require.NoError(t, err, "a zero cap means the default 10 MiB")
	assert.True(t, f.Inline())
}

func TestSanitizeVisitorFileName(t *testing.T) {
	cases := map[string]string{
		"report.pdf":                "report.pdf",
		"  spaced  ":                "spaced",
		"a/b\\c.txt":                "a_b_c.txt",
		"evil\u202egnp.exe":         "evilgnp.exe",
		"zero\u200bwidth\ufeff.txt": "zerowidth.txt",
		"tab\tnew\nline.txt":        "tabnewline.txt",
		"bad\xffutf8.txt":           "badutf8.txt",
		"":                          "file",
		"..":                        "file",
		"\u202e":                    "file",
		"été 2026.png":              "été 2026.png",
	}
	for in, want := range cases {
		assert.Equal(t, want, domain.SanitizeVisitorFileName(in), "%q", in)
	}
	long := strings.Repeat("é", 400) + ".jpeg"
	got := domain.SanitizeVisitorFileName(long)
	assert.Len(t, []rune(got), domain.MaxVisitorFileNameRunes)
	assert.True(t, strings.HasSuffix(got, ".jpeg"), "the extension survives truncation")
}

func TestValidateBucketAndBucketPage(t *testing.T) {
	for _, ok := range []string{"photos", "a", "home--photos", "A_b-9", strings.Repeat("a", 100)} {
		assert.NoError(t, domain.ValidateBucket(ok), ok)
	}
	for _, bad := range []string{"", "-photos", "_x", "a/b", "a b", "../x", "é", strings.Repeat("a", 101)} {
		assert.ErrorIs(t, domain.ValidateBucket(bad), domain.ErrInvalidBucket, bad)
	}
	assert.Equal(t, "home", domain.BucketPage("home--photos"))
	assert.Equal(t, "", domain.BucketPage("photos"))
	assert.Equal(t, "", domain.BucketPage("Bad_Slug--photos"))
}

func TestFileRulesValidate(t *testing.T) {
	assert.NoError(t, domain.FileRules{}.Validate())
	assert.NoError(t, domain.FileRules{Default: domain.FilePolicyReadOwn, Buckets: map[string]domain.FilePolicy{"photos": domain.FilePolicyOpen}}.Validate())
	assert.ErrorIs(t, domain.FileRules{Default: "public"}.Validate(), domain.ErrInvalidFileRules)
	assert.ErrorIs(t, domain.FileRules{Buckets: map[string]domain.FilePolicy{"photos": "everyone"}}.Validate(), domain.ErrInvalidFileRules)
	assert.ErrorIs(t, domain.FileRules{Buckets: map[string]domain.FilePolicy{"a/b": domain.FilePolicyOpen}}.Validate(), domain.ErrInvalidFileRules)
	many := map[string]domain.FilePolicy{}
	for i := range 65 {
		many[strings.Repeat("b", i+1)] = domain.FilePolicyOpen
	}
	assert.ErrorIs(t, domain.FileRules{Buckets: many}.Validate(), domain.ErrInvalidFileRules)
}

func TestFileRulesAccessMatrix(t *testing.T) {
	mine := domain.VisitorFile{CreatedBy: "u1"}
	theirs := domain.VisitorFile{CreatedBy: "u2"}
	type want struct{ upload, deleteMine, deleteTheirs, seeTheirs bool }
	cases := []struct {
		policy    domain.FilePolicy
		role      domain.Role
		principal domain.UserID
		want      want
	}{
		{domain.FilePolicyOpen, domain.RoleContribute, "u1", want{true, true, true, true}},
		{domain.FilePolicyOwnerWrite, domain.RoleContribute, "u1", want{true, true, false, true}},
		{domain.FilePolicyAppendOnly, domain.RoleContribute, "u1", want{true, false, false, true}},
		{domain.FilePolicyReadOwn, domain.RoleContribute, "u1", want{true, true, false, false}},
		{domain.FilePolicyEditorOnly, domain.RoleContribute, "u1", want{false, false, false, true}},
		{domain.FilePolicyOpen, domain.RoleRead, "u1", want{false, false, false, true}},
		{domain.FilePolicyReadOwn, domain.RoleRead, "u1", want{false, false, false, false}},
		{domain.FilePolicyOpen, domain.RoleContribute, "", want{false, false, false, true}},
		{domain.FilePolicyReadOwn, domain.RoleRead, "", want{false, false, false, false}},
		{domain.FilePolicyEditorOnly, domain.RoleEditor, "u1", want{true, true, true, true}},
		{domain.FilePolicyReadOwn, domain.RoleOwner, "u1", want{true, true, true, true}},
		{domain.FilePolicyReadOwn, domain.RoleEditor, "", want{false, false, false, false}},
	}
	for _, c := range cases {
		rules := domain.FileRules{Buckets: map[string]domain.FilePolicy{"b": c.policy}}
		a := rules.AccessFor("b", c.role, c.principal)
		got := want{a.Upload, a.CanDelete(mine), a.CanDelete(theirs), a.CanSee(theirs)}
		assert.Equal(t, c.want, got, "%s %s %q", c.policy, c.role, c.principal)
		if c.policy == domain.FilePolicyReadOwn && c.principal == "u1" {
			assert.True(t, a.CanSee(mine), "read_own always shows a user their own files")
		}
	}
	assert.Equal(t, domain.FilePolicyOwnerWrite, domain.FileRules{}.PolicyFor("x"), "owner_write is the default")
	assert.Equal(t, domain.FilePolicyAppendOnly, domain.FileRules{Default: domain.FilePolicyAppendOnly}.PolicyFor("x"))
}

func TestParseVisitorFileIDAndLimits(t *testing.T) {
	id, err := domain.ParseVisitorFileID("0B0C3F43-5A8E-4F2C-9D7E-1F2A3B4C5D6E")
	require.NoError(t, err)
	assert.Equal(t, "0b0c3f43-5a8e-4f2c-9d7e-1f2a3b4c5d6e", id)
	for _, bad := range []string{"", "x", "../0b0c3f43-5a8e-4f2c-9d7e-1f2a3b4c5d6e"} {
		_, err := domain.ParseVisitorFileID(bad)
		assert.ErrorIs(t, err, domain.ErrFileNotFound, bad)
	}
	assert.Equal(t, domain.VisitorFileDefaultLimit, domain.ClampVisitorFileLimit(0))
	assert.Equal(t, domain.VisitorFileMaxLimit, domain.ClampVisitorFileLimit(10_000))
	assert.Equal(t, 7, domain.ClampVisitorFileLimit(7))
}

func TestVisitorFilesPathIsReservedInBundles(t *testing.T) {
	for _, p := range []string{"_files/x.png", "_files", "_runtime/x.js"} {
		_, err := domain.NormalizeFilePath(p)
		assert.ErrorIs(t, err, domain.ErrInvalidFilePath, p)
	}
	_, err := domain.NormalizeFilePath("assets/_files/x.png")
	assert.NoError(t, err, "only the bundle root is reserved")
}

func TestArtefactUploadsSwitchAndFileRules(t *testing.T) {
	now := time.Now()
	a, err := domain.NewArtefact(domain.UserID(domain.NewID()), nil, "t", "", "index.html", false, 0, now)
	require.NoError(t, err)
	assert.False(t, a.UploadsEnabled(), "uploads are off by default")
	a.SetUploadsEnabled(true, now)
	assert.True(t, a.UploadsEnabled())
	require.NoError(t, a.SetFileRules(domain.FileRules{Buckets: map[string]domain.FilePolicy{"photos": domain.FilePolicyReadOwn}}, now))
	assert.Equal(t, domain.FilePolicyReadOwn, a.FileRules().PolicyFor("photos"))
	assert.ErrorIs(t, a.SetFileRules(domain.FileRules{Default: "nope"}, now), domain.ErrInvalidFileRules)
	assert.Equal(t, int64(5<<20), a.DataQuotaBytes(5<<20), "without a DocumentDB quota the default applies")
	withDB, err := domain.NewArtefact(domain.UserID(domain.NewID()), nil, "t", "", "index.html", true, 1<<20, now)
	require.NoError(t, err)
	assert.Equal(t, int64(1<<20), withDB.DataQuotaBytes(5<<20), "the DocumentDB quota is the data quota")
}
