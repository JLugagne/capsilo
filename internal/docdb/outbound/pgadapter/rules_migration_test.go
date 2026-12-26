package pgadapter_test

import (
	"context"
	"io/fs"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/docdb/outbound/pgadapter"
	"github.com/stretchr/testify/require"
)

func TestRulesMigrationAddsAuthorshipToExistingSchemas(t *testing.T) {
	_, art, pool := startDocDB(t)
	ctx := context.Background()

	var schema string
	require.NoError(t, pool.QueryRow(ctx, `SELECT schema_name FROM docdb_schemas WHERE artefact_id = $1`, art).Scan(&schema))
	_, err := pool.Exec(ctx, `ALTER TABLE `+schema+`.documents DROP COLUMN created_by`)
	require.NoError(t, err)

	raw, err := pgadapterMigration("00002_rules.sql")
	require.NoError(t, err)
	block := raw[strings.Index(raw, "-- +goose StatementBegin")+len("-- +goose StatementBegin") : strings.Index(raw, "-- +goose StatementEnd")]
	_, err = pool.Exec(ctx, block)
	require.NoError(t, err)

	var exists bool
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM information_schema.columns
		WHERE table_schema = $1 AND table_name = 'documents' AND column_name = 'created_by')`, schema).Scan(&exists))
	require.True(t, exists)
}

func pgadapterMigration(name string) (string, error) {
	b, err := fs.ReadFile(pgadapter.Migrations(), name)
	return string(b), err
}
