package postgres

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var safeRoleRe = regexp.MustCompile(`^[a-z][a-z0-9_]{2,62}$`)

// ProvisionFrontendRole creates or updates a strictly least-privilege PostgreSQL
// role for the frontend pod:
//   - SELECT + UPDATE(used_at) on identity_render_tickets
//   - SELECT + INSERT on identity_render_sessions
//   - SELECT ONLY on artefacts_artefacts, artefacts_versions, artefacts_version_files, artefacts_blobs, docdb_schemas
//   - INSERT + UPDATE on artefacts_view_counts for the view-count upsert, plus the
//     column SELECT PostgreSQL requires for ON CONFLICT DO UPDATE; never DELETE
//   - column SELECT (id, public_access_mode) on artefacts_instance_policy, so artefact
//     queries enforce the public link mode; never the allowed group list
//   - SELECT + INSERT + DELETE on artefacts_visitor_files for /_r/{id}/_files/* (list,
//     upload, delete) and /t/<token>/_files/<id> (serving); never UPDATE or TRUNCATE
//   - EXECUTE on docdb_used_bytes(text), a SECURITY DEFINER size probe, so an upload
//     checks the data quota shared with the DocumentDB; never the documents themselves
//   - ZERO privileges on identity_users, identity_sessions, identity_pats, identity_oauth_*,
//     artefacts_folders, artefacts_shares, artefacts_user_quotas, and ZERO DDL privileges.
func ProvisionFrontendRole(ctx context.Context, adminPool *pgxpool.Pool, roleName, password string) error {
	if !safeRoleRe.MatchString(roleName) {
		return fmt.Errorf("postgres: invalid frontend role name %q", roleName)
	}
	if strings.ContainsRune(password, 0) {
		return fmt.Errorf("postgres: frontend role password must not contain NUL bytes")
	}
	var dbName string
	if err := adminPool.QueryRow(ctx, `SELECT current_database()`).Scan(&dbName); err != nil {
		return fmt.Errorf("postgres: current_database: %w", err)
	}
	rIdent := pgx.Identifier{roleName}.Sanitize()
	dbIdent := pgx.Identifier{dbName}.Sanitize()

	tx, err := adminPool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("postgres: begin role transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_roles WHERE rolname = $1)`, roleName).Scan(&exists); err != nil {
		return fmt.Errorf("postgres: check frontend role: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('capsilo.role_name', $1, true), set_config('capsilo.role_pwd', $2, true)`, roleName, password); err != nil {
		return fmt.Errorf("postgres: stage role credentials: %w", err)
	}
	// Pass credentials exclusively via transaction-local GUCs + format(%I, %L) so
	// passwords containing ' or $$ can never break out of the DO block.
	roleStmt := `DO $$ BEGIN EXECUTE format('CREATE ROLE %I LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOINHERIT PASSWORD %L', current_setting('capsilo.role_name'), current_setting('capsilo.role_pwd')); END $$;`
	if exists {
		// PostgreSQL 16+: a non-superuser owner may not even mention SUPERUSER, CREATEDB or REPLICATION in
		// ALTER ROLE (not even NO...). The role was created without them and this owner cannot grant them.
		roleStmt = `DO $$ BEGIN EXECUTE format('ALTER ROLE %I WITH LOGIN NOCREATEROLE NOINHERIT PASSWORD %L', current_setting('capsilo.role_name'), current_setting('capsilo.role_pwd')); END $$;`
	}
	if _, err := tx.Exec(ctx, roleStmt); err != nil {
		return fmt.Errorf("postgres: create or alter frontend role: %w", err)
	}

	stmts := []string{
		fmt.Sprintf(`REVOKE TEMP ON DATABASE %s FROM PUBLIC`, dbIdent),
		`REVOKE ALL ON SCHEMA public FROM PUBLIC`,
		fmt.Sprintf(`REVOKE ALL ON DATABASE %s FROM %s`, dbIdent, rIdent),
		fmt.Sprintf(`GRANT CONNECT ON DATABASE %s TO %s`, dbIdent, rIdent),
		fmt.Sprintf(`REVOKE ALL ON ALL TABLES IN SCHEMA public FROM %s`, rIdent),
		fmt.Sprintf(`GRANT USAGE ON SCHEMA public TO %s`, rIdent),
		fmt.Sprintf(`GRANT SELECT, UPDATE (used_at) ON TABLE identity_render_tickets TO %s`, rIdent),
		fmt.Sprintf(`GRANT SELECT, INSERT ON TABLE identity_render_sessions TO %s`, rIdent),
		fmt.Sprintf(`GRANT SELECT ON TABLE artefacts_artefacts, artefacts_versions, artefacts_version_files, artefacts_blobs, docdb_schemas TO %s`, rIdent),
		fmt.Sprintf(`GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE artefacts_crdt_docs, artefacts_crdt_updates TO %s`, rIdent),
		fmt.Sprintf(`GRANT SELECT (artefact_id, day, views), INSERT, UPDATE ON TABLE artefacts_view_counts TO %s`, rIdent),
		fmt.Sprintf(`GRANT SELECT (id, public_access_mode) ON TABLE artefacts_instance_policy TO %s`, rIdent),
		fmt.Sprintf(`GRANT SELECT, INSERT, DELETE ON TABLE artefacts_visitor_files TO %s`, rIdent),
		fmt.Sprintf(`GRANT EXECUTE ON FUNCTION docdb_used_bytes(text) TO %s`, rIdent),
	}
	for _, stmt := range stmts {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("postgres: provision frontend role: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres: commit frontend role: %w", err)
	}
	return nil
}

// VerifyFrontendRoleLeastPrivilege asserts at frontend pod startup that the
// connected PostgreSQL role is genuinely least-privilege (never superuser,
// database owner/DDL creator, or permitted to read sensitive backend tables).
func VerifyFrontendRoleLeastPrivilege(ctx context.Context, pool *pgxpool.Pool) error {
	if pool == nil {
		return fmt.Errorf("postgres: frontend pool is required")
	}

	var (
		roleName    string
		super       bool
		createDB    bool
		createRole  bool
		replication bool
	)
	err := pool.QueryRow(ctx,
		`SELECT current_user, rolsuper, rolcreatedb, rolcreaterole, rolreplication FROM pg_roles WHERE rolname = current_user`,
	).Scan(&roleName, &super, &createDB, &createRole, &replication)
	if err != nil {
		return fmt.Errorf("postgres: inspect frontend role privileges: %w", err)
	}
	if super || createDB || createRole || replication {
		return fmt.Errorf("postgres: frontend role %q has elevated role attributes (super=%t createdb=%t createrole=%t replication=%t); refusing to start",
			roleName, super, createDB, createRole, replication)
	}

	var canCreateInPublic bool
	if err := pool.QueryRow(ctx, `SELECT has_schema_privilege(current_user, 'public', 'CREATE')`).Scan(&canCreateInPublic); err != nil {
		return fmt.Errorf("postgres: inspect public schema privileges: %w", err)
	}
	if canCreateInPublic {
		return fmt.Errorf("postgres: frontend role %q holds CREATE on schema public (DDL must not be granted to the renderer); refusing to start", roleName)
	}

	forbiddenReadTables := []string{
		"public.identity_users",
		"public.identity_sessions",
		"public.identity_pats",
		"public.identity_oauth_clients",
		"public.identity_oauth_codes",
		"public.identity_oauth_tokens",
		"public.identity_security_events",
		"public.identity_saml_requests",
		"public.identity_saml_replays",
		"public.admin_audit",
		"public.artefacts_shares",
		"public.artefacts_folders",
		"public.artefacts_comments",
		"public.artefacts_upload_grants",
		"public.artefacts_user_quotas",
	}
	for _, tbl := range forbiddenReadTables {
		var canRead bool
		if err := pool.QueryRow(ctx,
			`SELECT CASE WHEN to_regclass($1) IS NULL THEN false ELSE has_table_privilege(current_user, $1, 'SELECT') END`,
			tbl,
		).Scan(&canRead); err != nil {
			return fmt.Errorf("postgres: check frontend privilege on %s: %w", tbl, err)
		}
		if canRead {
			return fmt.Errorf("postgres: frontend role %q has forbidden SELECT privilege on %s; refusing to start", roleName, tbl)
		}
	}

	forbiddenWriteChecks := []struct {
		table string
		priv  string
	}{
		{"public.artefacts_artefacts", "UPDATE"},
		{"public.artefacts_artefacts", "DELETE"},
		{"public.artefacts_visitor_files", "UPDATE"},
		{"public.artefacts_visitor_files", "TRUNCATE"},
		{"public.artefacts_view_counts", "DELETE"},
		{"public.artefacts_view_counts", "TRUNCATE"},
	}
	for _, chk := range forbiddenWriteChecks {
		var hasPriv bool
		if err := pool.QueryRow(ctx,
			`SELECT CASE WHEN to_regclass($1) IS NULL THEN false ELSE has_table_privilege(current_user, $1, $2) END`,
			chk.table, chk.priv,
		).Scan(&hasPriv); err != nil {
			return fmt.Errorf("postgres: check frontend %s privilege on %s: %w", chk.priv, chk.table, err)
		}
		if hasPriv {
			return fmt.Errorf("postgres: frontend role %q has forbidden %s privilege on %s; refusing to start", roleName, chk.priv, chk.table)
		}
	}

	forbiddenColumnChecks := []struct {
		table  string
		column string
		priv   string
	}{
		{"public.artefacts_instance_policy", "public_access_groups", "SELECT"},
	}
	for _, chk := range forbiddenColumnChecks {
		var hasPriv bool
		if err := pool.QueryRow(ctx, `
			SELECT CASE
				WHEN to_regclass($1) IS NULL THEN false
				WHEN NOT EXISTS (
					SELECT 1 FROM pg_attribute
					WHERE attrelid = to_regclass($1) AND attname = $2 AND NOT attisdropped
				) THEN false
				ELSE has_column_privilege(current_user, $1, $2, $3)
			END`,
			chk.table, chk.column, chk.priv,
		).Scan(&hasPriv); err != nil {
			return fmt.Errorf("postgres: check frontend %s privilege on %s.%s: %w", chk.priv, chk.table, chk.column, err)
		}
		if hasPriv {
			return fmt.Errorf("postgres: frontend role %q has forbidden %s privilege on %s.%s; refusing to start", roleName, chk.priv, chk.table, chk.column)
		}
	}

	return nil
}
