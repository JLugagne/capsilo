// Package pglistener subscribes to PostgreSQL LISTEN/NOTIFY events so that every
// frontend/renderer replica pushes live updates over WebSocket.
package pglistener

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/JLugagne/capsilo/internal/renderer/domain/eventbus"
	"github.com/jackc/pgx/v5"
)

const (
	versionChannel   = "artefact_versions"
	docChannel       = "docdb_changes"
	presenceChannel  = "artefact_presence"
	crdtChannel      = "artefact_crdt"
	docQueueCap      = 256
	crdtQueueCap     = 256
	presenceQueueCap = 512
)

type subscriber struct {
	dsn string
	log *slog.Logger
}

func New(dsn string, log *slog.Logger) eventbus.Subscriber {
	if log == nil {
		log = slog.Default()
	}
	return &subscriber{dsn: dsn, log: log}
}

func (s *subscriber) Listen(ctx context.Context, h eventbus.Handlers) error {
	docCh := make(chan eventbus.DocChange, docQueueCap)
	crdtCh := make(chan eventbus.CRDTEvent, crdtQueueCap)
	presenceCh := make(chan eventbus.PresenceEvent, presenceQueueCap)

	var wg sync.WaitGroup
	startWorker := func(run func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			run()
		}()
	}
	if h.DocChange != nil {
		startWorker(func() {
			for {
				select {
				case <-ctx.Done():
					return
				case evt := <-docCh:
					h.DocChange(evt)
				}
			}
		})
	}
	if h.CRDT != nil {
		startWorker(func() {
			for {
				select {
				case <-ctx.Done():
					return
				case evt := <-crdtCh:
					h.CRDT(evt)
				}
			}
		})
	}
	if h.Presence != nil {
		startWorker(func() {
			for {
				select {
				case <-ctx.Done():
					return
				case evt := <-presenceCh:
					h.Presence(evt)
				}
			}
		})
	}
	defer wg.Wait()

	queues := dispatchQueues{doc: docCh, crdt: crdtCh, presence: presenceCh}
	for {
		if err := s.listenOnce(ctx, h, queues); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			s.log.Warn("pglistener: disconnected, retrying", "error", err)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(2 * time.Second):
			}
		}
	}
}

type dispatchQueues struct {
	doc      chan eventbus.DocChange
	crdt     chan eventbus.CRDTEvent
	presence chan eventbus.PresenceEvent
}

func (s *subscriber) listenOnce(ctx context.Context, h eventbus.Handlers, q dispatchQueues) error {
	conn, err := pgx.Connect(ctx, s.dsn)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()

	for _, ch := range []string{versionChannel, docChannel, presenceChannel, crdtChannel} {
		if _, err := conn.Exec(ctx, "LISTEN "+pgx.Identifier{ch}.Sanitize()); err != nil {
			return err
		}
	}
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		s.dispatch(n.Channel, n.Payload, h, q)
	}
}

func (s *subscriber) dispatch(channel, payload string, h eventbus.Handlers, q dispatchQueues) {
	switch channel {
	case versionChannel:
		var evt eventbus.VersionEvent
		if err := json.Unmarshal([]byte(payload), &evt); err != nil || evt.ArtefactID == "" {
			s.log.Warn("pglistener: invalid version payload", "error", err)
			return
		}
		if h.Version != nil {
			h.Version(evt)
		}
	case docChannel:
		var evt eventbus.DocChange
		if err := json.Unmarshal([]byte(payload), &evt); err != nil || evt.ArtefactID == "" {
			s.log.Warn("pglistener: invalid docdb change payload", "error", err)
			return
		}
		if h.DocChange != nil {
			select {
			case q.doc <- evt:
			default:
				s.log.Warn("pglistener: docdb change queue full, dropping event", "artefact_id", evt.ArtefactID)
			}
		}
	case presenceChannel:
		var evt eventbus.PresenceEvent
		if err := json.Unmarshal([]byte(payload), &evt); err != nil || evt.ArtefactID == "" || evt.Replica == "" {
			s.log.Warn("pglistener: invalid presence payload", "error", err)
			return
		}
		if h.Presence != nil {
			select {
			case q.presence <- evt:
			default:
				// Ephemeral presence is safely dropped under backpressure.
			}
		}
	case crdtChannel:
		var evt eventbus.CRDTEvent
		if err := json.Unmarshal([]byte(payload), &evt); err != nil || evt.ArtefactID == "" || evt.Doc == "" || evt.Seq <= 0 {
			s.log.Warn("pglistener: invalid crdt payload", "error", err)
			return
		}
		if h.CRDT != nil {
			select {
			case q.crdt <- evt:
			default:
				s.log.Warn("pglistener: crdt queue full, dropping event", "artefact_id", evt.ArtefactID, "doc", evt.Doc)
			}
		}
	}
}
