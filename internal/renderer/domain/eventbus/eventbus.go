// Package eventbus declares the outbound port for cross-pod renderer events
// (new versions, DocumentDB changes, presence, shared document updates) delivered through PostgreSQL LISTEN/NOTIFY.
package eventbus

import (
	"context"
	"encoding/json"

	"github.com/JLugagne/capsilo/internal/renderer/domain"
)

// VersionEvent represents a newly published artefact version.
type VersionEvent struct {
	ArtefactID string `json:"artefact_id"`
	VersionNum int    `json:"version"`
}

// DocChange is a committed DocumentDB write. CreatedBy is the author principal used
// to apply read_own visibility; it is never forwarded to clients.
type DocChange struct {
	ArtefactID string `json:"artefact_id"`
	Collection string `json:"collection"`
	ID         string `json:"id"`
	Op         string `json:"op"`
	Version    int    `json:"version,omitempty"`
	CreatedBy  string `json:"created_by,omitempty"`
}

// CRDTEvent announces an appended shared document update; replicas load its bytes once.
type CRDTEvent struct {
	ArtefactID string `json:"artefact_id"`
	Doc        string `json:"doc"`
	Seq        int64  `json:"seq"`
}

// Presence event kinds.
const (
	PresenceJoin      = "join"
	PresenceHere      = "here"
	PresenceUpdate    = "update"
	PresenceLeave     = "leave"
	PresenceBroadcast = "broadcast"
	PresenceAlive     = "alive"
)

// PresencePeer bundles one peer and its optional state for batched PresenceHere replies.
type PresencePeer struct {
	Peer  domain.Peer     `json:"p"`
	State json.RawMessage `json:"s,omitempty"`
}

// PresenceEvent relays ephemeral presence between replicas; it is never persisted.
// Replica identifies the publisher so it can ignore its own events. Join and Here
// carry Peer (and its current State) or, for batched Here replies, Peers; Update
// carries State; Broadcast carries Data; Alive lists the peer IDs still connected to
// the publishing replica.
type PresenceEvent struct {
	Replica    string          `json:"r"`
	ArtefactID string          `json:"a"`
	Kind       string          `json:"k"`
	Peer       *domain.Peer    `json:"p,omitempty"`
	PeerID     string          `json:"i,omitempty"`
	State      json.RawMessage `json:"s,omitempty"`
	Data       json.RawMessage `json:"d,omitempty"`
	IDs        []string        `json:"ids,omitempty"`
	Peers      []PresencePeer  `json:"ps,omitempty"`
}

// Handlers receive events; a nil handler drops its events.
type Handlers struct {
	Version   func(VersionEvent)
	DocChange func(DocChange)
	Presence  func(PresenceEvent)
	CRDT      func(CRDTEvent)
}

// Publisher sends presence events to every replica (including the sender, which
// must ignore its own Replica). Payloads must stay under 8000 bytes.
type Publisher interface {
	PublishPresence(ctx context.Context, evt PresenceEvent) error
}

// Subscriber listens for events until ctx is cancelled, calling handlers sequentially
// in publication order.
type Subscriber interface {
	Listen(ctx context.Context, h Handlers) error
}
