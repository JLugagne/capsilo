package pglistener_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/eventbus"
	"github.com/JLugagne/capsilo/internal/renderer/outbound/pglistener"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

func TestListenerDispatchesEveryChannel(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping postgres integration test in -short mode")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pg, err := tcpostgres.Run(ctx, "postgres:19-alpine",
		tcpostgres.WithDatabase("listener_test"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Skipf("docker/postgres unavailable: %v", err)
	}
	t.Cleanup(func() { _ = pg.Terminate(context.Background()) })
	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	versions := make(chan eventbus.VersionEvent, 1)
	changes := make(chan eventbus.DocChange, 1)
	presence := make(chan eventbus.PresenceEvent, 1)
	crdt := make(chan eventbus.CRDTEvent, 1)
	go func() {
		_ = pglistener.New(dsn, nil).Listen(ctx, eventbus.Handlers{
			Version:   func(e eventbus.VersionEvent) { versions <- e },
			DocChange: func(e eventbus.DocChange) { changes <- e },
			Presence:  func(e eventbus.PresenceEvent) { presence <- e },
			CRDT:      func(e eventbus.CRDTEvent) { crdt <- e },
		})
	}()

	pub := pglistener.NewPublisher(pool)
	evt := eventbus.PresenceEvent{Replica: "r1", ArtefactID: "a1", Kind: eventbus.PresenceJoin, Peer: &domain.Peer{ID: "p1", Name: "Ann"}, State: json.RawMessage(`{"x":1}`)}
	deadline := time.After(10 * time.Second)
	var got eventbus.PresenceEvent
	for got.ArtefactID == "" {
		require.NoError(t, pub.PublishPresence(ctx, evt))
		select {
		case got = <-presence:
		case <-time.After(200 * time.Millisecond):
		case <-deadline:
			t.Fatal("presence event never arrived")
		}
	}
	assert.Equal(t, "Ann", got.Peer.Name)
	assert.JSONEq(t, `{"x":1}`, string(got.State))

	_, err = pool.Exec(ctx, `SELECT pg_notify('artefact_versions', '{"artefact_id":"a1","version":4}')`)
	require.NoError(t, err)
	assert.Equal(t, eventbus.VersionEvent{ArtefactID: "a1", VersionNum: 4}, <-versions)
	_, err = pool.Exec(ctx, `SELECT pg_notify('docdb_changes', '{"artefact_id":"a1","collection":"c","id":"d","op":"delete","created_by":"u"}')`)
	require.NoError(t, err)
	assert.Equal(t, eventbus.DocChange{ArtefactID: "a1", Collection: "c", ID: "d", Op: "delete", CreatedBy: "u"}, <-changes)
	_, err = pool.Exec(ctx, `SELECT pg_notify('artefact_crdt', '{"artefact_id":"a1","doc":"board","seq":0}')`)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `SELECT pg_notify('artefact_crdt', '{"artefact_id":"a1","doc":"board","seq":3}')`)
	require.NoError(t, err)
	assert.Equal(t, eventbus.CRDTEvent{ArtefactID: "a1", Doc: "board", Seq: 3}, <-crdt, "invalid positions are dropped")

	huge := evt
	huge.State = json.RawMessage(`"` + strings.Repeat("x", 8000) + `"`)
	assert.ErrorIs(t, pub.PublishPresence(ctx, huge), pglistener.ErrPayloadTooLarge)
}

type blockingPublisher struct {
	started chan struct{}
	release chan struct{}
}

func (b *blockingPublisher) PublishPresence(context.Context, eventbus.PresenceEvent) error {
	select {
	case b.started <- struct{}{}:
	default:
	}
	<-b.release
	return nil
}

func TestAsyncPublisherDropsWhenQueueFullAndClosesCleanly(t *testing.T) {
	inner := &blockingPublisher{started: make(chan struct{}, 1), release: make(chan struct{})}
	ap := pglistener.NewAsyncPublisher(inner, 1)
	evt := eventbus.PresenceEvent{Replica: "r1", ArtefactID: "a1", Kind: eventbus.PresenceHere}

	require.NoError(t, ap.PublishPresence(context.Background(), evt))
	<-inner.started
	// Queue has capacity 1; enqueue one more and ensure extra events drop without blocking.
	require.NoError(t, ap.PublishPresence(context.Background(), evt))
	require.NoError(t, ap.PublishPresence(context.Background(), evt))
	close(inner.release)
	ap.Close()
	// Calling PublishPresence after Close is a safe no-op.
	require.NoError(t, ap.PublishPresence(context.Background(), evt))
}
