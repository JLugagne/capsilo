package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore/filestoretest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/versionpub"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/versionpub/versionpubtest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/originrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo/searchrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo/sharerepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow/uowtest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func acceptingSearch() searchrepo.SearchRepository {
	return &searchrepotest.MockSearchRepository{
		IndexFn:           func(context.Context, domain.ArtefactID, string) error { return nil },
		RefreshMetadataFn: func(context.Context, domain.ArtefactID) error { return nil },
	}
}

type searchFixture struct {
	app       *app.App
	art       *domain.Artefact
	owner     *domain.Actor
	search    *searchrepotest.MockSearchRepository
	indexed   map[domain.ArtefactID]string
	refreshed int
	indexErr  error
	published int
}

func newSearchFixture(t *testing.T) *searchFixture {
	t.Helper()
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	fx := &searchFixture{
		owner:   &domain.Actor{UserID: domain.UserID(domain.NewID())},
		indexed: map[domain.ArtefactID]string{},
	}
	fx.art = domain.ReconstituteArtefact(domain.NewArtefactID(), fx.owner.UserID, nil, "Roadmap", "Q3 plan", "index.html", 1, false, 0, domain.AccessNone, domain.AccessNone, 1, now, now)
	v1 := domain.ReconstituteArtefactVersion(domain.VersionID(domain.NewID()), fx.art.ID(), 1, "init", fx.owner.UserID, 5, 1, now)
	repo := &artefactrepotest.MockArtefactRepository{
		FindByIDFn: func(context.Context, domain.ArtefactID) (*domain.Artefact, error) { return fx.art, nil },
		UpdateFn:   func(_ context.Context, a *domain.Artefact) error { fx.art = a; return nil },
		FindVersionFn: func(context.Context, domain.ArtefactID, int) (*domain.ArtefactVersion, error) {
			return v1, nil
		},
		CreateVersionFn: func(context.Context, *domain.ArtefactVersion) error { return nil },
	}
	files := &filestoretest.MockFileStore{
		ListVersionFilesFn: func(context.Context, domain.VersionID) ([]domain.ArtefactFile, error) {
			return []domain.ArtefactFile{{Path: "index.html", MIMEType: "text/html", Content: []byte("<p>old</p>")}}, nil
		},
		PutVersionFilesFn: func(context.Context, domain.VersionID, []domain.ArtefactFile) error { return nil },
	}
	fx.search = &searchrepotest.MockSearchRepository{
		IndexFn: func(_ context.Context, id domain.ArtefactID, content string) error {
			if fx.indexErr != nil {
				return fx.indexErr
			}
			fx.indexed[id] = content
			return nil
		},
		RefreshMetadataFn: func(_ context.Context, id domain.ArtefactID) error {
			require.Equal(t, fx.art.ID(), id)
			fx.refreshed++
			return nil
		},
	}
	fx.app = app.New(app.Deps{
		Artefacts: repo,
		Shares: &sharerepotest.MockShareRepository{
			ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return nil, nil },
		},
		Files:  files,
		Search: fx.search,
		UoW: &uowtest.MockUnitOfWork{
			DoFn: func(ctx context.Context, fn func(context.Context, uow.Repositories) error) error {
				return fn(ctx, &uowtest.MockRepositories{
					OriginsFn:   func() originrepo.OriginRepository { return acceptingOrigins() },
					ArtefactsFn: func() artefactrepo.ArtefactRepository { return repo },
					FilesFn:     func() filestore.FileStore { return files },
					SearchFn:    func() searchrepo.SearchRepository { return fx.search },
				})
			},
		},
		Publisher: &versionpubtest.MockPublisher{
			PublishVersionFn: func(context.Context, versionpub.VersionEvent) error { fx.published++; return nil },
		},
		Now: func() time.Time { return now },
	})
	return fx
}

func TestPublishIndexesTheNewVersionInTheSameUnitOfWork(t *testing.T) {
	fx := newSearchFixture(t)

	_, err := fx.app.PublishVersion(context.Background(), fx.owner, fx.art.ID(), artefactuc.UpdateFilesInput{
		Mode: "replace",
		Files: []domain.ArtefactFile{
			{Path: "index.html", Content: []byte(`<h1>Quarterly <b>pipeline</b></h1><img src=x onerror="alert(1)">`)},
			{Path: "data.csv", Content: []byte("region,revenue\nnorth,12")},
			{Path: "logo.png", Content: []byte("\x89PNG\r\n\x1a\nbinary-secret")},
		},
	})
	require.NoError(t, err)

	text := fx.indexed[fx.art.ID()]
	assert.Contains(t, text, "Quarterly")
	assert.Contains(t, text, "pipeline")
	assert.Contains(t, text, "north,12")
	assert.NotContains(t, text, "<h1>", "markup is reduced to its text")
	assert.NotContains(t, text, "onerror", "attributes are not indexed")
	assert.NotContains(t, text, "binary-secret", "binaries are never indexed")
	assert.Equal(t, 1, fx.published)
}

func TestPublishFailsWhenTheIndexCannotBeUpdated(t *testing.T) {
	fx := newSearchFixture(t)
	fx.indexErr = errors.New("index down")

	_, err := fx.app.PublishVersion(context.Background(), fx.owner, fx.art.ID(), artefactuc.UpdateFilesInput{
		Files: []domain.ArtefactFile{{Path: "index.html", Content: []byte("<p>new</p>")}},
	})
	require.ErrorIs(t, err, fx.indexErr, "the version and its index entry commit together or not at all")
	assert.Zero(t, fx.published, "no live reload for a rolled back version")
}

func TestMetadataUpdateRefreshesTheIndexOnlyWhenTitleOrDescriptionChange(t *testing.T) {
	fx := newSearchFixture(t)
	ctx := context.Background()
	allow := true

	_, err := fx.app.UpdateArtefactMetadata(ctx, fx.owner, fx.art.ID(), artefactuc.UpdateMetadataInput{AllowRemix: &allow})
	require.NoError(t, err)
	assert.Zero(t, fx.refreshed)

	_, err = fx.app.UpdateArtefactMetadata(ctx, fx.owner, fx.art.ID(), artefactuc.UpdateMetadataInput{Title: "Roadmap 2027"})
	require.NoError(t, err)
	assert.Equal(t, 1, fx.refreshed)

	desc := "New plan"
	_, err = fx.app.UpdateArtefactMetadata(ctx, fx.owner, fx.art.ID(), artefactuc.UpdateMetadataInput{Description: &desc})
	require.NoError(t, err)
	assert.Equal(t, 2, fx.refreshed)
}

func TestSearchRejectsInvalidInputBeforeQuerying(t *testing.T) {
	fx := newSearchFixture(t)
	fx.search.SearchFn = nil
	ctx := context.Background()

	for _, q := range []string{"", " ", "a", " é ", strings.Repeat("x", domain.SearchQueryMaxRunes+1)} {
		_, err := fx.app.SearchArtefacts(ctx, fx.owner, artefactuc.SearchInput{Query: q})
		assert.ErrorIs(t, err, domain.ErrInvalidSearchQuery, "query %q", q)
		assert.ErrorIs(t, err, domain.ErrValidation)
	}
	for _, c := range []string{"nope", domain.EncodeSearchCursor(domain.SearchMaxOffset + 1), "b-1"} {
		_, err := fx.app.SearchArtefacts(ctx, fx.owner, artefactuc.SearchInput{Query: "plan", Cursor: c})
		assert.ErrorIs(t, err, domain.ErrInvalidSearchCursor, "cursor %q", c)
	}
	_, err := fx.app.SearchArtefacts(ctx, nil, artefactuc.SearchInput{Query: "plan"})
	assert.ErrorIs(t, err, domain.ErrActorRequired)
}

func TestSearchScopesToTheCallerAndReturnsTextSnippets(t *testing.T) {
	fx := newSearchFixture(t)
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	caller := &domain.Actor{UserID: domain.UserID(domain.NewID()), Groups: []string{"design"}}
	other := domain.UserID(domain.NewID())
	mk := func(owner domain.UserID, org domain.AccessLevel) *domain.Artefact {
		return domain.ReconstituteArtefact(domain.NewArtefactID(), owner, nil, "t", "", "index.html", 1, false, 0, domain.AccessNone, org, 1, now, now)
	}
	owned, shared, orgWide, noAccess, beyond := mk(caller.UserID, domain.AccessNone), mk(other, domain.AccessNone), mk(other, domain.AccessRead), mk(other, domain.AccessNone), mk(other, domain.AccessRead)

	var markers []string
	fx.search.SearchFn = func(_ context.Context, q searchrepo.Query) ([]searchrepo.Hit, error) {
		assert.Equal(t, "roadmap plan", q.Text)
		assert.Equal(t, caller.UserID, q.UserID)
		assert.Equal(t, []string{"design"}, q.Groups)
		assert.Equal(t, 4, q.Limit, "one extra row tells whether there is a next page")
		assert.Equal(t, 20, q.Offset)
		assert.NotEqual(t, q.HeadlineStart, q.HeadlineStop)
		markers = append(markers, q.HeadlineStart)
		hl := `<img src=x onerror=alert(1)> ` + q.HeadlineStart + `roadmap` + q.HeadlineStop + ` oaHLsFORGED plan`
		return []searchrepo.Hit{
			{Artefact: owned, Rank: 0.9, Headline: hl},
			{Artefact: shared, ShareRole: domain.RoleEditor, Rank: 0.5},
			{Artefact: noAccess, Rank: 0.4},
			{Artefact: orgWide, Rank: 0.3},
			{Artefact: beyond, Rank: 0.1},
		}[:4], nil
	}

	page, err := fx.app.SearchArtefacts(context.Background(), caller, artefactuc.SearchInput{Query: "  roadmap plan ", Limit: 3, Cursor: domain.EncodeSearchCursor(20)})
	require.NoError(t, err)
	require.Len(t, page.Results, 2, "a hit the caller cannot read is dropped, the 4th row only signals a next page")
	assert.Equal(t, domain.EncodeSearchCursor(23), page.NextCursor)
	assert.Equal(t, domain.RoleOwner, page.Results[0].Role)
	assert.Equal(t, domain.RoleEditor, page.Results[1].Role)
	assert.Equal(t, []domain.SnippetSegment{
		{Text: "<img src=x onerror=alert(1)> "},
		{Text: "roadmap", Match: true},
		{Text: " oaHLsFORGED plan"},
	}, page.Results[0].Snippet, "snippets are plain text segments; content cannot forge a highlight")

	_, err = fx.app.SearchArtefacts(context.Background(), caller, artefactuc.SearchInput{Query: "roadmap plan", Limit: 3, Cursor: domain.EncodeSearchCursor(20)})
	require.NoError(t, err)
	require.Len(t, markers, 2)
	assert.NotEqual(t, markers[0], markers[1], "highlight markers are a fresh nonce per query")
}

func TestSearchOrgRoleAndLastPage(t *testing.T) {
	fx := newSearchFixture(t)
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	caller := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	org := domain.ReconstituteArtefact(domain.NewArtefactID(), domain.UserID(domain.NewID()), nil, "t", "", "index.html", 1, false, 0, domain.AccessNone, domain.AccessContribute, 1, now, now)
	fx.search.SearchFn = func(_ context.Context, q searchrepo.Query) ([]searchrepo.Hit, error) {
		assert.Equal(t, domain.SearchDefaultLimit+1, q.Limit)
		assert.Zero(t, q.Offset)
		return []searchrepo.Hit{{Artefact: org, ShareRole: domain.RoleRead}}, nil
	}
	page, err := fx.app.SearchArtefacts(context.Background(), caller, artefactuc.SearchInput{Query: "plan"})
	require.NoError(t, err)
	require.Len(t, page.Results, 1)
	assert.Equal(t, domain.RoleContribute, page.Results[0].Role)
	assert.Empty(t, page.NextCursor)
	assert.Empty(t, page.Results[0].Snippet)
}

func TestBackfillIndexesUnindexedArtefactsWithoutOverwriting(t *testing.T) {
	fx := newSearchFixture(t)
	broken := domain.NewArtefactID()
	calls := 0
	fx.search.ListUnindexedFn = func(_ context.Context, after domain.ArtefactID, limit int) ([]searchrepo.Unindexed, error) {
		calls++
		if after == "" {
			return []searchrepo.Unindexed{{ID: broken, CurrentVersion: 1, EntryFile: "index.html"}, {ID: fx.art.ID(), CurrentVersion: 1, EntryFile: "index.html"}}, nil
		}
		assert.Equal(t, fx.art.ID(), after, "pages continue after the last listed id, failed ones included")
		return nil, nil
	}
	fx.search.IndexMissingFn = func(_ context.Context, id domain.ArtefactID, content string) error {
		if id == broken {
			return errors.New("boom")
		}
		fx.indexed[id] = content
		return nil
	}

	n, err := fx.app.BackfillSearchIndex(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	assert.Equal(t, 1, calls, "a short page is the last one")
	assert.Equal(t, "old", fx.indexed[fx.art.ID()])
}
