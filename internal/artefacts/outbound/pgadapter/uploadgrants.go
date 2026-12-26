package pgadapter

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/uploadgrantrepo"
	"github.com/jackc/pgx/v5"
)

// uploadGrantRetention keeps expired/used grants briefly for troubleshooting before purge.
const uploadGrantRetention = time.Hour

type uploadGrantRepository struct{ db DBTX }

func NewUploadGrantRepository(db DBTX) uploadgrantrepo.UploadGrantRepository {
	return &uploadGrantRepository{db: db}
}

func (r *uploadGrantRepository) Create(ctx context.Context, g *domain.UploadGrant) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM artefacts_upload_grants WHERE expires_at < $1`,
		g.CreatedAt().Add(-uploadGrantRetention)); err != nil {
		return wrap("purge upload grants", err)
	}
	var artefactID *string
	if g.ArtefactID() != "" {
		v := string(g.ArtefactID())
		artefactID = &v
	}
	var spec []byte
	if g.CreateSpec() != nil {
		b, err := json.Marshal(g.CreateSpec())
		if err != nil {
			return wrap("marshal upload create spec", err)
		}
		spec = b
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO artefacts_upload_grants (token_hash, artefact_id, user_id, mode, message, create_spec, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		g.TokenHash(), artefactID, string(g.UserID()), g.Mode(), g.Message(), spec, g.ExpiresAt(), g.CreatedAt(),
	)
	if err != nil {
		return wrap("create upload grant", err)
	}
	return nil
}

func scanUploadGrant(row pgx.Row) (*domain.UploadGrant, error) {
	var (
		hash, userID, mode, message string
		artefactID                  *string
		spec                        []byte
		expiresAt, createdAt        time.Time
	)
	if err := row.Scan(&hash, &artefactID, &userID, &mode, &message, &spec, &expiresAt, &createdAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUploadGrantNotFound
		}
		return nil, wrap("scan upload grant", err)
	}
	var aid domain.ArtefactID
	if artefactID != nil {
		aid = domain.ArtefactID(*artefactID)
	}
	var create *domain.UploadCreateSpec
	if len(spec) > 0 {
		create = &domain.UploadCreateSpec{}
		if err := json.Unmarshal(spec, create); err != nil {
			return nil, wrap("unmarshal upload create spec", err)
		}
	}
	return domain.ReconstituteUploadGrant(hash, aid, domain.UserID(userID), mode, message, create, expiresAt, createdAt), nil
}

func (r *uploadGrantRepository) FindActive(ctx context.Context, tokenHash string, now time.Time) (*domain.UploadGrant, error) {
	return scanUploadGrant(r.db.QueryRow(ctx, `
		SELECT token_hash, artefact_id::text, user_id::text, mode, message, create_spec, expires_at, created_at
		FROM artefacts_upload_grants
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > $2`, tokenHash, now))
}

func (r *uploadGrantRepository) Consume(ctx context.Context, tokenHash string, now time.Time) (*domain.UploadGrant, error) {
	return scanUploadGrant(r.db.QueryRow(ctx, `
		UPDATE artefacts_upload_grants SET used_at = $2
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > $2
		RETURNING token_hash, artefact_id::text, user_id::text, mode, message, create_spec, expires_at, created_at`, tokenHash, now))
}
