package pgadapter

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/quotarepo"
)

type quotaRepository struct{ db DBTX }

func NewQuotaRepository(db DBTX) quotarepo.QuotaRepository { return &quotaRepository{db: db} }

func userIDStrings(ids []domain.UserID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = string(id)
	}
	return out
}

func (r *quotaRepository) LockOwner(ctx context.Context, owner domain.UserID) error {
	if _, err := r.db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('artefacts_user_quota:' || $1::text, 0))`, string(owner)); err != nil {
		return wrap("lock owner quota", err)
	}
	return nil
}

func (r *quotaRepository) FileBytes(ctx context.Context, owners []domain.UserID) (map[domain.UserID]int64, error) {
	out := make(map[domain.UserID]int64, len(owners))
	if len(owners) == 0 {
		return out, nil
	}
	rows, err := r.db.Query(ctx, `
		WITH owner_ids AS (SELECT UNNEST($1::uuid[]) AS owner_id),
		blobs AS (
			SELECT d.owner_id, COALESCE(SUM(b.size_bytes), 0)::bigint AS bytes
			FROM (
				SELECT DISTINCT a.owner_id, f.sha256
				FROM artefacts_artefacts a
				JOIN artefacts_versions v ON v.artefact_id = a.id
				JOIN artefacts_version_files f ON f.version_id = v.id
				WHERE a.owner_id = ANY($1::uuid[])
			) d
			JOIN artefacts_blobs b ON b.sha256 = d.sha256
			GROUP BY d.owner_id
		),
		crdt AS (
			SELECT a.owner_id,
				COALESCE(SUM(cd.snapshot_bytes + cd.log_bytes), 0)::bigint AS bytes
			FROM artefacts_artefacts a
			JOIN artefacts_crdt_docs cd ON cd.artefact_id = a.id
			WHERE a.owner_id = ANY($1::uuid[])
			GROUP BY a.owner_id
		),
		tpls AS (
			SELECT t.owner_id, COALESCE(SUM(octet_length(tf.content)), 0)::bigint AS bytes
			FROM artefacts_templates t
			JOIN artefacts_template_files tf ON tf.template_key = t.key
			WHERE t.owner_id = ANY($1::uuid[])
			GROUP BY t.owner_id
		)
		SELECT o.owner_id::text,
			(COALESCE(b.bytes, 0) + COALESCE(c.bytes, 0) + COALESCE(t.bytes, 0))::bigint
		FROM owner_ids o
		LEFT JOIN blobs b ON b.owner_id = o.owner_id
		LEFT JOIN crdt c ON c.owner_id = o.owner_id
		LEFT JOIN tpls t ON t.owner_id = o.owner_id`, userIDStrings(owners))
	if err != nil {
		return nil, wrap("file bytes per owner", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			owner string
			n     int64
		)
		if err := rows.Scan(&owner, &n); err != nil {
			return nil, wrap("scan file bytes", err)
		}
		out[domain.UserID(owner)] = n
	}
	return out, rows.Err()
}

func (r *quotaRepository) VisitorFileBytes(ctx context.Context, owners []domain.UserID) (map[domain.UserID]int64, error) {
	out := make(map[domain.UserID]int64, len(owners))
	if len(owners) == 0 {
		return out, nil
	}
	rows, err := r.db.Query(ctx, `
		SELECT a.owner_id::text, COALESCE(SUM(f.size_bytes), 0)::bigint
		FROM artefacts_artefacts a
		JOIN artefacts_visitor_files f ON f.artefact_id = a.id
		WHERE a.owner_id = ANY($1::uuid[])
		GROUP BY a.owner_id`, userIDStrings(owners))
	if err != nil {
		return nil, wrap("visitor file bytes per owner", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			owner string
			n     int64
		)
		if err := rows.Scan(&owner, &n); err != nil {
			return nil, wrap("scan visitor file bytes", err)
		}
		out[domain.UserID(owner)] = n
	}
	return out, rows.Err()
}

func (r *quotaRepository) DocDBArtefacts(ctx context.Context, owners []domain.UserID) (map[domain.UserID][]domain.ArtefactID, error) {
	out := make(map[domain.UserID][]domain.ArtefactID, len(owners))
	if len(owners) == 0 {
		return out, nil
	}
	rows, err := r.db.Query(ctx, `
		SELECT a.owner_id::text, a.id::text FROM artefacts_artefacts a
		WHERE a.db_enabled AND a.owner_id = ANY($1::uuid[])`, userIDStrings(owners))
	if err != nil {
		return nil, wrap("docdb artefacts per owner", err)
	}
	defer rows.Close()
	for rows.Next() {
		var owner, id string
		if err := rows.Scan(&owner, &id); err != nil {
			return nil, wrap("scan docdb artefact", err)
		}
		out[domain.UserID(owner)] = append(out[domain.UserID(owner)], domain.ArtefactID(id))
	}
	return out, rows.Err()
}

func (r *quotaRepository) Overrides(ctx context.Context, users []domain.UserID) (map[domain.UserID]int64, error) {
	out := make(map[domain.UserID]int64, len(users))
	if len(users) == 0 {
		return out, nil
	}
	rows, err := r.db.Query(ctx, `
		SELECT user_id::text, max_bytes FROM artefacts_user_quotas WHERE user_id = ANY($1::uuid[])`, userIDStrings(users))
	if err != nil {
		return nil, wrap("quota overrides", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			user string
			n    int64
		)
		if err := rows.Scan(&user, &n); err != nil {
			return nil, wrap("scan quota override", err)
		}
		out[domain.UserID(user)] = n
	}
	return out, rows.Err()
}

func (r *quotaRepository) SetOverride(ctx context.Context, user domain.UserID, maxBytes int64, now time.Time) error {
	if _, err := r.db.Exec(ctx, `
		INSERT INTO artefacts_user_quotas (user_id, max_bytes, updated_at) VALUES ($1, $2, $3)
		ON CONFLICT (user_id) DO UPDATE SET max_bytes = EXCLUDED.max_bytes, updated_at = EXCLUDED.updated_at`,
		string(user), maxBytes, now); err != nil {
		return wrap("set quota override", err)
	}
	return nil
}

func (r *quotaRepository) DeleteOverride(ctx context.Context, user domain.UserID) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM artefacts_user_quotas WHERE user_id = $1`, string(user)); err != nil {
		return wrap("delete quota override", err)
	}
	return nil
}
