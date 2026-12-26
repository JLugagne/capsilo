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

func TestTemplateOriginsRoundTrip(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewTemplateOriginRepository(pool)
	art := newArtefact(t, pool)
	fork := newArtefact(t, pool)
	t0 := time.Now().UTC().Truncate(time.Microsecond)

	root := domain.NewTemplateOrigin(art.ID(), "", "kanban", "Sprint & co", []domain.ArtefactFile{
		{Path: "index.html", Content: []byte("<h1>Sprint &amp; co</h1>")},
		{Path: "app.js", Content: []byte("go()")},
	}, t0)
	page := domain.NewTemplateOrigin(art.ID(), "deck", "slides", "Deck", []domain.ArtefactFile{{Path: "index.html", Content: []byte("d")}}, t0)
	require.NoError(t, repo.Put(ctx, root))
	require.NoError(t, repo.Put(ctx, page))

	got, err := repo.List(ctx, art.ID())
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "", got[0].Page)
	assert.Equal(t, root.BaseFiles, got[0].BaseFiles)
	assert.Equal(t, root.BaseRevision, got[0].BaseRevision)
	assert.Equal(t, "Sprint & co", got[0].TitleUsed)
	assert.True(t, got[0].CreatedAt.Equal(t0))
	assert.Equal(t, "deck", got[1].Page)

	moved := root
	moved.BaseFiles = map[string]string{"index.html": domain.ContentSHA256([]byte("v2"))}
	moved.BaseRevision = domain.TemplateRevision(moved.BaseFiles)
	moved.CreatedAt, moved.UpdatedAt = t0.Add(time.Hour), t0.Add(time.Hour)
	require.NoError(t, repo.Put(ctx, moved))
	got, err = repo.List(ctx, art.ID())
	require.NoError(t, err)
	assert.Equal(t, moved.BaseRevision, got[0].BaseRevision)
	assert.True(t, got[0].CreatedAt.Equal(t0), "an update keeps the creation time")
	assert.True(t, got[0].UpdatedAt.Equal(t0.Add(time.Hour)))

	inserted, err := repo.PutIfAbsent(ctx, root)
	require.NoError(t, err)
	assert.False(t, inserted, "an existing origin is never overwritten by the backfill")
	got, err = repo.List(ctx, art.ID())
	require.NoError(t, err)
	assert.Equal(t, moved.BaseRevision, got[0].BaseRevision)

	require.NoError(t, repo.Copy(ctx, art.ID(), fork.ID(), t0.Add(2*time.Hour)))
	copied, err := repo.List(ctx, fork.ID())
	require.NoError(t, err)
	require.Len(t, copied, 2)
	assert.Equal(t, fork.ID(), copied[0].ArtefactID)
	assert.Equal(t, moved.BaseRevision, copied[0].BaseRevision)
	assert.True(t, copied[0].CreatedAt.Equal(t0.Add(2*time.Hour)))

	require.NoError(t, repo.Delete(ctx, art.ID(), "deck"))
	got, err = repo.List(ctx, art.ID())
	require.NoError(t, err)
	assert.Len(t, got, 1)

	_, err = pool.Exec(ctx, `DELETE FROM artefacts_artefacts WHERE id = $1`, string(art.ID()))
	require.NoError(t, err)
	got, err = repo.List(ctx, art.ID())
	require.NoError(t, err)
	assert.Empty(t, got, "origins go with their artefact")
}

func TestListExamplesWithoutTemplateOrigin(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewTemplateOriginRepository(pool)
	now := time.Now().UTC()
	var ids []domain.ArtefactID
	for range 3 {
		art := newArtefact(t, pool)
		_, err := pool.Exec(ctx, `INSERT INTO artefacts_examples (artefact_id, user_id, template_key, created_at) VALUES ($1, $2, 'kanban', $3)`,
			string(art.ID()), string(art.OwnerID()), now)
		require.NoError(t, err)
		ids = append(ids, art.ID())
	}
	require.NoError(t, repo.Put(ctx, domain.NewTemplateOrigin(ids[1], "", "kanban", "x", nil, now)))

	all, err := repo.ListExamplesWithoutOrigin(ctx, "", 10)
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.NotContains(t, []domain.ArtefactID{all[0].ArtefactID, all[1].ArtefactID}, ids[1])
	assert.Equal(t, "kanban", all[0].TemplateKey)
	assert.Less(t, string(all[0].ArtefactID), string(all[1].ArtefactID))

	page, err := repo.ListExamplesWithoutOrigin(ctx, "", 1)
	require.NoError(t, err)
	require.Len(t, page, 1)
	next, err := repo.ListExamplesWithoutOrigin(ctx, page[0].ArtefactID, 10)
	require.NoError(t, err)
	require.Len(t, next, 1, "the cursor skips what was already listed")
	assert.Equal(t, all[1].ArtefactID, next[0].ArtefactID)
}

func TestReplaceTemplateFiles(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewTemplateRepository(pool)
	now := time.Now().UTC().Truncate(time.Microsecond)
	src := newArtefact(t, pool)
	other := newArtefact(t, pool)
	actor := &domain.Actor{UserID: src.OwnerID()}

	admin, err := domain.NewCustomTemplate(domain.Template{
		Key: "kanban", Label: "Kanban", Kind: domain.KindCode,
		Files: []domain.ArtefactFile{{Path: "index.html", Content: []byte("v1")}, {Path: "old.js", Content: []byte("x")}},
	}, domain.FileLimits{})
	require.NoError(t, err)
	require.NoError(t, repo.CreateCustom(ctx, admin, actor.UserID, now))
	user, err := domain.NewUserTemplate(domain.Template{
		Key: domain.NewUserTemplateKey(), Label: "Kit", Kind: domain.KindCode, Order: domain.UserTemplateOrder,
		Files: []domain.ArtefactFile{{Path: "index.html", Content: []byte("v1")}}, Scope: domain.TemplateScopeOrg,
	}, actor, domain.FileLimits{})
	require.NoError(t, err)
	require.NoError(t, repo.Publish(ctx, user, domain.TemplatePublication{OwnerID: src.OwnerID(), SourceArtefactID: src.ID(), PublishedAt: now}))
	fresh, err := repo.ListPublished(ctx, src.ID())
	require.NoError(t, err)
	require.Len(t, fresh, 1)
	assert.True(t, fresh[0].UpdatedAt.IsZero(), "never updated")

	next := admin
	next.EntryFile = "main.html"
	next.Files = []domain.ArtefactFile{{Path: "main.html", Content: []byte("v2"), MIMEType: "text/html"}}
	srcID := src.ID()
	assert.ErrorIs(t, repo.ReplaceFiles(ctx, next, &srcID, now), domain.ErrTemplateNotFound, "administrator templates have no source")
	require.NoError(t, repo.ReplaceFiles(ctx, next, nil, now))
	got, err := repo.GetCustom(ctx, "kanban")
	require.NoError(t, err)
	assert.Equal(t, "Kanban", got.Label)
	custom, err := repo.ListCustom(ctx)
	require.NoError(t, err)
	for _, e := range custom {
		if e.Key == "kanban" {
			assert.True(t, e.UpdatedAt.Equal(now), "administrator replacements are dated")
		}
	}
	assert.Equal(t, "main.html", got.EntryFile)
	require.Len(t, got.Files, 1)
	assert.Equal(t, "v2", string(got.Files[0].Content))

	updated := user
	updated.Files = []domain.ArtefactFile{{Path: "index.html", Content: []byte("v2"), MIMEType: "text/html"}}
	assert.ErrorIs(t, repo.ReplaceFiles(ctx, updated, nil, now), domain.ErrTemplateNotFound, "user templates are never replaced by administrators")
	otherID := other.ID()
	assert.ErrorIs(t, repo.ReplaceFiles(ctx, updated, &otherID, now), domain.ErrTemplateNotFound, "only from their own source")
	later := now.Add(time.Hour)
	require.NoError(t, repo.ReplaceFiles(ctx, updated, &srcID, later))
	got, err = repo.GetCustom(ctx, user.Key)
	require.NoError(t, err)
	assert.Equal(t, "v2", string(got.Files[0].Content))
	list, err := repo.ListPublished(ctx, src.ID())
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.True(t, list[0].CreatedAt.Equal(now), "published_at keeps the first publication")
	assert.True(t, list[0].UpdatedAt.Equal(later), "updated_at records the update")
}
