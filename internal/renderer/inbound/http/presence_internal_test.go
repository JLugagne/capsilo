package http

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/eventbus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordingPublisher struct {
	mu     sync.Mutex
	events []eventbus.PresenceEvent
}

func (p *recordingPublisher) PublishPresence(_ context.Context, evt eventbus.PresenceEvent) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, evt)
	return nil
}

func (p *recordingPublisher) take() []eventbus.PresenceEvent {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.events
	p.events = nil
	return out
}

func newPresenceClient(artefactID, name string) *wsClient {
	v := domain.Viewer{Role: "read", Principal: "u-" + name, DisplayName: name, Authenticated: true}
	return &wsClient{
		artefactID: artefactID,
		send:       make(chan []byte, 64),
		peer:       domain.NewPeer(artefactID, v, "conn-"+name),
		bucket:     domain.NewTokenBucket(domain.PresenceTabRate, domain.PresenceTabBurst, time.Now()),
		viewer:     v,
		subs:       map[string]struct{}{},
	}
}

func TestPresenceJoinUpdateBroadcastLeave(t *testing.T) {
	pub := &recordingPublisher{}
	h := NewHub().WithPublisher(pub)
	alice := newPresenceClient("a1", "alice")
	bob := newPresenceClient("a1", "bob")
	stranger := newPresenceClient("a2", "eve")
	h.join(stranger)
	drain(stranger)

	h.join(alice)
	got := drain(alice)
	require.Len(t, got, 1)
	assert.Equal(t, "presence_sync", got[0]["type"])
	assert.Empty(t, got[0]["peers"])

	h.join(bob)
	got = drain(bob)
	require.Len(t, got, 1)
	peers := got[0]["peers"].([]any)
	require.Len(t, peers, 1)
	assert.Equal(t, "alice", peers[0].(map[string]any)["name"])
	got = drain(alice)
	require.Len(t, got, 1)
	assert.Equal(t, "presence_join", got[0]["type"])
	assert.Equal(t, "bob", got[0]["peer"].(map[string]any)["name"])

	require.True(t, h.updateState(alice, json.RawMessage(`{"cursor":{"x":1}}`)))
	got = drain(bob)
	require.Len(t, got, 1)
	assert.Equal(t, map[string]any{"type": "presence_update", "id": "conn-alice", "state": map[string]any{"cursor": map[string]any{"x": float64(1)}}}, got[0])
	assert.Empty(t, drain(alice), "senders never get their own echo")

	require.True(t, h.broadcast(bob, json.RawMessage(`{"ping":true}`)))
	got = drain(alice)
	require.Len(t, got, 1)
	assert.Equal(t, "broadcast", got[0]["type"])
	assert.Equal(t, "conn-bob", got[0]["from"])

	h.leave(bob)
	got = drain(alice)
	require.Len(t, got, 1)
	assert.Equal(t, map[string]any{"type": "presence_leave", "id": "conn-bob"}, got[0])
	assert.Empty(t, drain(stranger), "presence never crosses artefacts")

	kinds := []string{}
	for _, e := range pub.take() {
		assert.Equal(t, h.replica, e.Replica)
		if e.ArtefactID == "a1" {
			kinds = append(kinds, e.Kind)
		}
	}
	assert.Equal(t, []string{"join", "join", "update", "broadcast", "leave"}, kinds)
}

func TestPresenceLimits(t *testing.T) {
	h := NewHub()
	alice := newPresenceClient("a1", "alice")
	bob := newPresenceClient("a1", "bob")
	h.join(alice)
	h.join(bob)
	drain(alice)
	drain(bob)

	big := json.RawMessage(`"` + strings.Repeat("x", domain.MaxPresencePayload) + `"`)
	assert.False(t, h.updateState(alice, big))
	assert.False(t, h.broadcast(alice, nil))

	frozen := time.Now()
	h.now = func() time.Time { return frozen }
	alice.bucket = domain.NewTokenBucket(domain.PresenceTabRate, domain.PresenceTabBurst, frozen)
	allowed := 0
	for range 100 {
		if h.broadcast(alice, json.RawMessage(`1`)) {
			allowed++
		}
	}
	assert.Equal(t, domain.PresenceTabBurst, allowed)
}

func TestPresenceArtefactLimitIsShared(t *testing.T) {
	h := NewHub()
	frozen := time.Now()
	h.now = func() time.Time { return frozen }
	allowed := 0
	for i := range 20 {
		c := newPresenceClient("a1", "u"+string(rune('a'+i)))
		c.bucket = domain.NewTokenBucket(domain.PresenceTabRate, domain.PresenceTabBurst, frozen)
		h.register(c)
		for range domain.PresenceTabBurst {
			if h.broadcast(c, json.RawMessage(`1`)) {
				allowed++
			}
		}
	}
	assert.Equal(t, domain.PresenceArtefactBurst, allowed)
}

func TestRemotePresence(t *testing.T) {
	pub := &recordingPublisher{}
	h := NewHub().WithPublisher(pub)
	alice := newPresenceClient("a1", "alice")
	h.join(alice)
	require.True(t, h.updateState(alice, json.RawMessage(`{"page":2}`)))
	drain(alice)
	pub.take()

	h.OnRemotePresence(eventbus.PresenceEvent{Replica: h.replica, ArtefactID: "a1", Kind: eventbus.PresenceLeave, PeerID: "x"})
	assert.Empty(t, drain(alice), "a replica ignores its own events")

	remote := domain.Peer{ID: "conn-remote", Name: "Remy"}
	h.OnRemotePresence(eventbus.PresenceEvent{Replica: "other", ArtefactID: "a1", Kind: eventbus.PresenceJoin, Peer: &remote})
	got := drain(alice)
	require.Len(t, got, 1)
	assert.Equal(t, "presence_join", got[0]["type"])
	answers := pub.take()
	require.Len(t, answers, 1, "a remote join is answered with the local peers")
	assert.Equal(t, eventbus.PresenceHere, answers[0].Kind)
	require.Len(t, answers[0].Peers, 1)
	assert.Equal(t, "conn-alice", answers[0].Peers[0].Peer.ID)
	assert.JSONEq(t, `{"page":2}`, string(answers[0].Peers[0].State))

	h.OnRemotePresence(eventbus.PresenceEvent{Replica: "other", ArtefactID: "a1", Kind: eventbus.PresenceHere, Peers: []eventbus.PresencePeer{{Peer: remote}}})
	assert.Len(t, drain(alice), 1)
	assert.Empty(t, pub.take(), "here answers are never answered")

	h.OnRemotePresence(eventbus.PresenceEvent{Replica: "other", ArtefactID: "a1", Kind: eventbus.PresenceAlive, IDs: []string{"conn-remote"}})
	got = drain(alice)
	require.Len(t, got, 1)
	assert.Equal(t, []any{"conn-remote"}, got[0]["ids"])

	h.Heartbeat()
	got = drain(alice)
	require.Len(t, got, 1)
	assert.Equal(t, []any{"conn-alice"}, got[0]["ids"])
	alive := pub.take()
	require.Len(t, alive, 1)
	assert.Equal(t, []string{"conn-alice"}, alive[0].IDs)
}

func TestHubCapsPerIPConnectionsAndThrottlesRemoteHereReplies(t *testing.T) {
	pub := &recordingPublisher{}
	h := NewHub().WithPublisher(pub)

	// Per-IP cap must reject connection #21 from the same IP.
	var joined []*wsClient
	for i := 0; i < wsMaxConnsPerIP; i++ {
		c := newPresenceClient("a1", "u")
		c.clientIP = "198.51.100.9"
		require.True(t, h.tryJoin(c))
		joined = append(joined, c)
	}
	extra := newPresenceClient("a1", "u")
	extra.clientIP = "198.51.100.9"
	assert.False(t, h.tryJoin(extra), "must reject WebSocket beyond per-IP limit")

	// Rapid remote joins within cooldown only emit one batched wave of PresenceHere replies.
	pub.take()
	remote := domain.Peer{ID: "conn-r1", Name: "R1"}
	h.OnRemotePresence(eventbus.PresenceEvent{Replica: "other", ArtefactID: "a1", Kind: eventbus.PresenceJoin, Peer: &remote})
	firstWave := pub.take()
	require.NotEmpty(t, firstWave)
	totalPeers := 0
	for _, ev := range firstWave {
		assert.Equal(t, eventbus.PresenceHere, ev.Kind)
		totalPeers += len(ev.Peers)
	}
	assert.Equal(t, wsMaxConnsPerIP, totalPeers)
	assert.Less(t, len(firstWave), wsMaxConnsPerIP, "here replies must be batched into fewer payloads")

	remote2 := domain.Peer{ID: "conn-r2", Name: "R2"}
	h.OnRemotePresence(eventbus.PresenceEvent{Replica: "other", ArtefactID: "a1", Kind: eventbus.PresenceJoin, Peer: &remote2})
	assert.Empty(t, pub.take(), "second immediate remote join must be throttled by cooldown")

	// Leaving frees the IP slot.
	h.leave(joined[0])
	assert.True(t, h.tryJoin(extra), "slot freed after leave")
}
