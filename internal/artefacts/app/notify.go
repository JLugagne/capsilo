package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/identityport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/pkg/logger"
)

const (
	maxInbox             = 100
	maxMentionCandidates = 10
	webhookBatch         = 50
	webhookWorkers       = 8
	webhookStaleClaim    = 5 * time.Minute
	notificationRetain   = 90 * 24 * time.Hour
)

func (a *App) notifyEnabled() bool { return a.notifications != nil && a.identity != nil }

func (a *App) logNotifyErr(ctx context.Context, op string, err error) {
	if err != nil {
		logger.FromContext(ctx).Warn("artefacts: "+op, slog.Any("error", err))
	}
}

func (a *App) readerName(art *domain.Artefact, shares []*domain.Share, u identityport.UserInfo) (string, bool) {
	actor := &domain.Actor{UserID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Groups: u.Groups}
	if _, err := domain.AuthorizeAt(actor, art, shares, domain.RoleRead, a.now()); err != nil {
		return "", false
	}
	return publicName(u.DisplayName, u.Email), true
}

func (a *App) readerInfo(ctx context.Context, art *domain.Artefact, shares []*domain.Share, userID domain.UserID) (string, bool) {
	u, err := a.identity.FindUserByID(ctx, userID)
	if err != nil {
		return "", false
	}
	return a.readerName(art, shares, u)
}

func publicName(displayName, email string) string {
	for _, s := range []string{displayName, email} {
		s, _, _ = strings.Cut(s, "@")
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}

func (a *App) autoWatch(ctx context.Context, artID domain.ArtefactID, userID domain.UserID) {
	if a.notifications == nil {
		return
	}
	a.logNotifyErr(ctx, "auto-watch", a.notifications.Watch(ctx, artID, userID, true, false, a.now()))
}

func (a *App) watchersOf(ctx context.Context, art *domain.Artefact) []domain.UserID {
	watching, optedOut, err := a.notifications.Watchers(ctx, art.ID())
	if err != nil {
		a.logNotifyErr(ctx, "list watchers", err)
		return nil
	}
	if !slices.Contains(optedOut, art.OwnerID()) && !slices.Contains(watching, art.OwnerID()) {
		watching = append(watching, art.OwnerID())
	}
	return watching
}

func (a *App) actorName(ctx context.Context, actor *domain.Actor) string {
	if actor == nil {
		return ""
	}
	email, name := a.authorIdentity(ctx, actor)
	return publicName(name, email)
}

func (a *App) notifyUsers(ctx context.Context, art *domain.Artefact, actor *domain.Actor, ev domain.NotificationEvent, recipients []domain.UserID) {
	if len(recipients) == 0 {
		return
	}
	shares, err := a.shares.ListByArtefact(ctx, art.ID())
	if err != nil {
		a.logNotifyErr(ctx, "notify: list shares", err)
		return
	}
	ev.ArtefactID = art.ID()
	now := a.now()
	seen := map[domain.UserID]bool{}
	for _, uid := range recipients {
		if seen[uid] || (actor != nil && uid == actor.UserID) {
			continue
		}
		seen[uid] = true
		if _, ok := a.readerInfo(ctx, art, shares, uid); !ok {
			continue
		}
		ev.UserID = uid
		a.logNotifyErr(ctx, "record notification", a.notifications.Record(ctx, ev, now))
	}
}

func (a *App) notifyWatchers(ctx context.Context, art *domain.Artefact, actor *domain.Actor, ev domain.NotificationEvent, skip []domain.UserID) {
	if !a.notifyEnabled() {
		return
	}
	var recipients []domain.UserID
	for _, uid := range a.watchersOf(ctx, art) {
		if !slices.Contains(skip, uid) {
			recipients = append(recipients, uid)
		}
	}
	a.notifyUsers(ctx, art, actor, ev, recipients)
}

func (a *App) afterVersion(ctx context.Context, art *domain.Artefact, actor *domain.Actor, ver *domain.ArtefactVersion) {
	if !a.notifyEnabled() {
		return
	}
	a.notifyWatchers(ctx, art, actor, domain.NotificationEvent{
		Kind:      domain.NotifyVersion,
		ActorName: a.actorName(ctx, actor),
		Excerpt:   domain.Excerpt(ver.Message(), 200),
		Version:   ver.VersionNum(),
	}, nil)
}

func (a *App) resolveMentions(ctx context.Context, art *domain.Artefact, raw []string) []domain.Mention {
	if !a.notifyEnabled() || len(raw) == 0 {
		return nil
	}
	shares, err := a.shares.ListByArtefact(ctx, art.ID())
	if err != nil {
		a.logNotifyErr(ctx, "mentions: list shares", err)
		return nil
	}
	var out []domain.Mention
	seen := map[domain.UserID]bool{}
	for _, r := range raw {
		if len(out) >= domain.MaxMentions {
			break
		}
		r = strings.TrimSpace(r)
		var uid domain.UserID
		if strings.Contains(r, "@") {
			u, err := a.identity.FindUserByEmail(ctx, r)
			if err != nil {
				continue
			}
			uid = u.ID
		} else if id, err := domain.ParseUserID(r); err == nil {
			uid = id
		} else {
			continue
		}
		if seen[uid] {
			continue
		}
		seen[uid] = true
		if name, ok := a.readerInfo(ctx, art, shares, uid); ok {
			out = append(out, domain.Mention{UserID: uid, DisplayName: name})
		}
	}
	return out
}

func (a *App) afterComment(ctx context.Context, art *domain.Artefact, actor *domain.Actor, c *domain.Comment) {
	if !a.notifyEnabled() {
		return
	}
	a.autoWatch(ctx, art.ID(), actor.UserID)
	ev := domain.NotificationEvent{
		ActorName: a.actorName(ctx, actor),
		Excerpt:   domain.Excerpt(c.Body(), 200),
	}
	cid := c.ID()
	ev.CommentID = &cid
	var mentioned []domain.UserID
	for _, m := range c.Mentions() {
		mentioned = append(mentioned, m.UserID)
		a.autoWatch(ctx, art.ID(), m.UserID)
	}
	mention := ev
	mention.Kind = domain.NotifyMention
	a.notifyUsers(ctx, art, actor, mention, mentioned)
	ev.Kind = domain.NotifyComment
	a.notifyWatchers(ctx, art, actor, ev, mentioned)
}

func (a *App) afterShare(ctx context.Context, art *domain.Artefact, actor *domain.Actor, sh *domain.Share) {
	if !a.notifyEnabled() || sh.PrincipalType() != domain.PrincipalUser {
		return
	}
	a.notifyUsers(ctx, art, actor, domain.NotificationEvent{
		Kind:      domain.NotifyShare,
		ActorName: a.actorName(ctx, actor),
		Excerpt:   string(sh.Role()),
	}, []domain.UserID{domain.UserID(sh.PrincipalID())})
}

func (a *App) afterUnshare(ctx context.Context, artID domain.ArtefactID, principalType domain.PrincipalType, principalID string) {
	if a.notifications == nil || principalType != domain.PrincipalUser {
		return
	}
	a.logNotifyErr(ctx, "forget watcher", a.notifications.ForgetWatcher(ctx, artID, domain.UserID(principalID)))
}

func (a *App) ListNotifications(ctx context.Context, actor *domain.Actor, unreadOnly bool, limit int) (artefactuc.Inbox, error) {
	if err := requireActor(actor); err != nil {
		return artefactuc.Inbox{}, err
	}
	if a.notifications == nil {
		return artefactuc.Inbox{Items: []domain.Notification{}}, nil
	}
	if limit <= 0 || limit > maxInbox {
		limit = maxInbox
	}
	items, err := a.notifications.List(ctx, actor.UserID, unreadOnly, limit)
	if err != nil {
		return artefactuc.Inbox{}, err
	}
	access := map[domain.ArtefactID]bool{}
	var gone []domain.NotificationID
	visible := make([]domain.Notification, 0, len(items))
	for _, n := range items {
		ok, known := access[n.ArtefactID]
		if !known {
			_, _, err := a.authorizeArtefact(ctx, actor, n.ArtefactID, domain.RoleRead)
			ok = err == nil
			access[n.ArtefactID] = ok
		}
		if !ok {
			if n.ReadAt == nil {
				gone = append(gone, n.ID)
			}
			continue
		}
		visible = append(visible, n)
	}
	if len(gone) > 0 {
		a.logNotifyErr(ctx, "hide inaccessible notifications", a.notifications.MarkRead(ctx, actor.UserID, gone, a.now()))
	}
	unread, err := a.notifications.UnreadCount(ctx, actor.UserID)
	if err != nil {
		return artefactuc.Inbox{}, err
	}
	return artefactuc.Inbox{Items: visible, Unread: unread}, nil
}

func (a *App) MarkNotificationsRead(ctx context.Context, actor *domain.Actor, ids []domain.NotificationID) error {
	if err := requireActor(actor); err != nil {
		return err
	}
	if a.notifications == nil {
		return nil
	}
	return a.notifications.MarkRead(ctx, actor.UserID, ids, a.now())
}

func (a *App) GetWatch(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID) (bool, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleRead)
	if err != nil {
		return false, err
	}
	if a.notifications == nil {
		return false, nil
	}
	st, err := a.notifications.WatchState(ctx, artefactID, actor.UserID)
	if err != nil {
		return false, err
	}
	if !st.Explicit {
		return art.OwnerID() == actor.UserID, nil
	}
	return st.Watching, nil
}

func (a *App) SetWatch(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, watching bool) (bool, error) {
	if _, _, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleRead); err != nil {
		return false, err
	}
	if a.notifications == nil {
		return false, nil
	}
	if err := a.notifications.Watch(ctx, artefactID, actor.UserID, watching, true, a.now()); err != nil {
		return false, err
	}
	return watching, nil
}

func (a *App) CommentReactions(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID) (map[domain.CommentID][]domain.ReactionSummary, error) {
	if _, _, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleRead); err != nil {
		return nil, err
	}
	if a.comments == nil {
		return map[domain.CommentID][]domain.ReactionSummary{}, nil
	}
	return a.comments.Reactions(ctx, artefactID, actor.UserID)
}

func (a *App) SetCommentReaction(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, commentID domain.CommentID, emoji string, on bool) ([]domain.ReactionSummary, error) {
	if _, _, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleRead); err != nil {
		return nil, err
	}
	if err := domain.ValidateReaction(emoji); err != nil {
		return nil, err
	}
	if _, err := a.comments.FindByID(ctx, artefactID, commentID); err != nil {
		return nil, err
	}
	if err := a.comments.SetReaction(ctx, commentID, actor.UserID, emoji, on, a.now()); err != nil {
		return nil, err
	}
	all, err := a.comments.Reactions(ctx, artefactID, actor.UserID)
	if err != nil {
		return nil, err
	}
	if all[commentID] == nil {
		return []domain.ReactionSummary{}, nil
	}
	return all[commentID], nil
}

// MentionCandidates lists users who can read the artefact: matches of query in the
// directory, or the owner, direct shares and commenters when query is empty.
func (a *App) MentionCandidates(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, query string) ([]domain.MentionCandidate, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleRead)
	if err != nil {
		return nil, err
	}
	out := []domain.MentionCandidate{}
	if a.identity == nil {
		return out, nil
	}
	shares, err := a.shares.ListByArtefact(ctx, artefactID)
	if err != nil {
		return nil, err
	}
	query = strings.TrimSpace(query)
	if runes := []rune(query); len(runes) > 100 {
		query = string(runes[:100])
	}
	seen := map[domain.UserID]bool{actor.UserID: true}
	if query != "" {
		users, err := a.identity.SearchDirectory(ctx, query, 25)
		if err != nil {
			return nil, err
		}
		for _, u := range users {
			if seen[u.ID] || len(out) >= maxMentionCandidates {
				continue
			}
			seen[u.ID] = true
			if name, ok := a.readerName(art, shares, u); ok {
				out = append(out, domain.MentionCandidate{UserID: u.ID, DisplayName: name})
			}
		}
		return out, nil
	}
	var ids []domain.UserID
	ids = append(ids, art.OwnerID())
	for _, sh := range shares {
		if sh.PrincipalType() == domain.PrincipalUser {
			ids = append(ids, domain.UserID(sh.PrincipalID()))
		}
	}
	if a.comments != nil {
		comments, err := a.comments.ListByArtefact(ctx, artefactID)
		if err != nil {
			return nil, err
		}
		for _, c := range comments {
			ids = append(ids, c.AuthorID())
		}
	}
	for _, id := range ids {
		if seen[id] || len(out) >= maxMentionCandidates {
			continue
		}
		seen[id] = true
		if name, ok := a.readerInfo(ctx, art, shares, id); ok {
			out = append(out, domain.MentionCandidate{UserID: id, DisplayName: name})
		}
	}
	return out, nil
}

func (a *App) GetWebhook(ctx context.Context, actor *domain.Actor) (artefactuc.WebhookSettings, error) {
	if err := requireActor(actor); err != nil {
		return artefactuc.WebhookSettings{}, err
	}
	out := artefactuc.WebhookSettings{Enabled: a.webhookAllow.Enabled() && a.notifications != nil, AllowedHosts: slices.Clone([]string(a.webhookAllow))}
	if a.notifications == nil {
		return out, nil
	}
	w, err := a.notifications.GetWebhook(ctx, actor.UserID)
	if errors.Is(err, domain.ErrWebhookNotFound) {
		return out, nil
	}
	if err != nil {
		return artefactuc.WebhookSettings{}, err
	}
	out.Webhook = &w
	return out, nil
}

func (a *App) SetWebhook(ctx context.Context, actor *domain.Actor, rawURL string) (artefactuc.WebhookSettings, error) {
	if err := requireActor(actor); err != nil {
		return artefactuc.WebhookSettings{}, err
	}
	if a.notifications == nil {
		return artefactuc.WebhookSettings{}, domain.ErrWebhooksDisabled
	}
	u, err := a.webhookAllow.ValidateWebhookURL(rawURL)
	if err != nil {
		return artefactuc.WebhookSettings{}, err
	}
	if err := a.notifications.SetWebhook(ctx, actor.UserID, u, a.now()); err != nil {
		return artefactuc.WebhookSettings{}, err
	}
	return a.GetWebhook(ctx, actor)
}

func (a *App) DeleteWebhook(ctx context.Context, actor *domain.Actor) error {
	if err := requireActor(actor); err != nil {
		return err
	}
	if a.notifications == nil {
		return nil
	}
	return a.notifications.DeleteWebhook(ctx, actor.UserID)
}

// DeliverWebhooks posts the closed notification batches and returns how many it sent.
// Entries whose recipient lost access, or whose URL is no longer allowed, are dropped.
// Deliveries run concurrently across a bounded worker pool serialized per recipient so
// one stalling endpoint cannot head-of-line block other users.
func (a *App) DeliverWebhooks(ctx context.Context) (int, error) {
	if a.notifications == nil || a.webhooks == nil || !a.webhookAllow.Enabled() {
		return 0, nil
	}
	now := a.now()
	batch, err := a.notifications.ClaimWebhookDeliveries(ctx, now.Add(-domain.NotificationBatchWindow), now.Add(-webhookStaleClaim), webhookBatch)
	if err != nil {
		return 0, err
	}
	if len(batch) == 0 {
		return 0, nil
	}

	type pendingDelivery struct {
		n    domain.Notification
		url  string
		body []byte
		err  error
	}
	byUser := make(map[domain.UserID][]*pendingDelivery)
	var userOrder []domain.UserID
	var all []*pendingDelivery

	// Phase 1: authorize, validate URL, drop stale/revoked entries, and marshal payloads.
	for _, d := range batch {
		n := d.Notification
		art, aerr := a.artefacts.FindByID(ctx, n.ArtefactID)
		var allowed bool
		if aerr == nil {
			shares, serr := a.shares.ListByArtefact(ctx, art.ID())
			if serr == nil {
				_, allowed = a.readerInfo(ctx, art, shares, n.UserID)
			}
		}
		if _, uerr := a.webhookAllow.ValidateWebhookURL(d.URL); uerr != nil || !allowed {
			a.logNotifyErr(ctx, "drop webhook delivery", a.notifications.DropWebhookDelivery(ctx, n.ID))
			continue
		}
		body, merr := json.Marshal(domain.NewWebhookPayload(n, a.appOrigin))
		if merr != nil {
			return 0, merr
		}
		item := &pendingDelivery{n: n, url: d.URL, body: body}
		if _, ok := byUser[n.UserID]; !ok {
			userOrder = append(userOrder, n.UserID)
		}
		byUser[n.UserID] = append(byUser[n.UserID], item)
		all = append(all, item)
	}
	if len(all) == 0 {
		return 0, nil
	}

	// Phase 2: deliver concurrently across distinct recipients (serialized per user)
	// so one stalling endpoint cannot head-of-line block other users.
	if len(userOrder) == 1 {
		for _, item := range byUser[userOrder[0]] {
			item.err = a.webhooks.Send(ctx, item.url, item.body)
		}
	} else {
		workers := webhookWorkers
		if len(userOrder) < workers {
			workers = len(userOrder)
		}
		jobs := make(chan []*pendingDelivery, len(userOrder))
		for _, uid := range userOrder {
			jobs <- byUser[uid]
		}
		close(jobs)

		var wg sync.WaitGroup
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for list := range jobs {
					for _, item := range list {
						item.err = a.webhooks.Send(ctx, item.url, item.body)
					}
				}
			}()
		}
		wg.Wait()
	}

	// Phase 3: record delivery outcomes sequentially.
	sent := 0
	for _, item := range all {
		msg := ""
		if item.err != nil {
			msg = domain.Excerpt(item.err.Error(), 300)
		} else {
			sent++
		}
		a.logNotifyErr(ctx, "complete webhook delivery", a.notifications.CompleteWebhookDelivery(ctx, item.n, msg, a.now()))
	}
	return sent, nil
}

// NotifyExpiringPublicWrites warns owners once before anonymous write access lapses.
func (a *App) NotifyExpiringPublicWrites(ctx context.Context) error {
	if a.notifications == nil {
		return nil
	}
	now := a.now()
	arts, err := a.artefacts.ListPublicWriteExpiring(ctx, now, now.Add(domain.PublicWriteExpiryNotice), 200)
	if err != nil {
		return err
	}
	for _, art := range arts {
		exp := art.PublicAccessExpiresAt()
		if exp == nil {
			continue
		}
		done, err := a.notifications.Notified(ctx, art.OwnerID(), art.ID(), domain.NotifyPublicWriteExpiring, exp.Add(-domain.PublicWriteExpiryNotice))
		if err != nil {
			return err
		}
		if done {
			continue
		}
		if err := a.notifications.Record(ctx, domain.NotificationEvent{
			UserID:     art.OwnerID(),
			ArtefactID: art.ID(),
			Kind:       domain.NotifyPublicWriteExpiring,
			Excerpt:    exp.UTC().Format("2006-01-02 15:04 UTC"),
		}, now); err != nil {
			return err
		}
	}
	return nil
}

// PurgeNotifications deletes read inbox entries older than 90 days.
func (a *App) PurgeNotifications(ctx context.Context) error {
	if a.notifications == nil {
		return nil
	}
	return a.notifications.Purge(ctx, a.now().Add(-notificationRetain))
}
