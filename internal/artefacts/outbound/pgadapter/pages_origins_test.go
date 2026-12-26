package pgadapter_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/pgadapter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVersionPagesRoundTrip(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	art := newArtefact(t, pool)
	repo := pgadapter.NewArtefactRepository(pool)

	legacy := seedVersion(t, pool, art, 1, map[string]string{"index.html": "x"})
	got, err := repo.FindVersion(ctx, art.ID(), 1)
	require.NoError(t, err)
	assert.Empty(t, got.Pages(), "a single page version stores no manifest")
	assert.Equal(t, legacy.ID(), got.ID())

	pages := []domain.Page{
		{Slug: "main", Title: "Main", Kind: domain.KindCode, EntryFile: "index.html"},
		{Slug: "deck", Title: "Deck", Kind: domain.KindPresentation, Dir: "pages/deck", EntryFile: "index.html", Template: "slides"},
	}
	v2 := domain.NewArtefactVersion(art.ID(), 2, "", art.OwnerID(), nil, time.Now()).WithPages(pages)
	require.NoError(t, repo.CreateVersion(ctx, v2))
	got, err = repo.FindVersion(ctx, art.ID(), 2)
	require.NoError(t, err)
	assert.Equal(t, pages, got.Pages())
}

func TestOriginsAreUpsertedAndFilteredByProject(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	art := newArtefact(t, pool)
	other := newArtefact(t, pool)
	ver := seedVersion(t, pool, art, 1, map[string]string{"index.html": "x"})
	repo := pgadapter.NewOriginRepository(pool)
	now := time.Now()

	o := domain.Origin{Source: domain.OriginMCP, Project: "shop", Repository: "https://git.example.com/acme/shop.git", Commit: "abcdef1", Request: "landing"}
	require.NoError(t, repo.SetArtefactOrigin(ctx, art.ID(), o, now))
	require.NoError(t, repo.SetVersionOrigin(ctx, art.ID(), ver.ID(), o))

	found, err := repo.FindArtefactOrigins(ctx, []domain.ArtefactID{art.ID(), other.ID()})
	require.NoError(t, err)
	assert.Equal(t, map[domain.ArtefactID]domain.Origin{art.ID(): o}, found)
	versions, err := repo.FindVersionOrigins(ctx, art.ID())
	require.NoError(t, err)
	assert.Equal(t, o, versions[ver.ID()])

	require.NoError(t, repo.SetProject(ctx, art.ID(), "billing", now))
	require.NoError(t, repo.SetProject(ctx, other.ID(), "billing", now))
	found, err = repo.FindArtefactOrigins(ctx, []domain.ArtefactID{art.ID(), other.ID()})
	require.NoError(t, err)
	assert.Equal(t, "billing", found[art.ID()].Project)
	assert.Equal(t, "abcdef1", found[art.ID()].Commit, "renaming the project keeps the rest of the origin")
	assert.Equal(t, "billing", found[other.ID()].Project, "an artefact without origin gets one carrying only its project")

	require.NoError(t, repo.SetProject(ctx, art.ID(), "", now))
	found, err = repo.FindArtefactOrigins(ctx, []domain.ArtefactID{art.ID()})
	require.NoError(t, err)
	assert.Empty(t, found[art.ID()].Project)
	var project string
	require.NoError(t, pool.QueryRow(ctx, `SELECT project FROM artefacts_origins WHERE artefact_id = $1`, string(art.ID())).Scan(&project))
	assert.Empty(t, project)

	_, err = pool.Exec(ctx, `DELETE FROM artefacts_artefacts WHERE id = $1`, string(art.ID()))
	require.NoError(t, err)
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM artefacts_origins WHERE artefact_id = $1) + (SELECT count(*) FROM artefacts_version_origins WHERE artefact_id = $1)`, string(art.ID())).Scan(&n))
	assert.Zero(t, n, "origins go with their artefact")
}

func TestCommentPageIsPersisted(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	art := newArtefact(t, pool)
	repo := pgadapter.NewCommentRepository(pool)
	c, err := domain.NewComment(art.ID(), art.OwnerID(), "a@b.c", "A", "hello", "", nil, time.Now())
	require.NoError(t, err)
	require.NoError(t, c.SetPage("deck"))
	require.NoError(t, repo.Create(ctx, c))
	got, err := repo.FindByID(ctx, art.ID(), c.ID())
	require.NoError(t, err)
	assert.Equal(t, "deck", got.Page())
	list, err := repo.ListByArtefact(ctx, art.ID())
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "deck", list[0].Page())
}
