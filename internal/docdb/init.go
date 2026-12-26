// Package docdb is the composition root for per-artefact PostgreSQL DocumentDBs.
package docdb

import (
	"context"
	"log/slog"

	"github.com/JLugagne/capsilo/internal/docdb/app"
	"github.com/JLugagne/capsilo/internal/docdb/domain/repositories/schemarepo"
	"github.com/JLugagne/capsilo/internal/docdb/domain/usecases/docdbuc"
	"github.com/JLugagne/capsilo/internal/docdb/outbound/pgadapter"
	"github.com/JLugagne/capsilo/internal/pkg/config"
	"github.com/JLugagne/capsilo/internal/pkg/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Deps configures the docdb module on the backend pod (with admin provisioning).
type Deps struct {
	Ctx       context.Context
	Pool      *pgxpool.Pool
	AdminPool *pgxpool.Pool
	BaseDSN   string
	MasterKey []byte
	Config    config.DocDBConfig
	Log       *slog.Logger
}

// FrontendDeps configures the docdb module on the restricted frontend pod (NO admin privileges).
type FrontendDeps struct {
	Pool      *pgxpool.Pool
	BaseDSN   string
	MasterKey []byte
	Config    config.DocDBConfig
}

// Module exposes docdb use-case ports to other bounded contexts.
type Module struct {
	app *app.App
}

func (m *Module) SchemaCommands() docdbuc.SchemaCommands     { return m.app }
func (m *Module) DocumentCommands() docdbuc.DocumentCommands { return m.app }
func (m *Module) DocumentQueries() docdbuc.DocumentQueries   { return m.app }

// InstanceStatsQueries serves DocumentDB aggregates to the admin context (backend only).
func (m *Module) InstanceStatsQueries() docdbuc.InstanceStatsQueries { return m.app }

// Migrate applies docdb SQL migrations idempotently.
func Migrate(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	return postgres.Migrate(ctx, pool, pgadapter.Migrations(), "docdb", log)
}

// RotateMasterKey re-encrypts every DocumentDB role password in docdb_schemas from
// oldKey to newKey inside a single PostgreSQL transaction. When dryRun is true, all
// rows are decrypted and verified, then the transaction is rolled back without writing.
func RotateMasterKey(ctx context.Context, pool *pgxpool.Pool, oldKey, newKey []byte, dryRun bool) (int, error) {
	return app.RotateMasterKey(ctx, func(ctx context.Context, fn func(repo schemarepo.SchemaRepository) error) error {
		return pgadapter.WithSchemaTx(ctx, pool, fn)
	}, oldKey, newKey, dryRun)
}

// New wires the full backend docdb module (migrations + admin provisioner + isolated role engine).
func New(d Deps) (*Module, error) {
	if err := Migrate(d.Ctx, d.Pool, d.Log); err != nil {
		return nil, err
	}
	adminPool := d.AdminPool
	if adminPool == nil {
		adminPool = d.Pool
	}
	docEng, err := pgadapter.NewDocumentEngine(d.BaseDSN, d.Config.MaxCachedPools, d.Config.PoolIdleTTL)
	if err != nil {
		return nil, err
	}
	application := app.New(app.Deps{
		Schemas:             pgadapter.NewSchemaRepository(d.Pool),
		Admin:               pgadapter.NewAdminEngine(adminPool),
		Docs:                docEng,
		MasterKey:           d.MasterKey,
		DefaultMaxSizeBytes: d.Config.DefaultMaxSizeBytes,
		HardMaxSizeBytes:    d.Config.HardMaxSizeBytes,
	})
	return &Module{app: application}, nil
}

// NewFrontendModule wires ONLY document operations using per-artefact isolated roles
// (zero admin/DDL credentials on the frontend pod).
func NewFrontendModule(d FrontendDeps) (*Module, error) {
	docEng, err := pgadapter.NewDocumentEngine(d.BaseDSN, d.Config.MaxCachedPools, d.Config.PoolIdleTTL)
	if err != nil {
		return nil, err
	}
	application := app.New(app.Deps{
		Schemas:             pgadapter.NewSchemaRepository(d.Pool),
		Admin:               nil, // Explicitly disabled on frontend pod!
		Docs:                docEng,
		MasterKey:           d.MasterKey,
		DefaultMaxSizeBytes: d.Config.DefaultMaxSizeBytes,
		HardMaxSizeBytes:    d.Config.HardMaxSizeBytes,
	})
	return &Module{app: application}, nil
}
