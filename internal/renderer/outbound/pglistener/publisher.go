package pglistener

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/JLugagne/capsilo/internal/renderer/domain/eventbus"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	maxNotifyPayload  = 7900
	asyncPublishQueue = 512
	asyncPublishTO    = 2 * time.Second
)

// ErrPayloadTooLarge is returned for presence events exceeding the NOTIFY payload limit.
var ErrPayloadTooLarge = errors.New("presence event exceeds the NOTIFY payload limit")

type publisher struct {
	pool *pgxpool.Pool
}

// NewPublisher publishes presence events with pg_notify; any role may NOTIFY, so the
// restricted renderer role is enough.
func NewPublisher(pool *pgxpool.Pool) eventbus.Publisher {
	return &publisher{pool: pool}
}

func (p *publisher) PublishPresence(ctx context.Context, evt eventbus.PresenceEvent) error {
	payload, err := json.Marshal(evt)
	if err != nil {
		return errors.Join(errors.New("marshal presence event"), err)
	}
	if len(payload) > maxNotifyPayload {
		return ErrPayloadTooLarge
	}
	if _, err := p.pool.Exec(ctx, `SELECT pg_notify($1, $2)`, presenceChannel, string(payload)); err != nil {
		return errors.Join(errors.New("notify presence"), err)
	}
	return nil
}

// AsyncPublisher buffers ephemeral presence events on a bounded queue and publishes
// them on a background worker, dropping events when the queue is full so callers and
// LISTEN loops never stall on pg_notify.
type AsyncPublisher struct {
	inner  eventbus.Publisher
	ch     chan eventbus.PresenceEvent
	done   chan struct{}
	closed chan struct{}
	once   sync.Once
}

// NewAsyncPublisher wraps inner with a bounded non-blocking worker goroutine.
func NewAsyncPublisher(inner eventbus.Publisher, queueSize int) *AsyncPublisher {
	if queueSize <= 0 {
		queueSize = asyncPublishQueue
	}
	ap := &AsyncPublisher{
		inner:  inner,
		ch:     make(chan eventbus.PresenceEvent, queueSize),
		done:   make(chan struct{}),
		closed: make(chan struct{}),
	}
	go func() {
		defer close(ap.closed)
		for {
			select {
			case <-ap.done:
				return
			case evt := <-ap.ch:
				ctx, cancel := context.WithTimeout(context.Background(), asyncPublishTO)
				_ = ap.inner.PublishPresence(ctx, evt)
				cancel()
			}
		}
	}()
	return ap
}

// PublishPresence enqueues evt without blocking, dropping it if the queue is full or closed.
func (a *AsyncPublisher) PublishPresence(_ context.Context, evt eventbus.PresenceEvent) error {
	select {
	case <-a.done:
		return nil
	default:
	}
	select {
	case a.ch <- evt:
	default:
		// Ephemeral presence is safely dropped under backpressure.
	}
	return nil
}

// Close stops the worker goroutine and waits for any in-flight publish to finish.
func (a *AsyncPublisher) Close() {
	a.once.Do(func() {
		close(a.done)
		<-a.closed
	})
}
