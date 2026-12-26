// Package http is the renderer context's isolated HTTP + WebSocket inbound adapter.
package http

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/eventbus"
	"github.com/gorilla/websocket"
)

const (
	wsMaxConnsGlobal       = 2000
	wsMaxConnsPerArtefact  = 200
	wsMaxConnsPerIP        = 20
	wsMaxCRDTQueuedBytes   = 4 << 20
	presenceHereMaxReplies = 50
	presenceHereMaxPayload = 7500
	presenceHereCooldown   = 2 * time.Second
)

type wsClient struct {
	artefactID   string
	clientIP     string
	conn         *websocket.Conn
	send         chan []byte
	pendingBytes atomic.Int64

	peer   domain.Peer
	bucket *domain.TokenBucket

	mu     sync.Mutex
	viewer domain.Viewer
	subs   map[string]struct{}
	docs   map[string]struct{}
	state  json.RawMessage
}

func (c *wsClient) crdtSubscribe(doc string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.docs == nil {
		c.docs = make(map[string]struct{})
	}
	if _, ok := c.docs[doc]; ok {
		return true
	}
	if len(c.docs) >= domain.MaxCRDTSubscriptions {
		return false
	}
	c.docs[doc] = struct{}{}
	return true
}

func (c *wsClient) crdtUnsubscribe(doc string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.docs, doc)
}

func (c *wsClient) crdtSubscribed(doc string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.docs[doc]
	return ok
}

func (c *wsClient) setViewer(v domain.Viewer) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.viewer = v
}

func (c *wsClient) currentViewer() domain.Viewer {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.viewer
}

func (c *wsClient) setState(state json.RawMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.state = state
}

func (c *wsClient) currentState() json.RawMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

func (c *wsClient) subscribe(collection string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.subs[collection]; ok {
		return true
	}
	if len(c.subs) >= domain.MaxSubscriptions {
		return false
	}
	c.subs[collection] = struct{}{}
	return true
}

func (c *wsClient) unsubscribe(collection string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.subs, collection)
}

func (c *wsClient) subscribed(collection string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.subs[collection]
	return ok
}

func (c *wsClient) push(payload []byte) {
	select {
	case c.send <- payload:
		c.pendingBytes.Add(int64(len(payload)))
	default:
	}
}

func (c *wsClient) pushCRDT(payload, resync []byte) {
	if c.pendingBytes.Load()+int64(len(payload)) > wsMaxCRDTQueuedBytes {
		if resync != nil {
			c.push(resync)
		}
		return
	}
	c.push(payload)
}

// Hub tracks active WebSocket connections grouped by artefactID and relays versions,
// DocumentDB changes and presence. Slow consumers drop events rather than block
// broadcasts. Presence reaches other replicas through the optional Publisher.
type Hub struct {
	mu           sync.RWMutex
	clients      map[string]map[*wsClient]struct{}
	ipCounts     map[string]int
	totalClients int

	limitMu      sync.Mutex
	limits       map[string]*domain.TokenBucket
	hereCooldown map[string]time.Time

	replica string
	pub     eventbus.Publisher
	now     func() time.Time
}

func NewHub() *Hub {
	return &Hub{
		clients:      make(map[string]map[*wsClient]struct{}),
		ipCounts:     make(map[string]int),
		limits:       make(map[string]*domain.TokenBucket),
		hereCooldown: make(map[string]time.Time),
		replica:      randomID(),
		now:          time.Now,
	}
}

// WithPublisher relays presence to the other replicas through pub.
func (h *Hub) WithPublisher(pub eventbus.Publisher) *Hub {
	h.pub = pub
	return h
}

func (h *Hub) tryRegister(c *wsClient) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.totalClients >= wsMaxConnsGlobal {
		return false
	}
	if len(h.clients[c.artefactID]) >= wsMaxConnsPerArtefact {
		return false
	}
	if c.clientIP != "" && h.ipCounts[c.clientIP] >= wsMaxConnsPerIP {
		return false
	}
	if h.clients[c.artefactID] == nil {
		h.clients[c.artefactID] = make(map[*wsClient]struct{})
	}
	h.clients[c.artefactID][c] = struct{}{}
	h.totalClients++
	if c.clientIP != "" {
		h.ipCounts[c.clientIP]++
	}
	return true
}

func (h *Hub) register(c *wsClient) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clients[c.artefactID] == nil {
		h.clients[c.artefactID] = make(map[*wsClient]struct{})
	}
	h.clients[c.artefactID][c] = struct{}{}
	h.totalClients++
	if c.clientIP != "" {
		h.ipCounts[c.clientIP]++
	}
}

func (h *Hub) unregister(c *wsClient) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if set, ok := h.clients[c.artefactID]; ok {
		if _, present := set[c]; present {
			delete(set, c)
			h.totalClients--
			if c.clientIP != "" {
				if n := h.ipCounts[c.clientIP] - 1; n <= 0 {
					delete(h.ipCounts, c.clientIP)
				} else {
					h.ipCounts[c.clientIP] = n
				}
			}
		}
		if len(set) == 0 {
			delete(h.clients, c.artefactID)
			h.limitMu.Lock()
			delete(h.limits, c.artefactID)
			delete(h.hereCooldown, c.artefactID)
			h.limitMu.Unlock()
		}
	}
	close(c.send)
}

func (h *Hub) allowHereReply(artefactID string) bool {
	now := h.now()
	h.limitMu.Lock()
	defer h.limitMu.Unlock()
	if last, ok := h.hereCooldown[artefactID]; ok && now.Sub(last) < presenceHereCooldown {
		return false
	}
	h.hereCooldown[artefactID] = now
	return true
}

func (h *Hub) snapshot(artefactID string, keep func(*wsClient) bool) []*wsClient {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]*wsClient, 0, len(h.clients[artefactID]))
	for c := range h.clients[artefactID] {
		if keep == nil || keep(c) {
			out = append(out, c)
		}
	}
	return out
}

func (h *Hub) deliver(c *wsClient, payload []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if _, ok := h.clients[c.artefactID][c]; ok {
		c.push(payload)
	}
}

func (h *Hub) deliverCRDT(c *wsClient, payload, resync []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if _, ok := h.clients[c.artefactID][c]; ok {
		c.pushCRDT(payload, resync)
	}
}

// BroadcastVersion notifies every WebSocket tab viewing artefactID of a new version.
func (h *Hub) BroadcastVersion(artefactID string, version int) {
	payload, err := json.Marshal(map[string]any{
		"type":    "version_updated",
		"version": version,
	})
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients[artefactID] {
		c.push(payload)
	}
}

type changeResolver interface {
	DocumentChange(ctx context.Context, artefactID, collection, docID string, withDocument bool) (artefactport.Change, error)
}

// BroadcastDocChange pushes a committed DocumentDB change to the tabs subscribed to its
// collection. The document is loaded once, then filtered per subscriber with the
// collection's read_own rule and stamped with that subscriber's "mine" flag.
func (h *Hub) BroadcastDocChange(ctx context.Context, r changeResolver, evt eventbus.DocChange) {
	if evt.Op != "put" && evt.Op != "delete" {
		return
	}
	subs := h.snapshot(evt.ArtefactID, func(c *wsClient) bool { return c.subscribed(evt.Collection) })
	if len(subs) == 0 {
		return
	}
	ch, err := r.DocumentChange(ctx, evt.ArtefactID, evt.Collection, evt.ID, evt.Op == "put")
	if err != nil {
		return
	}
	createdBy := evt.CreatedBy
	if evt.Op == "put" {
		if ch.Document == nil {
			return
		}
		createdBy = ch.CreatedBy
	}
	for _, c := range subs {
		viewer := c.currentViewer()
		visible, mine := domain.ChangeVisibility(ch.ReadOwn, createdBy, viewer.Role, viewer.Principal)
		if !visible {
			continue
		}
		msg := map[string]any{"type": "doc_changed", "collection": evt.Collection, "id": evt.ID, "op": evt.Op}
		if ch.Document != nil {
			d := *ch.Document
			d.Mine = mine
			msg["document"] = d
		}
		payload, err := json.Marshal(msg)
		if err != nil {
			continue
		}
		h.deliver(c, payload)
	}
}

type crdtResolver interface {
	CRDTUpdate(ctx context.Context, artefactID, name string, seq int64) ([]byte, error)
}

// BroadcastCRDT relays an appended shared document update to the tabs subscribed to
// it. The update is loaded once; when it was already compacted away, subscribers are
// told to resync from their last position instead.
func (h *Hub) BroadcastCRDT(ctx context.Context, r crdtResolver, evt eventbus.CRDTEvent) {
	subs := h.snapshot(evt.ArtefactID, func(c *wsClient) bool { return c.crdtSubscribed(evt.Doc) })
	if len(subs) == 0 {
		return
	}
	resyncPayload := marshal(map[string]any{"type": "crdt_resync", "doc": evt.Doc, "seq": evt.Seq})
	var payload []byte
	data, err := r.CRDTUpdate(ctx, evt.ArtefactID, evt.Doc, evt.Seq)
	switch {
	case err == nil:
		payload = marshal(map[string]any{"type": "crdt_update", "doc": evt.Doc, "seq": evt.Seq, "update": data})
	case errors.Is(err, domain.ErrNotFound):
		payload = resyncPayload
	default:
		return
	}
	if payload == nil {
		return
	}
	for _, c := range subs {
		h.deliverCRDT(c, payload, resyncPayload)
	}
}

func randomID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

type peerState struct {
	domain.Peer
	State json.RawMessage `json:"state,omitempty"`
}

func marshal(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}

func (h *Hub) fanOut(artefactID string, except *wsClient, payload []byte) {
	if payload == nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients[artefactID] {
		if c != except {
			c.push(payload)
		}
	}
}

func (h *Hub) publish(evt eventbus.PresenceEvent) {
	if h.pub == nil {
		return
	}
	evt.Replica = h.replica
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = h.pub.PublishPresence(ctx, evt)
}

func (h *Hub) allowPresence(c *wsClient) bool {
	h.limitMu.Lock()
	defer h.limitMu.Unlock()
	now := h.now()
	if !c.bucket.Allow(now) {
		return false
	}
	b, ok := h.limits[c.artefactID]
	if !ok {
		b = domain.NewTokenBucket(domain.PresenceArtefactRate, domain.PresenceArtefactBurst, now)
		h.limits[c.artefactID] = b
	}
	return b.Allow(now)
}

// tryJoin checks global, per-artefact, and per-IP WebSocket connection caps before
// registering c and broadcasting presence. Returns false when any cap is reached.
func (h *Hub) tryJoin(c *wsClient) bool {
	if !h.tryRegister(c) {
		return false
	}
	h.announceJoin(c)
	return true
}

// join registers c unconditionally (used in internal tests) and announces presence.
func (h *Hub) join(c *wsClient) {
	h.register(c)
	h.announceJoin(c)
}

func (h *Hub) announceJoin(c *wsClient) {
	others := h.snapshot(c.artefactID, func(o *wsClient) bool { return o != c })
	peers := make([]peerState, 0, len(others))
	for _, o := range others {
		peers = append(peers, peerState{Peer: o.peer, State: o.currentState()})
	}
	h.deliver(c, marshal(map[string]any{"type": "presence_sync", "peers": peers}))
	h.fanOut(c.artefactID, c, marshal(map[string]any{"type": "presence_join", "peer": c.peer}))
	peer := c.peer
	h.publish(eventbus.PresenceEvent{ArtefactID: c.artefactID, Kind: eventbus.PresenceJoin, Peer: &peer})
}

func (h *Hub) leave(c *wsClient) {
	h.unregister(c)
	h.fanOut(c.artefactID, nil, marshal(map[string]any{"type": "presence_leave", "id": c.peer.ID}))
	h.publish(eventbus.PresenceEvent{ArtefactID: c.artefactID, Kind: eventbus.PresenceLeave, PeerID: c.peer.ID})
}

func validPresencePayload(raw json.RawMessage) bool {
	return len(raw) <= domain.MaxPresencePayload
}

// updateState stores and relays the presence state of c. It returns false when the
// payload is too large or rate limited.
func (h *Hub) updateState(c *wsClient, state json.RawMessage) bool {
	if !validPresencePayload(state) || !h.allowPresence(c) {
		return false
	}
	c.setState(state)
	h.fanOut(c.artefactID, c, marshal(map[string]any{"type": "presence_update", "id": c.peer.ID, "state": state}))
	h.publish(eventbus.PresenceEvent{ArtefactID: c.artefactID, Kind: eventbus.PresenceUpdate, PeerID: c.peer.ID, State: state})
	return true
}

// broadcast relays an ephemeral message from c to every other tab of the artefact.
func (h *Hub) broadcast(c *wsClient, data json.RawMessage) bool {
	if len(data) == 0 || !validPresencePayload(data) || !h.allowPresence(c) {
		return false
	}
	h.fanOut(c.artefactID, c, marshal(map[string]any{"type": "broadcast", "from": c.peer.ID, "data": data}))
	h.publish(eventbus.PresenceEvent{ArtefactID: c.artefactID, Kind: eventbus.PresenceBroadcast, PeerID: c.peer.ID, Data: data})
	return true
}

// OnRemotePresence relays a presence event published by another replica to the local
// tabs, and answers a remote join by announcing the local peers.
func (h *Hub) OnRemotePresence(evt eventbus.PresenceEvent) {
	if evt.Replica == h.replica {
		return
	}
	switch evt.Kind {
	case eventbus.PresenceJoin, eventbus.PresenceHere:
		if len(evt.Peers) > 0 {
			for i := range evt.Peers {
				p := evt.Peers[i]
				h.fanOut(evt.ArtefactID, nil, marshal(map[string]any{"type": "presence_join", "peer": &p.Peer, "state": p.State}))
			}
			return
		}
		if evt.Peer == nil {
			return
		}
		h.fanOut(evt.ArtefactID, nil, marshal(map[string]any{"type": "presence_join", "peer": evt.Peer, "state": evt.State}))
		if evt.Kind == eventbus.PresenceJoin && h.allowHereReply(evt.ArtefactID) {
			snap := h.snapshot(evt.ArtefactID, nil)
			if len(snap) > presenceHereMaxReplies {
				snap = snap[:presenceHereMaxReplies]
			}
			var batch []eventbus.PresencePeer
			flushBatch := func() {
				if len(batch) == 0 {
					return
				}
				h.publish(eventbus.PresenceEvent{ArtefactID: evt.ArtefactID, Kind: eventbus.PresenceHere, Peers: batch})
				batch = nil
			}
			for _, c := range snap {
				entry := eventbus.PresencePeer{Peer: c.peer, State: c.currentState()}
				candidate := append(batch, entry)
				b := marshal(eventbus.PresenceEvent{Replica: h.replica, ArtefactID: evt.ArtefactID, Kind: eventbus.PresenceHere, Peers: candidate})
				if len(b) > presenceHereMaxPayload && len(batch) > 0 {
					flushBatch()
					batch = []eventbus.PresencePeer{entry}
				} else {
					batch = candidate
				}
			}
			flushBatch()
		}
	case eventbus.PresenceUpdate:
		h.fanOut(evt.ArtefactID, nil, marshal(map[string]any{"type": "presence_update", "id": evt.PeerID, "state": evt.State}))
	case eventbus.PresenceLeave:
		h.fanOut(evt.ArtefactID, nil, marshal(map[string]any{"type": "presence_leave", "id": evt.PeerID}))
	case eventbus.PresenceBroadcast:
		h.fanOut(evt.ArtefactID, nil, marshal(map[string]any{"type": "broadcast", "from": evt.PeerID, "data": evt.Data}))
	case eventbus.PresenceAlive:
		h.fanOut(evt.ArtefactID, nil, marshal(map[string]any{"type": "presence_alive", "ids": evt.IDs}))
	}
}

const aliveChunk = 200

// Heartbeat tells every tab, on this replica and the others, which peers of this
// replica are still connected, so that clients can expire the peers of a replica
// that disappeared without sending leave events.
func (h *Hub) Heartbeat() {
	h.mu.RLock()
	byArtefact := make(map[string][]string, len(h.clients))
	for id, set := range h.clients {
		for c := range set {
			byArtefact[id] = append(byArtefact[id], c.peer.ID)
		}
	}
	h.mu.RUnlock()
	for artefactID, ids := range byArtefact {
		for start := 0; start < len(ids); start += aliveChunk {
			chunk := ids[start:min(start+aliveChunk, len(ids))]
			h.fanOut(artefactID, nil, marshal(map[string]any{"type": "presence_alive", "ids": chunk}))
			h.publish(eventbus.PresenceEvent{ArtefactID: artefactID, Kind: eventbus.PresenceAlive, IDs: chunk})
		}
	}
}
