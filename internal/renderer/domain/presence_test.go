package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/stretchr/testify/assert"
)

func TestNewPeerNeverLeaksIdentity(t *testing.T) {
	v := domain.Viewer{Role: "read", Principal: "user-123", DisplayName: "alice@corp.io", Authenticated: true}
	p := domain.NewPeer("art-1", v, "conn-a")
	assert.Equal(t, "conn-a", p.ID)
	assert.Equal(t, "alice", p.Name, "emails are reduced to their local part")
	assert.False(t, p.Anonymous)
	assert.NotContains(t, p.User, "user-123")
	assert.Len(t, p.User, 16)
	assert.True(t, strings.HasPrefix(p.Color, "hsl("))

	same := domain.NewPeer("art-1", v, "conn-b")
	assert.Equal(t, p.User, same.User, "the tabs of one viewer share a user hash on an artefact")
	assert.Equal(t, p.Color, same.Color)
	assert.NotEqual(t, p.User, domain.NewPeer("art-2", v, "conn-a").User, "unlinkable across artefacts")
}

func TestNewPeerGuests(t *testing.T) {
	anon := domain.NewPeer("art-1", domain.Viewer{Role: "read", Principal: "anon:abc"}, "conn-a")
	assert.True(t, anon.Anonymous)
	assert.Regexp(t, `^Guest \d{4}$`, anon.Name)
	assert.Equal(t, anon.Name, domain.NewPeer("art-1", domain.Viewer{Role: "read", Principal: "anon:abc"}, "conn-z").Name)

	keyless := domain.NewPeer("art-1", domain.Viewer{Role: "read"}, "conn-a")
	assert.NotEqual(t, keyless.User, domain.NewPeer("art-1", domain.Viewer{Role: "read"}, "conn-b").User,
		"anonymous tabs without a key are told apart by connection")

	unnamed := domain.NewPeer("art-1", domain.Viewer{Role: "read", Principal: "u1", Authenticated: true}, "c")
	assert.False(t, unnamed.Anonymous)
	assert.Regexp(t, `^Guest \d{4}$`, unnamed.Name)
}

func TestTokenBucket(t *testing.T) {
	now := time.Unix(0, 0)
	b := domain.NewTokenBucket(2, 3, now)
	for range 3 {
		assert.True(t, b.Allow(now))
	}
	assert.False(t, b.Allow(now))
	assert.True(t, b.Allow(now.Add(500*time.Millisecond)))
	assert.False(t, b.Allow(now.Add(500*time.Millisecond)))
	assert.True(t, b.Allow(now.Add(10*time.Second)))
}
