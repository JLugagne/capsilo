package domain_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildSourcesAndOutputs(t *testing.T) {
	for p, want := range map[string]bool{
		"app.tsx": true, "a/b.ts": true, "c.jsx": true, "UP.TSX": true,
		"types.d.ts": false, "app.js": false, "x.mjs": false, "index.html": false, "ts": false,
	} {
		assert.Equal(t, want, domain.IsBuildSource(p), p)
	}
	assert.Equal(t, "src/app.js", domain.BuildOutputPath("src/app.tsx"))
	assert.Equal(t, "a.b.js", domain.BuildOutputPath("a.b.ts"))
}

func TestGeneratedBannerCannotBreakOutOfTheComment(t *testing.T) {
	b := domain.GeneratedBanner("a\nalert(1)// .tsx")
	assert.NotContains(t, b, "\n")
	assert.NotContains(t, b, " ")
	assert.True(t, strings.HasPrefix(b, "// "))
}

func buildCode(t *testing.T, err error) string {
	t.Helper()
	var derr *domain.Error
	require.True(t, errors.As(err, &derr), err)
	return derr.Code
}

func TestPrepareBuildDropsOnlyStaleOutputs(t *testing.T) {
	files := []domain.ArtefactFile{
		{Path: "app.tsx", Content: []byte("x")},
		{Path: "app.js", Content: []byte(domain.GeneratedBanner("app.tsx") + "\nold")},
		{Path: "gone.js", Content: []byte(domain.GeneratedBanner("gone.tsx") + "\nold")},
		{Path: "flagged.js", Content: []byte("x"), GeneratedFrom: "flagged.tsx"},
		{Path: "copy.js", Content: []byte(domain.GeneratedBanner("app.tsx") + "\ncopied by the user")},
		{Path: "mine.js", Content: []byte(domain.GeneratedBanner("mine.css") + "\n")},
		{Path: "index.html", Content: []byte("<p>")},
	}
	kept, entries, err := domain.PrepareBuild(files)
	require.NoError(t, err)
	var got []string
	for _, f := range kept {
		got = append(got, f.Path)
	}
	assert.Equal(t, []string{"app.tsx", "copy.js", "mine.js", "index.html"}, got,
		"a banner only marks a stale output at the output path of the source it names")
	assert.Equal(t, []string{"app.tsx"}, entries)
}

func TestPrepareBuildConflicts(t *testing.T) {
	_, _, err := domain.PrepareBuild([]domain.ArtefactFile{{Path: "a.tsx"}, {Path: "a.js", Content: []byte("mine")}})
	assert.Equal(t, "BUILD_OUTPUT_CONFLICT", buildCode(t, err))
	assert.ErrorIs(t, err, domain.ErrValidation)

	_, _, err = domain.PrepareBuild([]domain.ArtefactFile{{Path: "a.tsx"}, {Path: "a.jsx"}})
	assert.Equal(t, "BUILD_OUTPUT_CONFLICT", buildCode(t, err))

	many := make([]domain.ArtefactFile, 0, domain.MaxBuildEntries+1)
	for i := range domain.MaxBuildEntries + 1 {
		many = append(many, domain.ArtefactFile{Path: "f" + strconv.Itoa(i) + ".ts"})
	}
	_, _, err = domain.PrepareBuild(many)
	assert.ErrorIs(t, err, domain.ErrTooManyBuildEntries)
}

func TestValidateFilesAcceptsTypeScriptSources(t *testing.T) {
	out, err := domain.ValidateFiles([]domain.ArtefactFile{
		{Path: "a.ts", Content: []byte("1")}, {Path: "b.tsx", Content: []byte("1")}, {Path: "c.jsx", Content: []byte("1")},
	}, domain.FileLimits{})
	require.NoError(t, err)
	assert.Equal(t, "text/typescript", out[0].MIMEType)
	assert.Equal(t, "text/tsx", out[1].MIMEType)
	assert.Equal(t, "text/jsx", out[2].MIMEType)
}

func TestPrepareBuildCapsEachSource(t *testing.T) {
	big := make([]byte, domain.MaxBuildSourceBytes+1)
	for _, p := range []string{"app.tsx", "lib/a.ts", "c.jsx"} {
		_, _, err := domain.PrepareBuild([]domain.ArtefactFile{{Path: p, Content: big}})
		require.Error(t, err, p)
		assert.Equal(t, "BUILD_FAILED", buildCode(t, err))
		assert.ErrorIs(t, err, domain.ErrValidation)
		assert.Contains(t, err.Error(), p)
	}

	_, entries, err := domain.PrepareBuild([]domain.ArtefactFile{
		{Path: "app.tsx", Content: big[:domain.MaxBuildSourceBytes]},
		{Path: "vendor.js", Content: big},
		{Path: "types.d.ts", Content: big},
	})
	require.NoError(t, err, "the cap only applies to the sources the build compiles as entries")
	assert.Equal(t, []string{"app.tsx"}, entries)
}
