package pgadapter

import (
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/docdb/domain/engine"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocumentEngineSemaphoreRespectsContextCancellation(t *testing.T) {
	eng, err := NewDocumentEngine("postgres://user:pass@127.0.0.1:5432/db?sslmode=disable", 4, time.Minute)
	require.NoError(t, err)
	de := eng.(*documentEngine)

	// Fill all pod-wide concurrency slots.
	for i := 0; i < cap(de.connSem); i++ {
		de.connSem <- struct{}{}
	}
	defer func() {
		for i := 0; i < cap(de.connSem); i++ {
			<-de.connSem
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	_, _, err = de.acquirePool(ctx, engine.Credentials{
		ArtefactID: "art-1",
		SchemaName: "art_0123456789abcdef0123456789abcdef",
		RoleName:   "art_rw_0123456789abcdef0123456789abcdef",
		Password:   "pw",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestDocumentEngineEvictWhileInUseDoesNotBlock(t *testing.T) {
	eng, err := NewDocumentEngine("postgres://user:pass@127.0.0.1:5432/db?sslmode=disable", 4, time.Minute)
	require.NoError(t, err)
	de := eng.(*documentEngine)

	cp := &cachedPool{roleName: "art_rw_test", lastUsed: time.Now(), inUse: 1}
	de.pools["art-1"] = cp

	// Evicting an in-use pool must mark it evicted without blocking or closing prematurely.
	de.EvictPool("art-1")
	assert.True(t, cp.evicted)
	_, stillCached := de.pools["art-1"]
	assert.False(t, stillCached)
}

func TestDocumentEnginePerArtefactConcurrencyGate(t *testing.T) {
	eng, err := NewDocumentEngine("postgres://user:pass@127.0.0.1:5432/db?sslmode=disable", 4, time.Minute)
	require.NoError(t, err)
	de := eng.(*documentEngine)

	// One artefact can hold at most docDBMaxConcurrentPerArtefact slots.
	releases := make([]func(), 0, docDBMaxConcurrentPerArtefact)
	for range docDBMaxConcurrentPerArtefact {
		rel, err := de.acquireArtefactSem(context.Background(), "noisy-art")
		require.NoError(t, err)
		releases = append(releases, rel)
	}
	assert.Equal(t, 0, len(de.connSem), "per-artefact gate must not consume pod-wide connSem slots")

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err = de.acquireArtefactSem(ctx, "noisy-art")
	require.Error(t, err)
	assert.ErrorIs(t, err, context.DeadlineExceeded)

	// Another artefact is unaffected and immediately acquires a slot.
	otherRel, err := de.acquireArtefactSem(context.Background(), "quiet-art")
	require.NoError(t, err)
	otherRel()

	de.mu.Lock()
	_, quietLeft := de.artSems["quiet-art"]
	de.mu.Unlock()
	assert.False(t, quietLeft, "idle per-artefact semaphore must be cleaned up")

	for _, rel := range releases {
		rel()
	}
	de.mu.Lock()
	_, noisyLeft := de.artSems["noisy-art"]
	de.mu.Unlock()
	assert.False(t, noisyLeft, "releasing all slots must clean up artSems entry")
}

func TestDocumentEngineReplacesPoolOnPasswordRotation(t *testing.T) {
	eng, err := NewDocumentEngine("postgres://user:pass@127.0.0.1:5432/db?sslmode=disable", 4, time.Minute)
	require.NoError(t, err)
	de := eng.(*documentEngine)

	oldHash := sha256.Sum256([]byte("old-secret"))
	oldPool := &cachedPool{roleName: "art_rw_0123456789abcdef0123456789abcdef", passHash: oldHash, lastUsed: time.Now(), inUse: 1}
	de.pools["art-rot"] = oldPool

	// Acquiring with a rotated password (same roleName) must evict the old cached pool
	// and replace it (without blocking on the in-use old pool).
	newPool, release, err := de.acquirePool(context.Background(), engine.Credentials{
		ArtefactID: "art-rot",
		SchemaName: "art_0123456789abcdef0123456789abcdef",
		RoleName:   "art_rw_0123456789abcdef0123456789abcdef",
		Password:   "new-secret",
	})
	require.NoError(t, err)
	defer release()
	defer newPool.Close()

	assert.True(t, oldPool.evicted, "stale pool with old password fingerprint must be evicted")
	de.mu.Lock()
	cur := de.pools["art-rot"]
	de.mu.Unlock()
	require.NotNil(t, cur)
	assert.NotEqual(t, oldPool, cur)
	assert.Equal(t, sha256.Sum256([]byte("new-secret")), cur.passHash)
}
