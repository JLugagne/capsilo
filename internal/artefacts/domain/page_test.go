package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizePageSlug(t *testing.T) {
	for _, ok := range []string{"a", "design-b", "  V2 ", strings.Repeat("a", 32)} {
		_, err := domain.NormalizePageSlug(ok)
		assert.NoError(t, err, ok)
	}
	for _, bad := range []string{"", "-a", "a-", "a--b", "a_b", "a/b", "..", strings.Repeat("a", 33), "é"} {
		_, err := domain.NormalizePageSlug(bad)
		assert.ErrorIs(t, err, domain.ErrInvalidPage, bad)
	}
}

func TestSlugifyAndUniquePageSlug(t *testing.T) {
	assert.Equal(t, "design-b", domain.SlugifyPageTitle("  Design B!! "))
	assert.Equal(t, "page", domain.SlugifyPageTitle("???"))
	assert.LessOrEqual(t, len(domain.SlugifyPageTitle(strings.Repeat("ab ", 40))), 32)
	pages := []domain.Page{{Slug: "a"}, {Slug: "a-2"}}
	assert.Equal(t, "a-3", domain.UniquePageSlug(pages, "a"))
	assert.Equal(t, "b", domain.UniquePageSlug(pages, "b"))
	long := strings.Repeat("x", 32)
	got := domain.UniquePageSlug([]domain.Page{{Slug: long}}, long)
	_, err := domain.NormalizePageSlug(got)
	assert.NoError(t, err, got)
}

func TestResolvePages(t *testing.T) {
	now := time.Now()
	art := domain.ReconstituteArtefact(domain.NewArtefactID(), domain.UserID(domain.NewID()), nil, "T", "", "app.html", 1, false, 0, domain.AccessNone, domain.AccessNone, 1, now, now)
	implicit := domain.ResolvePages(art, nil)
	require.Len(t, implicit, 1)
	assert.Equal(t, domain.Page{Slug: "main", Title: "T", Kind: domain.KindCode, EntryFile: "app.html"}, implicit[0])

	stored := []domain.Page{{Slug: "home", Title: "Home", Kind: domain.KindDocument, EntryFile: "stale.html"}, {Slug: "b", Title: "B", Kind: domain.KindCode, Dir: "pages/b", EntryFile: "index.html"}}
	resolved := domain.ResolvePages(art, stored)
	assert.Equal(t, "app.html", resolved[0].EntryFile, "the root page follows the artefact entry file")
	assert.Equal(t, domain.KindCode, resolved[0].Kind)
	assert.Equal(t, "stale.html", stored[0].EntryFile, "the stored manifest is not mutated")
	assert.Equal(t, "pages/b/index.html", resolved[1].EntryPath())
	assert.Equal(t, "b--", resolved[1].DataPrefix())
	assert.Empty(t, resolved[0].DataPrefix())
}

func TestPageForPathAndDir(t *testing.T) {
	pages := []domain.Page{{Slug: "main"}, {Slug: "b", Dir: "pages/b"}}
	p, ok := domain.PageForPath(pages, "pages/b/app.js")
	assert.True(t, ok)
	assert.Equal(t, "b", p.Slug)
	p, ok = domain.PageForPath(pages, "pages/bb/app.js")
	assert.True(t, ok)
	assert.Equal(t, "main", p.Slug, "a sibling directory with a longer name is not the page")
	_, ok = domain.PageForPath(pages[1:], "shared.css")
	assert.False(t, ok, "without root page, files outside pages are shared")
	_, ok = domain.PageForDir(pages, "pages/b")
	assert.True(t, ok)
	_, ok = domain.PageForDir(pages, "")
	assert.False(t, ok, "the root page has no directory to match")
}

func TestValidatePages(t *testing.T) {
	files := []domain.ArtefactFile{{Path: "index.html"}, {Path: "pages/b/index.html"}}
	b := domain.Page{Slug: "b", Title: "B", Kind: domain.KindCode, Dir: "pages/b", EntryFile: "index.html"}
	root := domain.Page{Slug: "main", Title: "Main", EntryFile: "index.html"}
	require.NoError(t, domain.ValidatePages([]domain.Page{root, b}, files))

	assert.ErrorIs(t, domain.ValidatePages([]domain.Page{b, b}, files), domain.ErrPageExists)
	assert.ErrorIs(t, domain.ValidatePages([]domain.Page{root, {Slug: "x", Title: "X"}}, files), domain.ErrInvalidPage, "two root pages")
	wrongDir := b
	wrongDir.Dir = "pages/c"
	assert.ErrorIs(t, domain.ValidatePages([]domain.Page{wrongDir}, files), domain.ErrInvalidPage)
	missing := b
	missing.EntryFile = "missing.html"
	assert.ErrorIs(t, domain.ValidatePages([]domain.Page{missing}, files), domain.ErrPageEntryMissing)
	noTitle := b
	noTitle.Title = " "
	assert.ErrorIs(t, domain.ValidatePages([]domain.Page{noTitle}, files), domain.ErrInvalidPage)
	many := make([]domain.Page, domain.MaxPages+1)
	assert.ErrorIs(t, domain.ValidatePages(many, files), domain.ErrTooManyPages)
}

func TestNewPage(t *testing.T) {
	p, err := domain.NewPage("Board", " Sprint ", "", "", "kanban")
	require.NoError(t, err)
	assert.Equal(t, domain.Page{Slug: "board", Title: "Sprint", Kind: domain.KindCode, Dir: "pages/board", EntryFile: "index.html", Template: "kanban"}, p)
	_, err = domain.NewPage("ok", "T", "video", "", "")
	assert.ErrorIs(t, err, domain.ErrInvalidKind)
	_, err = domain.NewPage("ok", "T", "", "../x.html", "")
	assert.ErrorIs(t, err, domain.ErrInvalidFilePath)
}

func TestMergePageRules(t *testing.T) {
	files := []domain.ArtefactFile{
		{Path: "artefact.json", Content: []byte(`{"docdb":{"rules":{"default":"open","collections":{"votes":"append_only"}}}}`)},
		{Path: "pages/k/artefact.json", Content: []byte(`{"docdb":{"rules":{"default":"editor_only","collections":{"cards":"open"}}}}`)},
	}
	pages := []domain.Page{{Slug: "main"}, {Slug: "k", Dir: "pages/k"}}
	rules, found, err := domain.MergePageRules(pages, files)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, "open", rules.Default, "the root default wins")
	assert.Equal(t, map[string]string{"votes": "append_only", "k--cards": "open"}, rules.Collections)

	rules, found, err = domain.MergePageRules(pages[1:], files)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, "open", rules.Default, "the root manifest still applies without a root page")

	_, found, err = domain.MergePageRules(nil, nil)
	require.NoError(t, err)
	assert.False(t, found)

	_, _, err = domain.MergePageRules(pages, []domain.ArtefactFile{{Path: "pages/k/artefact.json", Content: []byte(`{"nope":1}`)}})
	assert.ErrorIs(t, err, domain.ErrInvalidManifest)
}

func TestEnsurePagesRenderedFiles(t *testing.T) {
	doc := domain.Page{Slug: "d", Title: "Doc", Kind: domain.KindDocument, Dir: "pages/d", EntryFile: "index.html"}
	code := domain.Page{Slug: "c", Title: "Code", Kind: domain.KindCode, Dir: "pages/c", EntryFile: "index.html"}
	files := []domain.ArtefactFile{
		{Path: "pages/d/document.html", Content: []byte("<p>hi</p>")},
		{Path: "pages/d/index.html", Content: []byte("stale")},
		{Path: "pages/c/index.html", Content: []byte("code")},
	}
	out := domain.EnsurePagesRenderedFiles([]domain.Page{doc, code}, files, func(string) bool { return false })
	byPath := map[string]string{}
	for _, f := range out {
		byPath[f.Path] = string(f.Content)
	}
	assert.Contains(t, byPath["pages/d/index.html"], "<p>hi</p>")
	assert.Equal(t, "code", byPath["pages/c/index.html"])
	assert.Len(t, out, 3)

	kept := domain.EnsurePagesRenderedFiles([]domain.Page{doc}, files, func(p string) bool { return p == "pages/d/index.html" })
	assert.Equal(t, files, kept, "an explicit index.html is kept")
}

func TestCommentPage(t *testing.T) {
	c, err := domain.NewComment(domain.NewArtefactID(), domain.UserID(domain.NewID()), "a@b.c", "A", "body", "", nil, time.Now())
	require.NoError(t, err)
	require.NoError(t, c.SetPage("Deck"))
	assert.Equal(t, "deck", c.Page())
	assert.ErrorIs(t, c.SetPage("bad slug"), domain.ErrInvalidPage)
	r, err := domain.NewReply(c, domain.UserID(domain.NewID()), "x@y.z", "X", "reply", time.Now())
	require.NoError(t, err)
	assert.Equal(t, "deck", r.Page(), "replies inherit the page of their thread")
}

func TestMergePageFileRules(t *testing.T) {
	files := []domain.ArtefactFile{
		{Path: "artefact.json", Content: []byte(`{"files":{"photos":"read_own"}}`)},
		{Path: "pages/k/artefact.json", Content: []byte(`{"docdb":{"rules":{"collections":{"cards":"open"}}},"files":{"uploads":"append_only"}}`)},
	}
	pages := []domain.Page{{Slug: "main"}, {Slug: "k", Dir: "pages/k"}}
	rules, found, err := domain.MergePageFileRules(pages, files)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, map[string]domain.FilePolicy{"photos": domain.FilePolicyReadOwn, "k--uploads": domain.FilePolicyAppendOnly}, rules)

	_, found, err = domain.MergePageFileRules(pages, nil)
	require.NoError(t, err)
	assert.False(t, found)
	_, found, err = domain.MergePageFileRules(pages, []domain.ArtefactFile{{Path: "artefact.json", Content: []byte(`{"docdb":{"rules":{"default":"open"}}}`)}})
	require.NoError(t, err)
	assert.False(t, found, "a manifest without files keeps the current bucket rules")
}
