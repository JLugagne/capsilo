package pgadapter

import (
	"context"
	"errors"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/templaterepo"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type templateRepository struct{ pool *pgxpool.Pool }

func NewTemplateRepository(pool *pgxpool.Pool) templaterepo.TemplateRepository {
	return &templateRepository{pool: pool}
}

const liveTemplates = `
	FROM artefacts_templates t
	LEFT JOIN artefacts_template_state s ON s.key = t.key
	LEFT JOIN artefacts_artefacts src ON src.id = t.source_artefact_id
	WHERE (t.source_artefact_id IS NULL OR src.deleted_at IS NULL)`

const entryCols = `t.key, t.label, t.description, t.badge, t.placeholder, t.kind, t.entry_file, t.db_enabled,
	t.sort_order, t.scope, COALESCE(t.group_name, ''), COALESCE(t.published_at, t.created_at), t.updated_at, COALESCE(s.enabled, TRUE)`

func (r *templateRepository) ListCustom(ctx context.Context) ([]domain.TemplateEntry, error) {
	return r.listEntries(ctx, `SELECT `+entryCols+liveTemplates+` ORDER BY t.sort_order, t.key`)
}

func (r *templateRepository) ListPublished(ctx context.Context, source domain.ArtefactID) ([]domain.TemplateEntry, error) {
	return r.listEntries(ctx, `SELECT `+entryCols+liveTemplates+`
		AND t.source_artefact_id = $1 ORDER BY t.published_at DESC, t.key`, string(source))
}

func (r *templateRepository) listEntries(ctx context.Context, query string, args ...any) ([]domain.TemplateEntry, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, wrap("list custom templates", err)
	}
	defer rows.Close()
	out := []domain.TemplateEntry{}
	for rows.Next() {
		var (
			e           domain.TemplateEntry
			kind, scope string
			updated     *time.Time
		)
		if err := rows.Scan(&e.Key, &e.Label, &e.Description, &e.Badge, &e.Placeholder, &kind, &e.EntryFile,
			&e.DBEnabled, &e.Order, &scope, &e.GroupName, &e.CreatedAt, &updated, &e.Enabled); err != nil {
			return nil, wrap("scan custom template", err)
		}
		if updated != nil {
			e.UpdatedAt = *updated
		}
		e.Kind = domain.ArtefactKind(kind)
		e.Scope = domain.TemplateScope(scope)
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, wrap("iterate custom templates", err)
	}
	rows.Close()
	return out, r.attachFilePaths(ctx, out)
}

func (r *templateRepository) attachFilePaths(ctx context.Context, entries []domain.TemplateEntry) error {
	index := make(map[string]int, len(entries))
	for i, e := range entries {
		index[e.Key] = i
	}
	if len(entries) == 0 {
		return nil
	}
	keys := make([]string, 0, len(entries))
	for _, e := range entries {
		keys = append(keys, e.Key)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT template_key, path, mime_type, octet_length(content) FROM artefacts_template_files
		WHERE template_key = ANY($1) ORDER BY template_key, path`, keys)
	if err != nil {
		return wrap("list custom template files", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			key string
			f   domain.ArtefactFile
		)
		if err := rows.Scan(&key, &f.Path, &f.MIMEType, &f.SizeBytes); err != nil {
			return wrap("scan custom template file", err)
		}
		if i, ok := index[key]; ok {
			entries[i].Files = append(entries[i].Files, f)
			entries[i].SizeBytes += f.SizeBytes
		}
	}
	if err := rows.Err(); err != nil {
		return wrap("iterate custom template files", err)
	}
	return nil
}

func (r *templateRepository) GetCustom(ctx context.Context, key string) (domain.Template, error) {
	var (
		t           domain.Template
		kind, scope string
	)
	err := r.pool.QueryRow(ctx, `
		SELECT t.key, t.label, t.description, t.badge, t.placeholder, t.kind, t.entry_file, t.db_enabled, t.sort_order,
		       t.scope, COALESCE(t.group_name, '')`+liveTemplates+` AND t.key = $1`, key).
		Scan(&t.Key, &t.Label, &t.Description, &t.Badge, &t.Placeholder, &kind, &t.EntryFile, &t.DBEnabled, &t.Order,
			&scope, &t.GroupName)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Template{}, domain.ErrTemplateNotFound
	}
	if err != nil {
		return domain.Template{}, wrap("get custom template", err)
	}
	t.Kind = domain.ArtefactKind(kind)
	t.Scope = domain.TemplateScope(scope)
	rows, err := r.pool.Query(ctx, `
		SELECT path, mime_type, content FROM artefacts_template_files WHERE template_key = $1 ORDER BY path`, key)
	if err != nil {
		return domain.Template{}, wrap("get custom template files", err)
	}
	defer rows.Close()
	for rows.Next() {
		var f domain.ArtefactFile
		if err := rows.Scan(&f.Path, &f.MIMEType, &f.Content); err != nil {
			return domain.Template{}, wrap("scan custom template file", err)
		}
		f.SizeBytes = int64(len(f.Content))
		t.Files = append(t.Files, f)
	}
	if err := rows.Err(); err != nil {
		return domain.Template{}, wrap("iterate custom template files", err)
	}
	return t, nil
}

func (r *templateRepository) CreateCustom(ctx context.Context, t domain.Template, createdBy domain.UserID, now time.Time) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		return insertTemplate(ctx, tx, t, createdBy, now, nil)
	})
}

func (r *templateRepository) Publish(ctx context.Context, t domain.Template, pub domain.TemplatePublication) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('artefacts_user_templates:' || $1::text, 0))`, string(pub.OwnerID)); err != nil {
			return wrap("lock user templates", err)
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM artefacts_templates WHERE owner_id = $1`, string(pub.OwnerID)).Scan(&n); err != nil {
			return wrap("count published templates", err)
		}
		if n >= domain.MaxPublishedTemplatesPerOwner {
			return domain.ErrTooManyTemplates
		}
		return insertTemplate(ctx, tx, t, pub.OwnerID, pub.PublishedAt, &pub)
	})
}

func insertTemplate(ctx context.Context, tx pgx.Tx, t domain.Template, createdBy domain.UserID, now time.Time, pub *domain.TemplatePublication) error {
	scope := string(domain.TemplateScopeAdmin)
	var group, owner, source *string
	var publishedAt *time.Time
	if pub != nil {
		scope = string(t.Scope)
		if t.GroupName != "" {
			group = &t.GroupName
		}
		o, src := string(pub.OwnerID), string(pub.SourceArtefactID)
		owner, source, publishedAt = &o, &src, &pub.PublishedAt
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO artefacts_templates (key, label, description, badge, placeholder, kind, entry_file, db_enabled, sort_order,
		                                 created_by, created_at, scope, group_name, owner_id, published_at, source_artefact_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`,
		t.Key, t.Label, t.Description, t.Badge, t.Placeholder, string(t.Kind), t.EntryFile, t.DBEnabled, t.Order,
		string(createdBy), now, scope, group, owner, publishedAt, source)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
		return domain.ErrTemplateExists
	}
	if err != nil {
		return wrap("create custom template", err)
	}
	for _, f := range t.Files {
		if _, err := tx.Exec(ctx, `
			INSERT INTO artefacts_template_files (template_key, path, mime_type, content) VALUES ($1, $2, $3, $4)`,
			t.Key, f.Path, f.MIMEType, f.Content); err != nil {
			return wrap("create custom template file", err)
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM artefacts_template_state WHERE key = $1`, t.Key); err != nil {
		return wrap("reset custom template state", err)
	}
	return nil
}

func (r *templateRepository) ReplaceFiles(ctx context.Context, t domain.Template, source *domain.ArtefactID, at time.Time) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var (
			tag pgconn.CommandTag
			err error
		)
		if source == nil {
			tag, err = tx.Exec(ctx, `
				UPDATE artefacts_templates SET kind = $2, entry_file = $3, db_enabled = $4, updated_at = $5
				WHERE key = $1 AND scope = 'admin'`, t.Key, string(t.Kind), t.EntryFile, t.DBEnabled, at)
		} else {
			tag, err = tx.Exec(ctx, `
				UPDATE artefacts_templates SET kind = $2, entry_file = $3, db_enabled = $4, updated_at = $5
				WHERE key = $1 AND scope <> 'admin' AND source_artefact_id = $6`,
				t.Key, string(t.Kind), t.EntryFile, t.DBEnabled, at, string(*source))
		}
		if err != nil {
			return wrap("replace template files", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrTemplateNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM artefacts_template_files WHERE template_key = $1`, t.Key); err != nil {
			return wrap("drop replaced template files", err)
		}
		for _, f := range t.Files {
			if _, err := tx.Exec(ctx, `
				INSERT INTO artefacts_template_files (template_key, path, mime_type, content) VALUES ($1, $2, $3, $4)`,
				t.Key, f.Path, f.MIMEType, f.Content); err != nil {
				return wrap("replace template file", err)
			}
		}
		return nil
	})
}

func (r *templateRepository) Unpublish(ctx context.Context, key string, source domain.ArtefactID) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			DELETE FROM artefacts_templates WHERE key = $1 AND source_artefact_id = $2 AND scope <> 'admin'`, key, string(source))
		if err != nil {
			return wrap("unpublish template", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrTemplateNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM artefacts_template_state WHERE key = $1`, key); err != nil {
			return wrap("delete unpublished template state", err)
		}
		return nil
	})
}

func (r *templateRepository) CountPublishedBy(ctx context.Context, owner domain.UserID) (int, error) {
	var n int
	if err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM artefacts_templates WHERE owner_id = $1 AND scope <> 'admin'`, string(owner)).Scan(&n); err != nil {
		return 0, wrap("count published templates", err)
	}
	return n, nil
}

func (r *templateRepository) DeleteCustom(ctx context.Context, key string) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM artefacts_templates WHERE key = $1 AND scope = 'admin'`, key)
		if err != nil {
			return wrap("delete custom template", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrTemplateNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM artefacts_template_state WHERE key = $1`, key); err != nil {
			return wrap("delete custom template state", err)
		}
		return nil
	})
}

func (r *templateRepository) Disabled(ctx context.Context) (map[string]bool, error) {
	rows, err := r.pool.Query(ctx, `SELECT key FROM artefacts_template_state WHERE NOT enabled`)
	if err != nil {
		return nil, wrap("list disabled templates", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, wrap("scan disabled template", err)
		}
		out[key] = true
	}
	if err := rows.Err(); err != nil {
		return nil, wrap("iterate disabled templates", err)
	}
	return out, nil
}

func (r *templateRepository) SetEnabled(ctx context.Context, key string, enabled bool, now time.Time) error {
	if _, err := r.pool.Exec(ctx, `
		INSERT INTO artefacts_template_state (key, enabled, updated_at) VALUES ($1, $2, $3)
		ON CONFLICT (key) DO UPDATE SET enabled = EXCLUDED.enabled, updated_at = EXCLUDED.updated_at`,
		key, enabled, now); err != nil {
		return wrap("set template state", err)
	}
	return nil
}
