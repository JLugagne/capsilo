package app_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/identityport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/identityport/identityporttest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/webhookpub/webhookpubtest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/commentrepo/commentrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/notifyrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/notifyrepo/notifyrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo/sharerepotest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recorded struct {
	user domain.UserID
	kind domain.NotificationKind
}

type notifyFixture struct {
	app      *app.App
	now      time.Time
	art      *domain.Artefact
	owner    domain.UserID
	reader   domain.UserID
	contrib  domain.UserID
	outsider domain.UserID
	users    map[domain.UserID]identityport.UserInfo
	notify   *notifyrepotest.MockNotificationRepository
	sender   *webhookpubtest.MockSender

	mu       sync.Mutex
	watching []domain.UserID
	optedOut []domain.UserID
	records  []recorded
	watched  []domain.UserID
}

func newNotifyFixture(t *testing.T) *notifyFixture {
	t.Helper()
	fx := &notifyFixture{
		now:      time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC),
		owner:    domain.UserID(domain.NewID()),
		reader:   domain.UserID(domain.NewID()),
		contrib:  domain.UserID(domain.NewID()),
		outsider: domain.UserID(domain.NewID()),
	}
	fx.users = map[domain.UserID]identityport.UserInfo{
		fx.owner:    {ID: fx.owner, Email: "owner@x.io", DisplayName: "Owner"},
		fx.reader:   {ID: fx.reader, Email: "reader@x.io", DisplayName: "Reader"},
		fx.contrib:  {ID: fx.contrib, Email: "contrib@x.io", DisplayName: ""},
		fx.outsider: {ID: fx.outsider, Email: "outsider@x.io", DisplayName: "Outsider"},
	}
	fx.art = domain.ReconstituteArtefact(domain.NewArtefactID(), fx.owner, nil, "Doc", "", "index.html", 1, false, 0, domain.AccessNone, domain.AccessNone, 1, fx.now, fx.now)
	shares := []*domain.Share{
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), fx.art.ID(), domain.PrincipalUser, string(fx.reader), "r", domain.RoleRead, fx.owner, fx.now, fx.now),
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), fx.art.ID(), domain.PrincipalUser, string(fx.contrib), "c", domain.RoleContribute, fx.owner, fx.now, fx.now),
	}
	fx.notify = &notifyrepotest.MockNotificationRepository{
		WatchFn: func(_ context.Context, _ domain.ArtefactID, uid domain.UserID, _, _ bool, _ time.Time) error {
			fx.mu.Lock()
			defer fx.mu.Unlock()
			fx.watched = append(fx.watched, uid)
			return nil
		},
		WatchersFn: func(context.Context, domain.ArtefactID) ([]domain.UserID, []domain.UserID, error) {
			fx.mu.Lock()
			defer fx.mu.Unlock()
			return append([]domain.UserID(nil), fx.watching...), append([]domain.UserID(nil), fx.optedOut...), nil
		},
		RecordFn: func(_ context.Context, ev domain.NotificationEvent, _ time.Time) error {
			fx.mu.Lock()
			defer fx.mu.Unlock()
			fx.records = append(fx.records, recorded{user: ev.UserID, kind: ev.Kind})
			return nil
		},
	}
	fx.sender = &webhookpubtest.MockSender{}
	comments := map[domain.CommentID]*domain.Comment{}
	fx.app = app.New(app.Deps{
		Artefacts: &artefactrepotest.MockArtefactRepository{
			FindByIDFn: func(_ context.Context, id domain.ArtefactID) (*domain.Artefact, error) {
				if id != fx.art.ID() {
					return nil, domain.ErrNotFound
				}
				return fx.art, nil
			},
		},
		Shares: &sharerepotest.MockShareRepository{
			ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return shares, nil },
		},
		Comments: &commentrepotest.MockCommentRepository{
			CreateFn: func(_ context.Context, c *domain.Comment) error {
				comments[c.ID()] = c
				return nil
			},
		},
		Identity: &identityporttest.MockIdentity{
			FindUserByIDFn: func(_ context.Context, id domain.UserID) (identityport.UserInfo, error) {
				u, ok := fx.users[id]
				if !ok {
					return identityport.UserInfo{}, domain.ErrNotFound
				}
				return u, nil
			},
			FindUserByEmailFn: func(_ context.Context, email string) (identityport.UserInfo, error) {
				for _, u := range fx.users {
					if u.Email == email {
						return u, nil
					}
				}
				return identityport.UserInfo{}, domain.ErrNotFound
			},
		},
		Notifications:    fx.notify,
		Webhooks:         fx.sender,
		WebhookAllowlist: domain.WebhookAllowlist{"hooks.slack.com"},
		AppOrigin:        "https://app.example.com",
		Now:              func() time.Time { return fx.now },
	})
	return fx
}

func (fx *notifyFixture) actor(id domain.UserID) *domain.Actor {
	u := fx.users[id]
	return &domain.Actor{UserID: u.ID, Email: u.Email, DisplayName: u.DisplayName}
}

func TestCommentMentionsResolveOnlyUsersWithAccess(t *testing.T) {
	fx := newNotifyFixture(t)
	fx.watching = []domain.UserID{fx.contrib}

	c, err := fx.app.AddComment(context.Background(), fx.actor(fx.reader), fx.art.ID(), "hey", "", nil, "",
		[]string{"owner@x.io", "outsider@x.io", string(fx.outsider), "nobody@x.io", "not-an-id", "owner@x.io"})
	require.NoError(t, err)

	require.Len(t, c.Mentions(), 1)
	assert.Equal(t, fx.owner, c.Mentions()[0].UserID)
	assert.Equal(t, "Owner", c.Mentions()[0].DisplayName)
	assert.ElementsMatch(t, []recorded{
		{user: fx.owner, kind: domain.NotifyMention},
		{user: fx.contrib, kind: domain.NotifyComment},
	}, fx.records)
	assert.ElementsMatch(t, []domain.UserID{fx.reader, fx.owner}, fx.watched)
}

func TestCommentNotifiesOwnerByDefaultButNotWhenOptedOut(t *testing.T) {
	fx := newNotifyFixture(t)
	_, err := fx.app.AddComment(context.Background(), fx.actor(fx.contrib), fx.art.ID(), "first", "", nil, "", nil)
	require.NoError(t, err)
	assert.Equal(t, []recorded{{user: fx.owner, kind: domain.NotifyComment}}, fx.records)

	fx.records = nil
	fx.optedOut = []domain.UserID{fx.owner}
	_, err = fx.app.AddComment(context.Background(), fx.actor(fx.contrib), fx.art.ID(), "second", "", nil, "", nil)
	require.NoError(t, err)
	assert.Empty(t, fx.records)
}

func TestWatchersWithoutAccessAndTheActorAreNotNotified(t *testing.T) {
	fx := newNotifyFixture(t)
	fx.watching = []domain.UserID{fx.outsider, fx.reader, fx.reader}

	_, err := fx.app.AddComment(context.Background(), fx.actor(fx.reader), fx.art.ID(), "note", "", nil, "", nil)
	require.NoError(t, err)
	assert.Equal(t, []recorded{{user: fx.owner, kind: domain.NotifyComment}}, fx.records)
}

func TestListNotificationsHidesArtefactsTheUserCannotRead(t *testing.T) {
	fx := newNotifyFixture(t)
	visible := domain.Notification{ID: domain.NotificationID(domain.NewID()), ArtefactID: fx.art.ID()}
	hidden := domain.Notification{ID: domain.NotificationID(domain.NewID()), ArtefactID: domain.NewArtefactID()}
	var marked []domain.NotificationID
	fx.notify.ListFn = func(context.Context, domain.UserID, bool, int) ([]domain.Notification, error) {
		return []domain.Notification{visible, hidden}, nil
	}
	fx.notify.MarkReadFn = func(_ context.Context, _ domain.UserID, ids []domain.NotificationID, _ time.Time) error {
		marked = ids
		return nil
	}
	fx.notify.UnreadCountFn = func(context.Context, domain.UserID) (int, error) { return 1, nil }

	inbox, err := fx.app.ListNotifications(context.Background(), fx.actor(fx.reader), false, 0)
	require.NoError(t, err)
	assert.Equal(t, []domain.Notification{visible}, inbox.Items)
	assert.Equal(t, 1, inbox.Unread)
	assert.Equal(t, []domain.NotificationID{hidden.ID}, marked)
}

func TestGetWatchDefaultsToOwnership(t *testing.T) {
	fx := newNotifyFixture(t)
	fx.notify.WatchStateFn = func(context.Context, domain.ArtefactID, domain.UserID) (notifyrepo.WatchState, error) {
		return notifyrepo.WatchState{}, nil
	}
	got, err := fx.app.GetWatch(context.Background(), fx.actor(fx.owner), fx.art.ID())
	require.NoError(t, err)
	assert.True(t, got)
	got, err = fx.app.GetWatch(context.Background(), fx.actor(fx.reader), fx.art.ID())
	require.NoError(t, err)
	assert.False(t, got)

	_, err = fx.app.GetWatch(context.Background(), fx.actor(fx.outsider), fx.art.ID())
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestMentionCandidatesExcludeTheActorAndUsersWithoutAccess(t *testing.T) {
	fx := newNotifyFixture(t)
	fx.app = app.New(app.Deps{
		Artefacts: &artefactrepotest.MockArtefactRepository{
			FindByIDFn: func(context.Context, domain.ArtefactID) (*domain.Artefact, error) { return fx.art, nil },
		},
		Shares: &sharerepotest.MockShareRepository{
			ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) {
				return []*domain.Share{
					domain.ReconstituteShare(domain.ShareID(domain.NewID()), fx.art.ID(), domain.PrincipalUser, string(fx.reader), "r", domain.RoleRead, fx.owner, fx.now, fx.now),
				}, nil
			},
		},
		Identity: &identityporttest.MockIdentity{
			FindUserByIDFn: func(_ context.Context, id domain.UserID) (identityport.UserInfo, error) {
				t.Fatalf("MentionCandidates with query must not call FindUserByID (got %s)", id)
				return identityport.UserInfo{}, nil
			},
			SearchDirectoryFn: func(context.Context, string, int) ([]identityport.UserInfo, error) {
				return []identityport.UserInfo{fx.users[fx.owner], fx.users[fx.reader], fx.users[fx.outsider]}, nil
			},
		},
		Now: func() time.Time { return fx.now },
	})

	got, err := fx.app.MentionCandidates(context.Background(), fx.actor(fx.reader), fx.art.ID(), "x.io")
	require.NoError(t, err)
	assert.Equal(t, []domain.MentionCandidate{{UserID: fx.owner, DisplayName: "Owner"}}, got)
}

func TestDeliverWebhooksSendsAllowedAndDropsTheRest(t *testing.T) {
	fx := newNotifyFixture(t)
	ok := domain.Notification{ID: domain.NotificationID(domain.NewID()), UserID: fx.reader, ArtefactID: fx.art.ID(), ArtefactTitle: "Doc", Kind: domain.NotifyComment, Count: 1}
	failing := ok
	failing.ID = domain.NotificationID(domain.NewID())
	failing.UserID = fx.contrib
	lostAccess := ok
	lostAccess.ID = domain.NotificationID(domain.NewID())
	lostAccess.UserID = fx.outsider
	badHost := ok
	badHost.ID = domain.NotificationID(domain.NewID())
	gone := ok
	gone.ID = domain.NotificationID(domain.NewID())
	gone.ArtefactID = domain.NewArtefactID()

	fx.notify.ClaimWebhookDeliveriesFn = func(_ context.Context, closedBefore, _ time.Time, _ int) ([]domain.WebhookDelivery, error) {
		assert.Equal(t, fx.now.Add(-domain.NotificationBatchWindow), closedBefore)
		return []domain.WebhookDelivery{
			{Notification: ok, URL: "https://hooks.slack.com/services/a"},
			{Notification: failing, URL: "https://hooks.slack.com/services/b"},
			{Notification: lostAccess, URL: "https://hooks.slack.com/services/c"},
			{Notification: badHost, URL: "https://evil.example.com/hook"},
			{Notification: gone, URL: "https://hooks.slack.com/services/d"},
		}, nil
	}
	var dropped []domain.NotificationID
	fx.notify.DropWebhookDeliveryFn = func(_ context.Context, id domain.NotificationID) error {
		dropped = append(dropped, id)
		return nil
	}
	completed := map[domain.NotificationID]string{}
	fx.notify.CompleteWebhookDeliveryFn = func(_ context.Context, n domain.Notification, deliveryErr string, _ time.Time) error {
		completed[n.ID] = deliveryErr
		return nil
	}
	var urlsMu sync.Mutex
	var urls []string
	fx.sender.SendFn = func(_ context.Context, url string, body []byte) error {
		urlsMu.Lock()
		urls = append(urls, url)
		urlsMu.Unlock()
		assert.Contains(t, string(body), "https://app.example.com/a/"+string(fx.art.ID()))
		if url == "https://hooks.slack.com/services/b" {
			return errors.New("status 500")
		}
		return nil
	}

	sent, err := fx.app.DeliverWebhooks(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, sent)
	assert.ElementsMatch(t, []string{"https://hooks.slack.com/services/a", "https://hooks.slack.com/services/b"}, urls)
	assert.Equal(t, map[domain.NotificationID]string{ok.ID: "", failing.ID: "status 500"}, completed)
	assert.ElementsMatch(t, []domain.NotificationID{lostAccess.ID, badHost.ID, gone.ID}, dropped)
}

func TestDeliverWebhooksIsANoopWithoutAllowlist(t *testing.T) {
	fx := newNotifyFixture(t)
	fx.app = app.New(app.Deps{Notifications: fx.notify, Webhooks: fx.sender, Now: func() time.Time { return fx.now }})
	sent, err := fx.app.DeliverWebhooks(context.Background())
	require.NoError(t, err)
	assert.Zero(t, sent)
}

func TestNotifyExpiringPublicWritesWarnsOwnerOnce(t *testing.T) {
	fx := newNotifyFixture(t)
	exp := fx.now.Add(3 * time.Hour)
	fx.art.RestorePublicAccessExpiry(&exp)
	noExpiry := domain.ReconstituteArtefact(domain.NewArtefactID(), fx.owner, nil, "Other", "", "index.html", 1, false, 0, domain.AccessContribute, domain.AccessNone, 1, fx.now, fx.now)
	repo := &artefactrepotest.MockArtefactRepository{
		ListPublicWriteExpiringFn: func(_ context.Context, from, to time.Time, _ int) ([]*domain.Artefact, error) {
			assert.Equal(t, fx.now, from)
			assert.Equal(t, fx.now.Add(domain.PublicWriteExpiryNotice), to)
			return []*domain.Artefact{fx.art, noExpiry}, nil
		},
	}
	already := false
	fx.notify.NotifiedFn = func(_ context.Context, uid domain.UserID, aid domain.ArtefactID, kind domain.NotificationKind, since time.Time) (bool, error) {
		assert.Equal(t, fx.owner, uid)
		assert.Equal(t, fx.art.ID(), aid)
		assert.Equal(t, domain.NotifyPublicWriteExpiring, kind)
		assert.Equal(t, exp.Add(-domain.PublicWriteExpiryNotice), since)
		return already, nil
	}
	a := app.New(app.Deps{Artefacts: repo, Notifications: fx.notify, Now: func() time.Time { return fx.now }})

	require.NoError(t, a.NotifyExpiringPublicWrites(context.Background()))
	assert.Equal(t, []recorded{{user: fx.owner, kind: domain.NotifyPublicWriteExpiring}}, fx.records)

	already = true
	require.NoError(t, a.NotifyExpiringPublicWrites(context.Background()))
	assert.Len(t, fx.records, 1)
}

func TestSetWebhookValidatesAgainstTheAllowlist(t *testing.T) {
	fx := newNotifyFixture(t)
	var stored string
	fx.notify.SetWebhookFn = func(_ context.Context, _ domain.UserID, url string, _ time.Time) error {
		stored = url
		return nil
	}
	fx.notify.GetWebhookFn = func(context.Context, domain.UserID) (domain.Webhook, error) {
		return domain.Webhook{URL: stored}, nil
	}

	_, err := fx.app.SetWebhook(context.Background(), fx.actor(fx.reader), "https://evil.example.com/hook")
	require.ErrorIs(t, err, domain.ErrInvalidWebhookURL)
	assert.Empty(t, stored)

	got, err := fx.app.SetWebhook(context.Background(), fx.actor(fx.reader), "https://hooks.slack.com/services/T/B/x")
	require.NoError(t, err)
	assert.True(t, got.Enabled)
	require.NotNil(t, got.Webhook)
	assert.Equal(t, "https://hooks.slack.com/services/T/B/x", got.Webhook.URL)

	disabled := app.New(app.Deps{Notifications: fx.notify, Now: func() time.Time { return fx.now }})
	_, err = disabled.SetWebhook(context.Background(), fx.actor(fx.reader), "https://hooks.slack.com/services/T/B/x")
	assert.ErrorIs(t, err, domain.ErrWebhooksDisabled)
}

func TestMentionNamesNeverExposeAnEmailUsedAsDisplayName(t *testing.T) {
	fx := newNotifyFixture(t)
	fx.users[fx.reader] = identityport.UserInfo{ID: fx.reader, Email: "reader@x.io", DisplayName: "reader@x.io"}

	c, err := fx.app.AddComment(context.Background(), fx.actor(fx.owner), fx.art.ID(), "hey", "", nil, "", []string{"reader@x.io", string(fx.contrib)})
	require.NoError(t, err)
	assert.Equal(t, []domain.Mention{
		{UserID: fx.reader, DisplayName: "reader"},
		{UserID: fx.contrib, DisplayName: "contrib"},
	}, c.Mentions())
}
