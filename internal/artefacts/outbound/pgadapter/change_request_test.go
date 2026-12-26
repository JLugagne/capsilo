package pgadapter_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/pgadapter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChangeRequestRoundTripsThroughTheRepository(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewCommentRepository(pool)
	art := newArtefact(t, pool)
	now := time.Now().UTC()
	assignee := domain.NewID()

	c, err := domain.NewChangeRequest(art.ID(), art.OwnerID(), "a@x.io", "A", "Shorten", "", &domain.CommentAnchor{Kind: "text", Quote: "Hello"}, assignee, "Eve", now)
	require.NoError(t, err)
	require.NoError(t, repo.Create(ctx, c))
	plain, err := domain.NewComment(art.ID(), art.OwnerID(), "a@x.io", "A", "plain", "", nil, now.Add(time.Second))
	require.NoError(t, err)
	require.NoError(t, repo.Create(ctx, plain))

	editor := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	require.NoError(t, c.ClaimRequest(editor, "Ed", domain.RoleEditor, now))
	require.NoError(t, repo.Update(ctx, c))
	got, err := repo.FindByID(ctx, art.ID(), c.ID())
	require.NoError(t, err)
	req, ok := got.Request()
	require.True(t, ok)
	assert.Equal(t, domain.RequestInProgress, req.Status)
	assert.Equal(t, assignee, req.Assignee)
	assert.Equal(t, "Eve", req.AssigneeName)
	assert.Equal(t, editor.UserID, *req.ClaimedBy)

	require.NoError(t, c.CompleteRequest(editor, domain.RoleEditor, 2, 2, now))
	require.NoError(t, repo.Update(ctx, c))
	got, err = repo.FindByID(ctx, art.ID(), c.ID())
	require.NoError(t, err)
	req, _ = got.Request()
	assert.Equal(t, domain.RequestDone, req.Status)
	assert.Equal(t, 2, *req.ResolvedVersion)
	assert.True(t, got.Resolved())

	list, err := repo.ListByArtefact(ctx, art.ID())
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, domain.KindRequest, list[0].Kind())
	assert.Equal(t, domain.KindComment, list[1].Kind())

	// Batch ListByArtefacts returns comments across multiple artefacts.
	art2 := newArtefact(t, pool)
	c2, err := domain.NewChangeRequest(art2.ID(), art2.OwnerID(), "b@x.io", "B", "Fix typo", "", nil, "", "", now.Add(2*time.Second))
	require.NoError(t, err)
	require.NoError(t, repo.Create(ctx, c2))
	batched, err := repo.ListByArtefacts(ctx, []domain.ArtefactID{art.ID(), art2.ID()})
	require.NoError(t, err)
	require.Len(t, batched, 3)

	// Optimistic status guard: stale expectedStatus yields ErrRequestStateConflict.
	require.NoError(t, c2.ClaimRequest(editor, "Ed", domain.RoleEditor, now))
	assert.ErrorIs(t, repo.UpdateStatus(ctx, c2, domain.RequestInProgress), domain.ErrRequestStateConflict)
	require.NoError(t, repo.UpdateStatus(ctx, c2, domain.RequestOpen))
	// Missing comment yields ErrCommentNotFound.
	missing, err := domain.NewChangeRequest(art2.ID(), art2.OwnerID(), "b@x.io", "B", "ghost", "", nil, "", "", now)
	require.NoError(t, err)
	assert.ErrorIs(t, repo.UpdateStatus(ctx, missing, domain.RequestOpen), domain.ErrCommentNotFound)
}

func TestChangeRequestConstraintsRejectInconsistentRows(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	art := newArtefact(t, pool)
	insert := func(set string) error {
		_, err := pool.Exec(ctx, `
			INSERT INTO artefacts_comments (id, artefact_id, author_id, author_email, author_name, body, created_at, updated_at, resolved, kind, status, assignee,
				claimed_by, claimed_at, resolved_version, status_reason)
			VALUES (gen_random_uuid(), $1, gen_random_uuid(), 'a@x.io', 'A', 'b', now(), now(), `+set+`)`, string(art.ID()))
		return err
	}
	const ts = "now()"
	cases := map[string]string{
		"kind outside the enum":             "false, 'task', NULL, NULL, NULL, NULL, NULL, ''",
		"status outside the enum":           "false, 'request', 'pending', 'any_agent', NULL, NULL, NULL, ''",
		"status on a plain comment":         "false, 'comment', 'open', NULL, NULL, NULL, NULL, ''",
		"assignee on a plain comment":       "false, 'comment', NULL, 'any_agent', NULL, NULL, NULL, ''",
		"request without status":            "false, 'request', NULL, 'any_agent', NULL, NULL, NULL, ''",
		"request without assignee":          "false, 'request', 'open', NULL, NULL, NULL, NULL, ''",
		"assignee that is not a user id":    "false, 'request', 'open', 'bob', NULL, NULL, NULL, ''",
		"in_progress without a claim":       "false, 'request', 'in_progress', 'any_agent', NULL, NULL, NULL, ''",
		"open with a claim":                 "false, 'request', 'open', 'any_agent', gen_random_uuid(), " + ts + ", NULL, ''",
		"claimed_by without claimed_at":     "false, 'request', 'in_progress', 'any_agent', gen_random_uuid(), NULL, NULL, ''",
		"done without a version":            "true, 'request', 'done', 'any_agent', NULL, NULL, NULL, ''",
		"done with version 0":               "true, 'request', 'done', 'any_agent', NULL, NULL, 0, ''",
		"version on an open request":        "false, 'request', 'open', 'any_agent', NULL, NULL, 3, ''",
		"declined without a reason":         "true, 'request', 'declined', 'any_agent', NULL, NULL, NULL, ''",
		"reason on an open request":         "false, 'request', 'open', 'any_agent', NULL, NULL, NULL, 'why'",
		"reason over 500 characters":        "true, 'request', 'declined', 'any_agent', NULL, NULL, NULL, '" + strings.Repeat("x", 501) + "'",
		"done but the thread is unresolved": "false, 'request', 'done', 'any_agent', NULL, NULL, 1, ''",
		"open but the thread is resolved":   "true, 'request', 'open', 'any_agent', NULL, NULL, NULL, ''",
	}
	for name, set := range cases {
		assert.Error(t, insert(set), name)
	}
	valid := map[string]string{
		"plain comment":    "false, 'comment', NULL, NULL, NULL, NULL, NULL, ''",
		"open request":     "false, 'request', 'open', 'any_agent', NULL, NULL, NULL, ''",
		"user assignee":    "false, 'request', 'open', '" + domain.NewID() + "', NULL, NULL, NULL, ''",
		"claimed request":  "false, 'request', 'in_progress', 'any_agent', gen_random_uuid(), " + ts + ", NULL, ''",
		"done request":     "true, 'request', 'done', 'any_agent', gen_random_uuid(), " + ts + ", 2, ''",
		"declined request": "true, 'request', 'declined', 'any_agent', NULL, NULL, NULL, 'No'",
	}
	for name, set := range valid {
		assert.NoError(t, insert(set), name)
	}
}

func TestChangeRequestsAreThreadRootsOnly(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	art := newArtefact(t, pool)
	repo := pgadapter.NewCommentRepository(pool)
	root, err := domain.NewComment(art.ID(), art.OwnerID(), "a@x.io", "A", "root", "", nil, time.Now())
	require.NoError(t, err)
	require.NoError(t, repo.Create(ctx, root))
	_, err = pool.Exec(ctx, `
		INSERT INTO artefacts_comments (id, artefact_id, author_id, author_email, author_name, body, created_at, updated_at, parent_id, kind, status, assignee)
		VALUES (gen_random_uuid(), $1, gen_random_uuid(), 'a@x.io', 'A', 'b', now(), now(), $2, 'request', 'open', 'any_agent')`,
		string(art.ID()), string(root.ID()))
	assert.Error(t, err)
}
