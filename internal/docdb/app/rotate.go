package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/JLugagne/capsilo/internal/docdb/domain/repositories/schemarepo"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
)

// TxFunc runs fn inside a single transaction against a transaction-scoped
// SchemaRepository. Returning a non-nil error rolls back the transaction.
type TxFunc func(ctx context.Context, fn func(repo schemarepo.SchemaRepository) error) error

var (
	errDryRunRollback = errors.New("docdb: dry-run rollback")
	errSameMasterKey  = errors.New("docdb: new master key must differ from old master key")
)

func sealRolePasswordWithSubkey(subkey []byte, artefactID string, rawPwd []byte) (string, error) {
	sealed, err := crypto.SealWithAAD(subkey, rawPwd, []byte(strings.ToLower(strings.TrimSpace(artefactID))))
	if err != nil {
		return "", err
	}
	return encV2Prefix + sealed, nil
}

func openRolePasswordWithKeys(masterKey, subkey []byte, artefactID, encoded string) ([]byte, error) {
	if trimmed, ok := strings.CutPrefix(encoded, encV2Prefix); ok {
		return crypto.OpenWithAAD(subkey, trimmed, []byte(strings.ToLower(strings.TrimSpace(artefactID))))
	}
	// Seamless fallback for pre-HKDF rows encrypted directly with masterKey.
	return crypto.Open(masterKey, encoded)
}

// RotateMasterKey decrypts every encrypted_password row in docdb_schemas with oldKey
// inside a single atomic transaction. When dryRun is false, each password is re-encrypted
// with a fresh nonce under newKey (v2 HKDF subkey + lowercase artefact ID AAD) and written
// back. If any row fails to decrypt or update, or when dryRun is true, the entire
// transaction is rolled back without modifying stored ciphertexts.
func RotateMasterKey(ctx context.Context, withTx TxFunc, oldKey, newKey []byte, dryRun bool) (int, error) {
	if len(oldKey) != 32 {
		return 0, fmt.Errorf("docdb: old master key: %w", crypto.ErrInvalidKey)
	}
	if len(newKey) != 32 {
		return 0, fmt.Errorf("docdb: new master key: %w", crypto.ErrInvalidKey)
	}
	if bytes.Equal(oldKey, newKey) {
		return 0, errSameMasterKey
	}

	oldSubkey, err := crypto.DeriveSubkey(oldKey, docdbKeyPurpose)
	if err != nil {
		return 0, fmt.Errorf("docdb: derive old subkey: %w", err)
	}
	newSubkey, err := crypto.DeriveSubkey(newKey, docdbKeyPurpose)
	if err != nil {
		return 0, fmt.Errorf("docdb: derive new subkey: %w", err)
	}

	var count int
	err = withTx(ctx, func(repo schemarepo.SchemaRepository) error {
		rows, err := repo.ListEncryptedPasswordsForUpdate(ctx)
		if err != nil {
			return err
		}
		for _, row := range rows {
			pwd, err := openRolePasswordWithKeys(oldKey, oldSubkey, row.ArtefactID, row.EncryptedPassword)
			if err != nil {
				return fmt.Errorf("docdb: decrypt role password for artefact %s: %w", row.ArtefactID, err)
			}
			if !dryRun {
				reencrypted, err := sealRolePasswordWithSubkey(newSubkey, row.ArtefactID, pwd)
				if err != nil {
					return fmt.Errorf("docdb: encrypt role password for artefact %s: %w", row.ArtefactID, err)
				}
				if err := repo.UpdateEncryptedPassword(ctx, row.ArtefactID, reencrypted); err != nil {
					return fmt.Errorf("docdb: update role password for artefact %s: %w", row.ArtefactID, err)
				}
			}
			count++
		}
		if dryRun {
			return errDryRunRollback
		}
		return nil
	})
	if errors.Is(err, errDryRunRollback) {
		return count, nil
	}
	if err != nil {
		return 0, err
	}
	return count, nil
}
