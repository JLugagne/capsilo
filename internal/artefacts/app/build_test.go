package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/bundler/bundlertest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore/filestoretest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/originrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo/sharerepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow/uowtest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type buildFixture struct {
	app     *app.App
	art     *domain.Artefact
	owner   *domain.Actor
	bundler *bundlertest.MockBundler
	stored  map[domain.VersionID][]domain.ArtefactFile
	current domain.VersionID
	shares  []*domain.Share
}

func newBuildFixture(t *testing.T, limits domain.FileLimits, existing []domain.ArtefactFile) *buildFixture {
	t.Helper()
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	ownerID := domain.UserID(domain.NewID())
	fx := &buildFixture{
		owner:   &domain.Actor{UserID: ownerID},
		bundler: &bundlertest.MockBundler{},
		stored:  map[domain.VersionID][]domain.ArtefactFile{},
	}
	fx.art = domain.ReconstituteArtefact(domain.NewArtefactID(), ownerID, nil, "TSX", "", "index.html", 1, false, 0, domain.AccessNone, domain.AccessNone, 1, now, now)
	versions := map[int]*domain.ArtefactVersion{}
	v1 := domain.ReconstituteArtefactVersion(domain.VersionID(domain.NewID()), fx.art.ID(), 1, "init", ownerID, 1, len(existing), now)
	versions[1] = v1
	fx.stored[v1.ID()] = existing
	fx.current = v1.ID()

	artRepo := &artefactrepotest.MockArtefactRepository{
		FindByIDFn: func(context.Context, domain.ArtefactID) (*domain.Artefact, error) { return fx.art, nil },
		UpdateFn:   func(_ context.Context, updated *domain.Artefact) error { fx.art = updated; return nil },
		FindVersionFn: func(_ context.Context, _ domain.ArtefactID, num int) (*domain.ArtefactVersion, error) {
			if v, ok := versions[num]; ok {
				return v, nil
			}
			return nil, domain.ErrVersionNotFound
		},
		CreateVersionFn: func(_ context.Context, v *domain.ArtefactVersion) error {
			versions[v.VersionNum()] = v
			fx.current = v.ID()
			return nil
		},
	}
	files := &filestoretest.MockFileStore{
		ListVersionFilesFn: func(_ context.Context, vid domain.VersionID) ([]domain.ArtefactFile, error) {
			return fx.stored[vid], nil
		},
		PutVersionFilesFn: func(_ context.Context, vid domain.VersionID, f []domain.ArtefactFile) error {
			fx.stored[vid] = f
			return nil
		},
	}
	shares := &sharerepotest.MockShareRepository{
		ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return fx.shares, nil },
	}
	repos := &uowtest.MockRepositories{
		OriginsFn:   func() originrepo.OriginRepository { return acceptingOrigins() },
		ArtefactsFn: func() artefactrepo.ArtefactRepository { return artRepo },
		FilesFn:     func() filestore.FileStore { return files },
		SearchFn:    func() searchrepo.SearchRepository { return acceptingSearch() },
	}
	fx.app = app.New(app.Deps{
		Artefacts:  artRepo,
		Shares:     shares,
		Files:      files,
		Bundler:    fx.bundler,
		FileLimits: limits,
		UoW: &uowtest.MockUnitOfWork{DoFn: func(ctx context.Context, fn func(context.Context, uow.Repositories) error) error {
			return fn(ctx, repos)
		}},
		Now: func() time.Time { return now },
	})
	return fx
}

func file(p, content string) domain.ArtefactFile {
	return domain.ArtefactFile{Path: p, Content: []byte(content)}
}

func paths(files []domain.ArtefactFile) []string {
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out
}

func byPath(files []domain.ArtefactFile, p string) (domain.ArtefactFile, bool) {
	for _, f := range files {
		if f.Path == p {
			return f, true
		}
	}
	return domain.ArtefactFile{}, false
}

func errCode(t *testing.T, err error) string {
	t.Helper()
	var derr *domain.Error
	require.True(t, errors.As(err, &derr), err)
	return derr.Code
}

func TestPublishBuildsTSXIntoReadOnlyDerivedFiles(t *testing.T) {
	fx := newBuildFixture(t, domain.FileLimits{MaxVersionSizeBytes: 1 << 20}, []domain.ArtefactFile{file("index.html", "<p>v1</p>")})
	stale := file("app.js", domain.GeneratedBanner("app.tsx")+"\nold build")
	fx.bundler.BuildFn = func(_ context.Context, files []domain.ArtefactFile, entries []string, maxOut int64) ([]domain.ArtefactFile, error) {
		assert.ElementsMatch(t, []string{"app.tsx", "index.html", "types.d.ts"}, paths(files), "stale build outputs never reach the bundler")
		assert.Equal(t, []string{"app.tsx"}, entries, "declaration files are not entries")
		assert.Equal(t, int64(1<<20), maxOut)
		return []domain.ArtefactFile{{Path: "app.js", MIMEType: "application/javascript", Content: []byte(domain.GeneratedBanner("app.tsx") + "\nnew build"), GeneratedFrom: "app.tsx"}}, nil
	}
	d, err := fx.app.PublishVersion(context.Background(), fx.owner, fx.art.ID(), artefactuc.UpdateFilesInput{
		Files: []domain.ArtefactFile{file("index.html", `<script type="module" src="app.js"></script>`), file("app.tsx", "export const a = <p />;"), file("types.d.ts", "declare const x: number;"), stale},
	})
	require.NoError(t, err)
	out, ok := byPath(d.Files, "app.js")
	require.True(t, ok)
	assert.Equal(t, "app.tsx", out.GeneratedFrom)
	assert.Contains(t, string(out.Content), "new build")
	src, ok := byPath(d.Files, "app.tsx")
	require.True(t, ok, "sources are kept")
	assert.Equal(t, "text/tsx", src.MIMEType)
	assert.Empty(t, src.GeneratedFrom)
	stored, ok := byPath(fx.stored[fx.current], "app.js")
	require.True(t, ok)
	assert.Equal(t, "app.tsx", stored.GeneratedFrom, "the derived flag is persisted")
}

func TestPublishRejectsAnAuthoredFileAtTheBuildOutputPath(t *testing.T) {
	fx := newBuildFixture(t, domain.FileLimits{}, []domain.ArtefactFile{file("index.html", "<p>v1</p>")})
	_, err := fx.app.PublishVersion(context.Background(), fx.owner, fx.art.ID(), artefactuc.UpdateFilesInput{
		Files: []domain.ArtefactFile{file("index.html", "<p>x</p>"), file("app.tsx", "export {}"), file("app.js", "console.log('mine')")},
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrValidation)
	assert.Equal(t, "BUILD_OUTPUT_CONFLICT", errCode(t, err))

	_, err = fx.app.PublishVersion(context.Background(), fx.owner, fx.art.ID(), artefactuc.UpdateFilesInput{
		Files: []domain.ArtefactFile{file("index.html", "<p>x</p>"), file("app.tsx", "export {}"), file("app.ts", "export {}")},
	})
	assert.Equal(t, "BUILD_OUTPUT_CONFLICT", errCode(t, err), "two sources cannot share an output")
}

func TestPatchPublishRebuildsAndDropsOrphanedOutputs(t *testing.T) {
	existing := []domain.ArtefactFile{
		file("index.html", "<p>v1</p>"),
		file("app.tsx", "export const v = 1;"),
		{Path: "app.js", Content: []byte("// built"), GeneratedFrom: "app.tsx"},
	}
	fx := newBuildFixture(t, domain.FileLimits{}, existing)
	calls := 0
	fx.bundler.BuildFn = func(_ context.Context, files []domain.ArtefactFile, entries []string, _ int64) ([]domain.ArtefactFile, error) {
		calls++
		assert.NotContains(t, paths(files), "app.js")
		return []domain.ArtefactFile{{Path: "app.js", Content: []byte("// rebuilt"), GeneratedFrom: "app.tsx"}}, nil
	}
	d, err := fx.app.PublishVersion(context.Background(), fx.owner, fx.art.ID(), artefactuc.UpdateFilesInput{
		Mode: "patch", Files: []domain.ArtefactFile{file("app.tsx", "export const v = 2;")},
	})
	require.NoError(t, err)
	assert.Equal(t, 1, calls)
	out, _ := byPath(d.Files, "app.js")
	assert.Equal(t, "// rebuilt", string(out.Content))

	d, err = fx.app.PublishVersion(context.Background(), fx.owner, fx.art.ID(), artefactuc.UpdateFilesInput{
		Mode: "patch", DeletePaths: []string{"app.tsx"},
	})
	require.NoError(t, err)
	assert.Equal(t, 1, calls, "no source left, no build")
	assert.Equal(t, []string{"index.html"}, paths(d.Files), "derived files disappear with their source")
}

func TestPublishBuildFailureStoresNothing(t *testing.T) {
	fx := newBuildFixture(t, domain.FileLimits{}, []domain.ArtefactFile{file("index.html", "<p>v1</p>")})
	before := fx.current
	fx.bundler.BuildFn = func(context.Context, []domain.ArtefactFile, []string, int64) ([]domain.ArtefactFile, error) {
		return nil, domain.NewBuildError("app.tsx:1:15: absolute import \"/etc/passwd\" is not allowed")
	}
	_, err := fx.app.PublishVersion(context.Background(), fx.owner, fx.art.ID(), artefactuc.UpdateFilesInput{
		Files: []domain.ArtefactFile{file("index.html", "<p>x</p>"), file("app.tsx", "import p from '/etc/passwd'")},
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, domain.ErrValidation)
	assert.Equal(t, "BUILD_FAILED", errCode(t, err))
	assert.Contains(t, err.Error(), "app.tsx:1:15")
	assert.Equal(t, before, fx.current, "no version is created")
}

func TestPublishAppliesSizeLimitsBeforeAndAfterTheBuild(t *testing.T) {
	fx := newBuildFixture(t, domain.FileLimits{MaxFileSizeBytes: 64, MaxVersionSizeBytes: 128}, []domain.ArtefactFile{file("index.html", "<p>v1</p>")})
	_, err := fx.app.PublishVersion(context.Background(), fx.owner, fx.art.ID(), artefactuc.UpdateFilesInput{
		Files: []domain.ArtefactFile{file("app.tsx", strings.Repeat("x", 65))},
	})
	assert.ErrorIs(t, err, domain.ErrFileTooLarge, "the bundler is never called on oversized input")

	fx.bundler.BuildFn = func(context.Context, []domain.ArtefactFile, []string, int64) ([]domain.ArtefactFile, error) {
		return []domain.ArtefactFile{{Path: "app.js", Content: []byte(strings.Repeat("y", 60)), GeneratedFrom: "app.tsx"}}, nil
	}
	_, err = fx.app.PublishVersion(context.Background(), fx.owner, fx.art.ID(), artefactuc.UpdateFilesInput{
		Files: []domain.ArtefactFile{file("app.tsx", strings.Repeat("x", 60)), file("b.css", strings.Repeat("z", 20))},
	})
	assert.ErrorIs(t, err, domain.ErrVersionTooLarge, "derived files count against the version limit")
}

func TestCreateArtefactBuildsTSX(t *testing.T) {
	fx := newBuildFixture(t, domain.FileLimits{}, nil)
	_, err := fx.app.CreateArtefact(context.Background(), fx.owner, artefactuc.CreateArtefactInput{
		Title: "x", Files: []domain.ArtefactFile{file("index.html", "<p>x</p>"), file("app.jsx", "export {}"), file("app.js", "mine")},
	})
	assert.Equal(t, "BUILD_OUTPUT_CONFLICT", errCode(t, err), "creation runs the same build as publish")
}
