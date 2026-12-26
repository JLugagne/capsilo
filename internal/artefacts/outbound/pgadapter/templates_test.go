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

func TestCustomTemplatesRoundTripWithTheirState(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewTemplateRepository(pool)
	now := time.Now().UTC().Truncate(time.Microsecond)
	by := domain.UserID(domain.NewID())

	tpl, err := domain.NewCustomTemplate(domain.Template{
		Key: "kanban", Label: "Kanban", Description: "Board", Kind: domain.KindCode, Order: 5, DBEnabled: true,
		Files: []domain.ArtefactFile{
			{Path: "index.html", Content: []byte("<h1>{{title}}</h1>")},
			{Path: "app.js", Content: []byte("go()")},
		},
	}, domain.FileLimits{})
	require.NoError(t, err)
	require.NoError(t, repo.CreateCustom(ctx, tpl, by, now))
	assert.ErrorIs(t, repo.CreateCustom(ctx, tpl, by, now), domain.ErrTemplateExists)

	list, err := repo.ListCustom(ctx)
	require.NoError(t, err)
	require.Len(t, list, 1)
	e := list[0]
	assert.Equal(t, "Kanban", e.Label)
	assert.True(t, e.Enabled)
	assert.True(t, e.DBEnabled)
	assert.True(t, e.CreatedAt.Equal(now))
	assert.Equal(t, int64(len("<h1>{{title}}</h1>")+len("go()")), e.SizeBytes)
	require.Len(t, e.Files, 2)
	assert.Equal(t, "app.js", e.Files[0].Path)
	assert.Nil(t, e.Files[0].Content, "listings never load content")

	got, err := repo.GetCustom(ctx, "kanban")
	require.NoError(t, err)
	require.Len(t, got.Files, 2)
	assert.Equal(t, "go()", string(got.Files[0].Content))
	assert.Equal(t, "application/javascript", got.Files[0].MIMEType)
	_, err = repo.GetCustom(ctx, "ghost")
	assert.ErrorIs(t, err, domain.ErrTemplateNotFound)

	require.NoError(t, repo.SetEnabled(ctx, "kanban", false, now))
	require.NoError(t, repo.SetEnabled(ctx, "blank", false, now))
	disabled, err := repo.Disabled(ctx)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"kanban": true, "blank": true}, disabled)
	list, err = repo.ListCustom(ctx)
	require.NoError(t, err)
	assert.False(t, list[0].Enabled)

	require.NoError(t, repo.DeleteCustom(ctx, "kanban"))
	assert.ErrorIs(t, repo.DeleteCustom(ctx, "kanban"), domain.ErrTemplateNotFound)
	disabled, err = repo.Disabled(ctx)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"blank": true}, disabled, "deleting a custom template forgets its switch")
	var files int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM artefacts_template_files`).Scan(&files))
	assert.Zero(t, files)
}

func TestUserTemplatesArePublishedPerSourceAndHiddenWhileTrashed(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewTemplateRepository(pool)
	arts := pgadapter.NewArtefactRepository(pool)
	now := time.Now().UTC().Truncate(time.Microsecond)
	src := newArtefact(t, pool)
	other := newArtefact(t, pool)
	owner := src.OwnerID()
	actor := &domain.Actor{UserID: owner, Groups: []string{"design"}}
	limits := domain.FileLimits{}

	publish := func(source *domain.Artefact, scope domain.TemplateScope, group, label string, at time.Time) domain.Template {
		t.Helper()
		tpl, err := domain.NewUserTemplate(domain.Template{
			Key: domain.NewUserTemplateKey(), Label: label, Kind: domain.KindCode, Order: domain.UserTemplateOrder,
			Files: []domain.ArtefactFile{{Path: "index.html", Content: []byte("<p>snapshot</p>")}},
			Scope: scope, GroupName: group,
		}, actor, limits)
		require.NoError(t, err)
		require.NoError(t, repo.Publish(ctx, tpl, domain.TemplatePublication{OwnerID: source.OwnerID(), SourceArtefactID: source.ID(), PublishedAt: at}))
		return tpl
	}
	org := publish(src, domain.TemplateScopeOrg, "", "Org kit", now)
	grp := publish(src, domain.TemplateScopeGroup, "design", "Design kit", now.Add(time.Second))
	foreign := publish(other, domain.TemplateScopeOrg, "", "Other kit", now)
	assert.ErrorIs(t, repo.Publish(ctx, org, domain.TemplatePublication{OwnerID: owner, SourceArtefactID: src.ID(), PublishedAt: now}), domain.ErrTemplateExists)

	got, err := repo.GetCustom(ctx, grp.Key)
	require.NoError(t, err)
	assert.Equal(t, domain.TemplateScopeGroup, got.Scope)
	assert.Equal(t, "design", got.GroupName)
	assert.Equal(t, "<p>snapshot</p>", string(got.Files[0].Content))

	list, err := repo.ListPublished(ctx, src.ID())
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, grp.Key, list[0].Key, "newest first")
	assert.Equal(t, org.Key, list[1].Key)
	assert.Equal(t, domain.TemplateScopeOrg, list[1].Scope)
	assert.True(t, list[1].CreatedAt.Equal(now))
	assert.Equal(t, int64(len("<p>snapshot</p>")), list[1].SizeBytes)

	n, err := repo.CountPublishedBy(ctx, owner)
	require.NoError(t, err)
	assert.Equal(t, 2, n)

	assert.ErrorIs(t, repo.Unpublish(ctx, foreign.Key, src.ID()), domain.ErrTemplateNotFound, "only templates of that source")
	assert.ErrorIs(t, repo.DeleteCustom(ctx, org.Key), domain.ErrTemplateNotFound, "the admin delete never removes user templates")

	require.NoError(t, arts.Trash(ctx, src.ID(), now))
	all, err := repo.ListCustom(ctx)
	require.NoError(t, err)
	require.Len(t, all, 1, "templates of a trashed artefact are hidden")
	assert.Equal(t, foreign.Key, all[0].Key)
	_, err = repo.GetCustom(ctx, org.Key)
	assert.ErrorIs(t, err, domain.ErrTemplateNotFound)
	require.NoError(t, arts.Restore(ctx, src.ID(), owner, now.Add(-time.Hour), now))
	all, err = repo.ListCustom(ctx)
	require.NoError(t, err)
	assert.Len(t, all, 3, "restoring the artefact brings them back")

	require.NoError(t, repo.SetEnabled(ctx, org.Key, false, now))
	require.NoError(t, repo.Unpublish(ctx, org.Key, src.ID()))
	assert.ErrorIs(t, repo.Unpublish(ctx, org.Key, src.ID()), domain.ErrTemplateNotFound)
	disabled, err := repo.Disabled(ctx)
	require.NoError(t, err)
	assert.NotContains(t, disabled, org.Key, "unpublishing forgets the switch")

	require.NoError(t, arts.Delete(ctx, src.ID()))
	all, err = repo.ListCustom(ctx)
	require.NoError(t, err)
	require.Len(t, all, 1, "purging the source deletes its templates")
	var files int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM artefacts_template_files WHERE template_key = $1`, grp.Key).Scan(&files))
	assert.Zero(t, files)
}

func TestUserTemplateConstraints(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	src := newArtefact(t, pool)
	insert := func(key, scope string, group, owner, source any) error {
		_, err := pool.Exec(ctx, `
			INSERT INTO artefacts_templates (key, label, kind, entry_file, created_by, created_at, scope, group_name, owner_id, published_at, source_artefact_id)
			VALUES ($1, 'L', 'code', 'index.html', $2, now(), $3, $4, $5, CASE WHEN $5::uuid IS NULL THEN NULL ELSE now() END, $6)`,
			key, string(src.OwnerID()), scope, group, owner, source)
		return err
	}
	ownerID, srcID := string(src.OwnerID()), string(src.ID())
	require.NoError(t, insert("u-ok", "org", nil, ownerID, srcID))
	require.NoError(t, insert("admin-ok", "admin", nil, nil, nil))
	assert.Error(t, insert("u-bad1", "public", nil, ownerID, srcID), "unknown scope")
	assert.Error(t, insert("u-bad2", "group", nil, ownerID, srcID), "group scope needs a group")
	assert.Error(t, insert("u-bad3", "org", "design", ownerID, srcID), "org scope has no group")
	assert.Error(t, insert("u-bad4", "org", nil, nil, nil), "user templates need a publication")
	assert.Error(t, insert("bad5", "org", nil, ownerID, srcID), "user template keys start with u-")
	assert.Error(t, insert("bad6", "admin", nil, ownerID, srcID), "admin templates have no source")
}
