package pgadapter_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/pgadapter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCRDTLogAppendLoadAndCompact(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	art := newArtefact(t, pool)
	repo := pgadapter.NewCRDTRepository(pool)

	empty, err := repo.Load(ctx, art.ID(), "board", 0)
	require.NoError(t, err)
	assert.Zero(t, empty.HeadSeq)
	assert.Empty(t, empty.Updates)

	conn, err := pool.Acquire(ctx)
	require.NoError(t, err)
	defer conn.Release()
	_, err = conn.Exec(ctx, `LISTEN `+domain.CRDTChannel)
	require.NoError(t, err)

	for i := 1; i <= 3; i++ {
		st, err := repo.Append(ctx, art.ID(), "board", []byte{byte(i)})
		require.NoError(t, err)
		assert.Equal(t, int64(i), st.HeadSeq)
		assert.Equal(t, i, st.LogCount)
	}

	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	n, err := conn.Conn().WaitForNotification(waitCtx)
	require.NoError(t, err)
	var evt struct {
		ArtefactID string `json:"artefact_id"`
		Doc        string `json:"doc"`
		Seq        int64  `json:"seq"`
	}
	require.NoError(t, json.Unmarshal([]byte(n.Payload), &evt))
	assert.Equal(t, string(art.ID()), evt.ArtefactID)
	assert.Equal(t, "board", evt.Doc)
	assert.Equal(t, int64(1), evt.Seq)

	st, err := repo.Load(ctx, art.ID(), "board", 1)
	require.NoError(t, err)
	require.Len(t, st.Updates, 2)
	assert.Equal(t, int64(2), st.Updates[0].Seq)
	assert.Nil(t, st.Snapshot)

	upd, err := repo.GetUpdate(ctx, art.ID(), "board", 2)
	require.NoError(t, err)
	assert.Equal(t, []byte{2}, upd)

	require.ErrorIs(t, repo.Compact(ctx, art.ID(), "board", []byte("snap"), 4), domain.ErrCRDTStaleSnapshot)
	require.NoError(t, repo.Compact(ctx, art.ID(), "board", []byte("snap"), 2))
	require.ErrorIs(t, repo.Compact(ctx, art.ID(), "board", []byte("old"), 2), domain.ErrCRDTStaleSnapshot)

	_, err = repo.GetUpdate(ctx, art.ID(), "board", 2)
	require.ErrorIs(t, err, domain.ErrCRDTUpdateNotFound)

	st, err = repo.Load(ctx, art.ID(), "board", 0)
	require.NoError(t, err)
	assert.Equal(t, []byte("snap"), st.Snapshot)
	assert.Equal(t, int64(2), st.SnapshotSeq)
	assert.Equal(t, int64(3), st.HeadSeq)
	assert.Equal(t, 1, st.LogCount)
	require.Len(t, st.Updates, 1)
	assert.Equal(t, int64(3), st.Updates[0].Seq)

	st, err = repo.Load(ctx, art.ID(), "board", 3)
	require.NoError(t, err)
	assert.Nil(t, st.Snapshot, "an up-to-date client gets neither the snapshot nor updates")
	assert.Empty(t, st.Updates)

	st, err = repo.Load(ctx, art.ID(), "board", 99)
	require.NoError(t, err)
	assert.Equal(t, []byte("snap"), st.Snapshot, "a client ahead of the server reloads from the snapshot")
}

func TestCRDTLimits(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	art := newArtefact(t, pool)
	repo := pgadapter.NewCRDTRepository(pool)

	for i := range domain.MaxCRDTDocsPerArtefact {
		_, err := repo.Append(ctx, art.ID(), "doc"+string(rune('a'+i)), []byte{1})
		require.NoError(t, err)
	}
	_, err := repo.Append(ctx, art.ID(), "one-too-many", []byte{1})
	require.ErrorIs(t, err, domain.ErrCRDTTooManyDocs)

	big := bytes.Repeat([]byte{7}, domain.MaxCRDTUpdateBytes)
	for range domain.MaxCRDTLogBytes / domain.MaxCRDTUpdateBytes {
		_, err := repo.Append(ctx, art.ID(), "doca", big)
		if err != nil {
			require.ErrorIs(t, err, domain.ErrCRDTCompaction)
			break
		}
	}
	_, err = repo.Append(ctx, art.ID(), "doca", big)
	require.ErrorIs(t, err, domain.ErrCRDTCompaction, "a full log refuses appends until compacted")

	st, err := repo.Load(ctx, art.ID(), "doca", 0)
	require.NoError(t, err)
	require.NoError(t, repo.Compact(ctx, art.ID(), "doca", []byte("small"), st.HeadSeq))
	_, err = repo.Append(ctx, art.ID(), "doca", []byte{2})
	require.NoError(t, err)
}

func TestCRDTDocsAreDeletedWithTheArtefact(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	art := newArtefact(t, pool)
	repo := pgadapter.NewCRDTRepository(pool)
	_, err := repo.Append(ctx, art.ID(), "board", []byte{1})
	require.NoError(t, err)
	require.NoError(t, pgadapter.NewArtefactRepository(pool).Delete(ctx, art.ID()))
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM artefacts_crdt_updates`).Scan(&n))
	assert.Zero(t, n)
}
