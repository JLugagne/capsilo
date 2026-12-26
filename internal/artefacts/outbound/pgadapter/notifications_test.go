package pgadapter_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/notifyrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/pgadapter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNotificationBatchingAndInbox(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	art := newArtefact(t, pool)
	repo := pgadapter.NewNotificationRepository(pool)
	bob := domain.UserID(domain.NewID())
	t0 := time.Now().UTC().Truncate(time.Millisecond)

	ev := domain.NotificationEvent{UserID: bob, ArtefactID: art.ID(), Kind: domain.NotifyVersion, ActorName: "Alice", Excerpt: "v2", Version: 2}
	require.NoError(t, repo.Record(ctx, ev, t0))
	ev.Version, ev.Excerpt = 3, "v3"
	require.NoError(t, repo.Record(ctx, ev, t0.Add(30*time.Second)))
	ev.Version, ev.Excerpt = 4, "v4"
	require.NoError(t, repo.Record(ctx, ev, t0.Add(80*time.Second)), "still within a minute of the last event")
	ev.Version, ev.Excerpt = 5, "v5"
	require.NoError(t, repo.Record(ctx, ev, t0.Add(200*time.Second)), "after a quiet minute a new entry starts")
	require.NoError(t, repo.Record(ctx, domain.NotificationEvent{UserID: bob, ArtefactID: art.ID(), Kind: domain.NotifyComment, ActorName: "Alice", Excerpt: "hello"}, t0.Add(201*time.Second)))

	list, err := repo.List(ctx, bob, false, 10)
	require.NoError(t, err)
	require.Len(t, list, 3)
	assert.Equal(t, domain.NotifyComment, list[0].Kind)
	assert.Equal(t, 1, list[1].Count)
	assert.Equal(t, 5, list[1].Version)
	assert.Equal(t, 3, list[2].Count)
	assert.Equal(t, 4, list[2].Version)
	assert.Equal(t, "v4", list[2].Excerpt)
	assert.Equal(t, art.Title(), list[0].ArtefactTitle)

	n, err := repo.UnreadCount(ctx, bob)
	require.NoError(t, err)
	assert.Equal(t, 3, n)
	require.NoError(t, repo.MarkRead(ctx, bob, []domain.NotificationID{list[0].ID}, t0))
	n, _ = repo.UnreadCount(ctx, bob)
	assert.Equal(t, 2, n)
	require.NoError(t, repo.MarkRead(ctx, domain.UserID(domain.NewID()), nil, t0))
	n, _ = repo.UnreadCount(ctx, bob)
	assert.Equal(t, 2, n, "marking someone else's inbox never touches bob's")
	require.NoError(t, repo.MarkRead(ctx, bob, nil, t0))
	unread, err := repo.List(ctx, bob, true, 10)
	require.NoError(t, err)
	assert.Empty(t, unread)

	ok, err := repo.Notified(ctx, bob, art.ID(), domain.NotifyComment, t0)
	require.NoError(t, err)
	assert.True(t, ok)

	require.NoError(t, pgadapter.NewArtefactRepository(pool).Trash(ctx, art.ID(), t0))
	list, err = repo.List(ctx, bob, false, 10)
	require.NoError(t, err)
	assert.Empty(t, list, "trashed artefacts disappear from the inbox")
}

func TestWatchersAndWebhookDeliveries(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	art := newArtefact(t, pool)
	repo := pgadapter.NewNotificationRepository(pool)
	alice, bob := domain.UserID(domain.NewID()), domain.UserID(domain.NewID())
	now := time.Now().UTC()

	require.NoError(t, repo.Watch(ctx, art.ID(), bob, false, true, now))
	require.NoError(t, repo.Watch(ctx, art.ID(), bob, true, false, now), "automatic watching never overrides an opt-out")
	require.NoError(t, repo.Watch(ctx, art.ID(), alice, true, false, now))
	watching, optedOut, err := repo.Watchers(ctx, art.ID())
	require.NoError(t, err)
	assert.Equal(t, []domain.UserID{alice}, watching)
	assert.Equal(t, []domain.UserID{bob}, optedOut)
	st, err := repo.WatchState(ctx, art.ID(), bob)
	require.NoError(t, err)
	assert.Equal(t, notifyrepo.WatchState{Watching: false, Explicit: true}, st)
	require.NoError(t, repo.ForgetWatcher(ctx, art.ID(), bob))
	st, err = repo.WatchState(ctx, art.ID(), bob)
	require.NoError(t, err)
	assert.False(t, st.Explicit)

	_, err = repo.GetWebhook(ctx, alice)
	require.ErrorIs(t, err, domain.ErrWebhookNotFound)
	require.NoError(t, repo.SetWebhook(ctx, alice, "https://hooks.example.com/a", now))
	require.NoError(t, repo.Record(ctx, domain.NotificationEvent{UserID: alice, ArtefactID: art.ID(), Kind: domain.NotifyComment, ActorName: "Bob", Excerpt: "hi"}, now))
	require.NoError(t, repo.Record(ctx, domain.NotificationEvent{UserID: bob, ArtefactID: art.ID(), Kind: domain.NotifyComment, ActorName: "Alice", Excerpt: "yo"}, now))

	claimed, err := repo.ClaimWebhookDeliveries(ctx, now, now.Add(-5*time.Minute), 10)
	require.NoError(t, err)
	assert.Empty(t, claimed, "an open batch is not delivered yet")

	later := now.Add(2 * time.Minute)
	claimed, err = repo.ClaimWebhookDeliveries(ctx, later.Add(-domain.NotificationBatchWindow), later.Add(-5*time.Minute), 10)
	require.NoError(t, err)
	require.Len(t, claimed, 1, "only users with a webhook are queued")
	assert.Equal(t, "https://hooks.example.com/a", claimed[0].URL)
	assert.Equal(t, alice, claimed[0].Notification.UserID)

	again, err := repo.ClaimWebhookDeliveries(ctx, later.Add(-domain.NotificationBatchWindow), later.Add(-5*time.Minute), 10)
	require.NoError(t, err)
	assert.Empty(t, again, "a claimed delivery is not handed out twice")

	require.NoError(t, repo.CompleteWebhookDelivery(ctx, claimed[0].Notification, "HTTP 500", later))
	w, err := repo.GetWebhook(ctx, alice)
	require.NoError(t, err)
	assert.Equal(t, "HTTP 500", w.LastError)
	require.NotNil(t, w.LastDeliveryAt)

	require.NoError(t, repo.Record(ctx, domain.NotificationEvent{UserID: alice, ArtefactID: art.ID(), Kind: domain.NotifyComment, ActorName: "Bob", Excerpt: "again"}, later))
	list, err := repo.List(ctx, alice, false, 10)
	require.NoError(t, err)
	assert.Len(t, list, 2, "a delivered batch is closed: later events start a new entry")

	require.NoError(t, repo.DeleteWebhook(ctx, alice))
	evenLater := later.Add(5 * time.Minute)
	claimed, err = repo.ClaimWebhookDeliveries(ctx, evenLater, evenLater, 10)
	require.NoError(t, err)
	assert.Empty(t, claimed, "removing the webhook cancels queued deliveries")
}

func TestCommentMentionsAndReactions(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	art := newArtefact(t, pool)
	repo := pgadapter.NewCommentRepository(pool)
	alice, bob := domain.UserID(domain.NewID()), domain.UserID(domain.NewID())
	now := time.Now().UTC()

	c, err := domain.NewComment(art.ID(), alice, "alice@corp.io", "Alice", "@Bob look", "", nil, now)
	require.NoError(t, err)
	c.SetMentions([]domain.Mention{{UserID: bob, DisplayName: "Bob"}, {UserID: bob, DisplayName: "Bob"}})
	require.NoError(t, repo.Create(ctx, c))
	got, err := repo.FindByID(ctx, art.ID(), c.ID())
	require.NoError(t, err)
	assert.Equal(t, []domain.Mention{{UserID: bob, DisplayName: "Bob"}}, got.Mentions())

	require.NoError(t, repo.SetReaction(ctx, c.ID(), alice, "👍", true, now))
	require.NoError(t, repo.SetReaction(ctx, c.ID(), alice, "👍", true, now))
	require.NoError(t, repo.SetReaction(ctx, c.ID(), bob, "👍", true, now))
	require.NoError(t, repo.SetReaction(ctx, c.ID(), bob, "🎉", true, now.Add(time.Second)))
	require.NoError(t, repo.SetReaction(ctx, c.ID(), bob, "🎉", false, now))
	require.NoError(t, repo.SetReaction(ctx, c.ID(), bob, "🎉", false, now))
	sum, err := repo.Reactions(ctx, art.ID(), alice)
	require.NoError(t, err)
	assert.Equal(t, []domain.ReactionSummary{{Emoji: "👍", Count: 2, Mine: true}}, sum[c.ID()])
}
