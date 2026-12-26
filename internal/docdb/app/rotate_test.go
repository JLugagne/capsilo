package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/docdb/app"
	"github.com/JLugagne/capsilo/internal/docdb/domain"
	"github.com/JLugagne/capsilo/internal/docdb/domain/engine"
	"github.com/JLugagne/capsilo/internal/docdb/domain/engine/enginetest"
	"github.com/JLugagne/capsilo/internal/docdb/domain/repositories/schemarepo"
	"github.com/JLugagne/capsilo/internal/docdb/domain/repositories/schemarepo/schemarepotest"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSchemaStore struct {
	rows        []schemarepo.EncryptedPasswordRow
	updateCalls int
	rolledBack  bool
	committed   bool
}

func (s *fakeSchemaStore) withTx(ctx context.Context, fn func(repo schemarepo.SchemaRepository) error) error {
	snapshot := make([]schemarepo.EncryptedPasswordRow, len(s.rows))
	copy(snapshot, s.rows)

	txRepo := &schemarepotest.MockSchemaRepository{
		ListEncryptedPasswordsForUpdateFn: func(context.Context) ([]schemarepo.EncryptedPasswordRow, error) {
			out := make([]schemarepo.EncryptedPasswordRow, len(s.rows))
			copy(out, s.rows)
			return out, nil
		},
		UpdateEncryptedPasswordFn: func(_ context.Context, artefactID, encryptedPassword string) error {
			s.updateCalls++
			for i := range s.rows {
				if s.rows[i].ArtefactID == artefactID {
					s.rows[i].EncryptedPassword = encryptedPassword
					return nil
				}
			}
			return domain.ErrSchemaNotFound
		},
	}

	if err := fn(txRepo); err != nil {
		s.rows = snapshot
		s.rolledBack = true
		return err
	}
	s.committed = true
	return nil
}

func mustParseKey(t *testing.T, hexKey string) []byte {
	t.Helper()
	k, err := crypto.ParseMasterKey(hexKey)
	require.NoError(t, err)
	return k
}

func mustSealV2(t *testing.T, masterKey []byte, artefactID, pwd string) string {
	t.Helper()
	sub, err := crypto.DeriveSubkey(masterKey, "capsilo-docdb-v1")
	require.NoError(t, err)
	sealed, err := crypto.SealWithAAD(sub, []byte(pwd), []byte(strings.ToLower(strings.TrimSpace(artefactID))))
	require.NoError(t, err)
	return "v2:" + sealed
}

func mustOpenV2(t *testing.T, masterKey []byte, artefactID, encoded string) string {
	t.Helper()
	require.True(t, strings.HasPrefix(encoded, "v2:"))
	sub, err := crypto.DeriveSubkey(masterKey, "capsilo-docdb-v1")
	require.NoError(t, err)
	pt, err := crypto.OpenWithAAD(sub, strings.TrimPrefix(encoded, "v2:"), []byte(strings.ToLower(strings.TrimSpace(artefactID))))
	require.NoError(t, err)
	return string(pt)
}

func TestRotateMasterKey_HappyPathAndRoundTrip(t *testing.T) {
	oldKey := mustParseKey(t, "1111111111111111111111111111111111111111111111111111111111111111")
	newKey := mustParseKey(t, "2222222222222222222222222222222222222222222222222222222222222222")

	artV2 := uuid.NewString()
	artLegacy := uuid.NewString()

	origV2 := mustSealV2(t, oldKey, artV2, "secret-v2-password")
	origLegacy, err := crypto.Seal(oldKey, []byte("secret-legacy-password"))
	require.NoError(t, err)

	store := &fakeSchemaStore{
		rows: []schemarepo.EncryptedPasswordRow{
			{ArtefactID: artV2, EncryptedPassword: origV2},
			{ArtefactID: artLegacy, EncryptedPassword: origLegacy},
		},
	}

	count, err := app.RotateMasterKey(context.Background(), store.withTx, oldKey, newKey, false)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
	assert.True(t, store.committed)
	assert.False(t, store.rolledBack)
	assert.Equal(t, 2, store.updateCalls)

	// Ciphertexts must be replaced and round-trip with newKey (and fail with oldKey).
	assert.NotEqual(t, origV2, store.rows[0].EncryptedPassword)
	assert.NotEqual(t, origLegacy, store.rows[1].EncryptedPassword)
	assert.Equal(t, "secret-v2-password", mustOpenV2(t, newKey, artV2, store.rows[0].EncryptedPassword))
	assert.Equal(t, "secret-legacy-password", mustOpenV2(t, newKey, artLegacy, store.rows[1].EncryptedPassword))

	oldSub, err := crypto.DeriveSubkey(oldKey, "capsilo-docdb-v1")
	require.NoError(t, err)
	_, err = crypto.OpenWithAAD(oldSub, strings.TrimPrefix(store.rows[0].EncryptedPassword, "v2:"), []byte(strings.ToLower(artV2)))
	assert.Error(t, err)

	// Verify App.openRolePassword works end-to-end with the rotated ciphertext under newKey.
	var gotPwd string
	reloaded := app.New(app.Deps{
		Schemas: &schemarepotest.MockSchemaRepository{
			FindByArtefactIDFn: func(_ context.Context, id string) (*domain.SchemaInfo, error) {
				info := domain.ReconstituteSchemaInfo(id, "art_s", "art_r", store.rows[0].EncryptedPassword, 1<<20, domain.Rules{}, time.Time{}, time.Time{})
				return info, nil
			},
		},
		Docs: &enginetest.MockDocumentEngine{
			GetFn: func(_ context.Context, creds engine.Credentials, col, id string, _ domain.Access) (domain.Document, error) {
				gotPwd = creds.Password
				return domain.Document{Collection: col, ID: id, Data: json.RawMessage(`{}`)}, nil
			},
		},
		MasterKey: newKey,
	})
	_, err = reloaded.GetDocument(context.Background(), artV2, "notes", "n1", domain.Caller{Principal: "u1", Privileged: true})
	require.NoError(t, err)
	assert.Equal(t, "secret-v2-password", gotPwd)
}

func TestRotateMasterKey_WrongOldKeyRollsBackEntireTx(t *testing.T) {
	oldKey := mustParseKey(t, "1111111111111111111111111111111111111111111111111111111111111111")
	wrongKey := mustParseKey(t, "3333333333333333333333333333333333333333333333333333333333333333")
	newKey := mustParseKey(t, "2222222222222222222222222222222222222222222222222222222222222222")

	art1 := uuid.NewString()
	art2 := uuid.NewString()
	enc1 := mustSealV2(t, oldKey, art1, "pwd-1")
	// Row 2 encrypted under a different key so decryption fails after row 1 is updated.
	enc2 := mustSealV2(t, wrongKey, art2, "pwd-2")

	store := &fakeSchemaStore{
		rows: []schemarepo.EncryptedPasswordRow{
			{ArtefactID: art1, EncryptedPassword: enc1},
			{ArtefactID: art2, EncryptedPassword: enc2},
		},
	}

	count, err := app.RotateMasterKey(context.Background(), store.withTx, oldKey, newKey, false)
	require.Error(t, err)
	assert.Equal(t, 0, count)
	assert.Contains(t, err.Error(), art2)
	assert.Equal(t, 1, store.updateCalls, "row 1 was updated inside the tx before row 2 failed")
	assert.True(t, store.rolledBack)
	assert.False(t, store.committed)
	assert.Equal(t, enc1, store.rows[0].EncryptedPassword, "row 1 must be rolled back")
	assert.Equal(t, enc2, store.rows[1].EncryptedPassword, "row 2 must remain unchanged")
}

func TestRotateMasterKey_DryRunRollsBackWithoutWriting(t *testing.T) {
	oldKey := mustParseKey(t, "1111111111111111111111111111111111111111111111111111111111111111")
	newKey := mustParseKey(t, "2222222222222222222222222222222222222222222222222222222222222222")

	art1 := uuid.NewString()
	enc1 := mustSealV2(t, oldKey, art1, "pwd-1")
	store := &fakeSchemaStore{
		rows: []schemarepo.EncryptedPasswordRow{
			{ArtefactID: art1, EncryptedPassword: enc1},
		},
	}

	count, err := app.RotateMasterKey(context.Background(), store.withTx, oldKey, newKey, true)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
	assert.Equal(t, 0, store.updateCalls)
	assert.True(t, store.rolledBack)
	assert.False(t, store.committed)
	assert.Equal(t, enc1, store.rows[0].EncryptedPassword)
}

func TestRotateMasterKey_EmptyTable(t *testing.T) {
	oldKey := mustParseKey(t, "1111111111111111111111111111111111111111111111111111111111111111")
	newKey := mustParseKey(t, "2222222222222222222222222222222222222222222222222222222222222222")

	store := &fakeSchemaStore{}
	count, err := app.RotateMasterKey(context.Background(), store.withTx, oldKey, newKey, false)
	require.NoError(t, err)
	assert.Equal(t, 0, count)
	assert.Equal(t, 0, store.updateCalls)
	assert.True(t, store.committed)
}

func TestRotateMasterKey_RejectsInvalidAndIdenticalKeys(t *testing.T) {
	validA := mustParseKey(t, "1111111111111111111111111111111111111111111111111111111111111111")
	validB := mustParseKey(t, "2222222222222222222222222222222222222222222222222222222222222222")
	txCalled := false
	txFn := func(_ context.Context, _ func(repo schemarepo.SchemaRepository) error) error {
		txCalled = true
		return errors.New("should not be called")
	}

	_, err := app.RotateMasterKey(context.Background(), txFn, validA, validA, false)
	require.Error(t, err)
	assert.False(t, txCalled)

	_, err = app.RotateMasterKey(context.Background(), txFn, []byte("short"), validB, false)
	require.ErrorIs(t, err, crypto.ErrInvalidKey)
	assert.False(t, txCalled)

	_, err = app.RotateMasterKey(context.Background(), txFn, validA, []byte("short"), false)
	require.ErrorIs(t, err, crypto.ErrInvalidKey)
	assert.False(t, txCalled)
}
