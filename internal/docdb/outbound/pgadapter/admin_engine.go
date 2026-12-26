package pgadapter

import (
	"context"
	"fmt"

	"github.com/JLugagne/capsilo/internal/docdb/domain/engine"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type adminEngine struct {
	pool *pgxpool.Pool
}

// NewAdminEngine builds the schema/role provisioner (backend pod only).
func NewAdminEngine(pool *pgxpool.Pool) engine.AdminEngine {
	return &adminEngine{pool: pool}
}

func (e *adminEngine) ProvisionSchema(ctx context.Context, schemaName, roleName, password string, maxSizeBytes int64) error {
	if err := validateIdent(schemaName); err != nil {
		return err
	}
	if err := validateIdent(roleName); err != nil {
		return err
	}

	tx, err := e.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return wrap("begin provision tx", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	var dbName string
	if err := tx.QueryRow(ctx, `SELECT current_database()`).Scan(&dbName); err != nil {
		return wrap("current_database", err)
	}

	sIdent := pgx.Identifier{schemaName}.Sanitize()
	rIdent := pgx.Identifier{roleName}.Sanitize()
	dbIdent := pgx.Identifier{dbName}.Sanitize()

	var roleExists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_roles WHERE rolname = $1)`, roleName).Scan(&roleExists); err != nil {
		return wrap("check artefact role", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('oa.role_name', $1, true), set_config('oa.role_pwd', $2, true)`, roleName, password); err != nil {
		return wrap("stage artefact role credentials", err)
	}
	// Create strictly unprivileged login role for this artefact only, passing credentials
	// exclusively via transaction-local GUCs + format(%I, %L).
	roleStmt := `DO $$ BEGIN EXECUTE format('CREATE ROLE %I LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOINHERIT PASSWORD %L', current_setting('oa.role_name'), current_setting('oa.role_pwd')); END $$;`
	if roleExists {
		// PostgreSQL 16+: a non-superuser owner may not even mention SUPERUSER, CREATEDB or REPLICATION in
		// ALTER ROLE (not even NO...). The role was created without them and this owner cannot grant them.
		roleStmt = `DO $$ BEGIN EXECUTE format('ALTER ROLE %I WITH LOGIN NOCREATEROLE NOINHERIT PASSWORD %L', current_setting('oa.role_name'), current_setting('oa.role_pwd')); END $$;`
	}
	if _, err := tx.Exec(ctx, roleStmt); err != nil {
		return wrap("create or alter artefact role", err)
	}

	stmts := []string{

		fmt.Sprintf(`REVOKE ALL ON DATABASE %s FROM %s`, dbIdent, rIdent),
		fmt.Sprintf(`GRANT CONNECT ON DATABASE %s TO %s`, dbIdent, rIdent),
		fmt.Sprintf(`REVOKE ALL ON SCHEMA public FROM %s`, rIdent),

		fmt.Sprintf(`CREATE SCHEMA IF NOT EXISTS %s`, sIdent),
		fmt.Sprintf(`REVOKE ALL ON SCHEMA %s FROM PUBLIC`, sIdent),
		fmt.Sprintf(`GRANT USAGE ON SCHEMA %s TO %s`, sIdent, rIdent),
		fmt.Sprintf(`ALTER ROLE %s SET search_path = %s`, rIdent, sIdent),
		fmt.Sprintf(`ALTER ROLE %s SET statement_timeout = '5s'`, rIdent),
		fmt.Sprintf(`ALTER ROLE %s SET lock_timeout = '2s'`, rIdent),
		fmt.Sprintf(`ALTER ROLE %s SET idle_in_transaction_session_timeout = '10s'`, rIdent),

		// Admin-owned quota table (read-only for the artefact role).
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s._quota (
			id        INT PRIMARY KEY CHECK (id = 1),
			max_bytes BIGINT NOT NULL CHECK (max_bytes > 0)
		)`, sIdent),
		fmt.Sprintf(`INSERT INTO %s._quota (id, max_bytes) VALUES (1, %d)
			ON CONFLICT (id) DO UPDATE SET max_bytes = EXCLUDED.max_bytes`, sIdent, maxSizeBytes),
		fmt.Sprintf(`REVOKE ALL ON TABLE %s._quota FROM PUBLIC, %s`, sIdent, rIdent),
		fmt.Sprintf(`GRANT SELECT ON TABLE %s._quota TO %s`, sIdent, rIdent),

		// JSONB DocumentDB table + GIN index.
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s.documents (
			collection TEXT        NOT NULL,
			id         TEXT        NOT NULL,
			data       JSONB       NOT NULL,
			version    INT         NOT NULL DEFAULT 1,
			created_by TEXT        NOT NULL DEFAULT '',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			PRIMARY KEY (collection, id)
		)`, sIdent),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS idx_documents_data_gin ON %s.documents USING GIN (data)`, sIdent),
		fmt.Sprintf(`CREATE INDEX IF NOT EXISTS idx_documents_created_by ON %s.documents (collection, created_by)`, sIdent),
		fmt.Sprintf(`REVOKE ALL ON TABLE %s.documents FROM PUBLIC`, sIdent),
		fmt.Sprintf(`GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %s.documents TO %s`, sIdent, rIdent),

		// Storage quota enforced in PostgreSQL itself on every INSERT / UPDATE, by the shared
		// public.docdb_enforce_quota() (migration 00003), which also counts visitor files.
		fmt.Sprintf(`DROP TRIGGER IF EXISTS trg_enforce_quota ON %s.documents`, sIdent),
		fmt.Sprintf(`CREATE TRIGGER trg_enforce_quota BEFORE INSERT OR UPDATE ON %s.documents
			FOR EACH ROW EXECUTE FUNCTION public.docdb_enforce_quota()`, sIdent),
	}

	for _, stmt := range stmts {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return wrap("provision ddl", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return wrap("commit provision tx", err)
	}
	return nil
}

func (e *adminEngine) UpdateQuota(ctx context.Context, schemaName string, maxSizeBytes int64) error {
	if err := validateIdent(schemaName); err != nil {
		return err
	}
	sIdent := pgx.Identifier{schemaName}.Sanitize()
	_, err := e.pool.Exec(ctx, fmt.Sprintf(`UPDATE %s._quota SET max_bytes = $1 WHERE id = 1`, sIdent), maxSizeBytes)
	if err != nil {
		return wrap("update quota", err)
	}
	return nil
}

func (e *adminEngine) DropSchema(ctx context.Context, schemaName, roleName string) error {
	if err := validateIdent(schemaName); err != nil {
		return err
	}
	if err := validateIdent(roleName); err != nil {
		return err
	}
	sIdent := pgx.Identifier{schemaName}.Sanitize()
	rIdent := pgx.Identifier{roleName}.Sanitize()

	// Terminate active sessions for this role so DROP ROLE succeeds cleanly.
	_, _ = e.pool.Exec(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE usename = $1 AND pid <> pg_backend_pid()`, roleName)

	if _, err := e.pool.Exec(ctx, fmt.Sprintf(`DROP SCHEMA IF EXISTS %s CASCADE`, sIdent)); err != nil {
		return wrap("drop schema", err)
	}
	_, _ = e.pool.Exec(ctx, fmt.Sprintf(`DO $$ BEGIN
		IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = %s) THEN
			DROP OWNED BY %s;
			DROP ROLE %s;
		END IF;
	END $$;`, quoteLiteral(roleName), rIdent, rIdent))
	return nil
}
