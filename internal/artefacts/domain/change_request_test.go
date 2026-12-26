package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var crNow = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

func crActor() *domain.Actor { return &domain.Actor{UserID: domain.UserID(domain.NewID())} }

func newRequest(t *testing.T, author *domain.Actor) *domain.Comment {
	t.Helper()
	c, err := domain.NewChangeRequest(domain.NewArtefactID(), author.UserID, "a@x.io", "A", "Shorten this title", "", nil, "", "", crNow)
	require.NoError(t, err)
	return c
}

func TestCanTransitionTable(t *testing.T) {
	all := []domain.RequestStatus{domain.RequestOpen, domain.RequestInProgress, domain.RequestDone, domain.RequestDeclined}
	allowed := map[[2]domain.RequestStatus]bool{
		{domain.RequestOpen, domain.RequestInProgress}:     true,
		{domain.RequestOpen, domain.RequestDone}:           true,
		{domain.RequestOpen, domain.RequestDeclined}:       true,
		{domain.RequestInProgress, domain.RequestDone}:     true,
		{domain.RequestInProgress, domain.RequestDeclined}: true,
		{domain.RequestInProgress, domain.RequestOpen}:     true,
		{domain.RequestDone, domain.RequestOpen}:           true,
		{domain.RequestDeclined, domain.RequestOpen}:       true,
	}
	for _, from := range all {
		for _, to := range all {
			assert.Equal(t, allowed[[2]domain.RequestStatus{from, to}], domain.CanTransition(from, to), "%s -> %s", from, to)
		}
	}
}

func TestNewChangeRequestDefaultsAndInvariants(t *testing.T) {
	author := crActor()
	c := newRequest(t, author)
	req, ok := c.Request()
	require.True(t, ok)
	assert.Equal(t, domain.KindRequest, c.Kind())
	assert.Equal(t, domain.RequestOpen, req.Status)
	assert.Equal(t, domain.AssigneeAnyAgent, req.Assignee)
	assert.Nil(t, req.ClaimedBy)
	assert.False(t, c.Resolved())

	plain, err := domain.NewComment(domain.NewArtefactID(), author.UserID, "a@x.io", "A", "hi", "", nil, crNow)
	require.NoError(t, err)
	_, ok = plain.Request()
	assert.False(t, ok)
	assert.Equal(t, domain.KindComment, plain.Kind())

	reply, err := domain.NewReply(c, author.UserID, "a@x.io", "A", "me too", crNow)
	require.NoError(t, err)
	assert.Equal(t, domain.KindComment, reply.Kind(), "only thread roots are requests")

	_, err = domain.NewChangeRequest(domain.NewArtefactID(), author.UserID, "a@x.io", "A", "x", "", nil, "not-a-user", "", crNow)
	assert.ErrorIs(t, err, domain.ErrInvalidAssignee)
	_, err = domain.NewChangeRequest(domain.NewArtefactID(), author.UserID, "a@x.io", "A", " ", "", nil, "", "", crNow)
	assert.ErrorIs(t, err, domain.ErrInvalidComment)

	uid := domain.NewID()
	c2, err := domain.NewChangeRequest(domain.NewArtefactID(), author.UserID, "a@x.io", "A", "x", "", nil, uid, "Eve", crNow)
	require.NoError(t, err)
	req2, _ := c2.Request()
	assert.Equal(t, uid, req2.Assignee)
	assert.Equal(t, "Eve", req2.AssigneeName)
}

func TestParseCommentKind(t *testing.T) {
	for in, want := range map[string]domain.CommentKind{"": domain.KindComment, "comment": domain.KindComment, "request": domain.KindRequest} {
		got, err := domain.ParseCommentKind(in)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	}
	_, err := domain.ParseCommentKind("task")
	assert.ErrorIs(t, err, domain.ErrInvalidComment)
}

func TestRequestActionsRequireEditor(t *testing.T) {
	roles := []domain.Role{domain.RoleNone, domain.RoleRead, domain.RoleContribute}
	actions := map[string]func(c *domain.Comment, a *domain.Actor, r domain.Role) error{
		"claim": func(c *domain.Comment, a *domain.Actor, r domain.Role) error { return c.ClaimRequest(a, "A", r, crNow) },
		"complete": func(c *domain.Comment, a *domain.Actor, r domain.Role) error {
			return c.CompleteRequest(a, r, 1, 1, crNow)
		},
		"decline": func(c *domain.Comment, a *domain.Actor, r domain.Role) error {
			return c.DeclineRequest(a, r, "no", crNow)
		},
		"reopen": func(c *domain.Comment, a *domain.Actor, r domain.Role) error {
			return c.ReopenRequest(a, r, crNow)
		},
		"assign": func(c *domain.Comment, a *domain.Actor, r domain.Role) error {
			return c.AssignRequest(r, domain.AssigneeAnyAgent, "", crNow)
		},
	}
	for name, act := range actions {
		for _, r := range roles {
			author := crActor()
			c := newRequest(t, author)
			assert.ErrorIs(t, act(c, author, r), domain.ErrForbidden, "%s as %s, even for the author", name, r)
		}
	}
	for name, act := range actions {
		c := newRequest(t, crActor())
		if name == "reopen" {
			assert.ErrorIs(t, act(c, crActor(), domain.RoleEditor), domain.ErrRequestStateConflict, "an open request cannot be reopened")
			continue
		}
		assert.NoError(t, act(c, crActor(), domain.RoleEditor), name)
	}
}

func TestRequestLifecycle(t *testing.T) {
	author, editor := crActor(), crActor()
	c := newRequest(t, author)

	require.NoError(t, c.ClaimRequest(editor, "Ed", domain.RoleEditor, crNow))
	req, _ := c.Request()
	assert.Equal(t, domain.RequestInProgress, req.Status)
	assert.Equal(t, editor.UserID, *req.ClaimedBy)
	assert.Equal(t, "Ed", req.ClaimedByName)
	assert.NotNil(t, req.ClaimedAt)
	assert.ErrorIs(t, c.ClaimRequest(editor, "Ed", domain.RoleEditor, crNow), domain.ErrRequestStateConflict)

	require.NoError(t, c.CompleteRequest(editor, domain.RoleOwner, 2, 3, crNow))
	req, _ = c.Request()
	assert.Equal(t, domain.RequestDone, req.Status)
	assert.Equal(t, 2, *req.ResolvedVersion)
	assert.True(t, c.Resolved())
	assert.ErrorIs(t, c.DeclineRequest(editor, domain.RoleEditor, "late", crNow), domain.ErrRequestStateConflict)
	assert.ErrorIs(t, c.WithdrawRequest(author, crNow), domain.ErrRequestStateConflict)
	assert.ErrorIs(t, c.AssignRequest(domain.RoleEditor, domain.AssigneeAnyAgent, "", crNow), domain.ErrRequestStateConflict)

	require.NoError(t, c.ReopenRequest(editor, domain.RoleEditor, crNow))
	req, _ = c.Request()
	assert.Equal(t, domain.RequestOpen, req.Status)
	assert.Nil(t, req.ClaimedBy)
	assert.Nil(t, req.ClaimedAt)
	assert.Nil(t, req.ResolvedVersion)
	assert.False(t, c.Resolved())
}

func TestCompleteRequiresAnExistingVersion(t *testing.T) {
	editor := crActor()
	for _, v := range []int{0, -1, 4} {
		c := newRequest(t, crActor())
		assert.ErrorIs(t, c.CompleteRequest(editor, domain.RoleEditor, v, 3, crNow), domain.ErrInvalidResolvedVersion, "version %d", v)
		req, _ := c.Request()
		assert.Equal(t, domain.RequestOpen, req.Status)
	}
}

func TestDeclineRequiresAReason(t *testing.T) {
	editor := crActor()
	for _, reason := range []string{"", "   ", strings.Repeat("x", 501)} {
		c := newRequest(t, crActor())
		assert.ErrorIs(t, c.DeclineRequest(editor, domain.RoleEditor, reason, crNow), domain.ErrRequestReasonRequired)
	}
	c := newRequest(t, crActor())
	require.NoError(t, c.DeclineRequest(editor, domain.RoleEditor, "  out of scope ", crNow))
	req, _ := c.Request()
	assert.Equal(t, "out of scope", req.StatusReason)
	assert.True(t, c.Resolved())
	require.NoError(t, c.ReopenRequest(editor, domain.RoleEditor, crNow))
	req, _ = c.Request()
	assert.Empty(t, req.StatusReason)
}

func TestWithdrawIsForTheAuthorOnly(t *testing.T) {
	author := crActor()
	c := newRequest(t, author)
	assert.ErrorIs(t, c.WithdrawRequest(crActor(), crNow), domain.ErrForbidden)
	require.NoError(t, c.ClaimRequest(crActor(), "Ed", domain.RoleEditor, crNow))
	require.NoError(t, c.WithdrawRequest(author, crNow), "an in_progress request can be withdrawn")
	req, _ := c.Request()
	assert.Equal(t, domain.RequestDeclined, req.Status)
	assert.Equal(t, domain.WithdrawnReason, req.StatusReason)
	assert.True(t, c.Resolved())
}

func TestPlainCommentsAreNotChangeRequests(t *testing.T) {
	author := crActor()
	c, err := domain.NewComment(domain.NewArtefactID(), author.UserID, "a@x.io", "A", "hi", "", nil, crNow)
	require.NoError(t, err)
	assert.ErrorIs(t, c.ClaimRequest(author, "A", domain.RoleOwner, crNow), domain.ErrNotChangeRequest)
	assert.ErrorIs(t, c.CompleteRequest(author, domain.RoleOwner, 1, 1, crNow), domain.ErrNotChangeRequest)
	assert.ErrorIs(t, c.DeclineRequest(author, domain.RoleOwner, "x", crNow), domain.ErrNotChangeRequest)
	assert.ErrorIs(t, c.ReopenRequest(author, domain.RoleOwner, crNow), domain.ErrNotChangeRequest)
	assert.ErrorIs(t, c.WithdrawRequest(author, crNow), domain.ErrNotChangeRequest)
	assert.ErrorIs(t, c.AssignRequest(domain.RoleOwner, "", "", crNow), domain.ErrNotChangeRequest)
}

func TestAssignRequestSetsAndClearsTheAssignee(t *testing.T) {
	c := newRequest(t, crActor())
	uid := domain.NewID()
	require.NoError(t, c.AssignRequest(domain.RoleEditor, uid, "Eve", crNow))
	req, _ := c.Request()
	assert.Equal(t, uid, req.Assignee)
	require.NoError(t, c.AssignRequest(domain.RoleEditor, "any_agent", "ignored", crNow))
	req, _ = c.Request()
	assert.Equal(t, domain.AssigneeAnyAgent, req.Assignee)
	assert.Empty(t, req.AssigneeName)
	assert.ErrorIs(t, c.AssignRequest(domain.RoleEditor, "bob", "", crNow), domain.ErrInvalidAssignee)
}

func TestRequestNotificationSummaries(t *testing.T) {
	n := domain.Notification{ArtefactTitle: "Doc", ActorName: "Ed", Excerpt: "fix", Version: 4, Count: 1}
	for kind, want := range map[domain.NotificationKind]string{
		domain.NotifyRequestCreated:   "Ed requested a change on “Doc”: fix",
		domain.NotifyRequestDone:      "Ed completed your change request on “Doc” in version 4: fix",
		domain.NotifyRequestDeclined:  "Ed declined your change request on “Doc”: fix",
		domain.NotifyRequestClaimed:   "Ed started working on your change request on “Doc”: fix",
		domain.NotifyRequestReopened:  "Ed reopened a change request on “Doc”: fix",
		domain.NotifyRequestWithdrawn: "Ed withdrew a change request assigned to you on “Doc”: fix",
	} {
		n.Kind = kind
		assert.Equal(t, want, n.Summary())
	}
	n.Kind = domain.NotifyRequestCreated
	n.Count = 3
	assert.Contains(t, n.Summary(), "3 new change requests")
}
