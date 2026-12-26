package pgadapter

import (
	"context"
	"encoding/json"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/originrepo"
)

type originRepository struct{ db DBTX }

func NewOriginRepository(db DBTX) originrepo.OriginRepository { return &originRepository{db: db} }

func (r *originRepository) SetArtefactOrigin(ctx context.Context, id domain.ArtefactID, o domain.Origin, at time.Time) error {
	raw, err := json.Marshal(o)
	if err != nil {
		return wrap("marshal origin", err)
	}
	_, err = r.db.Exec(ctx, `
		INSERT INTO artefacts_origins (artefact_id, project, origin, updated_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT (artefact_id) DO UPDATE SET project = EXCLUDED.project, origin = EXCLUDED.origin, updated_at = EXCLUDED.updated_at`,
		string(id), o.Project, raw, at)
	if err != nil {
		return wrap("set artefact origin", err)
	}
	return nil
}

func (r *originRepository) SetProject(ctx context.Context, id domain.ArtefactID, project string, at time.Time) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO artefacts_origins (artefact_id, project, origin, updated_at)
		VALUES ($1, $2, jsonb_build_object('source', '', 'project', $2::text), $3)
		ON CONFLICT (artefact_id) DO UPDATE
		SET project = EXCLUDED.project,
		    origin = CASE WHEN EXCLUDED.project = '' THEN artefacts_origins.origin - 'project'
		                  ELSE jsonb_set(artefacts_origins.origin, '{project}', to_jsonb(EXCLUDED.project)) END,
		    updated_at = EXCLUDED.updated_at`,
		string(id), project, at)
	if err != nil {
		return wrap("set project", err)
	}
	return nil
}

func (r *originRepository) FindArtefactOrigins(ctx context.Context, ids []domain.ArtefactID) (map[domain.ArtefactID]domain.Origin, error) {
	out := make(map[domain.ArtefactID]domain.Origin, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	raw := make([]string, len(ids))
	for i, id := range ids {
		raw[i] = string(id)
	}
	rows, err := r.db.Query(ctx, `SELECT artefact_id, origin FROM artefacts_origins WHERE artefact_id = ANY($1::uuid[])`, raw)
	if err != nil {
		return nil, wrap("find artefact origins", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id   string
			data []byte
			o    domain.Origin
		)
		if err := rows.Scan(&id, &data); err != nil {
			return nil, wrap("scan artefact origin", err)
		}
		if err := json.Unmarshal(data, &o); err != nil {
			return nil, wrap("decode artefact origin", err)
		}
		out[domain.ArtefactID(id)] = o
	}
	return out, rows.Err()
}

func (r *originRepository) SetVersionOrigin(ctx context.Context, artefactID domain.ArtefactID, versionID domain.VersionID, o domain.Origin) error {
	raw, err := json.Marshal(o)
	if err != nil {
		return wrap("marshal version origin", err)
	}
	_, err = r.db.Exec(ctx, `
		INSERT INTO artefacts_version_origins (version_id, artefact_id, origin) VALUES ($1, $2, $3)
		ON CONFLICT (version_id) DO UPDATE SET origin = EXCLUDED.origin`,
		string(versionID), string(artefactID), raw)
	if err != nil {
		return wrap("set version origin", err)
	}
	return nil
}

func (r *originRepository) FindVersionOrigins(ctx context.Context, artefactID domain.ArtefactID) (map[domain.VersionID]domain.Origin, error) {
	rows, err := r.db.Query(ctx, `SELECT version_id, origin FROM artefacts_version_origins WHERE artefact_id = $1`, string(artefactID))
	if err != nil {
		return nil, wrap("find version origins", err)
	}
	defer rows.Close()
	out := map[domain.VersionID]domain.Origin{}
	for rows.Next() {
		var (
			id   string
			data []byte
			o    domain.Origin
		)
		if err := rows.Scan(&id, &data); err != nil {
			return nil, wrap("scan version origin", err)
		}
		if err := json.Unmarshal(data, &o); err != nil {
			return nil, wrap("decode version origin", err)
		}
		out[domain.VersionID(id)] = o
	}
	return out, rows.Err()
}
