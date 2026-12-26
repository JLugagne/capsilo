// Package notifyrepo declares the persistence port of watchers, the notification inbox
// and per-user outbound webhooks.
package notifyrepo

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

// WatchState is a user's explicit choice on an artefact; Explicit is false when the
// user never chose (owners then watch by default).
type WatchState struct {
	Watching bool
	Explicit bool
}

type NotificationRepository interface {
	// Watch records watching. With explicit false it never overrides an existing choice
	// (automatic watching of commenters and mentioned users).
	Watch(ctx context.Context, artefactID domain.ArtefactID, userID domain.UserID, watching, explicit bool, now time.Time) error
	WatchState(ctx context.Context, artefactID domain.ArtefactID, userID domain.UserID) (WatchState, error)
	// Watchers returns the users watching and the users who opted out.
	Watchers(ctx context.Context, artefactID domain.ArtefactID) (watching, optedOut []domain.UserID, err error)
	ForgetWatcher(ctx context.Context, artefactID domain.ArtefactID, userID domain.UserID) error

	// Record merges ev into the recipient's unread entry of the same artefact and kind
	// updated within domain.NotificationBatchWindow, else creates one. Entries of users
	// with a webhook are queued for delivery.
	Record(ctx context.Context, ev domain.NotificationEvent, now time.Time) error
	// List returns the newest entries first, skipping trashed artefacts.
	List(ctx context.Context, userID domain.UserID, unreadOnly bool, limit int) ([]domain.Notification, error)
	UnreadCount(ctx context.Context, userID domain.UserID) (int, error)
	// MarkRead marks ids (all unread entries when ids is empty) as read.
	MarkRead(ctx context.Context, userID domain.UserID, ids []domain.NotificationID, now time.Time) error
	// Notified reports whether userID got a kind entry for artefactID since the given time.
	Notified(ctx context.Context, userID domain.UserID, artefactID domain.ArtefactID, kind domain.NotificationKind, since time.Time) (bool, error)
	// Purge deletes read entries last updated before the given time.
	Purge(ctx context.Context, before time.Time) error

	GetWebhook(ctx context.Context, userID domain.UserID) (domain.Webhook, error)
	SetWebhook(ctx context.Context, userID domain.UserID, url string, now time.Time) error
	DeleteWebhook(ctx context.Context, userID domain.UserID) error
	// ClaimWebhookDeliveries claims up to limit queued entries whose batch closed before
	// closedBefore (and stale claims older than staleBefore) for exactly one sender.
	ClaimWebhookDeliveries(ctx context.Context, closedBefore, staleBefore time.Time, limit int) ([]domain.WebhookDelivery, error)
	// CompleteWebhookDelivery records the outcome (deliveryErr empty on success).
	CompleteWebhookDelivery(ctx context.Context, n domain.Notification, deliveryErr string, now time.Time) error
	// DropWebhookDelivery cancels a claimed delivery that must not be sent.
	DropWebhookDelivery(ctx context.Context, id domain.NotificationID) error
}
