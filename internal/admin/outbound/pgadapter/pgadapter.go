// Package pgadapter implements the admin audit trail on PostgreSQL (backend pod only).
package pgadapter

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"time"

	"github.com/JLugagne/capsilo/internal/admin/domain"
	"github.com/JLugagne/capsilo/internal/admin/domain/repositories/auditrepo"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

func wrap(op string, err error) error {
	return errors.Join(errors.New("admin/pgadapter: "+op), err)
}

type auditRepository struct{ pool *pgxpool.Pool }

func NewAuditRepository(pool *pgxpool.Pool) auditrepo.AuditRepository {
	return &auditRepository{pool: pool}
}

func (r *auditRepository) Record(ctx context.Context, e domain.AuditEntry) error {
	details := e.Details
	if details == nil {
		details = map[string]string{}
	}
	raw, err := json.Marshal(details)
	if err != nil {
		return wrap("marshal audit details", err)
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO admin_audit (id, actor_id, actor_name, action, target, details, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		e.ID, e.ActorID, e.ActorName, string(e.Action), e.Target, raw, e.CreatedAt)
	if err != nil {
		return wrap("insert audit entry", err)
	}
	return nil
}

func (r *auditRepository) List(ctx context.Context, before *time.Time, limit int) ([]domain.AuditEntry, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, actor_id, actor_name, action, target, details, created_at
		FROM admin_audit
		WHERE $1::timestamptz IS NULL OR created_at < $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2`, before, limit)
	if err != nil {
		return nil, wrap("list audit entries", err)
	}
	defer rows.Close()
	out := []domain.AuditEntry{}
	for rows.Next() {
		var (
			e      domain.AuditEntry
			action string
			raw    []byte
		)
		if err := rows.Scan(&e.ID, &e.ActorID, &e.ActorName, &action, &e.Target, &raw, &e.CreatedAt); err != nil {
			return nil, wrap("scan audit entry", err)
		}
		e.Action = domain.AuditAction(action)
		if err := json.Unmarshal(raw, &e.Details); err != nil {
			return nil, wrap("unmarshal audit details", err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, wrap("iterate audit entries", err)
	}
	return out, nil
}
