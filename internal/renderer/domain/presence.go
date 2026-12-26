package domain

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// Presence limits: payload size of a state or broadcast message, per-tab and
// per-artefact (per replica) rates, heartbeat period and peer expiry on clients.
const (
	MaxPresencePayload    = 4 << 10
	PresenceTabRate       = 20
	PresenceTabBurst      = 40
	PresenceArtefactRate  = 200
	PresenceArtefactBurst = 400
	PresenceHeartbeat     = 30 * time.Second
)

// Viewer is the verified identity behind a Host Shell WebSocket.
type Viewer struct {
	Role          string
	Principal     string
	DisplayName   string
	Authenticated bool
}

// Peer is what other viewers of the same artefact learn about a tab. It never carries
// an email, groups or a principal: User is a per-artefact hash grouping the tabs of
// one viewer, unlinkable across artefacts.
type Peer struct {
	ID        string `json:"id"`
	User      string `json:"user"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	Anonymous bool   `json:"anonymous"`
}

// NewPeer derives the presence descriptor of a tab; connID must be a random,
// unguessable identifier of the connection.
func NewPeer(artefactID string, v Viewer, connID string) Peer {
	seed := connID
	if v.Principal != "" {
		seed = v.Principal
	}
	sum := sha256.Sum256([]byte("oa-presence\x00" + artefactID + "\x00" + seed))
	p := Peer{
		ID:    connID,
		User:  hex.EncodeToString(sum[:8]),
		Color: fmt.Sprintf("hsl(%d 70%% 55%%)", binary.BigEndian.Uint16(sum[8:10])%360),
	}
	name := strings.TrimSpace(v.DisplayName)
	if at := strings.IndexByte(name, '@'); at >= 0 {
		name = strings.TrimSpace(name[:at])
	}
	if !v.Authenticated || name == "" {
		p.Anonymous = !v.Authenticated
		name = fmt.Sprintf("Guest %04d", binary.BigEndian.Uint16(sum[10:12])%10000)
	}
	if len(name) > 64 {
		name = name[:64]
	}
	p.Name = name
	return p
}

// TokenBucket is a non-thread-safe token bucket rate limiter.
type TokenBucket struct {
	rate   float64
	burst  float64
	tokens float64
	last   time.Time
}

func NewTokenBucket(ratePerSecond, burst int, now time.Time) *TokenBucket {
	return &TokenBucket{rate: float64(ratePerSecond), burst: float64(burst), tokens: float64(burst), last: now}
}

// Allow consumes one token when available.
func (b *TokenBucket) Allow(now time.Time) bool {
	if elapsed := now.Sub(b.last).Seconds(); elapsed > 0 {
		b.tokens = min(b.burst, b.tokens+elapsed*b.rate)
		b.last = now
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}
