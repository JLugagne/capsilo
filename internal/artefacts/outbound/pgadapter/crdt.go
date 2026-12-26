package pgadapter

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/crdtrepo"
	"github.com/jackc/pgx/v5"
)

// TxBeginner opens the transactions of repositories that must lock and notify atomically.
type TxBeginner interface {
	BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error)
}

type crdtRepository struct{ db TxBeginner }

// NewCRDTRepository serializes the writes of one artefact with a transaction-scoped
// advisory lock, so it only needs table privileges (the renderer role has no UPDATE
// on artefacts_artefacts).
func NewCRDTRepository(db TxBeginner) crdtrepo.CRDTRepository { return &crdtRepository{db: db} }

type crdtHead struct {
	snapshotBytes, snapshotSeq, headSeq, logBytes int64
	logCount                                      int
}

func lockCRDT(ctx context.Context, tx pgx.Tx, artefactID domain.ArtefactID) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('artefact_crdt:' || $1, 0))`, string(artefactID)); err != nil {
		return wrap("lock crdt", err)
	}
	return nil
}

func readCRDTHead(ctx context.Context, q pgx.Tx, artefactID domain.ArtefactID, name string) (crdtHead, bool, error) {
	var h crdtHead
	err := q.QueryRow(ctx, `
		SELECT snapshot_bytes, snapshot_seq, head_seq, log_count, log_bytes
		FROM artefacts_crdt_docs WHERE artefact_id = $1 AND name = $2`, string(artefactID), name).
		Scan(&h.snapshotBytes, &h.snapshotSeq, &h.headSeq, &h.logCount, &h.logBytes)
	if errors.Is(err, pgx.ErrNoRows) {
		return crdtHead{}, false, nil
	}
	if err != nil {
		return crdtHead{}, false, wrap("read crdt doc", err)
	}
	return h, true, nil
}

func crdtArtefactBytes(ctx context.Context, tx pgx.Tx, artefactID domain.ArtefactID) (int64, int, error) {
	var total int64
	var docs int
	err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(snapshot_bytes + log_bytes), 0)::bigint, COUNT(*)::int
		FROM artefacts_crdt_docs WHERE artefact_id = $1`, string(artefactID)).Scan(&total, &docs)
	if err != nil {
		return 0, 0, wrap("crdt usage", err)
	}
	return total, docs, nil
}

func (r *crdtRepository) Load(ctx context.Context, artefactID domain.ArtefactID, name string, since int64) (domain.CRDTState, error) {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return domain.CRDTState{}, wrap("begin crdt load", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		snapshot []byte
		h        crdtHead
	)
	err = tx.QueryRow(ctx, `
		SELECT snapshot, snapshot_seq, head_seq, log_count, log_bytes
		FROM artefacts_crdt_docs WHERE artefact_id = $1 AND name = $2`, string(artefactID), name).
		Scan(&snapshot, &h.snapshotSeq, &h.headSeq, &h.logCount, &h.logBytes)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CRDTState{}, nil
	}
	if err != nil {
		return domain.CRDTState{}, wrap("load crdt doc", err)
	}
	st := domain.CRDTState{SnapshotSeq: h.snapshotSeq, HeadSeq: h.headSeq, LogCount: h.logCount, LogBytes: h.logBytes}
	from := since
	if since < h.snapshotSeq || since > h.headSeq {
		st.Snapshot = snapshot
		from = h.snapshotSeq
	}
	rows, err := tx.Query(ctx, `
		SELECT seq, data FROM artefacts_crdt_updates
		WHERE artefact_id = $1 AND name = $2 AND seq > $3 ORDER BY seq`, string(artefactID), name, from)
	if err != nil {
		return domain.CRDTState{}, wrap("load crdt updates", err)
	}
	defer rows.Close()
	for rows.Next() {
		var u domain.CRDTUpdate
		if err := rows.Scan(&u.Seq, &u.Data); err != nil {
			return domain.CRDTState{}, wrap("scan crdt update", err)
		}
		st.Updates = append(st.Updates, u)
	}
	if err := rows.Err(); err != nil {
		return domain.CRDTState{}, wrap("load crdt updates", err)
	}
	return st, nil
}

func (r *crdtRepository) Append(ctx context.Context, artefactID domain.ArtefactID, name string, update []byte) (domain.CRDTState, error) {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return domain.CRDTState{}, wrap("begin crdt append", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockCRDT(ctx, tx, artefactID); err != nil {
		return domain.CRDTState{}, err
	}
	h, found, err := readCRDTHead(ctx, tx, artefactID, name)
	if err != nil {
		return domain.CRDTState{}, err
	}
	total, docs, err := crdtArtefactBytes(ctx, tx, artefactID)
	if err != nil {
		return domain.CRDTState{}, err
	}
	size := int64(len(update))
	switch {
	case !found && docs >= domain.MaxCRDTDocsPerArtefact:
		return domain.CRDTState{}, domain.ErrCRDTTooManyDocs
	case h.logCount >= domain.MaxCRDTLogUpdates || h.logBytes+size > domain.MaxCRDTLogBytes:
		return domain.CRDTState{}, domain.ErrCRDTCompaction
	case total+size > domain.MaxCRDTArtefactBytes:
		return domain.CRDTState{}, domain.ErrCRDTQuotaExceeded
	}
	if !found {
		if _, err := tx.Exec(ctx, `INSERT INTO artefacts_crdt_docs (artefact_id, name) VALUES ($1, $2)`, string(artefactID), name); err != nil {
			return domain.CRDTState{}, wrap("create crdt doc", err)
		}
	}
	h.headSeq++
	h.logCount++
	h.logBytes += size
	if _, err := tx.Exec(ctx, `INSERT INTO artefacts_crdt_updates (artefact_id, name, seq, data) VALUES ($1, $2, $3, $4)`,
		string(artefactID), name, h.headSeq, update); err != nil {
		return domain.CRDTState{}, wrap("append crdt update", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE artefacts_crdt_docs SET head_seq = $3, log_count = $4, log_bytes = $5, updated_at = now()
		WHERE artefact_id = $1 AND name = $2`, string(artefactID), name, h.headSeq, h.logCount, h.logBytes); err != nil {
		return domain.CRDTState{}, wrap("advance crdt head", err)
	}
	payload, err := json.Marshal(struct {
		ArtefactID string `json:"artefact_id"`
		Doc        string `json:"doc"`
		Seq        int64  `json:"seq"`
	}{string(artefactID), name, h.headSeq})
	if err != nil {
		return domain.CRDTState{}, wrap("marshal crdt notify", err)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_notify($1, $2)`, domain.CRDTChannel, string(payload)); err != nil {
		return domain.CRDTState{}, wrap("notify crdt", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.CRDTState{}, wrap("commit crdt append", err)
	}
	return domain.CRDTState{SnapshotSeq: h.snapshotSeq, HeadSeq: h.headSeq, LogCount: h.logCount, LogBytes: h.logBytes}, nil
}

func (r *crdtRepository) Compact(ctx context.Context, artefactID domain.ArtefactID, name string, snapshot []byte, uptoSeq int64) error {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return wrap("begin crdt compact", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockCRDT(ctx, tx, artefactID); err != nil {
		return err
	}
	h, found, err := readCRDTHead(ctx, tx, artefactID, name)
	if err != nil {
		return err
	}
	if !found || uptoSeq <= h.snapshotSeq || uptoSeq > h.headSeq {
		return domain.ErrCRDTStaleSnapshot
	}
	if _, err := tx.Exec(ctx, `DELETE FROM artefacts_crdt_updates WHERE artefact_id = $1 AND name = $2 AND seq <= $3`,
		string(artefactID), name, uptoSeq); err != nil {
		return wrap("drop compacted crdt updates", err)
	}
	var logCount int
	var logBytes int64
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*)::int, COALESCE(SUM(octet_length(data)), 0)::bigint
		FROM artefacts_crdt_updates WHERE artefact_id = $1 AND name = $2`, string(artefactID), name).Scan(&logCount, &logBytes); err != nil {
		return wrap("count crdt log", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE artefacts_crdt_docs
		SET snapshot = $3, snapshot_bytes = $4, snapshot_seq = $5, log_count = $6, log_bytes = $7, updated_at = now()
		WHERE artefact_id = $1 AND name = $2`,
		string(artefactID), name, snapshot, int64(len(snapshot)), uptoSeq, logCount, logBytes); err != nil {
		return wrap("store crdt snapshot", err)
	}
	total, _, err := crdtArtefactBytes(ctx, tx, artefactID)
	if err != nil {
		return err
	}
	if total > domain.MaxCRDTArtefactBytes {
		return domain.ErrCRDTQuotaExceeded
	}
	if err := tx.Commit(ctx); err != nil {
		return wrap("commit crdt compact", err)
	}
	return nil
}

func (r *crdtRepository) GetUpdate(ctx context.Context, artefactID domain.ArtefactID, name string, seq int64) ([]byte, error) {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, wrap("begin crdt get", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var data []byte
	err = tx.QueryRow(ctx, `SELECT data FROM artefacts_crdt_updates WHERE artefact_id = $1 AND name = $2 AND seq = $3`,
		string(artefactID), name, seq).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrCRDTUpdateNotFound
	}
	if err != nil {
		return nil, wrap("get crdt update", err)
	}
	return data, nil
}
