package pgadapter_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/docdb"
	"github.com/JLugagne/capsilo/internal/docdb/domain"
	"github.com/JLugagne/capsilo/internal/docdb/domain/engine"
	"github.com/JLugagne/capsilo/internal/pkg/config"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
	"github.com/JLugagne/capsilo/internal/pkg/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

var (
	alice  = domain.Caller{Principal: "alice", CanWrite: true}
	bob    = domain.Caller{Principal: "bob", CanWrite: true}
	editor = domain.Caller{Principal: "ed", CanWrite: true, Privileged: true}
	reader = domain.Caller{Principal: "rita"}
)

func startDocDB(t *testing.T) (*docdb.Module, string, *pgxpool.Pool) {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping postgres integration test in -short mode")
	}
	ctx := context.Background()
	pgContainer, err := tcpostgres.Run(ctx, "postgres:19-alpine",
		tcpostgres.WithDatabase("docdb_policy_test"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Skipf("docker/postgres unavailable: %v", err)
	}
	t.Cleanup(func() { _ = pgContainer.Terminate(context.Background()) })
	dsn, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	pool, err := postgres.Connect(ctx, postgres.PoolConfig{DSN: dsn})
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	key, err := crypto.ParseMasterKey("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	require.NoError(t, err)
	mod, err := docdb.New(docdb.Deps{
		Ctx: ctx, Pool: pool, AdminPool: pool, BaseDSN: dsn, MasterKey: key,
		Config: config.DocDBConfig{DefaultMaxSizeBytes: 256 << 10, HardMaxSizeBytes: 2 << 20, MaxCachedPools: 8, PoolIdleTTL: time.Minute},
	})
	require.NoError(t, err)
	art := uuid.NewString()
	_, err = mod.SchemaCommands().Provision(ctx, art, nil)
	require.NoError(t, err)
	return mod, art, pool
}

func put(mod *docdb.Module, art, col, id string, c domain.Caller) (domain.Document, error) {
	return mod.DocumentCommands().PutDocument(context.Background(), art, col, id, json.RawMessage(`{"v":1}`), nil, c)
}

func TestDocDBDefaultPolicyIsOwnerWrite(t *testing.T) {
	mod, art, _ := startDocDB(t)
	ctx := context.Background()

	doc, err := put(mod, art, "votes", "a1", alice)
	require.NoError(t, err)
	assert.True(t, doc.Mine)

	_, err = put(mod, art, "votes", "a1", bob)
	assert.ErrorIs(t, err, domain.ErrPolicyDenied, "bob must not overwrite alice's document")
	_, err = mod.DocumentCommands().PutDocument(ctx, art, "votes", "a1", json.RawMessage(`{"v":2}`), &doc.Version, bob)
	assert.ErrorIs(t, err, domain.ErrPolicyDenied, "nor with an expected version")
	assert.ErrorIs(t, mod.DocumentCommands().DeleteDocument(ctx, art, "votes", "a1", bob), domain.ErrPolicyDenied)

	updated, err := put(mod, art, "votes", "a1", alice)
	require.NoError(t, err)
	assert.Equal(t, 2, updated.Version)

	seen, err := mod.DocumentQueries().GetDocument(ctx, art, "votes", "a1", bob)
	require.NoError(t, err, "owner_write documents stay readable by everyone")
	assert.False(t, seen.Mine)

	_, err = put(mod, art, "votes", "b1", bob)
	require.NoError(t, err)
	_, err = put(mod, art, "votes", "a1", editor)
	require.NoError(t, err, "editors bypass the policy")
	require.NoError(t, mod.DocumentCommands().DeleteDocument(ctx, art, "votes", "a1", alice))
	assert.ErrorIs(t, mod.DocumentCommands().DeleteDocument(ctx, art, "votes", "missing", alice), domain.ErrDocumentNotFound)
}

func TestDocDBAppendOnlyAndEditorOnly(t *testing.T) {
	mod, art, _ := startDocDB(t)
	ctx := context.Background()
	_, err := mod.SchemaCommands().SetRules(ctx, art, domain.Rules{Collections: map[string]domain.Policy{
		"log":    domain.PolicyAppendOnly,
		"config": domain.PolicyEditorOnly,
	}})
	require.NoError(t, err)

	_, err = put(mod, art, "log", "e1", alice)
	require.NoError(t, err)
	_, err = put(mod, art, "log", "e1", alice)
	assert.ErrorIs(t, err, domain.ErrPolicyDenied, "append_only forbids updates, even by the creator")
	assert.ErrorIs(t, mod.DocumentCommands().DeleteDocument(ctx, art, "log", "e1", alice), domain.ErrPolicyDenied)

	_, err = put(mod, art, "config", "c1", alice)
	assert.ErrorIs(t, err, domain.ErrPolicyDenied)
	_, err = put(mod, art, "config", "c1", editor)
	require.NoError(t, err)

	_, err = put(mod, art, "log", "e2", reader)
	assert.ErrorIs(t, err, domain.ErrReadOnly)
}

func TestDocDBReadOwnHidesOtherDocuments(t *testing.T) {
	mod, art, _ := startDocDB(t)
	ctx := context.Background()
	_, err := mod.SchemaCommands().SetRules(ctx, art, domain.Rules{Default: domain.PolicyReadOwn})
	require.NoError(t, err)

	_, err = put(mod, art, "answers", "a", alice)
	require.NoError(t, err)
	_, err = put(mod, art, "answers", "b", bob)
	require.NoError(t, err)

	list, err := mod.DocumentQueries().ListDocuments(ctx, art, "answers", engine.ListOptions{}, alice)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "a", list[0].ID)

	res, err := mod.DocumentQueries().QueryDocuments(ctx, art, "answers", domain.QuerySpec{Where: json.RawMessage(`{"v":1}`)}, bob)
	require.NoError(t, err)
	assert.Equal(t, int64(1), res.Total)
	require.Len(t, res.Items, 1)
	assert.Equal(t, "b", res.Items[0].ID)

	_, err = mod.DocumentQueries().GetDocument(ctx, art, "answers", "a", bob)
	assert.ErrorIs(t, err, domain.ErrDocumentNotFound)

	all, err := mod.DocumentQueries().ListDocuments(ctx, art, "answers", engine.ListOptions{}, editor)
	require.NoError(t, err)
	assert.Len(t, all, 2)

	info, err := mod.DocumentQueries().GetSchemaInfo(ctx, art)
	require.NoError(t, err)
	assert.Equal(t, domain.PolicyReadOwn, info.Rules().PolicyFor("answers"))
}

func TestDocDBSetRulesRejectsInvalidRules(t *testing.T) {
	mod, art, _ := startDocDB(t)
	_, err := mod.SchemaCommands().SetRules(context.Background(), art, domain.Rules{Default: "everyone"})
	assert.ErrorIs(t, err, domain.ErrInvalidRules)
}
