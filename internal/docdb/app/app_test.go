package app_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/docdb/app"
	"github.com/JLugagne/capsilo/internal/docdb/domain"
	"github.com/JLugagne/capsilo/internal/docdb/domain/engine"
	"github.com/JLugagne/capsilo/internal/docdb/domain/engine/enginetest"
	"github.com/JLugagne/capsilo/internal/docdb/domain/repositories/schemarepo/schemarepotest"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProvisionAndPutDocumentEnforcement(t *testing.T) {
	key, err := crypto.ParseMasterKey("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	require.NoError(t, err)
	artID := uuid.NewString()
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

	var stored *domain.SchemaInfo
	var provisionedRole string
	var usedCreds engine.Credentials
	var usedAccess domain.Access

	a := app.New(app.Deps{
		Schemas: &schemarepotest.MockSchemaRepository{
			FindByArtefactIDFn: func(_ context.Context, id string) (*domain.SchemaInfo, error) {
				if stored != nil && stored.ArtefactID() == id {
					return stored, nil
				}
				return nil, domain.ErrSchemaNotFound
			},
			CreateFn: func(_ context.Context, info *domain.SchemaInfo) error {
				stored = info
				return nil
			},
		},
		Admin: &enginetest.MockAdminEngine{
			ProvisionSchemaFn: func(_ context.Context, schemaName, roleName, password string, maxBytes int64) error {
				provisionedRole = roleName
				assert.NotEmpty(t, password)
				assert.Equal(t, int64(1<<20), maxBytes)
				return nil
			},
		},
		Docs: &enginetest.MockDocumentEngine{
			PutFn: func(_ context.Context, creds engine.Credentials, col, id string, data json.RawMessage, _ *int, access domain.Access) (domain.Document, error) {
				usedCreds = creds
				usedAccess = access
				return domain.Document{Collection: col, ID: id, Data: data, Version: 1}, nil
			},
		},
		MasterKey:           key,
		DefaultMaxSizeBytes: 1 << 20,
		HardMaxSizeBytes:    10 << 20,
		Now:                 func() time.Time { return now },
	})

	info, err := a.Provision(context.Background(), artID, nil)
	require.NoError(t, err)
	assert.Equal(t, provisionedRole, info.RoleName())

	// Read-only caller cannot write.
	_, err = a.PutDocument(context.Background(), artID, "notes", "n1", json.RawMessage(`{"a":1}`), nil, domain.Caller{Principal: "reader"})
	assert.ErrorIs(t, err, domain.ErrReadOnly)

	// Contribute+ caller writes using the artefact's isolated role credentials.
	doc, err := a.PutDocument(context.Background(), artID, "notes", "n1", json.RawMessage(`{"a":1}`), nil, domain.Caller{Principal: "u1", CanWrite: true})
	require.NoError(t, err)
	assert.Equal(t, domain.Access{Principal: "u1", Write: domain.WriteOwn}, usedAccess, "collections without a rule default to owner_write")
	assert.Equal(t, 1, doc.Version)
	assert.Equal(t, info.RoleName(), usedCreds.RoleName)
	assert.NotEmpty(t, usedCreds.Password)
}

func TestFrontendPodCannotProvision(t *testing.T) {
	a := app.New(app.Deps{Admin: nil})
	_, err := a.Provision(context.Background(), uuid.NewString(), nil)
	assert.ErrorIs(t, err, domain.ErrAdminUnavailable)
}

func TestProvisionRaceConflictReturnsExistingWithoutDroppingSchema(t *testing.T) {
	key, err := crypto.ParseMasterKey("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	require.NoError(t, err)
	artID := uuid.NewString()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

	winner, err := domain.NewSchemaInfo(artID, "enc", 1<<20, 10<<20, now)
	require.NoError(t, err)
	findCalls := 0
	dropCalls := 0
	provisionCalls := 0

	a := app.New(app.Deps{
		Schemas: &schemarepotest.MockSchemaRepository{
			FindByArtefactIDFn: func(_ context.Context, id string) (*domain.SchemaInfo, error) {
				findCalls++
				if findCalls == 1 {
					return nil, domain.ErrSchemaNotFound
				}
				return winner, nil
			},
			CreateFn: func(_ context.Context, _ *domain.SchemaInfo) error {
				return domain.ErrConflict
			},
		},
		Admin: &enginetest.MockAdminEngine{
			ProvisionSchemaFn: func(context.Context, string, string, string, int64) error {
				provisionCalls++
				return nil
			},
			DropSchemaFn: func(context.Context, string, string) error {
				dropCalls++
				return nil
			},
		},
		MasterKey:           key,
		DefaultMaxSizeBytes: 1 << 20,
		HardMaxSizeBytes:    10 << 20,
		Now:                 func() time.Time { return now },
	})

	got, err := a.Provision(context.Background(), artID, nil)
	require.NoError(t, err)
	assert.Equal(t, winner.SchemaName(), got.SchemaName())
	assert.Equal(t, 0, provisionCalls, "racing loser must not rotate role password")
	assert.Equal(t, 0, dropCalls, "racing loser must never drop live schema")
}
