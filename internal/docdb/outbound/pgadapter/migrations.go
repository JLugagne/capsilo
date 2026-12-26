// Package pgadapter implements docdb metadata persistence, per-artefact schema/role
// provisioning, and isolated per-role connection pooling on PostgreSQL.
package pgadapter

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"regexp"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/docdb/domain"
	"github.com/JLugagne/capsilo/internal/docdb/domain/repositories/schemarepo"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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

type DBTX interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

var safeIdentRe = regexp.MustCompile(`^[a-z][a-z0-9_]{3,62}$`)

func validateIdent(name string) error {
	if !safeIdentRe.MatchString(name) {
		return domain.ErrInvalidArtefactID
	}
	return nil
}

func quoteLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func wrap(op string, err error) error { return errors.Join(errors.New("docdb/pgadapter: "+op), err) }

type schemaRepository struct{ db DBTX }

func NewSchemaRepository(db DBTX) schemarepo.SchemaRepository { return &schemaRepository{db: db} }

func (r *schemaRepository) Create(ctx context.Context, info *domain.SchemaInfo) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO docdb_schemas (artefact_id, schema_name, role_name, encrypted_password, max_size_bytes, rules, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		info.ArtefactID(), info.SchemaName(), info.RoleName(), info.EncryptedPassword(),
		info.MaxSizeBytes(), info.Rules(), info.CreatedAt(), info.UpdatedAt(),
	)
	if err != nil {
		return wrap("create schema metadata", err)
	}
	return nil
}

func (r *schemaRepository) FindByArtefactID(ctx context.Context, artefactID string) (*domain.SchemaInfo, error) {
	var (
		aid, sname, rname, encPwd string
		maxBytes                  int64
		rules                     domain.Rules
		created, updated          time.Time
	)
	err := r.db.QueryRow(ctx, `
		SELECT artefact_id, schema_name, role_name, encrypted_password, max_size_bytes, rules, created_at, updated_at
		FROM docdb_schemas WHERE artefact_id = $1`, artefactID).
		Scan(&aid, &sname, &rname, &encPwd, &maxBytes, &rules, &created, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrSchemaNotFound
	}
	if err != nil {
		return nil, wrap("find schema metadata", err)
	}
	return domain.ReconstituteSchemaInfo(aid, sname, rname, encPwd, maxBytes, rules, created, updated), nil
}

func (r *schemaRepository) UpdateQuota(ctx context.Context, info *domain.SchemaInfo) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE docdb_schemas SET max_size_bytes = $1, updated_at = $2 WHERE artefact_id = $3`,
		info.MaxSizeBytes(), info.UpdatedAt(), info.ArtefactID())
	if err != nil {
		return wrap("update quota metadata", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrSchemaNotFound
	}
	return nil
}

func (r *schemaRepository) UpdateRules(ctx context.Context, info *domain.SchemaInfo) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE docdb_schemas SET rules = $1, updated_at = $2 WHERE artefact_id = $3`,
		info.Rules(), info.UpdatedAt(), info.ArtefactID())
	if err != nil {
		return wrap("update rules metadata", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrSchemaNotFound
	}
	return nil
}

func (r *schemaRepository) Usage(ctx context.Context) ([]domain.SchemaUsage, error) {
	rows, err := r.db.Query(ctx, `
		SELECT COALESCE(pg_total_relation_size(to_regclass(format('%I.documents', schema_name))), 0), max_size_bytes
		FROM docdb_schemas`)
	if err != nil {
		return nil, wrap("schema usage", err)
	}
	defer rows.Close()
	var out []domain.SchemaUsage
	for rows.Next() {
		var u domain.SchemaUsage
		if err := rows.Scan(&u.UsedBytes, &u.MaxBytes); err != nil {
			return nil, wrap("scan schema usage", err)
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, wrap("iterate schema usage", err)
	}
	return out, nil
}

func (r *schemaRepository) UsedBytes(ctx context.Context, artefactIDs []string) (map[string]int64, error) {
	rows, err := r.db.Query(ctx, `
		SELECT artefact_id, COALESCE(pg_total_relation_size(to_regclass(format('%I.documents', schema_name))), 0)
		FROM docdb_schemas
		WHERE artefact_id = ANY($1)`, artefactIDs)
	if err != nil {
		return nil, wrap("schema used bytes", err)
	}
	defer rows.Close()
	out := make(map[string]int64, len(artefactIDs))
	for rows.Next() {
		var (
			id   string
			size int64
		)
		if err := rows.Scan(&id, &size); err != nil {
			return nil, wrap("scan schema used bytes", err)
		}
		out[id] = size
	}
	if err := rows.Err(); err != nil {
		return nil, wrap("iterate schema used bytes", err)
	}
	return out, nil
}

func (r *schemaRepository) Delete(ctx context.Context, artefactID string) error {
	_, err := r.db.Exec(ctx, `DELETE FROM docdb_schemas WHERE artefact_id = $1`, artefactID)
	if err != nil {
		return wrap("delete schema metadata", err)
	}
	return nil
}

func (r *schemaRepository) ListEncryptedPasswordsForUpdate(ctx context.Context) ([]schemarepo.EncryptedPasswordRow, error) {
	rows, err := r.db.Query(ctx, `
		SELECT artefact_id, encrypted_password
		FROM docdb_schemas
		ORDER BY artefact_id
		FOR UPDATE`)
	if err != nil {
		return nil, wrap("list encrypted passwords for update", err)
	}
	defer rows.Close()
	var out []schemarepo.EncryptedPasswordRow
	for rows.Next() {
		var row schemarepo.EncryptedPasswordRow
		if err := rows.Scan(&row.ArtefactID, &row.EncryptedPassword); err != nil {
			return nil, wrap("scan encrypted password row", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, wrap("iterate encrypted password rows", err)
	}
	return out, nil
}

func (r *schemaRepository) UpdateEncryptedPassword(ctx context.Context, artefactID, encryptedPassword string) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE docdb_schemas SET encrypted_password = $1 WHERE artefact_id = $2`,
		encryptedPassword, artefactID)
	if err != nil {
		return wrap("update encrypted password", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrSchemaNotFound
	}
	return nil
}

// WithSchemaTx runs fn inside a single PostgreSQL transaction against a
// transaction-scoped SchemaRepository. Any non-nil error rolls back the transaction.
func WithSchemaTx(ctx context.Context, pool *pgxpool.Pool, fn func(repo schemarepo.SchemaRepository) error) error {
	if pool == nil {
		return errors.New("docdb/pgadapter: pool is nil")
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return wrap("begin schema tx", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	if err := fn(NewSchemaRepository(tx)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return wrap("commit schema tx", err)
	}
	return nil
}
