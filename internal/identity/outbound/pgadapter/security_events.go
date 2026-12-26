package pgadapter

import (
	"context"
	"encoding/json"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/securityeventrepo"
)

type securityEventRepository struct{ db DBTX }

func NewSecurityEventRepository(db DBTX) securityeventrepo.SecurityEventRepository {
	return &securityEventRepository{db: db}
}

func (r *securityEventRepository) Record(ctx context.Context, ev domain.SecurityEvent) error {
	details := ev.Details
	if details == nil {
		details = map[string]string{}
	}
	raw, err := json.Marshal(details)
	if err != nil {
		return wrap("marshal security event details", err)
	}
	if _, err := r.db.Exec(ctx, `INSERT INTO identity_security_events (id, user_id, action, details, created_at)
		VALUES ($1, $2, $3, $4, $5)`,
		string(ev.ID), string(ev.UserID), string(ev.Action), raw, ev.CreatedAt); err != nil {
		return wrap("insert security event", err)
	}
	return nil
}

func (r *securityEventRepository) ListByUser(ctx context.Context, userID domain.UserID, before *domain.SecurityEventID, limit int) ([]domain.SecurityEvent, error) {
	var cursor *string
	if before != nil {
		c := string(*before)
		cursor = &c
	}
	rows, err := r.db.Query(ctx, `SELECT id::text, user_id::text, action, details, created_at
		FROM identity_security_events
		WHERE user_id = $1 AND ($2::uuid IS NULL OR id < $2::uuid)
		ORDER BY id DESC
		LIMIT $3`, string(userID), cursor, limit)
	if err != nil {
		return nil, wrap("list security events", err)
	}
	defer rows.Close()
	out := []domain.SecurityEvent{}
	for rows.Next() {
		var (
			ev              domain.SecurityEvent
			id, uid, action string
			raw             []byte
		)
		if err := rows.Scan(&id, &uid, &action, &raw, &ev.CreatedAt); err != nil {
			return nil, wrap("scan security event", err)
		}
		ev.ID, ev.UserID, ev.Action = domain.SecurityEventID(id), domain.UserID(uid), domain.SecurityAction(action)
		if err := json.Unmarshal(raw, &ev.Details); err != nil {
			return nil, wrap("unmarshal security event details", err)
		}
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, wrap("iterate security events", err)
	}
	return out, nil
}

func (r *securityEventRepository) Purge(ctx context.Context, before time.Time) (int64, error) {
	tag, err := r.db.Exec(ctx, `DELETE FROM identity_security_events WHERE created_at < $1`, before)
	if err != nil {
		return 0, wrap("purge security events", err)
	}
	return tag.RowsAffected(), nil
}

func (r *securityEventRepository) CountByAction(ctx context.Context, since time.Time) (map[domain.SecurityAction]int64, error) {
	rows, err := r.db.Query(ctx, `SELECT action, COUNT(*) FROM identity_security_events WHERE created_at >= $1 GROUP BY action`, since)
	if err != nil {
		return nil, wrap("count security events", err)
	}
	defer rows.Close()
	out := map[domain.SecurityAction]int64{}
	for rows.Next() {
		var (
			action string
			n      int64
		)
		if err := rows.Scan(&action, &n); err != nil {
			return nil, wrap("scan security event count", err)
		}
		out[domain.SecurityAction(action)] = n
	}
	if err := rows.Err(); err != nil {
		return nil, wrap("iterate security event counts", err)
	}
	return out, nil
}
