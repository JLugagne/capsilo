package postgres_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/JLugagne/capsilo/internal/pkg/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

// ProvisionFrontendRole runs on every migrate job, as the database owner (a non-superuser CREATEROLE role, like the
// CNPG "app" owner), so the second call must succeed once the role already exists.
func TestProvisionFrontendRoleIsRepeatableAsNonSuperuserOwner(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping postgres integration test in -short mode")
	}
	ctx := context.Background()
	pgContainer, err := tcpostgres.Run(ctx, "postgres:19-alpine",
		tcpostgres.WithDatabase("capsilo_test"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Skipf("docker/postgres unavailable: %v", err)
	}
	t.Cleanup(func() { _ = pgContainer.Terminate(context.Background()) })

	superDSN, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	superPool, err := postgres.Connect(ctx, postgres.PoolConfig{DSN: superDSN})
	require.NoError(t, err)
	defer superPool.Close()

	// Same shape as the CNPG owner: CREATEROLE, but neither SUPERUSER, CREATEDB nor REPLICATION.
	for _, stmt := range []string{
		`CREATE ROLE capsilo_owner LOGIN CREATEROLE NOSUPERUSER NOCREATEDB NOREPLICATION PASSWORD 'owner'`,
		`ALTER DATABASE capsilo_test OWNER TO capsilo_owner`,
		`ALTER SCHEMA public OWNER TO capsilo_owner`,
	} {
		_, err := superPool.Exec(ctx, stmt)
		require.NoError(t, err, stmt)
	}

	host, err := pgContainer.Host(ctx)
	require.NoError(t, err)
	port, err := pgContainer.MappedPort(ctx, "5432/tcp")
	require.NoError(t, err)
	ownerDSN := fmt.Sprintf("postgres://capsilo_owner:owner@%s:%s/capsilo_test?sslmode=disable", host, port.Port())
	ownerPool, err := postgres.Connect(ctx, postgres.PoolConfig{DSN: ownerDSN})
	require.NoError(t, err)
	defer ownerPool.Close()

	for _, stmt := range []string{
		`CREATE TABLE identity_render_tickets (id UUID PRIMARY KEY, used_at TIMESTAMPTZ)`,
		`CREATE TABLE identity_render_sessions (id UUID PRIMARY KEY)`,
		`CREATE TABLE artefacts_artefacts (id UUID PRIMARY KEY)`,
		`CREATE TABLE artefacts_versions (id UUID PRIMARY KEY)`,
		`CREATE TABLE artefacts_version_files (id UUID PRIMARY KEY)`,
		`CREATE TABLE artefacts_blobs (sha256 TEXT PRIMARY KEY)`,
		`CREATE TABLE docdb_schemas (id UUID PRIMARY KEY)`,
		`CREATE TABLE artefacts_crdt_docs (artefact_id UUID PRIMARY KEY)`,
		`CREATE TABLE artefacts_crdt_updates (artefact_id UUID PRIMARY KEY)`,
		`CREATE TABLE artefacts_view_counts (artefact_id UUID, day DATE, views BIGINT, PRIMARY KEY (artefact_id, day))`,
		`CREATE TABLE artefacts_instance_policy (id SMALLINT PRIMARY KEY, public_access_mode TEXT, public_access_groups TEXT[])`,
		`CREATE TABLE artefacts_visitor_files (id UUID PRIMARY KEY, artefact_id UUID NOT NULL, name TEXT NOT NULL, bytes BYTEA NOT NULL)`,
		`CREATE TABLE identity_security_events (id UUID PRIMARY KEY)`,
		`CREATE TABLE identity_saml_requests (id UUID PRIMARY KEY)`,
		`CREATE TABLE identity_saml_replays (id UUID PRIMARY KEY)`,
		`CREATE TABLE admin_audit (id UUID PRIMARY KEY)`,
		`CREATE FUNCTION docdb_used_bytes(p TEXT) RETURNS BIGINT LANGUAGE sql AS $$ SELECT 42::bigint $$`,
		`REVOKE ALL ON FUNCTION docdb_used_bytes(TEXT) FROM PUBLIC`,
	} {
		_, err := ownerPool.Exec(ctx, stmt)
		require.NoError(t, err, stmt)
	}

	require.NoError(t, postgres.ProvisionFrontendRole(ctx, ownerPool, "capsilo_renderer", "first$$;SELECT 1;--'"))
	require.NoError(t, postgres.ProvisionFrontendRole(ctx, ownerPool, "capsilo_renderer", "second"),
		"re-provisioning an existing role must work for a non-superuser owner")

	var super, createDB, createRole, replication, inherit, login bool
	require.NoError(t, superPool.QueryRow(ctx,
		`SELECT rolsuper, rolcreatedb, rolcreaterole, rolreplication, rolinherit, rolcanlogin FROM pg_roles WHERE rolname = 'capsilo_renderer'`,
	).Scan(&super, &createDB, &createRole, &replication, &inherit, &login))
	assert.False(t, super)
	assert.False(t, createDB)
	assert.False(t, createRole)
	assert.False(t, replication)
	assert.False(t, inherit)
	assert.True(t, login)

	// The password of the second call is the one in effect.
	rendererDSN := fmt.Sprintf("postgres://capsilo_renderer:second@%s:%s/capsilo_test?sslmode=disable", host, port.Port())
	rendererPool, err := postgres.Connect(ctx, postgres.PoolConfig{DSN: rendererDSN})
	require.NoError(t, err)
	defer rendererPool.Close()

	_, err = rendererPool.Exec(ctx, `SELECT public_access_mode FROM artefacts_instance_policy WHERE id = 1`)
	require.NoError(t, err, "the renderer reads the public access mode")
	_, err = rendererPool.Exec(ctx, `SELECT public_access_groups FROM artefacts_instance_policy`)
	assert.Error(t, err, "the renderer never reads the allowed group list")
	_, err = rendererPool.Exec(ctx, `UPDATE artefacts_instance_policy SET public_access_mode = 'all'`)
	assert.Error(t, err, "the renderer never changes the policy")

	fileID, artID := "6f1c1d2e-0000-4000-8000-000000000001", "6f1c1d2e-0000-4000-8000-0000000000aa"
	_, err = rendererPool.Exec(ctx, `INSERT INTO artefacts_visitor_files (id, artefact_id, name, bytes) VALUES ($1, $2, 'a.txt', 'hi')`, fileID, artID)
	require.NoError(t, err, "the renderer stores visitor uploads")
	_, err = rendererPool.Exec(ctx, `SELECT name, bytes FROM artefacts_visitor_files WHERE id = $1`, fileID)
	require.NoError(t, err, "the renderer serves and lists visitor files")
	_, err = rendererPool.Exec(ctx, `UPDATE artefacts_visitor_files SET name = 'b.txt' WHERE id = $1`, fileID)
	assert.Error(t, err, "the renderer never rewrites a visitor file")
	_, err = rendererPool.Exec(ctx, `TRUNCATE artefacts_visitor_files`)
	assert.Error(t, err, "the renderer never truncates visitor files")
	_, err = rendererPool.Exec(ctx, `DELETE FROM artefacts_visitor_files WHERE id = $1`, fileID)
	require.NoError(t, err, "the renderer deletes visitor files under the bucket rules")
	_, err = rendererPool.Exec(ctx, `UPDATE artefacts_artefacts SET id = id`)
	assert.Error(t, err, "the renderer never changes artefacts (the uploads switch stays control plane)")
	var docdbBytes int64
	require.NoError(t, rendererPool.QueryRow(ctx, `SELECT docdb_used_bytes('x')`).Scan(&docdbBytes), "uploads check the shared data quota")
	assert.Equal(t, int64(42), docdbBytes)

	// Least-privilege assertion: accepts the provisioned renderer role, refuses owner and superuser pools.
	require.NoError(t, postgres.VerifyFrontendRoleLeastPrivilege(ctx, rendererPool))
	assert.Error(t, postgres.VerifyFrontendRoleLeastPrivilege(ctx, ownerPool))
	assert.Error(t, postgres.VerifyFrontendRoleLeastPrivilege(ctx, superPool))

	// Refuses if any newly-hardened privilege is accidentally granted.
	for _, grant := range []string{
		`GRANT SELECT ON TABLE public.identity_security_events TO capsilo_renderer`,
		`GRANT SELECT ON TABLE public.identity_saml_requests TO capsilo_renderer`,
		`GRANT SELECT ON TABLE public.identity_saml_replays TO capsilo_renderer`,
		`GRANT SELECT ON TABLE public.admin_audit TO capsilo_renderer`,
		`GRANT DELETE ON TABLE public.artefacts_view_counts TO capsilo_renderer`,
		`GRANT TRUNCATE ON TABLE public.artefacts_view_counts TO capsilo_renderer`,
		`GRANT SELECT (public_access_groups) ON TABLE public.artefacts_instance_policy TO capsilo_renderer`,
	} {
		_, err := ownerPool.Exec(ctx, grant)
		require.NoError(t, err, grant)
		assert.Error(t, postgres.VerifyFrontendRoleLeastPrivilege(ctx, rendererPool), grant)
		revoke := "REVOKE" + grant[len("GRANT"):]
		revoke = revoke[:len(revoke)-len(" TO capsilo_renderer")] + " FROM capsilo_renderer"
		_, err = ownerPool.Exec(ctx, revoke)
		require.NoError(t, err, revoke)
		require.NoError(t, postgres.VerifyFrontendRoleLeastPrivilege(ctx, rendererPool), "after %s", revoke)
	}
}

func TestProvisionFrontendRoleRejectsInvalidRoleOrNulPassword(t *testing.T) {
	err := postgres.ProvisionFrontendRole(context.Background(), nil, "bad-role!", "secret")
	assert.Error(t, err)
	err = postgres.ProvisionFrontendRole(context.Background(), nil, "capsilo_renderer", "has\x00nul")
	assert.Error(t, err)
}

func TestVerifyFrontendRoleLeastPrivilegeRejectsNilPool(t *testing.T) {
	assert.Error(t, postgres.VerifyFrontendRoleLeastPrivilege(context.Background(), nil))
}
