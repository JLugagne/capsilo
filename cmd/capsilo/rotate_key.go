package capsilo

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/JLugagne/capsilo/internal/docdb"
	"github.com/JLugagne/capsilo/internal/pkg/config"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
	"github.com/JLugagne/capsilo/internal/pkg/logger"
	"github.com/JLugagne/capsilo/internal/pkg/postgres"
	"github.com/spf13/cobra"
)

const (
	envOldMasterKey = "CAPSILO_SECURITY__OLD_MASTER_KEY"
	envNewMasterKey = "CAPSILO_SECURITY__NEW_MASTER_KEY"
)

func newRotateMasterKeyCmd() *cobra.Command {
	var dryRun, allowExampleKey bool
	cmd := &cobra.Command{
		Use:   "rotate-master-key",
		Short: "Atomically re-encrypt DocumentDB role passwords from CAPSILO_SECURITY__OLD_MASTER_KEY to CAPSILO_SECURITY__NEW_MASTER_KEY",
		RunE: func(cmd *cobra.Command, _ []string) error {
			oldKey, newKey, err := parseRotationKeys(
				os.Getenv(envOldMasterKey),
				os.Getenv(envNewMasterKey),
				allowExampleKey,
			)
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			log := logger.New(out, slog.LevelInfo)
			cfg, err := config.Load(cfgPath)
			if err != nil {
				return err
			}

			ctx := cmd.Context()
			pool, err := postgres.Connect(ctx, postgres.PoolConfig{
				DSN: cfg.Postgres.DSN, MaxConns: cfg.Postgres.MaxConns, MinConns: cfg.Postgres.MinConns,
			})
			if err != nil {
				return err
			}
			defer pool.Close()

			count, err := docdb.RotateMasterKey(ctx, pool, oldKey, newKey, dryRun)
			if err != nil {
				return err
			}
			if dryRun {
				log.Info("dry run succeeded; transaction rolled back without writing", "rows_verified", count)
			} else {
				log.Info("rotated docdb master key", "rows_rotated", count)
			}
			printRolloutReminder(out, dryRun)
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "decrypt and verify all rows inside a transaction, then roll back without writing")
	cmd.Flags().BoolVar(&allowExampleKey, "allow-example-key", false, "allow rotating to the well-known example master key")
	return cmd
}

func parseRotationKeys(oldRaw, newRaw string, allowExampleNewKey bool) ([]byte, []byte, error) {
	oldTrimmed := strings.TrimSpace(oldRaw)
	if oldTrimmed == "" {
		return nil, nil, fmt.Errorf("%s is required (keys must be supplied via environment variables, never CLI flags)", envOldMasterKey)
	}
	newTrimmed := strings.TrimSpace(newRaw)
	if newTrimmed == "" {
		return nil, nil, fmt.Errorf("%s is required (keys must be supplied via environment variables, never CLI flags)", envNewMasterKey)
	}

	oldKey, err := crypto.ParseMasterKey(oldTrimmed)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid %s: %w", envOldMasterKey, err)
	}
	newKey, err := crypto.ParseMasterKey(newTrimmed)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid %s: %w", envNewMasterKey, err)
	}
	if bytes.Equal(oldKey, newKey) {
		return nil, nil, errors.New("new master key must differ from old master key")
	}
	if !allowExampleNewKey && crypto.IsExampleMasterKey(newKey) {
		return nil, nil, fmt.Errorf("refusing to rotate to the example master key via %s; generate a unique key with openssl rand -hex 32 or pass --allow-example-key", envNewMasterKey)
	}
	return oldKey, newKey, nil
}

func printRolloutReminder(w io.Writer, dryRun bool) {
	if dryRun {
		_, _ = fmt.Fprintln(w, "Dry run complete: no rows were modified. Re-run without --dry-run to commit the rotation.")
		_, _ = fmt.Fprintln(w, "After committing, update CAPSILO_SECURITY__MASTER_KEY on both backend and frontend and restart them together.")
		_, _ = fmt.Fprintln(w, "Note: __Secure-capsilo_unlock and in-flight auth flow cookies will be invalidated on rollout.")
		return
	}
	_, _ = fmt.Fprintln(w, "Rollout reminder: update CAPSILO_SECURITY__MASTER_KEY on both backend and frontend and restart them together.")
	_, _ = fmt.Fprintln(w, "Note: __Secure-capsilo_unlock and in-flight auth flow cookies will be invalidated on rollout.")
}
