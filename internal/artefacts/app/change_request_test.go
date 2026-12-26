package app_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/identityport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/identityport/identityporttest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/commentrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/commentrepo/commentrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/eventrepo/eventrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/notifyrepo/notifyrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo/sharerepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow/uowtest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type requestFixture struct {
	app      *app.App
	art      *domain.Artefact
	users    map[domain.UserID]identityport.UserInfo
	owner    *domain.Actor
	editor   *domain.Actor
	editor2  *domain.Actor
	contrib  *domain.Actor
	reader   *domain.Actor
	author   *domain.Actor
	stranger *domain.Actor
	grouped  *domain.Actor
	comments map[domain.CommentID]*domain.Comment
	order    []domain.CommentID
	events   []domain.Event
	notified []recorded
	events2  []domain.NotificationEvent
	mu       sync.Mutex
}

func newRequestFixture(t *testing.T) *requestFixture {
	t.Helper()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	fx := &requestFixture{users: map[domain.UserID]identityport.UserInfo{}, comments: map[domain.CommentID]*domain.Comment{}}
	mk := func(name string) *domain.Actor {
		id := domain.UserID(domain.NewID())
		fx.users[id] = identityport.UserInfo{ID: id, Email: name + "@x.io", DisplayName: name}
		return &domain.Actor{UserID: id, Email: name + "@x.io", DisplayName: name}
	}
	fx.grouped = mk("Grouped")
	fx.grouped.Groups = []string{"design"}
	fx.users[fx.grouped.UserID] = identityport.UserInfo{ID: fx.grouped.UserID, Email: "Grouped@x.io", DisplayName: "Grouped", Groups: []string{"design"}}
	fx.owner, fx.editor, fx.editor2 = mk("Owner"), mk("Editor"), mk("Editor2")
	fx.contrib, fx.reader, fx.author, fx.stranger = mk("Contrib"), mk("Reader"), mk("Author"), mk("Stranger")
	fx.art = domain.ReconstituteArtefact(domain.NewArtefactID(), fx.owner.UserID, nil, "Doc", "", "index.html", 3, false, 0, domain.AccessNone, domain.AccessNone, 1, now, now)
	share := func(a *domain.Actor, r domain.Role) *domain.Share {
		return domain.ReconstituteShare(domain.ShareID(domain.NewID()), fx.art.ID(), domain.PrincipalUser, string(a.UserID), "x", r, fx.owner.UserID, now, now)
	}
	shares := []*domain.Share{
		share(fx.editor, domain.RoleEditor), share(fx.editor2, domain.RoleEditor), share(fx.contrib, domain.RoleContribute),
		share(fx.reader, domain.RoleRead), share(fx.author, domain.RoleRead),
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), fx.art.ID(), domain.PrincipalGroup, "design", "design", domain.RoleEditor, fx.owner.UserID, now, now),
	}
	fx.app = app.New(app.Deps{
		Artefacts: &artefactrepotest.MockArtefactRepository{
			FindByIDFn: func(_ context.Context, id domain.ArtefactID) (*domain.Artefact, error) {
				if id != fx.art.ID() {
					return nil, domain.ErrArtefactNotFound
				}
				return fx.art, nil
			},
			FindVersionFn: func(_ context.Context, id domain.ArtefactID, n int) (*domain.ArtefactVersion, error) {
				if n < 1 || n > 3 {
					return nil, domain.ErrVersionNotFound
				}
				return domain.ReconstituteArtefactVersion(domain.VersionID(domain.NewID()), id, n, "", fx.owner.UserID, 0, 0, now), nil
			},
			ListOwnedFn: func(_ context.Context, owner domain.UserID, _ *domain.FolderID, _ bool) ([]*domain.Artefact, error) {
				if owner == fx.owner.UserID {
					return []*domain.Artefact{fx.art}, nil
				}
				return nil, nil
			},
			ListSharedWithFn: func(_ context.Context, uid domain.UserID, _ []string) ([]artefactrepo.SharedItem, error) {
				for _, sh := range shares {
					if domain.UserID(sh.PrincipalID()) == uid {
						return []artefactrepo.SharedItem{{Artefact: fx.art, Role: sh.Role()}}, nil
					}
				}
				return nil, nil
			},
		},
		Shares: &sharerepotest.MockShareRepository{
			ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return shares, nil },
		},
		Comments: &commentrepotest.MockCommentRepository{
			CreateFn: func(_ context.Context, c *domain.Comment) error {
				fx.comments[c.ID()] = c
				fx.order = append(fx.order, c.ID())
				return nil
			},
			FindByIDFn: func(_ context.Context, art domain.ArtefactID, id domain.CommentID) (*domain.Comment, error) {
				c, ok := fx.comments[id]
				if !ok || c.ArtefactID() != art {
					return nil, domain.ErrCommentNotFound
				}
				return c, nil
			},
			UpdateFn: func(_ context.Context, c *domain.Comment) error {
				fx.comments[c.ID()] = c
				return nil
			},
			UpdateStatusFn: func(_ context.Context, c *domain.Comment, expected domain.RequestStatus) error {
				fx.mu.Lock()
				defer fx.mu.Unlock()
				if cur, ok := fx.comments[c.ID()]; !ok || cur.ArtefactID() != c.ArtefactID() {
					return domain.ErrCommentNotFound
				}
				if req, ok := c.Request(); ok && !domain.CanTransition(expected, req.Status) && expected != req.Status {
					return domain.ErrRequestStateConflict
				}
				fx.comments[c.ID()] = c
				return nil
			},
			ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Comment, error) {
				out := make([]*domain.Comment, 0, len(fx.order))
				for _, id := range fx.order {
					out = append(out, fx.comments[id])
				}
				return out, nil
			},
			ListByArtefactsFn: func(_ context.Context, artIDs []domain.ArtefactID) ([]*domain.Comment, error) {
				allowed := make(map[domain.ArtefactID]bool, len(artIDs))
				for _, id := range artIDs {
					allowed[id] = true
				}
				out := make([]*domain.Comment, 0, len(fx.order))
				for _, id := range fx.order {
					if c := fx.comments[id]; allowed[c.ArtefactID()] {
						out = append(out, c)
					}
				}
				return out, nil
			},
		},
		Events: &eventrepotest.MockEventRepository{
			RecordFn: func(_ context.Context, ev domain.Event) error {
				fx.events = append(fx.events, ev)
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
			SearchDirectoryFn: func(_ context.Context, q string, limit int) ([]identityport.UserInfo, error) {
				var out []identityport.UserInfo
				for _, u := range fx.users {
					if strings.Contains(strings.ToLower(u.Email), strings.ToLower(q)) && len(out) < limit {
						out = append(out, u)
					}
				}
				return out, nil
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
		Notifications: &notifyrepotest.MockNotificationRepository{
			WatchFn: func(context.Context, domain.ArtefactID, domain.UserID, bool, bool, time.Time) error { return nil },
			WatchersFn: func(context.Context, domain.ArtefactID) ([]domain.UserID, []domain.UserID, error) {
				return []domain.UserID{fx.editor.UserID}, nil, nil
			},
			RecordFn: func(_ context.Context, ev domain.NotificationEvent, _ time.Time) error {
				fx.mu.Lock()
				defer fx.mu.Unlock()
				fx.notified = append(fx.notified, recorded{user: ev.UserID, kind: ev.Kind})
				fx.events2 = append(fx.events2, ev)
				return nil
			},
		},
		Now: func() time.Time { return now },
	})
	return fx
}

func (fx *requestFixture) file(t *testing.T, by *domain.Actor, assignee string) *domain.Comment {
	t.Helper()
	c, err := fx.app.AddChangeRequest(context.Background(), by, fx.art.ID(), artefactuc.ChangeRequestInput{Body: "Shorten the title", Assignee: assignee})
	require.NoError(t, err)
	return c
}

func (fx *requestFixture) replies(root *domain.Comment) []*domain.Comment {
	var out []*domain.Comment
	for _, id := range fx.order {
		if p := fx.comments[id].ParentID(); p != nil && *p == root.ID() {
			out = append(out, fx.comments[id])
		}
	}
	return out
}

func status(c *domain.Comment) domain.RequestStatus {
	req, _ := c.Request()
	return req.Status
}

func TestAnyReaderFilesARequestButStrangersGetNotFound(t *testing.T) {
	fx := newRequestFixture(t)
	for _, by := range []*domain.Actor{fx.reader, fx.contrib, fx.editor, fx.owner} {
		c := fx.file(t, by, "")
		assert.Equal(t, domain.KindRequest, c.Kind())
		assert.Equal(t, domain.RequestOpen, status(c))
	}
	_, err := fx.app.AddChangeRequest(context.Background(), fx.stranger, fx.art.ID(), artefactuc.ChangeRequestInput{Body: "x"})
	assert.ErrorIs(t, err, domain.ErrNotFound)
	_, err = fx.app.AddChangeRequest(context.Background(), fx.reader, fx.art.ID(), artefactuc.ChangeRequestInput{Body: " "})
	assert.ErrorIs(t, err, domain.ErrInvalidComment)
}

func TestAssigneeValidation(t *testing.T) {
	fx := newRequestFixture(t)
	ctx := context.Background()

	c := fx.file(t, fx.editor, fx.editor2.Email)
	req, _ := c.Request()
	assert.Equal(t, string(fx.editor2.UserID), req.Assignee, "emails resolve like mentions")
	assert.Equal(t, "Editor2", req.AssigneeName)
	c = fx.file(t, fx.owner, string(fx.editor2.UserID))
	req, _ = c.Request()
	assert.Equal(t, string(fx.editor2.UserID), req.Assignee)
	c = fx.file(t, fx.reader, "any_agent")
	req, _ = c.Request()
	assert.Equal(t, domain.AssigneeAnyAgent, req.Assignee)

	for _, bad := range []string{string(fx.reader.UserID), string(fx.contrib.UserID), string(fx.stranger.UserID), "nobody@x.io", "garbage", domain.NewID()} {
		_, err := fx.app.AddChangeRequest(ctx, fx.editor, fx.art.ID(), artefactuc.ChangeRequestInput{Body: "x", Assignee: bad})
		assert.ErrorIs(t, err, domain.ErrInvalidAssignee, bad)
	}
	_, err := fx.app.AddChangeRequest(ctx, fx.reader, fx.art.ID(), artefactuc.ChangeRequestInput{Body: "x", Assignee: string(fx.editor2.UserID)})
	assert.ErrorIs(t, err, domain.ErrForbidden, "assigning a user requires editor+")

	_, err = fx.app.AssignChangeRequest(ctx, fx.editor, fx.art.ID(), c.ID(), string(fx.reader.UserID))
	assert.ErrorIs(t, err, domain.ErrInvalidAssignee)
	_, err = fx.app.AssignChangeRequest(ctx, fx.reader, fx.art.ID(), c.ID(), string(fx.editor.UserID))
	assert.ErrorIs(t, err, domain.ErrForbidden)
	got, err := fx.app.AssignChangeRequest(ctx, fx.owner, fx.art.ID(), c.ID(), fx.editor.Email)
	require.NoError(t, err)
	req, _ = got.Request()
	assert.Equal(t, string(fx.editor.UserID), req.Assignee)
}

func TestClaimCompleteDeclineReopenPermissions(t *testing.T) {
	ctx := context.Background()
	type op struct {
		name string
		run  func(fx *requestFixture, by *domain.Actor, c *domain.Comment) error
	}
	ops := []op{
		{"claim", func(fx *requestFixture, by *domain.Actor, c *domain.Comment) error {
			_, err := fx.app.ClaimChangeRequest(ctx, by, fx.art.ID(), c.ID())
			return err
		}},
		{"complete", func(fx *requestFixture, by *domain.Actor, c *domain.Comment) error {
			_, err := fx.app.CompleteChangeRequest(ctx, by, fx.art.ID(), c.ID(), 3)
			return err
		}},
		{"decline", func(fx *requestFixture, by *domain.Actor, c *domain.Comment) error {
			_, err := fx.app.DeclineChangeRequest(ctx, by, fx.art.ID(), c.ID(), "no")
			return err
		}},
	}
	for _, o := range ops {
		fx := newRequestFixture(t)
		c := fx.file(t, fx.author, "")
		for _, by := range []*domain.Actor{fx.reader, fx.contrib, fx.author} {
			assert.ErrorIs(t, o.run(fx, by, c), domain.ErrForbidden, "%s by %s", o.name, by.DisplayName)
		}
		assert.ErrorIs(t, o.run(fx, fx.stranger, c), domain.ErrNotFound, "%s by a stranger", o.name)
		assert.Equal(t, domain.RequestOpen, status(c))
		assert.NoError(t, o.run(fx, fx.editor, c), "%s by an editor", o.name)
		fx2 := newRequestFixture(t)
		assert.NoError(t, o.run(fx2, fx2.owner, fx2.file(t, fx2.author, "")), "%s by the owner", o.name)
	}

	fx := newRequestFixture(t)
	c := fx.file(t, fx.author, "")
	_, err := fx.app.ReopenChangeRequest(ctx, fx.owner, fx.art.ID(), c.ID())
	assert.ErrorIs(t, err, domain.ErrRequestStateConflict)
	_, err = fx.app.ClaimChangeRequest(ctx, fx.editor, fx.art.ID(), c.ID())
	require.NoError(t, err)
	for _, by := range []*domain.Actor{fx.reader, fx.author, fx.contrib} {
		_, err = fx.app.ReopenChangeRequest(ctx, by, fx.art.ID(), c.ID())
		assert.ErrorIs(t, err, domain.ErrForbidden)
	}
	_, err = fx.app.ReopenChangeRequest(ctx, fx.stranger, fx.art.ID(), c.ID())
	assert.ErrorIs(t, err, domain.ErrNotFound)
	got, err := fx.app.ReopenChangeRequest(ctx, fx.editor2, fx.art.ID(), c.ID())
	require.NoError(t, err)
	req, _ := got.Request()
	assert.Equal(t, domain.RequestOpen, req.Status)
	assert.Nil(t, req.ClaimedBy, "reopening clears the claim")
}

func TestClaimsNeverExpire(t *testing.T) {
	fx := newRequestFixture(t)
	c := fx.file(t, fx.author, "")
	_, err := fx.app.ClaimChangeRequest(context.Background(), fx.editor, fx.art.ID(), c.ID())
	require.NoError(t, err)
	_, err = fx.app.ClaimChangeRequest(context.Background(), fx.editor2, fx.art.ID(), c.ID())
	assert.ErrorIs(t, err, domain.ErrRequestStateConflict, "a held claim is not stolen")
	req, _ := c.Request()
	assert.Equal(t, fx.editor.UserID, *req.ClaimedBy)
}

func TestCompleteResolvesTheThreadWithASystemReply(t *testing.T) {
	fx := newRequestFixture(t)
	ctx := context.Background()
	c := fx.file(t, fx.author, "")
	_, err := fx.app.ClaimChangeRequest(ctx, fx.editor, fx.art.ID(), c.ID())
	require.NoError(t, err)

	for _, v := range []int{0, 4} {
		_, err = fx.app.CompleteChangeRequest(ctx, fx.editor, fx.art.ID(), c.ID(), v)
		assert.ErrorIs(t, err, domain.ErrInvalidResolvedVersion, "version %d", v)
	}
	assert.Empty(t, fx.replies(c))

	got, err := fx.app.CompleteChangeRequest(ctx, fx.editor2, fx.art.ID(), c.ID(), 2)
	require.NoError(t, err)
	req, _ := got.Request()
	assert.Equal(t, domain.RequestDone, req.Status)
	assert.Equal(t, 2, *req.ResolvedVersion)
	assert.True(t, got.Resolved())
	replies := fx.replies(c)
	require.Len(t, replies, 1)
	assert.Equal(t, "Done in version 2", replies[0].Body())
	assert.Equal(t, fx.editor2.UserID, replies[0].AuthorID(), "the system reply is authored by the acting user")

	reopened, err := fx.app.SetCommentResolved(ctx, fx.editor, fx.art.ID(), c.ID(), false)
	require.NoError(t, err)
	req, _ = reopened.Request()
	assert.Equal(t, domain.RequestOpen, req.Status, "reopening the thread reopens the request")
	assert.Nil(t, req.ResolvedVersion)
	assert.False(t, reopened.Resolved())
}

func TestDeclineAndWithdraw(t *testing.T) {
	fx := newRequestFixture(t)
	ctx := context.Background()
	c := fx.file(t, fx.author, "")
	_, err := fx.app.DeclineChangeRequest(ctx, fx.editor, fx.art.ID(), c.ID(), " ")
	assert.ErrorIs(t, err, domain.ErrRequestReasonRequired)
	got, err := fx.app.DeclineChangeRequest(ctx, fx.editor, fx.art.ID(), c.ID(), "Out of scope")
	require.NoError(t, err)
	assert.True(t, got.Resolved())
	assert.Equal(t, "Declined: Out of scope", fx.replies(c)[0].Body())

	w := fx.file(t, fx.author, "")
	_, err = fx.app.WithdrawChangeRequest(ctx, fx.reader, fx.art.ID(), w.ID())
	assert.ErrorIs(t, err, domain.ErrForbidden, "only the author withdraws")
	_, err = fx.app.WithdrawChangeRequest(ctx, fx.stranger, fx.art.ID(), w.ID())
	assert.ErrorIs(t, err, domain.ErrNotFound)
	_, err = fx.app.ClaimChangeRequest(ctx, fx.editor, fx.art.ID(), w.ID())
	require.NoError(t, err)
	got, err = fx.app.WithdrawChangeRequest(ctx, fx.author, fx.art.ID(), w.ID())
	require.NoError(t, err)
	req, _ := got.Request()
	assert.Equal(t, domain.RequestDeclined, req.Status)
	assert.Equal(t, domain.WithdrawnReason, req.StatusReason)
	_, err = fx.app.WithdrawChangeRequest(ctx, fx.author, fx.art.ID(), w.ID())
	assert.ErrorIs(t, err, domain.ErrRequestStateConflict)
}

func TestGenericResolveIsRefusedForRequests(t *testing.T) {
	fx := newRequestFixture(t)
	ctx := context.Background()
	c := fx.file(t, fx.author, "")
	for _, by := range []*domain.Actor{fx.author, fx.editor, fx.owner} {
		_, err := fx.app.SetCommentResolved(ctx, by, fx.art.ID(), c.ID(), true)
		assert.ErrorIs(t, err, domain.ErrUseRequestStatus)
	}
	reply, err := fx.app.ReplyToComment(ctx, fx.reader, fx.art.ID(), c.ID(), "agreed", nil)
	require.NoError(t, err)
	_, err = fx.app.SetCommentResolved(ctx, fx.editor, fx.art.ID(), reply.ID(), true)
	assert.ErrorIs(t, err, domain.ErrUseRequestStatus, "a reply targets its request root")
	assert.False(t, c.Resolved())

	_, err = fx.app.ClaimChangeRequest(ctx, fx.editor, fx.art.ID(), c.ID())
	require.NoError(t, err)
	_, err = fx.app.SetCommentResolved(ctx, fx.author, fx.art.ID(), c.ID(), false)
	assert.ErrorIs(t, err, domain.ErrForbidden, "reopening a request is for editors")
	got, err := fx.app.SetCommentResolved(ctx, fx.editor, fx.art.ID(), c.ID(), false)
	require.NoError(t, err)
	assert.Equal(t, domain.RequestOpen, status(got))
}

func TestRequestActionsOnPlainCommentsAreRefused(t *testing.T) {
	fx := newRequestFixture(t)
	plain, err := fx.app.AddComment(context.Background(), fx.reader, fx.art.ID(), "hi", "", nil, "", nil)
	require.NoError(t, err)
	_, err = fx.app.ClaimChangeRequest(context.Background(), fx.editor, fx.art.ID(), plain.ID())
	assert.ErrorIs(t, err, domain.ErrNotChangeRequest)
}

func TestRequestEventsAndNotifications(t *testing.T) {
	fx := newRequestFixture(t)
	ctx := context.Background()
	c := fx.file(t, fx.author, "")
	assert.ElementsMatch(t, []recorded{
		{user: fx.editor.UserID, kind: domain.NotifyRequestCreated},
		{user: fx.owner.UserID, kind: domain.NotifyRequestCreated},
	}, fx.notified, "watchers and the owner are told")
	fx.notified = nil
	_, err := fx.app.AssignChangeRequest(ctx, fx.owner, fx.art.ID(), c.ID(), string(fx.editor2.UserID))
	require.NoError(t, err)
	assert.Equal(t, []recorded{{user: fx.editor2.UserID, kind: domain.NotifyRequestCreated}}, fx.notified, "the assignee is told directly")
	direct := newRequestFixture(t)
	direct.file(t, direct.editor, string(direct.editor2.UserID))
	assert.ElementsMatch(t, []recorded{
		{user: direct.editor2.UserID, kind: domain.NotifyRequestCreated},
		{user: direct.owner.UserID, kind: domain.NotifyRequestCreated},
	}, direct.notified, "an assignee that also watches is told once; the actor never")

	fx.notified = nil
	_, err = fx.app.ClaimChangeRequest(ctx, fx.editor, fx.art.ID(), c.ID())
	require.NoError(t, err)
	assert.Equal(t, []recorded{{user: fx.author.UserID, kind: domain.NotifyRequestClaimed}}, fx.notified)
	fx.notified = nil
	_, err = fx.app.CompleteChangeRequest(ctx, fx.editor, fx.art.ID(), c.ID(), 3)
	require.NoError(t, err)
	assert.Equal(t, []recorded{{user: fx.author.UserID, kind: domain.NotifyRequestDone}}, fx.notified)
	assert.Equal(t, 3, fx.events2[len(fx.events2)-1].Version)

	d := fx.file(t, fx.reader, "")
	fx.notified = nil
	_, err = fx.app.DeclineChangeRequest(ctx, fx.editor, fx.art.ID(), d.ID(), "No")
	require.NoError(t, err)
	assert.Equal(t, []recorded{{user: fx.reader.UserID, kind: domain.NotifyRequestDeclined}}, fx.notified)

	w := fx.file(t, fx.author, "")
	fx.notified = nil
	_, err = fx.app.WithdrawChangeRequest(ctx, fx.author, fx.art.ID(), w.ID())
	require.NoError(t, err)
	assert.Empty(t, fx.notified, "authors are not notified of their own action")

	var actions []domain.EventAction
	for _, ev := range fx.events {
		actions = append(actions, ev.Action)
		assert.NotContains(t, ev.Details, "body")
		assert.Equal(t, string(c.ID()) == ev.Details["comment_id"] || ev.Details["comment_id"] != "", true)
	}
	assert.Equal(t, []domain.EventAction{domain.EventRequestClaim, domain.EventRequestDone, domain.EventRequestDeclined, domain.EventRequestDeclined}, actions)
	assert.Equal(t, "3", fx.events[1].Details["version"])
	assert.Equal(t, "true", fx.events[3].Details["withdrawn"])
}

func TestListChangeRequestsIsScopedToEditableArtefacts(t *testing.T) {
	fx := newRequestFixture(t)
	ctx := context.Background()
	a := fx.file(t, fx.reader, "")
	b := fx.file(t, fx.editor, string(fx.editor2.UserID))
	c := fx.file(t, fx.reader, "")
	_, err := fx.app.ClaimChangeRequest(ctx, fx.editor, fx.art.ID(), c.ID())
	require.NoError(t, err)
	d := fx.file(t, fx.reader, "")
	_, err = fx.app.DeclineChangeRequest(ctx, fx.editor, fx.art.ID(), d.ID(), "no")
	require.NoError(t, err)
	_, err = fx.app.AddComment(ctx, fx.reader, fx.art.ID(), "plain", "", nil, "", nil)
	require.NoError(t, err)

	ids := func(p artefactuc.ThreadsPage) []domain.CommentID {
		var out []domain.CommentID
		for _, th := range p.Threads {
			out = append(out, th.Root.ID())
		}
		return out
	}
	page, err := fx.app.ListChangeRequests(ctx, fx.editor, artefactuc.RequestsInput{})
	require.NoError(t, err)
	assert.ElementsMatch(t, []domain.CommentID{a.ID(), b.ID(), c.ID()}, ids(page), "open and in_progress, no plain comments")
	assert.Len(t, page.Threads[0].Replies, 0)

	page, err = fx.app.ListChangeRequests(ctx, fx.owner, artefactuc.RequestsInput{Statuses: []domain.RequestStatus{domain.RequestDeclined}})
	require.NoError(t, err)
	assert.Equal(t, []domain.CommentID{d.ID()}, ids(page))
	assert.Len(t, page.Threads[0].Replies, 1)

	page, err = fx.app.ListChangeRequests(ctx, fx.editor2, artefactuc.RequestsInput{Assignee: artefactuc.RequestAssigneeMe})
	require.NoError(t, err)
	assert.Equal(t, []domain.CommentID{b.ID()}, ids(page))
	page, err = fx.app.ListChangeRequests(ctx, fx.editor2, artefactuc.RequestsInput{Assignee: artefactuc.RequestAssigneeAnyAgent})
	require.NoError(t, err)
	assert.ElementsMatch(t, []domain.CommentID{a.ID(), c.ID()}, ids(page))
	_, err = fx.app.ListChangeRequests(ctx, fx.editor2, artefactuc.RequestsInput{Assignee: "someone"})
	assert.ErrorIs(t, err, domain.ErrInvalidAssignee)

	for _, nobody := range []*domain.Actor{fx.reader, fx.contrib, fx.stranger} {
		page, err = fx.app.ListChangeRequests(ctx, nobody, artefactuc.RequestsInput{})
		require.NoError(t, err)
		assert.Empty(t, page.Threads, nobody.DisplayName)
		artID := fx.art.ID()
		_, err = fx.app.ListChangeRequests(ctx, nobody, artefactuc.RequestsInput{ArtefactID: &artID})
		assert.ErrorIs(t, err, domain.ErrArtefactNotFound, nobody.DisplayName)
	}

	first, err := fx.app.ListChangeRequests(ctx, fx.owner, artefactuc.RequestsInput{Limit: 1})
	require.NoError(t, err)
	require.Len(t, first.Threads, 1)
	require.NotEmpty(t, first.NextCursor)
	second, err := fx.app.ListChangeRequests(ctx, fx.owner, artefactuc.RequestsInput{Limit: 1, Cursor: first.NextCursor})
	require.NoError(t, err)
	require.Len(t, second.Threads, 1)
	assert.False(t, slices.Equal(ids(first), ids(second)))
}

func TestClaimReopenAndWithdrawNotifications(t *testing.T) {
	fx := newRequestFixture(t)
	ctx := context.Background()
	c := fx.file(t, fx.author, "")
	_, err := fx.app.AssignChangeRequest(ctx, fx.owner, fx.art.ID(), c.ID(), string(fx.editor2.UserID))
	require.NoError(t, err)

	fx.notified = nil
	_, err = fx.app.ClaimChangeRequest(ctx, fx.editor, fx.art.ID(), c.ID())
	require.NoError(t, err)
	assert.Equal(t, []recorded{{user: fx.author.UserID, kind: domain.NotifyRequestClaimed}}, fx.notified)

	fx.notified = nil
	_, err = fx.app.ReopenChangeRequest(ctx, fx.editor, fx.art.ID(), c.ID())
	require.NoError(t, err)
	assert.ElementsMatch(t, []recorded{
		{user: fx.author.UserID, kind: domain.NotifyRequestReopened},
		{user: fx.editor2.UserID, kind: domain.NotifyRequestReopened},
	}, fx.notified, "the author and the user assignee, never the actor")

	fx.notified = nil
	_, err = fx.app.ReopenChangeRequest(ctx, fx.editor2, fx.art.ID(), c.ID())
	assert.ErrorIs(t, err, domain.ErrRequestStateConflict)
	assert.Empty(t, fx.notified)

	_, err = fx.app.ClaimChangeRequest(ctx, fx.author, fx.art.ID(), c.ID())
	assert.ErrorIs(t, err, domain.ErrForbidden)

	fx.notified = nil
	_, err = fx.app.WithdrawChangeRequest(ctx, fx.author, fx.art.ID(), c.ID())
	require.NoError(t, err)
	assert.Equal(t, []recorded{{user: fx.editor2.UserID, kind: domain.NotifyRequestWithdrawn}}, fx.notified)

	any := fx.file(t, fx.author, "")
	fx.notified = nil
	_, err = fx.app.WithdrawChangeRequest(ctx, fx.author, fx.art.ID(), any.ID())
	require.NoError(t, err)
	assert.Empty(t, fx.notified, "no user assignee, nobody to tell")

	done := fx.file(t, fx.reader, "")
	_, err = fx.app.DeclineChangeRequest(ctx, fx.editor, fx.art.ID(), done.ID(), "no")
	require.NoError(t, err)
	fx.notified = nil
	got, err := fx.app.SetCommentResolved(ctx, fx.editor2, fx.art.ID(), done.ID(), false)
	require.NoError(t, err)
	assert.Equal(t, domain.RequestOpen, status(got))
	assert.Equal(t, []recorded{{user: fx.reader.UserID, kind: domain.NotifyRequestReopened}}, fx.notified, "the generic reopen notifies too")

	claimedByAuthor := fx.file(t, fx.editor, "")
	fx.notified = nil
	_, err = fx.app.ClaimChangeRequest(ctx, fx.editor, fx.art.ID(), claimedByAuthor.ID())
	require.NoError(t, err)
	assert.Empty(t, fx.notified, "an author claiming their own request is not told")
}

func TestAssigneeCandidatesAreEditorsOnly(t *testing.T) {
	fx := newRequestFixture(t)
	ctx := context.Background()
	names := func(list []domain.AssigneeCandidate) []string {
		out := []string{}
		for _, c := range list {
			out = append(out, c.DisplayName)
		}
		return out
	}

	list, err := fx.app.AssigneeCandidates(ctx, fx.editor, fx.art.ID(), "")
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"Owner", "Editor", "Editor2"}, names(list), "owner and user shares at editor+; no readers or contributors")
	assert.NotEmpty(t, list[0].Email)

	list, err = fx.app.AssigneeCandidates(ctx, fx.owner, fx.art.ID(), "@x.io")
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"Owner", "Editor", "Editor2", "Grouped"}, names(list), "group members at editor+ are found through the directory; readers, contributors and strangers never")

	list, err = fx.app.AssigneeCandidates(ctx, fx.owner, fx.art.ID(), "reader")
	require.NoError(t, err)
	assert.Empty(t, list)
	list, err = fx.app.AssigneeCandidates(ctx, fx.owner, fx.art.ID(), "stranger")
	require.NoError(t, err)
	assert.Empty(t, list, "only people who already have access")

	for _, by := range []*domain.Actor{fx.reader, fx.contrib, fx.author} {
		_, err = fx.app.AssigneeCandidates(ctx, by, fx.art.ID(), "")
		assert.ErrorIs(t, err, domain.ErrForbidden, by.DisplayName)
	}
	_, err = fx.app.AssigneeCandidates(ctx, fx.stranger, fx.art.ID(), "")
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestChangeRequestConflictPreventsSystemReplyAndUsesStatusGuard(t *testing.T) {
	fx := newRequestFixture(t)
	ctx := context.Background()
	c := fx.file(t, fx.author, "")

	// Track expected status passed to UpdateStatus and simulate a lost-update conflict.
	var gotExpected domain.RequestStatus
	var replyCreated bool
	var txRan bool
	commentRepo := &commentrepotest.MockCommentRepository{
		FindByIDFn: func(_ context.Context, art domain.ArtefactID, id domain.CommentID) (*domain.Comment, error) {
			return fx.comments[id], nil
		},
		UpdateStatusFn: func(_ context.Context, _ *domain.Comment, expected domain.RequestStatus) error {
			gotExpected = expected
			return domain.ErrRequestStateConflict
		},
		CreateFn: func(_ context.Context, _ *domain.Comment) error {
			replyCreated = true
			return nil
		},
	}
	uowRepos := &uowtest.MockRepositories{
		CommentsFn: func() commentrepo.CommentRepository { return commentRepo },
	}
	conflictApp := app.New(app.Deps{
		Artefacts: &artefactrepotest.MockArtefactRepository{
			FindByIDFn: func(_ context.Context, _ domain.ArtefactID) (*domain.Artefact, error) { return fx.art, nil },
			FindVersionFn: func(_ context.Context, id domain.ArtefactID, n int) (*domain.ArtefactVersion, error) {
				return domain.ReconstituteArtefactVersion(domain.VersionID(domain.NewID()), id, n, "", fx.owner.UserID, 0, 0, time.Now()), nil
			},
		},
		Shares: &sharerepotest.MockShareRepository{
			ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return nil, nil },
		},
		Comments: commentRepo,
		UoW: &uowtest.MockUnitOfWork{
			DoFn: func(ctx context.Context, fn func(context.Context, uow.Repositories) error) error {
				txRan = true
				return fn(ctx, uowRepos)
			},
		},
	})

	_, err := conflictApp.CompleteChangeRequest(ctx, fx.owner, fx.art.ID(), c.ID(), 2)
	assert.ErrorIs(t, err, domain.ErrRequestStateConflict)
	assert.True(t, txRan, "CompleteChangeRequest runs inside a transaction")
	assert.Equal(t, domain.RequestOpen, gotExpected)
	assert.False(t, replyCreated, "no contradictory system reply may be posted on conflict")

	// Use a fresh open request because CompleteChangeRequest mutates its in-memory copy before calling UpdateStatus.
	c2 := fx.file(t, fx.author, "")
	txRan = false
	gotExpected = ""
	_, err = conflictApp.DeclineChangeRequest(ctx, fx.owner, fx.art.ID(), c2.ID(), "nope")
	assert.ErrorIs(t, err, domain.ErrRequestStateConflict)
	assert.True(t, txRan, "DeclineChangeRequest runs inside a transaction")
	assert.Equal(t, domain.RequestOpen, gotExpected)
	assert.False(t, replyCreated, "no contradictory system reply may be posted on conflict")
}
