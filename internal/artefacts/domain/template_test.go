package domain_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTemplateRenderEscapesTheTitlePerContext(t *testing.T) {
	tpl := domain.Template{
		Key: "demo",
		Files: []domain.ArtefactFile{
			{Path: "index.html", Content: []byte("<title>{{title}}</title><h1>{{title}}</h1>")},
			{Path: "scene.js", Content: []byte("const T = {{title_json}};")},
			{Path: "logo.png", Content: []byte{0x89, 'P', 'N', 'G', '{', '{'}},
		},
	}
	title := `Q4 <b>"R&D"</b> \ </script>`

	files := tpl.Render(title)
	require.Len(t, files, 3)
	assert.Equal(t, `<title>Q4 &lt;b&gt;&#34;R&amp;D&#34;&lt;/b&gt; \ &lt;/script&gt;</title><h1>Q4 &lt;b&gt;&#34;R&amp;D&#34;&lt;/b&gt; \ &lt;/script&gt;</h1>`, string(files[0].Content))
	js := strings.TrimSuffix(strings.TrimPrefix(string(files[1].Content), "const T = "), ";")
	var decoded string
	require.NoError(t, json.Unmarshal([]byte(js), &decoded))
	assert.Equal(t, title, decoded, "{{title_json}} is a JSON string literal")
	assert.NotContains(t, js, "</script>")
	assert.Equal(t, []byte{0x89, 'P', 'N', 'G', '{', '{'}, files[2].Content, "binary files are copied verbatim")
	assert.Equal(t, "<title>{{title}}</title><h1>{{title}}</h1>", string(tpl.Files[0].Content), "rendering never mutates the template")
}

func TestTemplateVisibility(t *testing.T) {
	member := &domain.Actor{UserID: "u1", Groups: []string{"design"}}
	outsider := &domain.Actor{UserID: "u2", Groups: []string{"sales"}}
	cases := map[string]struct {
		tpl      domain.Template
		member   bool
		outsider bool
	}{
		"builtin":       {domain.Template{Key: "b"}, true, true},
		"admin":         {domain.Template{Key: "a", Scope: domain.TemplateScopeAdmin}, true, true},
		"org":           {domain.Template{Key: "u-o", Scope: domain.TemplateScopeOrg}, true, true},
		"group":         {domain.Template{Key: "u-g", Scope: domain.TemplateScopeGroup, GroupName: "design"}, true, false},
		"unnamed group": {domain.Template{Key: "u-x", Scope: domain.TemplateScopeGroup}, false, false},
		"unknown scope": {domain.Template{Key: "u-y", Scope: "public"}, false, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.member, tc.tpl.VisibleTo(member))
			assert.Equal(t, tc.outsider, tc.tpl.VisibleTo(outsider))
			assert.False(t, tc.tpl.VisibleTo(nil), "anonymous callers never see templates")
			assert.False(t, tc.tpl.VisibleTo(&domain.Actor{Groups: []string{"design"}}))
		})
	}
}

func TestNewUserTemplate(t *testing.T) {
	limits := domain.FileLimits{MaxFileSizeBytes: 1 << 10, MaxVersionSizeBytes: 4 << 10}
	actor := &domain.Actor{UserID: "u1", Groups: []string{"design"}}
	base := func() domain.Template {
		return domain.Template{
			Key: domain.NewUserTemplateKey(), Label: `<img src=x onerror=alert(1)>`, Kind: domain.KindCode,
			EntryFile: "index.html", Files: []domain.ArtefactFile{{Path: "index.html", Content: []byte("x")}},
		}
	}

	org := base()
	org.Scope = domain.TemplateScopeOrg
	got, err := domain.NewUserTemplate(org, actor, limits)
	require.NoError(t, err)
	assert.Equal(t, domain.TemplateScopeOrg, got.Scope)
	assert.Equal(t, `<img src=x onerror=alert(1)>`, got.Label, "labels are stored verbatim and rendered as text")

	grp := base()
	grp.Scope, grp.GroupName = domain.TemplateScopeGroup, " design "
	got, err = domain.NewUserTemplate(grp, actor, limits)
	require.NoError(t, err)
	assert.Equal(t, "design", got.GroupName)

	cases := map[string]struct {
		mutate func(*domain.Template)
		want   error
	}{
		"no scope":           {func(t *domain.Template) {}, domain.ErrInvalidTemplateScope},
		"admin scope":        {func(t *domain.Template) { t.Scope = domain.TemplateScopeAdmin }, domain.ErrInvalidTemplateScope},
		"org with group":     {func(t *domain.Template) { t.Scope, t.GroupName = domain.TemplateScopeOrg, "design" }, domain.ErrInvalidTemplateScope},
		"group without name": {func(t *domain.Template) { t.Scope = domain.TemplateScopeGroup }, domain.ErrInvalidTemplateScope},
		"foreign group":      {func(t *domain.Template) { t.Scope, t.GroupName = domain.TemplateScopeGroup, "sales" }, domain.ErrTemplateGroupNotMember},
		"chosen key":         {func(t *domain.Template) { t.Scope, t.Key = domain.TemplateScopeOrg, "kanban" }, domain.ErrInvalidTemplateKey},
		"empty label":        {func(t *domain.Template) { t.Scope, t.Label = domain.TemplateScopeOrg, " " }, domain.ErrInvalidTemplate},
		"too large":          {func(t *domain.Template) { t.Scope, t.Files[0].Content = domain.TemplateScopeOrg, make([]byte, 2<<10) }, domain.ErrFileTooLarge},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			tpl := base()
			tc.mutate(&tpl)
			_, err := domain.NewUserTemplate(tpl, actor, limits)
			assert.ErrorIs(t, err, tc.want)
		})
	}
}

func TestUserTemplateKeysAreRandomAndValid(t *testing.T) {
	seen := map[string]bool{}
	for range 100 {
		k := domain.NewUserTemplateKey()
		require.NoError(t, domain.ValidateTemplateKey(k))
		assert.True(t, strings.HasPrefix(k, domain.UserTemplateKeyPrefix))
		assert.Len(t, k, 14)
		assert.False(t, seen[k])
		seen[k] = true
	}
}

func TestTruncateRunes(t *testing.T) {
	assert.Equal(t, "héll", domain.TruncateRunes("  héllo ", 4))
	assert.Equal(t, "ab", domain.TruncateRunes("ab", 4))
}
