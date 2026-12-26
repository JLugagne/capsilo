package http

import (
	"context"
	"encoding/base64"
	"errors"
	"testing"

	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/eventbus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type crdtResolverFunc func(ctx context.Context, artefactID, name string, seq int64) ([]byte, error)

func (f crdtResolverFunc) CRDTUpdate(ctx context.Context, artefactID, name string, seq int64) ([]byte, error) {
	return f(ctx, artefactID, name, seq)
}

func TestBroadcastCRDTRelaysToSubscribedTabsOnly(t *testing.T) {
	h := NewHub()
	reader := newTestClient(h, "a1", "read", "u1")
	require.True(t, reader.crdtSubscribe("board"))
	other := newTestClient(h, "a1", "owner", "u2")
	require.True(t, other.crdtSubscribe("notes"))
	foreign := newTestClient(h, "a2", "owner", "u3")
	require.True(t, foreign.crdtSubscribe("board"))

	calls := 0
	r := crdtResolverFunc(func(_ context.Context, artefactID, name string, seq int64) ([]byte, error) {
		calls++
		assert.Equal(t, "a1", artefactID)
		assert.Equal(t, "board", name)
		return []byte{1, 2, 3}, nil
	})
	h.BroadcastCRDT(context.Background(), r, eventbus.CRDTEvent{ArtefactID: "a1", Doc: "board", Seq: 4})
	assert.Equal(t, 1, calls)

	got := drain(reader)
	require.Len(t, got, 1)
	assert.Equal(t, "crdt_update", got[0]["type"])
	assert.Equal(t, float64(4), got[0]["seq"])
	assert.Equal(t, base64.StdEncoding.EncodeToString([]byte{1, 2, 3}), got[0]["update"])
	assert.Empty(t, drain(other))
	assert.Empty(t, drain(foreign))

	h.BroadcastCRDT(context.Background(), crdtResolverFunc(func(context.Context, string, string, int64) ([]byte, error) {
		return nil, domain.ErrNotFound
	}), eventbus.CRDTEvent{ArtefactID: "a1", Doc: "board", Seq: 5})
	got = drain(reader)
	require.Len(t, got, 1)
	assert.Equal(t, "crdt_resync", got[0]["type"], "a compacted update asks the tab to reload")

	h.BroadcastCRDT(context.Background(), crdtResolverFunc(func(context.Context, string, string, int64) ([]byte, error) {
		return nil, errors.New("db down")
	}), eventbus.CRDTEvent{ArtefactID: "a1", Doc: "board", Seq: 6})
	assert.Empty(t, drain(reader))

	h.BroadcastCRDT(context.Background(), crdtResolverFunc(func(context.Context, string, string, int64) ([]byte, error) {
		panic("not loaded without subscribers")
	}), eventbus.CRDTEvent{ArtefactID: "a1", Doc: "empty", Seq: 1})
}

func TestCRDTSubscriptionsAreBounded(t *testing.T) {
	c := &wsClient{}
	for i := range domain.MaxCRDTSubscriptions {
		require.True(t, c.crdtSubscribe(string(rune('a'+i))))
	}
	assert.True(t, c.crdtSubscribe("a"), "re-subscribing is idempotent")
	assert.False(t, c.crdtSubscribe("overflow"))
	c.crdtUnsubscribe("a")
	assert.True(t, c.crdtSubscribe("overflow"))
}

func TestCRDTBodyErrorDistinguishesOversizedBodies(t *testing.T) {
	assert.ErrorIs(t, crdtBodyError(errors.New("bad json")), domain.ErrValidation)
	assert.NotErrorIs(t, crdtBodyError(errors.New("bad json")), domain.ErrCRDTTooLarge)
}

func TestBroadcastCRDTEmitsResyncWhenQueuedBytesExceedCap(t *testing.T) {
	h := NewHub()
	reader := newTestClient(h, "a1", "read", "u1")
	require.True(t, reader.crdtSubscribe("board"))
	reader.pendingBytes.Store(wsMaxCRDTQueuedBytes)

	r := crdtResolverFunc(func(context.Context, string, string, int64) ([]byte, error) {
		return []byte{1, 2, 3, 4}, nil
	})
	h.BroadcastCRDT(context.Background(), r, eventbus.CRDTEvent{ArtefactID: "a1", Doc: "board", Seq: 9})
	got := drain(reader)
	require.Len(t, got, 1)
	assert.Equal(t, "crdt_resync", got[0]["type"], "client exceeding queued CRDT byte cap receives crdt_resync")
	assert.Equal(t, float64(9), got[0]["seq"])
}
