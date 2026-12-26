package pgadapter

import (
	"context"
	"errors"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/policyrepo"
	"github.com/jackc/pgx/v5"
)

type policyRepository struct{ db DBTX }

func NewPolicyRepository(db DBTX) policyrepo.PolicyRepository { return &policyRepository{db: db} }

func (r *policyRepository) Get(ctx context.Context) (domain.PublicAccessPolicy, error) {
	var (
		mode   string
		groups []string
	)
	err := r.db.QueryRow(ctx, `SELECT public_access_mode, public_access_groups FROM artefacts_instance_policy WHERE id = 1`).Scan(&mode, &groups)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.PublicAccessPolicy{Mode: domain.PublicAccessModeOff, Groups: []string{}}, nil
	}
	if err != nil {
		return domain.PublicAccessPolicy{}, wrap("get instance policy", err)
	}
	if groups == nil {
		groups = []string{}
	}
	return domain.PublicAccessPolicy{Mode: domain.PublicAccessMode(mode), Groups: groups}, nil
}

func (r *policyRepository) Set(ctx context.Context, p domain.PublicAccessPolicy, now time.Time) error {
	groups := p.Groups
	if groups == nil {
		groups = []string{}
	}
	if _, err := r.db.Exec(ctx, `
		INSERT INTO artefacts_instance_policy (id, public_access_mode, public_access_groups, updated_at)
		VALUES (1, $1, $2, $3)
		ON CONFLICT (id) DO UPDATE SET
			public_access_mode = EXCLUDED.public_access_mode,
			public_access_groups = EXCLUDED.public_access_groups,
			updated_at = EXCLUDED.updated_at`,
		string(p.Mode), groups, now); err != nil {
		return wrap("set instance policy", err)
	}
	return nil
}

func (r *policyRepository) CountPublicLinks(ctx context.Context, now time.Time) (map[domain.AccessLevel]int64, error) {
	rows, err := r.db.Query(ctx, `
		SELECT public_access, COUNT(*)
		FROM artefacts_artefacts
		WHERE deleted_at IS NULL AND public_access <> 'none'
		  AND (public_access_expires_at IS NULL OR public_access_expires_at > $1)
		GROUP BY public_access`, now)
	if err != nil {
		return nil, wrap("count public links", err)
	}
	defer rows.Close()
	out := map[domain.AccessLevel]int64{}
	for rows.Next() {
		var (
			level string
			n     int64
		)
		if err := rows.Scan(&level, &n); err != nil {
			return nil, wrap("scan public link count", err)
		}
		out[domain.AccessLevel(level)] = n
	}
	if err := rows.Err(); err != nil {
		return nil, wrap("count public links rows", err)
	}
	return out, nil
}
