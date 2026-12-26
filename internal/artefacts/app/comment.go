package app

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
)

// ListComments returns all comments on an artefact (authenticated read+ required, anti-IDOR 404).
func (a *App) ListComments(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID) ([]*domain.Comment, error) {
	if _, _, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleRead); err != nil {
		return nil, err
	}
	if a.comments == nil {
		return nil, nil
	}
	return a.comments.ListByArtefact(ctx, artefactID)
}

// AddComment posts a comment strictly bound to the authenticated SSO user (never anonymous).
func (a *App) AddComment(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, body, anchor string, anchorData *domain.CommentAnchor, page string, mentions []string) (*domain.Comment, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleRead)
	if err != nil {
		return nil, err
	}
	authorEmail, authorName := a.authorIdentity(ctx, actor)
	c, err := domain.NewComment(artefactID, actor.UserID, authorEmail, authorName, body, anchor, anchorData, a.now())
	if err != nil {
		return nil, err
	}
	if err := a.bindCommentPage(ctx, art, c, page); err != nil {
		return nil, err
	}
	c.SetMentions(a.resolveMentions(ctx, art, mentions))
	if err := a.comments.Create(ctx, c); err != nil {
		return nil, err
	}
	a.afterComment(ctx, art, actor, c)
	return c, nil
}

func (a *App) ReplyToComment(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, parentID domain.CommentID, body string, mentions []string) (*domain.Comment, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleRead)
	if err != nil {
		return nil, err
	}
	parent, err := a.comments.FindByID(ctx, artefactID, parentID)
	if err != nil {
		return nil, err
	}
	authorEmail, authorName := a.authorIdentity(ctx, actor)
	c, err := domain.NewReply(parent, actor.UserID, authorEmail, authorName, body, a.now())
	if err != nil {
		return nil, err
	}
	c.SetMentions(a.resolveMentions(ctx, art, mentions))
	if err := a.comments.Create(ctx, c); err != nil {
		return nil, err
	}
	a.afterComment(ctx, art, actor, c)
	return c, nil
}

func (a *App) authorIdentity(ctx context.Context, actor *domain.Actor) (string, string) {
	authorName := actor.DisplayName
	authorEmail := actor.Email
	if (authorName == "" || authorEmail == "") && a.identity != nil {
		if u, err := a.identity.FindUserByID(ctx, actor.UserID); err == nil {
			if authorEmail == "" {
				authorEmail = u.Email
			}
			if authorName == "" {
				authorName = u.DisplayName
			}
		}
	}
	return authorEmail, authorName
}

// SetCommentResolved toggles a thread's resolved state (permitted for the root author or editor+).
func (a *App) SetCommentResolved(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID, resolved bool) (*domain.Comment, error) {
	art, role, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleRead)
	if err != nil {
		return nil, err
	}
	c, err := a.comments.FindByID(ctx, artefactID, commentID)
	if err != nil {
		return nil, err
	}
	if c.ParentID() != nil {
		if c, err = a.comments.FindByID(ctx, artefactID, *c.ParentID()); err != nil {
			return nil, err
		}
	}
	if req, isRequest := c.Request(); isRequest {
		return a.setRequestThreadResolved(ctx, art, actor, role, c, req, resolved)
	}
	if c.AuthorID() != actor.UserID && !role.AtLeast(domain.RoleEditor) {
		return nil, domain.ErrForbidden
	}
	c.SetResolved(resolved, actor.UserID, a.now())
	if err := a.comments.Update(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

// DeleteComment deletes a comment (permitted only for the comment author or artefact owner).
func (a *App) DeleteComment(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID) error {
	_, role, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleRead)
	if err != nil {
		return err
	}
	c, err := a.comments.FindByID(ctx, artefactID, commentID)
	if err != nil {
		return err
	}
	if !c.CanDelete(actor, role) {
		return domain.ErrForbidden
	}
	return a.comments.Delete(ctx, artefactID, commentID)
}

const maxOpenThreadArtefacts = 500

// ReadAllComments lists unresolved threads across every artefact the actor can edit.
func (a *App) ReadAllComments(ctx context.Context, actor *domain.Actor, in artefactuc.ThreadsInput) (artefactuc.ThreadsPage, error) {
	if err := requireActor(actor); err != nil {
		return artefactuc.ThreadsPage{}, err
	}
	offset, err := domain.DecodeSearchCursor(in.Cursor)
	if err != nil {
		return artefactuc.ThreadsPage{}, err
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
		threads = append(threads, openThreads(art, byArt[art.ID()], in.Since)...)
	}
	sort.SliceStable(threads, func(i, j int) bool { return threads[i].LastActivity.After(threads[j].LastActivity) })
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

func (a *App) commentsByArtefact(ctx context.Context, arts []*domain.Artefact) (map[domain.ArtefactID][]*domain.Comment, error) {
	if len(arts) == 0 {
		return nil, nil
	}
	ids := make([]domain.ArtefactID, len(arts))
	for i, art := range arts {
		ids[i] = art.ID()
	}
	all, err := a.comments.ListByArtefacts(ctx, ids)
	if err != nil {
		return nil, err
	}
	byArt := make(map[domain.ArtefactID][]*domain.Comment, len(arts))
	for _, c := range all {
		byArt[c.ArtefactID()] = append(byArt[c.ArtefactID()], c)
	}
	return byArt, nil
}

func (a *App) editableArtefacts(ctx context.Context, actor *domain.Actor, only *domain.ArtefactID) ([]*domain.Artefact, error) {
	if only != nil {
		art, _, err := a.authorizeArtefact(ctx, actor, *only, domain.RoleEditor)
		if err != nil {
			if errors.Is(err, domain.ErrForbidden) {
				return nil, domain.ErrArtefactNotFound
			}
			return nil, err
		}
		return []*domain.Artefact{art}, nil
	}
	owned, err := a.artefacts.ListOwned(ctx, actor.UserID, nil, false)
	if err != nil {
		return nil, err
	}
	shared, err := a.artefacts.ListSharedWith(ctx, actor.UserID, actor.Groups)
	if err != nil {
		return nil, err
	}
	seen := map[domain.ArtefactID]bool{}
	out := make([]*domain.Artefact, 0, len(owned)+len(shared))
	for _, art := range owned {
		seen[art.ID()] = true
		out = append(out, art)
	}
	for _, item := range shared {
		if seen[item.Artefact.ID()] || !item.Role.AtLeast(domain.RoleEditor) {
			continue
		}
		seen[item.Artefact.ID()] = true
		out = append(out, item.Artefact)
	}
	if len(out) > maxOpenThreadArtefacts {
		sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt().After(out[j].UpdatedAt()) })
		out = out[:maxOpenThreadArtefacts]
	}
	return out, nil
}

func allThreads(art *domain.Artefact, comments []*domain.Comment) []artefactuc.OpenThread {
	byRoot := map[domain.CommentID]*artefactuc.OpenThread{}
	var roots []*artefactuc.OpenThread
	for _, c := range comments {
		if c.ParentID() != nil {
			continue
		}
		t := &artefactuc.OpenThread{Artefact: art, Root: c, LastActivity: c.CreatedAt()}
		byRoot[c.ID()] = t
		roots = append(roots, t)
	}
	for _, c := range comments {
		if c.ParentID() == nil {
			continue
		}
		t := byRoot[*c.ParentID()]
		if t == nil {
			continue
		}
		t.Replies = append(t.Replies, c)
		if c.CreatedAt().After(t.LastActivity) {
			t.LastActivity = c.CreatedAt()
		}
	}
	out := make([]artefactuc.OpenThread, 0, len(roots))
	for _, t := range roots {
		out = append(out, *t)
	}
	return out
}

func openThreads(art *domain.Artefact, comments []*domain.Comment, since *time.Time) []artefactuc.OpenThread {
	var out []artefactuc.OpenThread
	for _, t := range allThreads(art, comments) {
		if t.Root.Resolved() || (since != nil && t.LastActivity.Before(*since)) {
			continue
		}
		out = append(out, t)
	}
	return out
}

func (a *App) bindCommentPage(ctx context.Context, art *domain.Artefact, c *domain.Comment, page string) error {
	page = strings.TrimSpace(page)
	if page == "" {
		return nil
	}
	ver, err := a.artefacts.FindVersion(ctx, art.ID(), art.CurrentVersion())
	if err != nil {
		return err
	}
	p, ok := domain.FindPage(domain.ResolvePages(art, ver.Pages()), page)
	if !ok {
		return domain.ErrPageNotFound
	}
	if p.IsRoot() {
		return nil
	}
	return c.SetPage(p.Slug)
}

func (a *App) setRequestThreadResolved(ctx context.Context, art *domain.Artefact, actor *domain.Actor, role domain.Role, c *domain.Comment, req domain.ChangeRequest, resolved bool) (*domain.Comment, error) {
	if resolved {
		return nil, domain.ErrUseRequestStatus
	}
	if req.Status == domain.RequestOpen {
		return c, nil
	}
	return a.reopen(ctx, art, actor, role, c)
}
