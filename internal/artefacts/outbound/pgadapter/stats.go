package pgadapter

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/statsrepo"
)

type statsRepository struct{ db DBTX }

func NewStatsRepository(db DBTX) statsrepo.StatsRepository { return &statsRepository{db: db} }

func (r *statsRepository) InstanceStats(ctx context.Context, now time.Time) (domain.InstanceStats, error) {
	var s domain.InstanceStats
	err := r.db.QueryRow(ctx, `
		SELECT
		  (SELECT COUNT(*) FROM artefacts_artefacts WHERE deleted_at IS NULL),
		  (SELECT COUNT(*) FROM artefacts_artefacts WHERE deleted_at IS NOT NULL),
		  (SELECT COUNT(*) FROM artefacts_artefacts WHERE deleted_at IS NULL AND db_enabled),
		  (SELECT COUNT(*) FROM artefacts_versions),
		  (SELECT COALESCE(SUM(total_size_bytes), 0) FROM artefacts_versions),
		  (SELECT COUNT(*) FROM artefacts_blobs),
		  (SELECT COALESCE(SUM(size_bytes), 0) FROM artefacts_blobs),
		  (SELECT COUNT(*) FROM artefacts_shares),
		  (SELECT COUNT(*) FROM artefacts_comments),
		  (SELECT COUNT(*) FROM artefacts_artefacts a WHERE a.deleted_at IS NULL AND `+effectivePublicSQL("$1")+` = 'read'),
		  (SELECT COUNT(*) FROM artefacts_artefacts a WHERE a.deleted_at IS NULL AND `+effectivePublicSQL("$1")+` = 'contribute'),
		  (SELECT COUNT(*) FROM artefacts_artefacts WHERE deleted_at IS NULL AND org_access <> 'none'),
		  (SELECT COUNT(*) FROM artefacts_crdt_docs),
		  (SELECT COALESCE(SUM(snapshot_bytes + log_bytes), 0) FROM artefacts_crdt_docs),
		  (SELECT COUNT(*) FROM artefacts_webhooks),
		  (SELECT COUNT(*) FROM artefacts_notifications),
		  (SELECT COUNT(*) FROM artefacts_visitor_files),
		  (SELECT COALESCE(SUM(size_bytes), 0) FROM artefacts_visitor_files)`, now).Scan(
		&s.Artefacts, &s.Trashed, &s.DBEnabled, &s.Versions, &s.LogicalBytes, &s.StoredBlobs, &s.StoredBytes,
		&s.Shares, &s.Comments, &s.PublicRead, &s.PublicWrite, &s.OrgAccess, &s.CRDTDocs, &s.CRDTBytes,
		&s.Webhooks, &s.Notifications, &s.VisitorFiles, &s.VisitorFileBytes)
	if err != nil {
		return domain.InstanceStats{}, wrap("instance stats", err)
	}
	rows, err := r.db.Query(ctx, `SELECT kind, COUNT(*) FROM artefacts_artefacts WHERE deleted_at IS NULL GROUP BY kind`)
	if err != nil {
		return domain.InstanceStats{}, wrap("instance stats by kind", err)
	}
	defer rows.Close()
	s.ByKind = map[domain.ArtefactKind]int64{}
	for rows.Next() {
		var (
			kind string
			n    int64
		)
		if err := rows.Scan(&kind, &n); err != nil {
			return domain.InstanceStats{}, wrap("scan kind count", err)
		}
		s.ByKind[domain.ArtefactKind(kind)] = n
	}
	if err := rows.Err(); err != nil {
		return domain.InstanceStats{}, wrap("iterate kind counts", err)
	}
	counts, err := r.eventCounts(ctx, now.Add(-domain.EventStatsWindow))
	if err != nil {
		return domain.InstanceStats{}, err
	}
	s.EventCounts = counts
	return s, nil
}

func (r *statsRepository) eventCounts(ctx context.Context, since time.Time) (map[domain.EventAction]int64, error) {
	rows, err := r.db.Query(ctx, `SELECT action, COUNT(*) FROM artefacts_events WHERE created_at >= $1 GROUP BY action`, since)
	if err != nil {
		return nil, wrap("event counts", err)
	}
	defer rows.Close()
	out := map[domain.EventAction]int64{}
	for rows.Next() {
		var (
			action string
			n      int64
		)
		if err := rows.Scan(&action, &n); err != nil {
			return nil, wrap("scan event count", err)
		}
		out[domain.EventAction(action)] = n
	}
	if err := rows.Err(); err != nil {
		return nil, wrap("iterate event counts", err)
	}
	return out, nil
}
