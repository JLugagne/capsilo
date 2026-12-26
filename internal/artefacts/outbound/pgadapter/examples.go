package pgadapter

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/examplerepo"
)

type exampleRepository struct{ db DBTX }

func NewExampleRepository(db DBTX) examplerepo.ExampleRepository {
	return &exampleRepository{db: db}
}

func (r *exampleRepository) ClaimSeed(ctx context.Context, userID domain.UserID, at time.Time) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		INSERT INTO artefacts_example_seeds (user_id, seeded_at) VALUES ($1, $2)
		ON CONFLICT (user_id) DO NOTHING`, string(userID), at)
	if err != nil {
		return false, wrap("claim example seed", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *exampleRepository) LockFolder(ctx context.Context, userID domain.UserID) error {
	if _, err := r.db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('artefacts_examples_folder:' || $1::text, 0))`,
		string(userID)); err != nil {
		return wrap("lock examples folder", err)
	}
	return nil
}

func (r *exampleRepository) Record(ctx context.Context, userID domain.UserID, templateKey string, artefactID domain.ArtefactID, at time.Time) error {
	if _, err := r.db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('artefacts_examples:' || $1::text || ':' || $2::text, 0))`,
		string(userID), templateKey); err != nil {
		return wrap("lock example", err)
	}
	var exists bool
	if err := r.db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM artefacts_examples e
			JOIN artefacts_artefacts a ON a.id = e.artefact_id
			WHERE e.user_id = $1 AND e.template_key = $2 AND e.artefact_id <> $3
			  AND a.owner_id = $1 AND a.deleted_at IS NULL)`,
		string(userID), templateKey, string(artefactID)).Scan(&exists); err != nil {
		return wrap("check live example", err)
	}
	if exists {
		return domain.ErrExampleExists
	}
	if _, err := r.db.Exec(ctx, `
		INSERT INTO artefacts_examples (artefact_id, user_id, template_key, created_at) VALUES ($1, $2, $3, $4)`,
		string(artefactID), string(userID), templateKey, at); err != nil {
		return wrap("record example", err)
	}
	return nil
}

func (r *exampleRepository) HasRootExamples(ctx context.Context, userID domain.UserID) (bool, error) {
	var exists bool
	if err := r.db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM artefacts_examples e
			JOIN artefacts_artefacts a ON a.id = e.artefact_id
			WHERE e.user_id = $1 AND a.owner_id = $1 AND a.deleted_at IS NULL AND a.folder_id IS NULL)`,
		string(userID)).Scan(&exists); err != nil {
		return false, wrap("check root examples", err)
	}
	return exists, nil
}

func (r *exampleRepository) AdoptRootExamples(ctx context.Context, userID domain.UserID, folderID domain.FolderID) (int, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE artefacts_artefacts a SET folder_id = $2, lock_version = a.lock_version + 1
		FROM artefacts_examples e
		WHERE e.artefact_id = a.id AND e.user_id = $1 AND a.owner_id = $1
		  AND a.deleted_at IS NULL AND a.folder_id IS NULL
		  AND EXISTS (SELECT 1 FROM artefacts_folders f WHERE f.id = $2 AND f.owner_id = $1)`,
		string(userID), string(folderID))
	if err != nil {
		return 0, wrap("adopt root examples", err)
	}
	return int(tag.RowsAffected()), nil
}

func (r *exampleRepository) LiveTemplateKeys(ctx context.Context, userID domain.UserID) (map[string]bool, error) {
	rows, err := r.db.Query(ctx, `
		SELECT DISTINCT e.template_key
		FROM artefacts_examples e
		JOIN artefacts_artefacts a ON a.id = e.artefact_id
		WHERE e.user_id = $1 AND a.owner_id = $1 AND a.deleted_at IS NULL`, string(userID))
	if err != nil {
		return nil, wrap("list live examples", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, wrap("scan live example", err)
		}
		out[key] = true
	}
	if err := rows.Err(); err != nil {
		return nil, wrap("list live examples", err)
	}
	return out, nil
}
