package changebus

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/changepub"
	"github.com/jackc/pgx/v5"
)

type subscriber struct {
	dsn string
	log *slog.Logger
}

// NewSubscriber returns the PostgreSQL LISTEN change subscriber.
func NewSubscriber(dsn string, log *slog.Logger) changepub.Subscriber {
	if log == nil {
		log = slog.Default()
	}
	return &subscriber{dsn: dsn, log: log}
}

func (s *subscriber) Listen(ctx context.Context, handle changepub.Handler) error {
	if handle == nil {
		handle = func(changepub.Change) {}
	}
	for {
		if err := s.listenOnce(ctx, handle); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.log.Warn("changebus: disconnected, retrying", "error", err)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(2 * time.Second):
			}
		}
	}
}

func (s *subscriber) listenOnce(ctx context.Context, handle changepub.Handler) error {
	conn, err := pgx.Connect(ctx, s.dsn)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()

	if _, err := conn.Exec(ctx, "LISTEN "+pgx.Identifier{NotifyChannel}.Sanitize()); err != nil {
		return err
	}
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		if n.Channel != NotifyChannel {
			continue
		}
		s.dispatch(n.Payload, handle)
	}
}

func (s *subscriber) dispatch(payload string, handle changepub.Handler) {
	var evt changepub.Change
	if err := json.Unmarshal([]byte(payload), &evt); err != nil || evt.Kind == "" || (len(evt.Users) == 0 && len(evt.Groups) == 0) {
		s.log.Warn("changebus: invalid change payload")
		return
	}
	handle(evt)
}
