package templatefs_test

import (
	"testing"
	"testing/fstest"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/templatefs"
	"github.com/JLugagne/capsilo/templates"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadSortsByOrderAndReadsNestedFiles(t *testing.T) {
	fsys := fstest.MapFS{
		"embed.go":             {Data: []byte("package templates")},
		"b/manifest.json":      {Data: []byte(`{"label":"B","description":"d","order":2,"entry_file":"index.html"}`)},
		"b/index.html":         {Data: []byte("<h1>{{title}}</h1>")},
		"a/manifest.json":      {Data: []byte(`{"label":"A","description":"d","order":1,"entry_file":"index.html","db_enabled":true,"kind":"document"}`)},
		"a/index.html":         {Data: []byte("x")},
		"a/assets/css/app.css": {Data: []byte("a{}")},
	}
	cat, err := templatefs.Load(fsys)
	require.NoError(t, err)

	list := cat.List()
	require.Len(t, list, 2)
	assert.Equal(t, "a", list[0].Key)
	assert.True(t, list[0].DBEnabled)
	assert.Equal(t, domain.KindDocument, list[0].Kind)
	assert.Equal(t, domain.KindCode, list[1].Kind, "kind defaults to code")
	var paths []string
	for _, f := range list[0].Files {
		paths = append(paths, f.Path)
	}
	assert.ElementsMatch(t, []string{"index.html", "assets/css/app.css"}, paths)

	got, err := cat.Get("b")
	require.NoError(t, err)
	assert.Equal(t, "B", got.Label)
	_, err = cat.Get("nope")
	assert.ErrorIs(t, err, domain.ErrTemplateNotFound)
}

func TestLoadRejectsBrokenTemplates(t *testing.T) {
	cases := map[string]fstest.MapFS{
		"unknown manifest field": {"a/manifest.json": {Data: []byte(`{"label":"A","oops":1}`)}, "a/index.html": {Data: []byte("x")}},
		"missing entry file":     {"a/manifest.json": {Data: []byte(`{"label":"A","entry_file":"main.html"}`)}, "a/index.html": {Data: []byte("x")}},
		"bad key":                {"A B/manifest.json": {Data: []byte(`{"label":"A"}`)}, "A B/index.html": {Data: []byte("x")}},
		"missing label":          {"a/manifest.json": {Data: []byte(`{}`)}, "a/index.html": {Data: []byte("x")}},
	}
	for name, fsys := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := templatefs.Load(fsys)
			assert.Error(t, err)
		})
	}
}

func TestEmbeddedCatalogue(t *testing.T) {
	cat, err := templatefs.Load(templates.FS)
	require.NoError(t, err)
	var keys []string
	for _, tpl := range cat.List() {
		keys = append(keys, tpl.Key)
		_, err := domain.ValidateFiles(tpl.Render("A title"), domain.FileLimits{})
		require.NoError(t, err, "template %s must produce valid files", tpl.Key)
	}
	assert.Equal(t, []string{"whiteboard", "presentation", "document", "motion", "app-db", "kanban", "poll", "retro", "availability", "okr", "mindmap", "csv", "sheet", "calculator", "openapi", "notebook", "status", "postmortem", "adr", "roadmap", "scrolly", "quiz", "tutorial", "review", "blank"}, keys)

	wb, err := cat.Get("whiteboard")
	require.NoError(t, err)
	assert.False(t, wb.DBEnabled, "the whiteboard is a shared Yjs document, not DocumentDB")
	var board string
	for _, f := range wb.Render("Board") {
		if f.Path == "board.js" {
			board = string(f.Content)
		}
	}
	assert.Contains(t, board, "__artefact.yjs('board')")
}

func TestEmbeddedTemplatesAreHardened(t *testing.T) {
	cat, err := templatefs.Load(templates.FS)
	require.NoError(t, err)
	banned := []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "eval(", "new Function", "https://", "http://cdn", "<iframe"}
	for _, key := range []string{"kanban", "poll", "retro", "availability", "okr", "mindmap", "csv", "sheet", "calculator", "openapi", "notebook", "status", "postmortem", "adr", "roadmap", "scrolly", "quiz", "tutorial", "review"} {
		tpl, err := cat.Get(key)
		require.NoError(t, err)
		for _, f := range tpl.Render("Hardened") {
			text := string(f.Content)
			for _, b := range banned {
				assert.NotContains(t, text, b, "%s/%s must not contain %q", tpl.Key, f.Path, b)
			}
		}
	}
}

func TestCollaborativeTemplatesDeclareDocDBRules(t *testing.T) {
	cat, err := templatefs.Load(templates.FS)
	require.NoError(t, err)
	for _, key := range []string{"kanban", "poll", "retro", "availability", "okr", "sheet", "openapi", "notebook", "status", "postmortem", "adr", "roadmap", "scrolly", "quiz", "tutorial", "review"} {
		tpl, err := cat.Get(key)
		require.NoError(t, err)
		assert.True(t, tpl.DBEnabled, key)
		m, found, err := domain.FindManifest(tpl.Render("T"))
		require.NoError(t, err, key)
		require.True(t, found, key)
		require.NotNil(t, m.DocDB, key)
		assert.NotEmpty(t, m.DocDB.Rules.Collections, key)
	}
	for _, key := range []string{"mindmap", "csv", "calculator"} {
		tpl, err := cat.Get(key)
		require.NoError(t, err)
		assert.False(t, tpl.DBEnabled, key)
	}
}
