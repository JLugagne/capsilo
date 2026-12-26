package pgadapter

import (
	"context"
	"errors"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/notifyrepo"
	"github.com/jackc/pgx/v5"
)

type notificationRepository struct{ db DBTX }

func NewNotificationRepository(db DBTX) notifyrepo.NotificationRepository {
	return &notificationRepository{db: db}
}

func (r *notificationRepository) Watch(ctx context.Context, artefactID domain.ArtefactID, userID domain.UserID, watching, explicit bool, now time.Time) error {
	q := `INSERT INTO artefacts_watchers (artefact_id, user_id, watching, updated_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT (artefact_id, user_id) DO NOTHING`
	if explicit {
		q = `INSERT INTO artefacts_watchers (artefact_id, user_id, watching, updated_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT (artefact_id, user_id) DO UPDATE SET watching = EXCLUDED.watching, updated_at = EXCLUDED.updated_at`
	}
	if _, err := r.db.Exec(ctx, q, string(artefactID), string(userID), watching, now); err != nil {
		return wrap("watch artefact", err)
	}
	return nil
}

func (r *notificationRepository) WatchState(ctx context.Context, artefactID domain.ArtefactID, userID domain.UserID) (notifyrepo.WatchState, error) {
	var w bool
	err := r.db.QueryRow(ctx, `SELECT watching FROM artefacts_watchers WHERE artefact_id = $1 AND user_id = $2`,
		string(artefactID), string(userID)).Scan(&w)
	if errors.Is(err, pgx.ErrNoRows) {
		return notifyrepo.WatchState{}, nil
	}
	if err != nil {
		return notifyrepo.WatchState{}, wrap("watch state", err)
	}
	return notifyrepo.WatchState{Watching: w, Explicit: true}, nil
}

func (r *notificationRepository) Watchers(ctx context.Context, artefactID domain.ArtefactID) ([]domain.UserID, []domain.UserID, error) {
	rows, err := r.db.Query(ctx, `SELECT user_id::text, watching FROM artefacts_watchers WHERE artefact_id = $1`, string(artefactID))
	if err != nil {
		return nil, nil, wrap("list watchers", err)
	}
	defer rows.Close()
	var watching, optedOut []domain.UserID
	for rows.Next() {
		var id string
		var w bool
		if err := rows.Scan(&id, &w); err != nil {
			return nil, nil, wrap("scan watcher", err)
		}
		if w {
			watching = append(watching, domain.UserID(id))
		} else {
			optedOut = append(optedOut, domain.UserID(id))
		}
	}
	return watching, optedOut, rows.Err()
}

func (r *notificationRepository) ForgetWatcher(ctx context.Context, artefactID domain.ArtefactID, userID domain.UserID) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM artefacts_watchers WHERE artefact_id = $1 AND user_id = $2`, string(artefactID), string(userID)); err != nil {
		return wrap("forget watcher", err)
	}
	return nil
}

func (r *notificationRepository) Record(ctx context.Context, ev domain.NotificationEvent, now time.Time) error {
	_, err := r.db.Exec(ctx, `
		WITH open_batch AS (
			SELECT id FROM artefacts_notifications
			WHERE user_id = $1 AND artefact_id = $2 AND kind = $3 AND read_at IS NULL
			  AND updated_at > $9 AND webhook_state IN ('none', 'pending')
			ORDER BY updated_at DESC LIMIT 1 FOR UPDATE
		), merged AS (
			UPDATE artefacts_notifications n
			SET count = n.count + 1, actor_name = $4, excerpt = $5, comment_id = $6,
			    version = GREATEST(n.version, $7), updated_at = $8
			FROM open_batch WHERE n.id = open_batch.id
			RETURNING n.id
		)
		INSERT INTO artefacts_notifications (id, user_id, artefact_id, kind, actor_name, excerpt, comment_id, version, count, created_at, updated_at, webhook_state)
		SELECT $10, $1, $2, $3, $4, $5, $6, $7, 1, $8, $8,
		       CASE WHEN EXISTS (SELECT 1 FROM artefacts_webhooks w WHERE w.user_id = $1) THEN 'pending' ELSE 'none' END
		WHERE NOT EXISTS (SELECT 1 FROM merged)`,
		string(ev.UserID), string(ev.ArtefactID), string(ev.Kind), ev.ActorName, ev.Excerpt,
		optCommentID(ev.CommentID), ev.Version, now, now.Add(-domain.NotificationBatchWindow), domain.NewID())
	if err != nil {
		return wrap("record notification", err)
	}
	return nil
}

const notificationColumns = `n.id::text, n.user_id::text, n.artefact_id::text, a.title, n.kind, n.actor_name, n.excerpt,
	n.comment_id::text, n.version, n.count, n.created_at, n.updated_at, n.read_at`

func scanNotification(row pgx.Row, extra ...any) (domain.Notification, error) {
	var (
		n                       domain.Notification
		id, userID, artID, kind string
		commentID               *string
	)
	dest := append([]any{&id, &userID, &artID, &n.ArtefactTitle, &kind, &n.ActorName, &n.Excerpt,
		&commentID, &n.Version, &n.Count, &n.CreatedAt, &n.UpdatedAt, &n.ReadAt}, extra...)
	if err := row.Scan(dest...); err != nil {
		return domain.Notification{}, err
	}
	n.ID = domain.NotificationID(id)
	n.UserID = domain.UserID(userID)
	n.ArtefactID = domain.ArtefactID(artID)
	n.Kind = domain.NotificationKind(kind)
	if commentID != nil {
		c := domain.CommentID(*commentID)
		n.CommentID = &c
	}
	return n, nil
}

func (r *notificationRepository) List(ctx context.Context, userID domain.UserID, unreadOnly bool, limit int) ([]domain.Notification, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+notificationColumns+`
		FROM artefacts_notifications n JOIN artefacts_artefacts a ON a.id = n.artefact_id
		WHERE n.user_id = $1 AND a.deleted_at IS NULL AND (NOT $2 OR n.read_at IS NULL)
		ORDER BY n.updated_at DESC LIMIT $3`, string(userID), unreadOnly, limit)
	if err != nil {
		return nil, wrap("list notifications", err)
	}
	defer rows.Close()
	out := []domain.Notification{}
	for rows.Next() {
		n, err := scanNotification(rows)
		if err != nil {
			return nil, wrap("scan notification", err)
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (r *notificationRepository) UnreadCount(ctx context.Context, userID domain.UserID) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM artefacts_notifications n JOIN artefacts_artefacts a ON a.id = n.artefact_id
		WHERE n.user_id = $1 AND n.read_at IS NULL AND a.deleted_at IS NULL`, string(userID)).Scan(&n)
	if err != nil {
		return 0, wrap("count unread notifications", err)
	}
	return n, nil
}

func (r *notificationRepository) MarkRead(ctx context.Context, userID domain.UserID, ids []domain.NotificationID, now time.Time) error {
	var err error
	if len(ids) == 0 {
		_, err = r.db.Exec(ctx, `UPDATE artefacts_notifications SET read_at = $2 WHERE user_id = $1 AND read_at IS NULL`, string(userID), now)
	} else {
		raw := make([]string, len(ids))
		for i, id := range ids {
			raw[i] = string(id)
		}
		_, err = r.db.Exec(ctx, `UPDATE artefacts_notifications SET read_at = $2
			WHERE user_id = $1 AND read_at IS NULL AND id::text = ANY($3)`, string(userID), now, raw)
	}
	if err != nil {
		return wrap("mark notifications read", err)
	}
	return nil
}

func (r *notificationRepository) Notified(ctx context.Context, userID domain.UserID, artefactID domain.ArtefactID, kind domain.NotificationKind, since time.Time) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM artefacts_notifications
		WHERE user_id = $1 AND artefact_id = $2 AND kind = $3 AND created_at >= $4)`,
		string(userID), string(artefactID), string(kind), since).Scan(&ok)
	if err != nil {
		return false, wrap("notified", err)
	}
	return ok, nil
}

func (r *notificationRepository) Purge(ctx context.Context, before time.Time) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM artefacts_notifications WHERE read_at IS NOT NULL AND updated_at < $1`, before); err != nil {
		return wrap("purge notifications", err)
	}
	return nil
}

func (r *notificationRepository) GetWebhook(ctx context.Context, userID domain.UserID) (domain.Webhook, error) {
	w := domain.Webhook{UserID: userID}
	err := r.db.QueryRow(ctx, `SELECT url, last_error, last_delivery_at FROM artefacts_webhooks WHERE user_id = $1`, string(userID)).
		Scan(&w.URL, &w.LastError, &w.LastDeliveryAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Webhook{}, domain.ErrWebhookNotFound
	}
	if err != nil {
		return domain.Webhook{}, wrap("get webhook", err)
	}
	return w, nil
}

func (r *notificationRepository) SetWebhook(ctx context.Context, userID domain.UserID, url string, now time.Time) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO artefacts_webhooks (user_id, url, created_at, updated_at) VALUES ($1, $2, $3, $3)
		ON CONFLICT (user_id) DO UPDATE SET url = EXCLUDED.url, last_error = '', updated_at = EXCLUDED.updated_at`,
		string(userID), url, now)
	if err != nil {
		return wrap("set webhook", err)
	}
	return nil
}

func (r *notificationRepository) DeleteWebhook(ctx context.Context, userID domain.UserID) error {
	if b, ok := r.db.(interface {
		Begin(ctx context.Context) (pgx.Tx, error)
	}); ok {
		tx, err := b.Begin(ctx)
		if err != nil {
			return wrap("begin delete webhook tx", err)
		}
		defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
		if err := deleteWebhookExec(ctx, tx, userID); err != nil {
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return wrap("commit delete webhook tx", err)
		}
		return nil
	}
	return deleteWebhookExec(ctx, r.db, userID)
}

func deleteWebhookExec(ctx context.Context, db DBTX, userID domain.UserID) error {
	if _, err := db.Exec(ctx, `DELETE FROM artefacts_webhooks WHERE user_id = $1`, string(userID)); err != nil {
		return wrap("delete webhook", err)
	}
	if _, err := db.Exec(ctx, `UPDATE artefacts_notifications SET webhook_state = 'none'
		WHERE user_id = $1 AND webhook_state IN ('pending', 'sending')`, string(userID)); err != nil {
		return wrap("cancel webhook deliveries", err)
	}
	return nil
}

func (r *notificationRepository) ClaimWebhookDeliveries(ctx context.Context, closedBefore, staleBefore time.Time, limit int) ([]domain.WebhookDelivery, error) {
	rows, err := r.db.Query(ctx, `
		WITH claimed AS (
			UPDATE artefacts_notifications SET webhook_state = 'sending', webhook_claimed_at = now()
			WHERE id IN (
				SELECT n.id FROM artefacts_notifications n
				WHERE ((n.webhook_state = 'pending' AND n.updated_at < $1)
				   OR (n.webhook_state = 'sending' AND n.webhook_claimed_at < $2))
				  AND EXISTS (SELECT 1 FROM artefacts_webhooks w WHERE w.user_id = n.user_id)
				ORDER BY n.updated_at LIMIT $3 FOR UPDATE OF n SKIP LOCKED
			)
			RETURNING *
		)
		SELECT `+notificationColumns+`, w.url
		FROM claimed n
		JOIN artefacts_artefacts a ON a.id = n.artefact_id
		JOIN artefacts_webhooks w ON w.user_id = n.user_id`, closedBefore, staleBefore, limit)
	if err != nil {
		return nil, wrap("claim webhook deliveries", err)
	}
	defer rows.Close()
	var out []domain.WebhookDelivery
	for rows.Next() {
		var d domain.WebhookDelivery
		n, err := scanNotification(rows, &d.URL)
		if err != nil {
			return nil, wrap("scan webhook delivery", err)
		}
		d.Notification = n
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *notificationRepository) CompleteWebhookDelivery(ctx context.Context, n domain.Notification, deliveryErr string, now time.Time) error {
	state := "sent"
	if deliveryErr != "" {
		state = "failed"
	}
	if _, err := r.db.Exec(ctx, `UPDATE artefacts_notifications SET webhook_state = $2 WHERE id = $1`, string(n.ID), state); err != nil {
		return wrap("complete webhook delivery", err)
	}
	if _, err := r.db.Exec(ctx, `UPDATE artefacts_webhooks SET last_error = $2, last_delivery_at = $3 WHERE user_id = $1`,
		string(n.UserID), deliveryErr, now); err != nil {
		return wrap("record webhook delivery", err)
	}
	return nil
}

func (r *notificationRepository) DropWebhookDelivery(ctx context.Context, id domain.NotificationID) error {
	if _, err := r.db.Exec(ctx, `UPDATE artefacts_notifications SET webhook_state = 'none' WHERE id = $1`, string(id)); err != nil {
		return wrap("drop webhook delivery", err)
	}
	return nil
}
