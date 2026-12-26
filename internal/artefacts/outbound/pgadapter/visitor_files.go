package pgadapter

import (
	"context"
	"errors"
	"math"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/visitorfilerepo"
	"github.com/jackc/pgx/v5"
)

// VisitorFileDB is what the visitor file repository needs: queries plus transactions
// for the quota-checked insert.
type VisitorFileDB interface {
	DBTX
	TxBeginner
}

type visitorFileRepository struct{ db VisitorFileDB }

// NewVisitorFileRepository serializes the uploads of one artefact with a
// transaction-scoped advisory lock, so it only needs SELECT, INSERT and DELETE on
// artefacts_visitor_files (the renderer role grants).
func NewVisitorFileRepository(db VisitorFileDB) visitorfilerepo.VisitorFileRepository {
	return &visitorFileRepository{db: db}
}

const visitorFileCols = `id::text, artefact_id::text, page, bucket, created_by::text, created_by_name, name, content_type, size_bytes, sha256, created_at`

func scanVisitorFile(row pgx.Row, extra ...any) (domain.VisitorFile, error) {
	var (
		f              domain.VisitorFile
		artefactID, by string
	)
	dest := append([]any{&f.ID, &artefactID, &f.Page, &f.Bucket, &by, &f.CreatedByName, &f.Name, &f.ContentType, &f.Size, &f.SHA256, &f.CreatedAt}, extra...)
	if err := row.Scan(dest...); err != nil {
		return domain.VisitorFile{}, err
	}
	f.ArtefactID = domain.ArtefactID(artefactID)
	f.CreatedBy = domain.UserID(by)
	return f, nil
}

func (r *visitorFileRepository) Create(ctx context.Context, f domain.VisitorFile, dataQuota int64) error {
	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return wrap("begin visitor file create", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('capsilo_data_quota:' || $1::text, 0))`, string(f.ArtefactID)); err != nil {
		return wrap("lock artefact data quota", err)
	}
	var used int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(size_bytes), 0)::bigint FROM artefacts_visitor_files WHERE artefact_id = $1`,
		string(f.ArtefactID)).Scan(&used); err != nil {
		return wrap("visitor files usage", err)
	}
	docdb, err := docDBUsedBytes(ctx, tx, f.ArtefactID)
	if err != nil {
		return err
	}
	if used+docdb+f.Size > dataQuota {
		return domain.ErrDataQuotaExceeded
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO artefacts_visitor_files (id, artefact_id, page, bucket, created_by, created_by_name, name, content_type, size_bytes, sha256, bytes, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		f.ID, string(f.ArtefactID), f.Page, f.Bucket, string(f.CreatedBy), f.CreatedByName, f.Name, f.ContentType,
		f.Size, f.SHA256, f.Content, f.CreatedAt); err != nil {
		return wrap("insert visitor file", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return wrap("commit visitor file", err)
	}
	return nil
}

func docDBUsedBytes(ctx context.Context, tx pgx.Tx, artefactID domain.ArtefactID) (int64, error) {
	var available bool
	if err := tx.QueryRow(ctx, `SELECT to_regprocedure('public.docdb_used_bytes(text)') IS NOT NULL`).Scan(&available); err != nil {
		return 0, wrap("find docdb usage function", err)
	}
	if !available {
		return 0, nil
	}
	var used int64
	if err := tx.QueryRow(ctx, `SELECT public.docdb_used_bytes($1)`, string(artefactID)).Scan(&used); err != nil {
		return 0, wrap("docdb usage", err)
	}
	return used, nil
}

func (r *visitorFileRepository) Find(ctx context.Context, artefactID domain.ArtefactID, id string) (domain.VisitorFile, error) {
	f, err := scanVisitorFile(r.db.QueryRow(ctx, `SELECT `+visitorFileCols+` FROM artefacts_visitor_files WHERE artefact_id = $1 AND id = $2`,
		string(artefactID), id))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.VisitorFile{}, domain.ErrFileNotFound
	}
	if err != nil {
		return domain.VisitorFile{}, wrap("find visitor file", err)
	}
	return f, nil
}

func (r *visitorFileRepository) Open(ctx context.Context, artefactID domain.ArtefactID, id string) (domain.VisitorFile, error) {
	var content []byte
	f, err := scanVisitorFile(r.db.QueryRow(ctx, `SELECT `+visitorFileCols+`, bytes FROM artefacts_visitor_files WHERE artefact_id = $1 AND id = $2`,
		string(artefactID), id), &content)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.VisitorFile{}, domain.ErrFileNotFound
	}
	if err != nil {
		return domain.VisitorFile{}, wrap("open visitor file", err)
	}
	f.Content = content
	return f, nil
}

func (r *visitorFileRepository) OpenRange(ctx context.Context, artefactID domain.ArtefactID, id string, start, length int64) (domain.VisitorFile, error) {
	if length <= 0 || start < 0 || start >= math.MaxInt32 {
		return r.Find(ctx, artefactID, id)
	}
	if length > math.MaxInt32 {
		length = math.MaxInt32
	}
	var content []byte
	// PostgreSQL substring() is 1-indexed.
	f, err := scanVisitorFile(r.db.QueryRow(ctx,
		`SELECT `+visitorFileCols+`, substring(bytes FROM $3::int FOR $4::int) FROM artefacts_visitor_files WHERE artefact_id = $1 AND id = $2`,
		string(artefactID), id, int(start+1), int(length)), &content)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.VisitorFile{}, domain.ErrFileNotFound
	}
	if err != nil {
		return domain.VisitorFile{}, wrap("open visitor file range", err)
	}
	f.Content = content
	return f, nil
}

func (r *visitorFileRepository) List(ctx context.Context, artefactID domain.ArtefactID, filter visitorfilerepo.ListFilter) (visitorfilerepo.Page, error) {
	var by *string
	if filter.CreatedBy != "" {
		s := string(filter.CreatedBy)
		by = &s
	}
	rows, err := r.db.Query(ctx, `
		SELECT `+visitorFileCols+`, COUNT(*) OVER ()
		FROM artefacts_visitor_files
		WHERE artefact_id = $1 AND bucket = $2 AND ($3::uuid IS NULL OR created_by = $3::uuid)
		ORDER BY created_at DESC, id DESC
		LIMIT $4 OFFSET $5`, string(artefactID), filter.Bucket, by, domain.ClampVisitorFileLimit(filter.Limit), max(filter.Offset, 0))
	if err != nil {
		return visitorfilerepo.Page{}, wrap("list visitor files", err)
	}
	defer rows.Close()
	page := visitorfilerepo.Page{Items: []domain.VisitorFile{}}
	for rows.Next() {
		var total int64
		f, err := scanVisitorFile(rows, &total)
		if err != nil {
			return visitorfilerepo.Page{}, wrap("scan visitor file", err)
		}
		page.Items = append(page.Items, f)
		page.Total = total
	}
	if err := rows.Err(); err != nil {
		return visitorfilerepo.Page{}, wrap("iterate visitor files", err)
	}
	if len(page.Items) == 0 && filter.Offset > 0 {
		if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM artefacts_visitor_files
			WHERE artefact_id = $1 AND bucket = $2 AND ($3::uuid IS NULL OR created_by = $3::uuid)`,
			string(artefactID), filter.Bucket, by).Scan(&page.Total); err != nil {
			return visitorfilerepo.Page{}, wrap("count visitor files", err)
		}
	}
	return page, nil
}

func (r *visitorFileRepository) Delete(ctx context.Context, artefactID domain.ArtefactID, id string) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM artefacts_visitor_files WHERE artefact_id = $1 AND id = $2`, string(artefactID), id)
	if err != nil {
		return wrap("delete visitor file", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrFileNotFound
	}
	return nil
}

func (r *visitorFileRepository) UsedBytes(ctx context.Context, artefactID domain.ArtefactID) (int64, error) {
	var n int64
	if err := r.db.QueryRow(ctx, `SELECT COALESCE(SUM(size_bytes), 0)::bigint FROM artefacts_visitor_files WHERE artefact_id = $1`,
		string(artefactID)).Scan(&n); err != nil {
		return 0, wrap("visitor files used bytes", err)
	}
	return n, nil
}

func (r *visitorFileRepository) Buckets(ctx context.Context, artefactID domain.ArtefactID) ([]visitorfilerepo.BucketUsage, error) {
	rows, err := r.db.Query(ctx, `
		SELECT bucket, COUNT(*), COALESCE(SUM(size_bytes), 0)::bigint
		FROM artefacts_visitor_files WHERE artefact_id = $1
		GROUP BY bucket ORDER BY bucket`, string(artefactID))
	if err != nil {
		return nil, wrap("visitor file buckets", err)
	}
	defer rows.Close()
	out := []visitorfilerepo.BucketUsage{}
	for rows.Next() {
		var b visitorfilerepo.BucketUsage
		if err := rows.Scan(&b.Bucket, &b.Files, &b.Bytes); err != nil {
			return nil, wrap("scan visitor file bucket", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
