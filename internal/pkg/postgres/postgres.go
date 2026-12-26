// Package postgres manages pgxpool connections and per-context goose migrations.
package postgres

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// PoolConfig describes pool connection parameters.
type PoolConfig struct {
	DSN      string
	MaxConns int32
	MinConns int32
}

// Connect creates and pings a pgxpool.Pool.
func Connect(ctx context.Context, cfg PoolConfig) (*pgxpool.Pool, error) {
	pcfg, err := pgxpool.ParseConfig(cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("postgres: parse dsn: %w", err)
	}
	if cfg.MaxConns > 0 {
		pcfg.MaxConns = cfg.MaxConns
	}
	if cfg.MinConns > 0 {
		pcfg.MinConns = cfg.MinConns
	}
	if pcfg.ConnConfig.RuntimeParams == nil {
		pcfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	if _, ok := pcfg.ConnConfig.RuntimeParams["lock_timeout"]; !ok {
		pcfg.ConnConfig.RuntimeParams["lock_timeout"] = "5000"
	}
	if _, ok := pcfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"]; !ok {
		pcfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "30000"
	}
	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		return nil, fmt.Errorf("postgres: connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: ping: %w", err)
	}
	return pool, nil
}

// Migrate applies goose SQL migrations from migrationsFS using a per-context
// version table (goose_db_version_<contextName>). It is idempotent.
func Migrate(ctx context.Context, pool *pgxpool.Pool, migrationsFS fs.FS, contextName string, log *slog.Logger) error {
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()

	tableName := fmt.Sprintf("goose_db_version_%s", contextName)
	provider, err := goose.NewProvider(
		goose.DialectPostgres,
		db,
		migrationsFS,
		goose.WithTableName(tableName),
	)
	if err != nil {
		return fmt.Errorf("postgres: goose provider (%s): %w", contextName, err)
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("postgres: goose up (%s): %w", contextName, err)
	}
	if log != nil && len(results) > 0 {
		log.Info("applied migrations", "context", contextName, "count", len(results))
	}
	return nil
}
