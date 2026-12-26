package pgadapter_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/docdb/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocDBWritesPublishChangesOnCommitOnly(t *testing.T) {
	mod, art, pool := startDocDB(t)
	ctx := context.Background()

	conn, err := pool.Acquire(ctx)
	require.NoError(t, err)
	defer conn.Release()
	_, err = conn.Exec(ctx, `LISTEN `+domain.ChangeChannel)
	require.NoError(t, err)

	next := func() (domain.Change, bool) {
		wctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		n, err := conn.Conn().WaitForNotification(wctx)
		if err != nil {
			return domain.Change{}, false
		}
		var c domain.Change
		require.NoError(t, json.Unmarshal([]byte(n.Payload), &c))
		return c, true
	}

	_, err = put(mod, art, "cards", "c1", alice)
	require.NoError(t, err)
	c, ok := next()
	require.True(t, ok)
	assert.Equal(t, domain.Change{ArtefactID: art, Collection: "cards", ID: "c1", Op: domain.ChangePut, Version: 1, CreatedBy: "alice"}, c)

	_, err = put(mod, art, "cards", "c1", bob)
	assert.ErrorIs(t, err, domain.ErrPolicyDenied)
	_, err = mod.DocumentCommands().PutDocument(ctx, art, "cards", "c1", json.RawMessage(`{"v":2}`), new(7), alice)
	assert.ErrorIs(t, err, domain.ErrVersionConflict)
	assert.ErrorIs(t, mod.DocumentCommands().DeleteDocument(ctx, art, "cards", "c1", bob), domain.ErrPolicyDenied)

	require.NoError(t, mod.DocumentCommands().DeleteDocument(ctx, art, "cards", "c1", alice))
	c, ok = next()
	require.True(t, ok, "refused writes must not publish anything")
	assert.Equal(t, domain.Change{ArtefactID: art, Collection: "cards", ID: "c1", Op: domain.ChangeDelete, CreatedBy: "alice"}, c)

	_, ok = next()
	assert.False(t, ok)
}
