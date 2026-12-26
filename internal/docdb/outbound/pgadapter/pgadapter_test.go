package pgadapter_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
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

var system = domain.Caller{Principal: "system", CanWrite: true, Privileged: true}

func TestDocDBIsolationAndQuotaEnforcement(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping postgres integration test in -short mode")
	}
	ctx := context.Background()
	pgContainer, err := tcpostgres.Run(ctx, "postgres:18-alpine",
		tcpostgres.WithDatabase("capsilo_test"),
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
	defer pool.Close()

	key, err := crypto.ParseMasterKey("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	require.NoError(t, err)

	mod, err := docdb.New(docdb.Deps{
		Ctx:       ctx,
		Pool:      pool,
		AdminPool: pool,
		BaseDSN:   dsn,
		MasterKey: key,
		Config: config.DocDBConfig{
			DefaultMaxSizeBytes: 256 << 10, // 256 KiB
			HardMaxSizeBytes:    2 << 20,   // 2 MiB
			MaxCachedPools:      8,
			PoolIdleTTL:         time.Minute,
		},
	})
	require.NoError(t, err)

	artA := uuid.NewString()
	artB := uuid.NewString()

	// Provision two separate artefacts with small quota on A.
	smallQuota := int64(80 << 10) // 80 KiB
	infoA, err := mod.SchemaCommands().Provision(ctx, artA, &smallQuota)
	require.NoError(t, err)
	infoB, err := mod.SchemaCommands().Provision(ctx, artB, nil)
	require.NoError(t, err)

	// CRUD on A works.
	doc, err := mod.DocumentCommands().PutDocument(ctx, artA, "todos", "t1", json.RawMessage(`{"title":"secure","done":false}`), nil, system)
	require.NoError(t, err)
	assert.Equal(t, 1, doc.Version)

	list, err := mod.DocumentQueries().ListDocuments(ctx, artA, "todos", engine.ListOptions{
		Filter: json.RawMessage(`{"done":false}`),
	}, system)
	require.NoError(t, err)
	require.Len(t, list, 1)

	// Structured QueryDocuments: $gte, $icontains, $or, $not, $in, $contains, nested path, numeric sort & total.
	_, err = mod.DocumentCommands().PutDocument(ctx, artA, "posts", "p1", json.RawMessage(`{"title":"Auth SSO setup","votes":12,"pinned":false,"status":"open","tags":["sso","k3s"],"author":{"role":"admin"}}`), nil, system)
	require.NoError(t, err)
	_, err = mod.DocumentCommands().PutDocument(ctx, artA, "posts", "p2", json.RawMessage(`{"title":"Budget 2026","votes":3,"pinned":true,"status":"open","tags":["finance"],"author":{"role":"user"}}`), nil, system)
	require.NoError(t, err)
	_, err = mod.DocumentCommands().PutDocument(ctx, artA, "posts", "p3", json.RawMessage(`{"title":"SSO Troubleshooting","votes":25,"pinned":false,"status":"closed","tags":["sso","urgent"],"author":{"role":"mod"}}`), nil, system)
	require.NoError(t, err)
	_, err = mod.DocumentCommands().PutDocument(ctx, artA, "posts", "p4", json.RawMessage(`{"title":"No votes string","votes":"not-a-number","pinned":false,"status":"open","tags":[]}`), nil, system)
	require.NoError(t, err)

	qRes, err := mod.DocumentQueries().QueryDocuments(ctx, artA, "posts", domain.QuerySpec{
		Where: json.RawMessage(`{
			"$or": [
				{"votes": {"$gte": 10}},
				{"pinned": true}
			],
			"$not": {"status": "closed"}
		}`),
		Sort: []domain.SortField{
			{Field: "pinned", Dir: "desc", Type: "boolean"},
			{Field: "votes", Dir: "desc", Type: "number"},
		},
		Limit: 10,
	}, system)
	require.NoError(t, err)
	assert.Equal(t, int64(2), qRes.Total)
	require.Len(t, qRes.Items, 2)
	assert.Equal(t, "p2", qRes.Items[0].ID) // pinned=true first
	assert.Equal(t, "p1", qRes.Items[1].ID) // votes=12 second

	// Case-insensitive search + array contains + nested $in + pagination total
	qRes2, err := mod.DocumentQueries().QueryDocuments(ctx, artA, "posts", domain.QuerySpec{
		Where: json.RawMessage(`{
			"title": {"$icontains": "sso"},
			"tags": {"$contains": "sso"},
			"author.role": {"$in": ["admin", "mod"]}
		}`),
		Sort: []domain.SortField{
			{Field: "votes", Dir: "desc", Type: "number"},
		},
		Limit:  1,
		Offset: 0,
	}, system)
	require.NoError(t, err)
	assert.Equal(t, int64(2), qRes2.Total)
	require.Len(t, qRes2.Items, 1)
	assert.Equal(t, "p3", qRes2.Items[0].ID) // votes=25 > votes=12

	// Sorting numerically when one row has a non-numeric string must NOT error (NULLS LAST).
	qRes3, err := mod.DocumentQueries().QueryDocuments(ctx, artA, "posts", domain.QuerySpec{
		Sort: []domain.SortField{{Field: "votes", Dir: "desc", Type: "number"}},
	}, system)
	require.NoError(t, err)
	assert.Equal(t, int64(4), qRes3.Total)
	assert.Equal(t, "p3", qRes3.Items[0].ID)
	assert.Equal(t, "p4", qRes3.Items[3].ID)

	// SECURITY PROOF: Role passwords are encrypted with an HKDF subkey + artefactID AAD
	// (so raw master key or another artefact's AAD cannot decrypt them).
	require.True(t, strings.HasPrefix(infoA.EncryptedPassword(), "v2:"))
	_, err = crypto.Open(key, infoA.EncryptedPassword())
	require.Error(t, err, "raw master key must not decrypt HKDF-derived v2 ciphertext")
	docdbKey, err := crypto.DeriveSubkey(key, "capsilo-docdb-v1")
	require.NoError(t, err)
	_, err = crypto.OpenWithAAD(docdbKey, strings.TrimPrefix(infoA.EncryptedPassword(), "v2:"), []byte(infoB.ArtefactID()))
	require.Error(t, err, "wrong artefact AAD must fail authentication")
	pwdA, err := crypto.OpenWithAAD(docdbKey, strings.TrimPrefix(infoA.EncryptedPassword(), "v2:"), []byte(infoA.ArtefactID()))
	require.NoError(t, err)
	cfgA, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	cfgA.ConnConfig.User = infoA.RoleName()
	cfgA.ConnConfig.Password = string(pwdA)
	poolA, err := pgxpool.NewWithConfig(ctx, cfgA)
	require.NoError(t, err)
	defer poolA.Close()

	// 1. Cannot read Artefact B's schema!
	var dummy int
	err = poolA.QueryRow(ctx, fmt.Sprintf(`SELECT COUNT(*) FROM %s.documents`, infoB.SchemaName())).Scan(&dummy)
	require.Error(t, err, "artefact A role MUST NOT read artefact B schema")
	assert.Contains(t, err.Error(), "permission denied")

	// 2. Cannot read control-plane public.docdb_schemas!
	err = poolA.QueryRow(ctx, `SELECT COUNT(*) FROM public.docdb_schemas`).Scan(&dummy)
	require.Error(t, err, "artefact A role MUST NOT read control-plane tables")
	assert.Contains(t, err.Error(), "permission denied")

	// 3. Cannot tamper with its own _quota table!
	_, err = poolA.Exec(ctx, `UPDATE _quota SET max_bytes = 999999999999 WHERE id = 1`)
	require.Error(t, err, "artefact A role MUST NOT modify its own quota")
	assert.Contains(t, err.Error(), "permission denied")

	// QUOTA PROOF: Large payload exceeding 80 KiB is rejected with ErrQuotaExceeded.
	hugePayload := fmt.Sprintf(`{"blob":"%s"}`, strings.Repeat("A", 90<<10))
	_, err = mod.DocumentCommands().PutDocument(ctx, artA, "todos", "huge", json.RawMessage(hugePayload), nil, system)
	assert.ErrorIs(t, err, domain.ErrQuotaExceeded)

	// Raise quota -> write succeeds.
	_, err = mod.SchemaCommands().UpdateQuota(ctx, artA, 512<<10)
	require.NoError(t, err)
	_, err = mod.DocumentCommands().PutDocument(ctx, artA, "todos", "huge", json.RawMessage(hugePayload), nil, system)
	require.NoError(t, err)

	// Stats report usage accurately.
	st, err := mod.DocumentQueries().Stats(ctx, artA)
	require.NoError(t, err)
	assert.Greater(t, st.UsedBytes, int64(0))
	assert.Equal(t, int64(512<<10), st.MaxSizeBytes)

	// Drop cleans up schema and role.
	poolA.Close()
	require.NoError(t, mod.SchemaCommands().Drop(ctx, artA))
	_, err = mod.DocumentQueries().Stats(ctx, artA)
	assert.ErrorIs(t, err, domain.ErrSchemaNotFound)
}
