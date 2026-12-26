package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/identityport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/commentrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
)

// AddChangeRequest files a change request on an artefact (read+).
func (a *App) AddChangeRequest(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, in artefactuc.ChangeRequestInput) (*domain.Comment, error) {
	art, role, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleRead)
	if err != nil {
		return nil, err
	}
	assignee, assigneeName, err := a.resolveAssignee(ctx, art, role, in.Assignee)
	if err != nil {
		return nil, err
	}
	authorEmail, authorName := a.authorIdentity(ctx, actor)
	c, err := domain.NewChangeRequest(artefactID, actor.UserID, authorEmail, authorName, in.Body, in.Anchor, in.AnchorData, assignee, assigneeName, a.now())
	if err != nil {
		return nil, err
	}
	if err := a.bindCommentPage(ctx, art, c, in.Page); err != nil {
		return nil, err
	}
	c.SetMentions(a.resolveMentions(ctx, art, in.Mentions))
	if err := a.comments.Create(ctx, c); err != nil {
		return nil, err
	}
	a.afterChangeRequest(ctx, art, actor, c)
	return c, nil
}

func (a *App) resolveAssignee(ctx context.Context, art *domain.Artefact, role domain.Role, raw string) (string, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == domain.AssigneeAnyAgent {
		return domain.AssigneeAnyAgent, "", nil
	}
	if !role.AtLeast(domain.RoleEditor) {
		return "", "", domain.ErrForbidden
	}
	if a.identity == nil {
		return "", "", domain.ErrInvalidAssignee
	}
	var uid domain.UserID
	if strings.Contains(raw, "@") {
		u, err := a.identity.FindUserByEmail(ctx, raw)
		if err != nil {
			return "", "", domain.ErrInvalidAssignee
		}
		uid = u.ID
	} else {
		id, err := domain.ParseUserID(raw)
		if err != nil {
			return "", "", domain.ErrInvalidAssignee
		}
		uid = id
	}
	u, err := a.identity.FindUserByID(ctx, uid)
	if err != nil {
		return "", "", domain.ErrInvalidAssignee
	}
	shares, err := a.shares.ListByArtefact(ctx, art.ID())
	if err != nil {
		return "", "", err
	}
	target := &domain.Actor{UserID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Groups: u.Groups}
	if _, err := domain.AuthorizeAt(target, art, shares, domain.RoleEditor, a.now()); err != nil {
		return "", "", domain.ErrInvalidAssignee
	}
	return string(u.ID), publicName(u.DisplayName, u.Email), nil
}

func (a *App) afterChangeRequest(ctx context.Context, art *domain.Artefact, actor *domain.Actor, c *domain.Comment) {
	if !a.notifyEnabled() {
		return
	}
	a.autoWatch(ctx, art.ID(), actor.UserID)
	cid := c.ID()
	ev := domain.NotificationEvent{
		ActorName: a.actorName(ctx, actor),
		Excerpt:   domain.Excerpt(c.Body(), 200),
		CommentID: &cid,
	}
	var mentioned []domain.UserID
	for _, m := range c.Mentions() {
		mentioned = append(mentioned, m.UserID)
		a.autoWatch(ctx, art.ID(), m.UserID)
	}
	mention := ev
	mention.Kind = domain.NotifyMention
	a.notifyUsers(ctx, art, actor, mention, mentioned)
	ev.Kind = domain.NotifyRequestCreated
	skip := slices.Clone(mentioned)
	if req, ok := c.Request(); ok && req.Assignee != domain.AssigneeAnyAgent {
		assignee := domain.UserID(req.Assignee)
		if !slices.Contains(mentioned, assignee) {
			a.notifyUsers(ctx, art, actor, ev, []domain.UserID{assignee})
		}
		skip = append(skip, assignee)
	}
	a.notifyWatchers(ctx, art, actor, ev, skip)
}

func (a *App) loadRequest(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID) (*domain.Artefact, domain.Role, *domain.Comment, error) {
	art, role, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleRead)
	if err != nil {
		return nil, domain.RoleNone, nil, err
	}
	c, err := a.comments.FindByID(ctx, artefactID, commentID)
	if err != nil {
		return nil, domain.RoleNone, nil, err
	}
	return art, role, c, nil
}

func (a *App) withCommentTx(ctx context.Context, fn func(ctx context.Context, comments commentrepo.CommentRepository) error) error {
	if a.uow == nil {
		return fn(ctx, a.comments)
	}
	return a.uow.Do(ctx, func(ctx context.Context, r uow.Repositories) error {
		return fn(ctx, r.Comments())
	})
}

func reqStatus(c *domain.Comment) domain.RequestStatus {
	req, _ := c.Request()
	return req.Status
}

func (a *App) buildSystemReply(ctx context.Context, actor *domain.Actor, root *domain.Comment, body string) (*domain.Comment, error) {
	email, name := a.authorIdentity(ctx, actor)
	return domain.NewReply(root, actor.UserID, email, name, body, a.now())
}

func (a *App) notifyRequestAuthor(ctx context.Context, art *domain.Artefact, actor *domain.Actor, c *domain.Comment, kind domain.NotificationKind, version int) {
	a.notifyRequestUsers(ctx, art, actor, c, kind, version, c.AuthorID())
}

func (a *App) notifyRequestUsers(ctx context.Context, art *domain.Artefact, actor *domain.Actor, c *domain.Comment, kind domain.NotificationKind, version int, recipients ...domain.UserID) {
	if !a.notifyEnabled() {
		return
	}
	cid := c.ID()
	a.notifyUsers(ctx, art, actor, domain.NotificationEvent{
		Kind:      kind,
		ActorName: a.actorName(ctx, actor),
		Excerpt:   domain.Excerpt(c.Body(), 200),
		CommentID: &cid,
		Version:   version,
	}, recipients)
}

func userAssignee(c *domain.Comment) []domain.UserID {
	req, ok := c.Request()
	if !ok || req.Assignee == domain.AssigneeAnyAgent {
		return nil
	}
	return []domain.UserID{domain.UserID(req.Assignee)}
}

// ClaimChangeRequest moves an open request to in_progress (editor+).
func (a *App) ClaimChangeRequest(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID) (*domain.Comment, error) {
	art, role, c, err := a.loadRequest(ctx, actor, artefactID, commentID)
	if err != nil {
		return nil, err
	}
	expected := reqStatus(c)
	if err := c.ClaimRequest(actor, a.actorName(ctx, actor), role, a.now()); err != nil {
		return nil, err
	}
	if err := a.comments.UpdateStatus(ctx, c, expected); err != nil {
		return nil, err
	}
	a.recordEvent(ctx, art.ID(), actor, domain.EventRequestClaim, map[string]string{"comment_id": string(c.ID())})
	a.notifyRequestAuthor(ctx, art, actor, c, domain.NotifyRequestClaimed, 0)
	return c, nil
}

// CompleteChangeRequest closes a request as done in an existing version (editor+).
func (a *App) CompleteChangeRequest(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID, resolvedVersion int) (*domain.Comment, error) {
	art, role, c, err := a.loadRequest(ctx, actor, artefactID, commentID)
	if err != nil {
		return nil, err
	}
	expected := reqStatus(c)
	if err := c.CompleteRequest(actor, role, resolvedVersion, art.CurrentVersion(), a.now()); err != nil {
		return nil, err
	}
	if _, err := a.artefacts.FindVersion(ctx, art.ID(), resolvedVersion); err != nil {
		if errors.Is(err, domain.ErrVersionNotFound) {
			return nil, domain.ErrInvalidResolvedVersion
		}
		return nil, err
	}
	reply, err := a.buildSystemReply(ctx, actor, c, fmt.Sprintf("Done in version %d", resolvedVersion))
	if err != nil {
		return nil, err
	}
	if err := a.withCommentTx(ctx, func(ctx context.Context, comments commentrepo.CommentRepository) error {
		if err := comments.UpdateStatus(ctx, c, expected); err != nil {
			return err
		}
		return comments.Create(ctx, reply)
	}); err != nil {
		return nil, err
	}
	a.recordEvent(ctx, art.ID(), actor, domain.EventRequestDone, map[string]string{
		"comment_id": string(c.ID()), "version": fmt.Sprint(resolvedVersion),
	})
	a.notifyRequestAuthor(ctx, art, actor, c, domain.NotifyRequestDone, resolvedVersion)
	return c, nil
}

// DeclineChangeRequest closes a request as declined with a reason (editor+).
func (a *App) DeclineChangeRequest(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID, reason string) (*domain.Comment, error) {
	art, role, c, err := a.loadRequest(ctx, actor, artefactID, commentID)
	if err != nil {
		return nil, err
	}
	expected := reqStatus(c)
	if err := c.DeclineRequest(actor, role, reason, a.now()); err != nil {
		return nil, err
	}
	return a.afterDecline(ctx, art, actor, c, expected, map[string]string{"comment_id": string(c.ID())})
}

// WithdrawChangeRequest lets the author decline their own open or in_progress request.
func (a *App) WithdrawChangeRequest(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID) (*domain.Comment, error) {
	art, _, c, err := a.loadRequest(ctx, actor, artefactID, commentID)
	if err != nil {
		return nil, err
	}
	expected := reqStatus(c)
	if err := c.WithdrawRequest(actor, a.now()); err != nil {
		return nil, err
	}
	return a.afterDecline(ctx, art, actor, c, expected, map[string]string{"comment_id": string(c.ID()), "withdrawn": "true"})
}

func (a *App) afterDecline(ctx context.Context, art *domain.Artefact, actor *domain.Actor, c *domain.Comment, expected domain.RequestStatus, details map[string]string) (*domain.Comment, error) {
	req, _ := c.Request()
	reply, err := a.buildSystemReply(ctx, actor, c, "Declined: "+req.StatusReason)
	if err != nil {
		return nil, err
	}
	if err := a.withCommentTx(ctx, func(ctx context.Context, comments commentrepo.CommentRepository) error {
		if err := comments.UpdateStatus(ctx, c, expected); err != nil {
			return err
		}
		return comments.Create(ctx, reply)
	}); err != nil {
		return nil, err
	}
	a.recordEvent(ctx, art.ID(), actor, domain.EventRequestDeclined, details)
	if details["withdrawn"] == "true" {
		a.notifyRequestUsers(ctx, art, actor, c, domain.NotifyRequestWithdrawn, 0, userAssignee(c)...)
		return c, nil
	}
	a.notifyRequestAuthor(ctx, art, actor, c, domain.NotifyRequestDeclined, 0)
	return c, nil
}

// ReopenChangeRequest sends a request back to open and reopens its thread (editor+).
func (a *App) ReopenChangeRequest(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID) (*domain.Comment, error) {
	art, role, c, err := a.loadRequest(ctx, actor, artefactID, commentID)
	if err != nil {
		return nil, err
	}
	return a.reopen(ctx, art, actor, role, c)
}

func (a *App) reopen(ctx context.Context, art *domain.Artefact, actor *domain.Actor, role domain.Role, c *domain.Comment) (*domain.Comment, error) {
	expected := reqStatus(c)
	if err := c.ReopenRequest(actor, role, a.now()); err != nil {
		return nil, err
	}
	if err := a.comments.UpdateStatus(ctx, c, expected); err != nil {
		return nil, err
	}
	a.notifyRequestUsers(ctx, art, actor, c, domain.NotifyRequestReopened, 0, append([]domain.UserID{c.AuthorID()}, userAssignee(c)...)...)
	return c, nil
}

// AssignChangeRequest changes the assignee of an open or in_progress request (editor+).
func (a *App) AssignChangeRequest(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID, assignee string) (*domain.Comment, error) {
	art, role, c, err := a.loadRequest(ctx, actor, artefactID, commentID)
	if err != nil {
		return nil, err
	}
	ref, name, err := a.resolveAssignee(ctx, art, role, assignee)
	if err != nil {
		return nil, err
	}
	expected := reqStatus(c)
	if err := c.AssignRequest(role, ref, name, a.now()); err != nil {
		return nil, err
	}
	if err := a.comments.UpdateStatus(ctx, c, expected); err != nil {
		return nil, err
	}
	if ref != domain.AssigneeAnyAgent {
		cid := c.ID()
		a.notifyUsers(ctx, art, actor, domain.NotificationEvent{
			Kind:      domain.NotifyRequestCreated,
			ActorName: a.actorName(ctx, actor),
			Excerpt:   domain.Excerpt(c.Body(), 200),
			CommentID: &cid,
		}, []domain.UserID{domain.UserID(ref)})
	}
	return c, nil
}

// AssigneeCandidates lists users who can edit the artefact, for editors choosing an assignee.
func (a *App) AssigneeCandidates(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, query string) ([]domain.AssigneeCandidate, error) {
	art, role, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleRead)
	if err != nil {
		return nil, err
	}
	if !role.AtLeast(domain.RoleEditor) {
		return nil, domain.ErrForbidden
	}
	out := []domain.AssigneeCandidate{}
	if a.identity == nil {
		return out, nil
	}
	shares, err := a.shares.ListByArtefact(ctx, artefactID)
	if err != nil {
		return nil, err
	}
	var users []identityport.UserInfo
	query = strings.TrimSpace(query)
	if runes := []rune(query); len(runes) > 100 {
		query = string(runes[:100])
	}
	if query != "" {
		if users, err = a.identity.SearchDirectory(ctx, query, 20); err != nil {
			return nil, err
		}
	} else {
		ids := []domain.UserID{art.OwnerID()}
		for _, sh := range shares {
			if sh.PrincipalType() == domain.PrincipalUser {
				ids = append(ids, domain.UserID(sh.PrincipalID()))
			}
		}
		for _, id := range ids {
			if u, err := a.identity.FindUserByID(ctx, id); err == nil {
				users = append(users, u)
			}
		}
	}
	seen := map[domain.UserID]bool{}
	for _, u := range users {
		if seen[u.ID] || len(out) >= maxMentionCandidates {
			continue
		}
		seen[u.ID] = true
		target := &domain.Actor{UserID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Groups: u.Groups}
		if _, err := domain.AuthorizeAt(target, art, shares, domain.RoleEditor, a.now()); err != nil {
			continue
		}
		out = append(out, domain.AssigneeCandidate{UserID: u.ID, DisplayName: publicName(u.DisplayName, u.Email), Email: u.Email})
	}
	return out, nil
}

// ListChangeRequests lists request threads on the artefacts the actor can edit.
func (a *App) ListChangeRequests(ctx context.Context, actor *domain.Actor, in artefactuc.RequestsInput) (artefactuc.ThreadsPage, error) {
	if err := requireActor(actor); err != nil {
		return artefactuc.ThreadsPage{}, err
	}
	offset, err := domain.DecodeSearchCursor(in.Cursor)
	if err != nil {
		return artefactuc.ThreadsPage{}, err
	}
	switch in.Assignee {
	case "", artefactuc.RequestAssigneeMe, artefactuc.RequestAssigneeAnyAgent:
	default:
		return artefactuc.ThreadsPage{}, domain.ErrInvalidAssignee
	}
	statuses := in.Statuses
	if len(statuses) == 0 {
		statuses = []domain.RequestStatus{domain.RequestOpen, domain.RequestInProgress}
	}
	limit := domain.ClampSearchLimit(in.Limit)
	if a.comments == nil {
		return artefactuc.ThreadsPage{}, nil
	}
	arts, err := a.editableArtefacts(ctx, actor, in.ArtefactID)
	if err != nil {
		return artefactuc.ThreadsPage{}, err
	}
	byArt, err := a.commentsByArtefact(ctx, arts)
	if err != nil {
		return artefactuc.ThreadsPage{}, err
	}
	var threads []artefactuc.OpenThread
	for _, art := range arts {
		threads = append(threads, requestThreads(art, byArt[art.ID()], statuses, in.Assignee, actor.UserID)...)
	}
	sort.SliceStable(threads, func(i, j int) bool { return threads[i].Root.CreatedAt().After(threads[j].Root.CreatedAt()) })
	if offset >= len(threads) {
		return artefactuc.ThreadsPage{}, nil
	}
	end := offset + limit
	page := artefactuc.ThreadsPage{}
	if end < len(threads) {
		page.NextCursor = domain.EncodeSearchCursor(end)
	} else {
		end = len(threads)
	}
	page.Threads = threads[offset:end]
	return page, nil
}

func requestThreads(art *domain.Artefact, comments []*domain.Comment, statuses []domain.RequestStatus, assignee string, me domain.UserID) []artefactuc.OpenThread {
	var out []artefactuc.OpenThread
	for _, t := range allThreads(art, comments) {
		req, ok := t.Root.Request()
		if !ok || !slices.Contains(statuses, req.Status) {
			continue
		}
		switch assignee {
		case artefactuc.RequestAssigneeMe:
			if req.Assignee != string(me) {
				continue
			}
		case artefactuc.RequestAssigneeAnyAgent:
			if req.Assignee != domain.AssigneeAnyAgent {
				continue
			}
		}
		out = append(out, t)
	}
	return out
}
