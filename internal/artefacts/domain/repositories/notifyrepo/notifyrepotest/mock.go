// Package notifyrepotest provides a function-based test double for notifyrepo.
package notifyrepotest

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/notifyrepo"
)

type MockNotificationRepository struct {
	WatchFn                   func(ctx context.Context, artefactID domain.ArtefactID, userID domain.UserID, watching, explicit bool, now time.Time) error
	WatchStateFn              func(ctx context.Context, artefactID domain.ArtefactID, userID domain.UserID) (notifyrepo.WatchState, error)
	WatchersFn                func(ctx context.Context, artefactID domain.ArtefactID) ([]domain.UserID, []domain.UserID, error)
	ForgetWatcherFn           func(ctx context.Context, artefactID domain.ArtefactID, userID domain.UserID) error
	RecordFn                  func(ctx context.Context, ev domain.NotificationEvent, now time.Time) error
	ListFn                    func(ctx context.Context, userID domain.UserID, unreadOnly bool, limit int) ([]domain.Notification, error)
	UnreadCountFn             func(ctx context.Context, userID domain.UserID) (int, error)
	MarkReadFn                func(ctx context.Context, userID domain.UserID, ids []domain.NotificationID, now time.Time) error
	NotifiedFn                func(ctx context.Context, userID domain.UserID, artefactID domain.ArtefactID, kind domain.NotificationKind, since time.Time) (bool, error)
	PurgeFn                   func(ctx context.Context, before time.Time) error
	GetWebhookFn              func(ctx context.Context, userID domain.UserID) (domain.Webhook, error)
	SetWebhookFn              func(ctx context.Context, userID domain.UserID, url string, now time.Time) error
	DeleteWebhookFn           func(ctx context.Context, userID domain.UserID) error
	ClaimWebhookDeliveriesFn  func(ctx context.Context, closedBefore, staleBefore time.Time, limit int) ([]domain.WebhookDelivery, error)
	CompleteWebhookDeliveryFn func(ctx context.Context, n domain.Notification, deliveryErr string, now time.Time) error
	DropWebhookDeliveryFn     func(ctx context.Context, id domain.NotificationID) error
}

func (m *MockNotificationRepository) DropWebhookDelivery(ctx context.Context, id domain.NotificationID) error {
	if m.DropWebhookDeliveryFn == nil {
		panic("MockNotificationRepository.DropWebhookDeliveryFn not set")
	}
	return m.DropWebhookDeliveryFn(ctx, id)
}

var _ notifyrepo.NotificationRepository = (*MockNotificationRepository)(nil)

func (m *MockNotificationRepository) Watch(ctx context.Context, artefactID domain.ArtefactID, userID domain.UserID, watching, explicit bool, now time.Time) error {
	if m.WatchFn == nil {
		panic("MockNotificationRepository.WatchFn not set")
	}
	return m.WatchFn(ctx, artefactID, userID, watching, explicit, now)
}

func (m *MockNotificationRepository) WatchState(ctx context.Context, artefactID domain.ArtefactID, userID domain.UserID) (notifyrepo.WatchState, error) {
	if m.WatchStateFn == nil {
		panic("MockNotificationRepository.WatchStateFn not set")
	}
	return m.WatchStateFn(ctx, artefactID, userID)
}

func (m *MockNotificationRepository) Watchers(ctx context.Context, artefactID domain.ArtefactID) ([]domain.UserID, []domain.UserID, error) {
	if m.WatchersFn == nil {
		panic("MockNotificationRepository.WatchersFn not set")
	}
	return m.WatchersFn(ctx, artefactID)
}

func (m *MockNotificationRepository) ForgetWatcher(ctx context.Context, artefactID domain.ArtefactID, userID domain.UserID) error {
	if m.ForgetWatcherFn == nil {
		panic("MockNotificationRepository.ForgetWatcherFn not set")
	}
	return m.ForgetWatcherFn(ctx, artefactID, userID)
}

func (m *MockNotificationRepository) Record(ctx context.Context, ev domain.NotificationEvent, now time.Time) error {
	if m.RecordFn == nil {
		panic("MockNotificationRepository.RecordFn not set")
	}
	return m.RecordFn(ctx, ev, now)
}

func (m *MockNotificationRepository) List(ctx context.Context, userID domain.UserID, unreadOnly bool, limit int) ([]domain.Notification, error) {
	if m.ListFn == nil {
		panic("MockNotificationRepository.ListFn not set")
	}
	return m.ListFn(ctx, userID, unreadOnly, limit)
}

func (m *MockNotificationRepository) UnreadCount(ctx context.Context, userID domain.UserID) (int, error) {
	if m.UnreadCountFn == nil {
		panic("MockNotificationRepository.UnreadCountFn not set")
	}
	return m.UnreadCountFn(ctx, userID)
}

func (m *MockNotificationRepository) MarkRead(ctx context.Context, userID domain.UserID, ids []domain.NotificationID, now time.Time) error {
	if m.MarkReadFn == nil {
		panic("MockNotificationRepository.MarkReadFn not set")
	}
	return m.MarkReadFn(ctx, userID, ids, now)
}

func (m *MockNotificationRepository) Notified(ctx context.Context, userID domain.UserID, artefactID domain.ArtefactID, kind domain.NotificationKind, since time.Time) (bool, error) {
	if m.NotifiedFn == nil {
		panic("MockNotificationRepository.NotifiedFn not set")
	}
	return m.NotifiedFn(ctx, userID, artefactID, kind, since)
}

func (m *MockNotificationRepository) Purge(ctx context.Context, before time.Time) error {
	if m.PurgeFn == nil {
		panic("MockNotificationRepository.PurgeFn not set")
	}
	return m.PurgeFn(ctx, before)
}

func (m *MockNotificationRepository) GetWebhook(ctx context.Context, userID domain.UserID) (domain.Webhook, error) {
	if m.GetWebhookFn == nil {
		panic("MockNotificationRepository.GetWebhookFn not set")
	}
	return m.GetWebhookFn(ctx, userID)
}

func (m *MockNotificationRepository) SetWebhook(ctx context.Context, userID domain.UserID, url string, now time.Time) error {
	if m.SetWebhookFn == nil {
		panic("MockNotificationRepository.SetWebhookFn not set")
	}
	return m.SetWebhookFn(ctx, userID, url, now)
}

func (m *MockNotificationRepository) DeleteWebhook(ctx context.Context, userID domain.UserID) error {
	if m.DeleteWebhookFn == nil {
		panic("MockNotificationRepository.DeleteWebhookFn not set")
	}
	return m.DeleteWebhookFn(ctx, userID)
}

func (m *MockNotificationRepository) ClaimWebhookDeliveries(ctx context.Context, closedBefore, staleBefore time.Time, limit int) ([]domain.WebhookDelivery, error) {
	if m.ClaimWebhookDeliveriesFn == nil {
		panic("MockNotificationRepository.ClaimWebhookDeliveriesFn not set")
	}
	return m.ClaimWebhookDeliveriesFn(ctx, closedBefore, staleBefore, limit)
}

func (m *MockNotificationRepository) CompleteWebhookDelivery(ctx context.Context, n domain.Notification, deliveryErr string, now time.Time) error {
	if m.CompleteWebhookDeliveryFn == nil {
		panic("MockNotificationRepository.CompleteWebhookDeliveryFn not set")
	}
	return m.CompleteWebhookDeliveryFn(ctx, n, deliveryErr, now)
}
