package domain

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// CommentKind tells a plain comment from a change request.
type CommentKind string

const (
	KindComment CommentKind = "comment"
	KindRequest CommentKind = "request"
)

// ParseCommentKind maps "" to KindComment and rejects unknown kinds with ErrInvalidComment.
func ParseCommentKind(raw string) (CommentKind, error) {
	switch CommentKind(strings.TrimSpace(raw)) {
	case "", KindComment:
		return KindComment, nil
	case KindRequest:
		return KindRequest, nil
	}
	return "", ErrInvalidComment
}

// RequestStatus is the lifecycle state of a change request.
type RequestStatus string

const (
	RequestOpen       RequestStatus = "open"
	RequestInProgress RequestStatus = "in_progress"
	RequestDone       RequestStatus = "done"
	RequestDeclined   RequestStatus = "declined"
)

// AssigneeAnyAgent leaves a change request to whichever editor or agent claims it first.
const AssigneeAnyAgent = "any_agent"

// WithdrawnReason is the status reason recorded when the author withdraws a request.
const WithdrawnReason = "Withdrawn by the author"

const maxRequestReasonRunes = 500

// ParseRequestStatus returns ErrInvalidComment for unknown statuses.
func ParseRequestStatus(raw string) (RequestStatus, error) {
	switch s := RequestStatus(strings.TrimSpace(raw)); s {
	case RequestOpen, RequestInProgress, RequestDone, RequestDeclined:
		return s, nil
	}
	return "", ErrInvalidComment
}

// Terminal reports whether the status closes the thread.
func (s RequestStatus) Terminal() bool { return s == RequestDone || s == RequestDeclined }

// CanTransition reports whether a request may move from one status to another.
// Reopening (any non-open status back to open) is the only way out of a terminal status.
func CanTransition(from, to RequestStatus) bool {
	allowed := map[RequestStatus][]RequestStatus{
		RequestOpen:       {RequestInProgress, RequestDone, RequestDeclined},
		RequestInProgress: {RequestDone, RequestDeclined, RequestOpen},
		RequestDone:       {RequestOpen},
		RequestDeclined:   {RequestOpen},
	}
	return slices.Contains(allowed[from], to)
}

// ChangeRequest is the request state carried by a thread root. Claims never expire:
// in_progress lasts until an editor completes, declines or reopens the request.
type ChangeRequest struct {
	Status          RequestStatus
	Assignee        string
	AssigneeName    string
	ClaimedBy       *UserID
	ClaimedByName   string
	ClaimedAt       *time.Time
	ResolvedVersion *int
	StatusReason    string
}

// ValidateAssigneeRef accepts AssigneeAnyAgent or a user ID.
func ValidateAssigneeRef(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == AssigneeAnyAgent {
		return AssigneeAnyAgent, nil
	}
	id, err := ParseUserID(raw)
	if err != nil {
		return "", ErrInvalidAssignee
	}
	return string(id), nil
}

// NewChangeRequest creates an open request thread root. The assignee must already be
// verified as able to edit the artefact (assigneeName is its public display name).
func NewChangeRequest(artefactID ArtefactID, authorID UserID, authorEmail, authorName, body, anchor string, anchorData *CommentAnchor, assignee, assigneeName string, now time.Time) (*Comment, error) {
	ref, err := ValidateAssigneeRef(assignee)
	if err != nil {
		return nil, err
	}
	c, err := NewComment(artefactID, authorID, authorEmail, authorName, body, anchor, anchorData, now)
	if err != nil {
		return nil, err
	}
	if ref == AssigneeAnyAgent {
		assigneeName = ""
	}
	c.request = &ChangeRequest{Status: RequestOpen, Assignee: ref, AssigneeName: assigneeName}
	return c, nil
}

// Kind is KindRequest for change requests and KindComment otherwise.
func (c *Comment) Kind() CommentKind {
	if c.request != nil {
		return KindRequest
	}
	return KindComment
}

// Request returns a copy of the request state, false for plain comments and replies.
func (c *Comment) Request() (ChangeRequest, bool) {
	if c.request == nil {
		return ChangeRequest{}, false
	}
	return *c.request, true
}

// RestoreRequest sets the persisted request state when rehydrating a thread root.
func (c *Comment) RestoreRequest(r ChangeRequest) { c.request = &r }

func (c *Comment) requireRequest() error {
	if c.request == nil {
		return ErrNotChangeRequest
	}
	return nil
}

func requireEditor(role Role) error {
	if !role.AtLeast(RoleEditor) {
		return ErrForbidden
	}
	return nil
}

// ClaimRequest moves an open request to in_progress for the editor (or agent) actor.
// Errors: ErrNotChangeRequest, ErrForbidden below editor, ErrRequestStateConflict.
func (c *Comment) ClaimRequest(actor *Actor, actorName string, role Role, now time.Time) error {
	if err := c.requireRequest(); err != nil {
		return err
	}
	if err := requireEditor(role); err != nil {
		return err
	}
	if !CanTransition(c.request.Status, RequestInProgress) {
		return ErrRequestStateConflict
	}
	by := actor.UserID
	t := now
	c.request.Status = RequestInProgress
	c.request.ClaimedBy = &by
	c.request.ClaimedByName = actorName
	c.request.ClaimedAt = &t
	c.updatedAt = now
	return nil
}

// CompleteRequest closes the request as done and resolves the thread. version must be
// within 1..currentVersion (ErrInvalidResolvedVersion otherwise).
func (c *Comment) CompleteRequest(actor *Actor, role Role, version, currentVersion int, now time.Time) error {
	if err := c.requireRequest(); err != nil {
		return err
	}
	if err := requireEditor(role); err != nil {
		return err
	}
	if version < 1 || version > currentVersion {
		return ErrInvalidResolvedVersion
	}
	if !CanTransition(c.request.Status, RequestDone) {
		return ErrRequestStateConflict
	}
	v := version
	c.request.Status = RequestDone
	c.request.ResolvedVersion = &v
	c.request.StatusReason = ""
	c.SetResolved(true, actor.UserID, now)
	return nil
}

// DeclineRequest closes the request as declined with a mandatory reason and resolves the thread.
func (c *Comment) DeclineRequest(actor *Actor, role Role, reason string, now time.Time) error {
	if err := c.requireRequest(); err != nil {
		return err
	}
	if err := requireEditor(role); err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > maxRequestReasonRunes {
		return ErrRequestReasonRequired
	}
	return c.decline(actor, reason, now)
}

// WithdrawRequest lets the author close their own open or in_progress request.
func (c *Comment) WithdrawRequest(actor *Actor, now time.Time) error {
	if err := c.requireRequest(); err != nil {
		return err
	}
	if actor == nil || actor.UserID != c.authorID {
		return ErrForbidden
	}
	return c.decline(actor, WithdrawnReason, now)
}

func (c *Comment) decline(actor *Actor, reason string, now time.Time) error {
	if !CanTransition(c.request.Status, RequestDeclined) {
		return ErrRequestStateConflict
	}
	c.request.Status = RequestDeclined
	c.request.StatusReason = reason
	c.request.ResolvedVersion = nil
	c.SetResolved(true, actor.UserID, now)
	return nil
}

// ReopenRequest sends an in_progress, done or declined request back to open, clearing
// the claim, the resolved version and the reason, and reopens the thread.
func (c *Comment) ReopenRequest(actor *Actor, role Role, now time.Time) error {
	if err := c.requireRequest(); err != nil {
		return err
	}
	if err := requireEditor(role); err != nil {
		return err
	}
	if !CanTransition(c.request.Status, RequestOpen) {
		return ErrRequestStateConflict
	}
	c.request.Status = RequestOpen
	c.request.ClaimedBy = nil
	c.request.ClaimedByName = ""
	c.request.ClaimedAt = nil
	c.request.ResolvedVersion = nil
	c.request.StatusReason = ""
	c.SetResolved(false, actor.UserID, now)
	return nil
}

// AssignRequest changes the assignee of a request that is still open or in_progress.
// The assignee must already be verified as able to edit the artefact.
func (c *Comment) AssignRequest(role Role, assignee, assigneeName string, now time.Time) error {
	if err := c.requireRequest(); err != nil {
		return err
	}
	if err := requireEditor(role); err != nil {
		return err
	}
	ref, err := ValidateAssigneeRef(assignee)
	if err != nil {
		return err
	}
	if c.request.Status.Terminal() {
		return ErrRequestStateConflict
	}
	if ref == AssigneeAnyAgent {
		assigneeName = ""
	}
	c.request.Assignee = ref
	c.request.AssigneeName = assigneeName
	c.updatedAt = now
	return nil
}
