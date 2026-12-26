package pgadapter

import (
	"context"
	"encoding/json"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/templateoriginrepo"
)

type templateOriginRepository struct{ db DBTX }

func NewTemplateOriginRepository(db DBTX) templateoriginrepo.TemplateOriginRepository {
	return &templateOriginRepository{db: db}
}

func (r *templateOriginRepository) Put(ctx context.Context, o domain.TemplateOrigin) error {
	files, err := json.Marshal(o.BaseFiles)
	if err != nil {
		return wrap("marshal template origin files", err)
	}
	_, err = r.db.Exec(ctx, `
		INSERT INTO artefacts_template_origins (artefact_id, page, template_key, title_used, base_revision, base_files, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (artefact_id, page) DO UPDATE SET
			template_key = EXCLUDED.template_key, title_used = EXCLUDED.title_used,
			base_revision = EXCLUDED.base_revision, base_files = EXCLUDED.base_files, updated_at = EXCLUDED.updated_at`,
		string(o.ArtefactID), o.Page, o.TemplateKey, o.TitleUsed, o.BaseRevision, files, o.CreatedAt, o.UpdatedAt)
	if err != nil {
		return wrap("put template origin", err)
	}
	return nil
}

func (r *templateOriginRepository) PutIfAbsent(ctx context.Context, o domain.TemplateOrigin) (bool, error) {
	files, err := json.Marshal(o.BaseFiles)
	if err != nil {
		return false, wrap("marshal template origin files", err)
	}
	tag, err := r.db.Exec(ctx, `
		INSERT INTO artefacts_template_origins (artefact_id, page, template_key, title_used, base_revision, base_files, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (artefact_id, page) DO NOTHING`,
		string(o.ArtefactID), o.Page, o.TemplateKey, o.TitleUsed, o.BaseRevision, files, o.CreatedAt, o.UpdatedAt)
	if err != nil {
		return false, wrap("insert template origin", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *templateOriginRepository) List(ctx context.Context, id domain.ArtefactID) ([]domain.TemplateOrigin, error) {
	rows, err := r.db.Query(ctx, `
		SELECT page, template_key, title_used, base_revision, base_files, created_at, updated_at
		FROM artefacts_template_origins WHERE artefact_id = $1 ORDER BY page`, string(id))
	if err != nil {
		return nil, wrap("list template origins", err)
	}
	defer rows.Close()
	out := []domain.TemplateOrigin{}
	for rows.Next() {
		o := domain.TemplateOrigin{ArtefactID: id}
		var files []byte
		if err := rows.Scan(&o.Page, &o.TemplateKey, &o.TitleUsed, &o.BaseRevision, &files, &o.CreatedAt, &o.UpdatedAt); err != nil {
			return nil, wrap("scan template origin", err)
		}
		if err := json.Unmarshal(files, &o.BaseFiles); err != nil {
			return nil, wrap("decode template origin files", err)
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, wrap("iterate template origins", err)
	}
	return out, nil
}

func (r *templateOriginRepository) Delete(ctx context.Context, id domain.ArtefactID, page string) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM artefacts_template_origins WHERE artefact_id = $1 AND page = $2`, string(id), page); err != nil {
		return wrap("delete template origin", err)
	}
	return nil
}

func (r *templateOriginRepository) Copy(ctx context.Context, from, to domain.ArtefactID, at time.Time) error {
	if _, err := r.db.Exec(ctx, `
		INSERT INTO artefacts_template_origins (artefact_id, page, template_key, title_used, base_revision, base_files, created_at, updated_at)
		SELECT $2, page, template_key, title_used, base_revision, base_files, $3, $3
		FROM artefacts_template_origins WHERE artefact_id = $1
		ON CONFLICT (artefact_id, page) DO NOTHING`, string(from), string(to), at); err != nil {
		return wrap("copy template origins", err)
	}
	return nil
}

func (r *templateOriginRepository) ListExamplesWithoutOrigin(ctx context.Context, after domain.ArtefactID, limit int) ([]templateoriginrepo.ExampleWithoutOrigin, error) {
	var cursor any
	if after != "" {
		cursor = string(after)
	}
	rows, err := r.db.Query(ctx, `
		SELECT e.artefact_id, e.template_key FROM artefacts_examples e
		WHERE ($1::uuid IS NULL OR e.artefact_id > $1::uuid)
		  AND NOT EXISTS (SELECT 1 FROM artefacts_template_origins o WHERE o.artefact_id = e.artefact_id)
		ORDER BY e.artefact_id LIMIT $2`, cursor, limit)
	if err != nil {
		return nil, wrap("list examples without template origin", err)
	}
	defer rows.Close()
	out := []templateoriginrepo.ExampleWithoutOrigin{}
	for rows.Next() {
		var (
			id string
			e  templateoriginrepo.ExampleWithoutOrigin
		)
		if err := rows.Scan(&id, &e.TemplateKey); err != nil {
			return nil, wrap("scan example without template origin", err)
		}
		e.ArtefactID = domain.ArtefactID(id)
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, wrap("iterate examples without template origin", err)
	}
	return out, nil
}
