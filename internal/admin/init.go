// Package admin is the composition root of the administration bounded context
// (backend pod only). Admin routes expose aggregates, instance settings, the public link
// policy and per-user storage quotas (email, display name and usage only); they never
// widen access to content.
package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/JLugagne/capsilo/internal/admin/app"
	"github.com/JLugagne/capsilo/internal/admin/bridge/controladapter"
	"github.com/JLugagne/capsilo/internal/admin/bridge/statsadapter"
	"github.com/JLugagne/capsilo/internal/admin/bridge/templateadapter"
	"github.com/JLugagne/capsilo/internal/admin/domain"
	adminhttp "github.com/JLugagne/capsilo/internal/admin/inbound/http"
	"github.com/JLugagne/capsilo/internal/admin/outbound/pgadapter"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/docdb/domain/usecases/docdbuc"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
	"github.com/JLugagne/capsilo/internal/pkg/buildinfo"
	"github.com/JLugagne/capsilo/internal/pkg/config"
	"github.com/JLugagne/capsilo/internal/pkg/postgres"
	"github.com/gorilla/mux"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Deps struct {
	Ctx    context.Context
	Router *mux.Router
	Pool   *pgxpool.Pool
	// RequireAdmin MUST be the identity module guard (admin cookie sessions only).
	RequireAdmin  func(http.Handler) http.Handler
	UserStats     authuc.InstanceStatsQueries
	ArtefactStats artefactuc.InstanceStatsQueries
	DocDBStats    docdbuc.InstanceStatsQueries
	Templates     artefactuc.TemplateAdmin
	// Instance manages the public link policy and storage quotas; Users lists users
	// (email and display name only) for the quota console.
	Instance artefactuc.InstanceAdmin
	Users    authuc.UserDirectoryAdmin
	// MaxVersionSizeBytes bounds template uploads like artefact versions.
	MaxVersionSizeBytes int64
	// Settings MUST come from config.Config.PublicSettings (allowlist, no secrets).
	Settings []config.Setting
	Log      *slog.Logger
}

type Module struct {
	app *app.App
}

// Migrate applies the admin SQL migrations idempotently.
func Migrate(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	return postgres.Migrate(ctx, pool, pgadapter.Migrations(), "admin", log)
}

// New migrates and mounts the admin API. It fails without the RequireAdmin guard.
func New(d Deps) (*Module, error) {
	if d.RequireAdmin == nil {
		return nil, errors.New("admin: RequireAdmin guard is required")
	}
	if d.UserStats == nil || d.ArtefactStats == nil || d.DocDBStats == nil || d.Templates == nil {
		return nil, errors.New("admin: identity, artefacts and docdb stats queries and the template catalogue are required")
	}
	if d.Instance == nil || d.Users == nil {
		return nil, errors.New("admin: the instance administration and user directory use cases are required")
	}
	if err := Migrate(d.Ctx, d.Pool, d.Log); err != nil {
		return nil, err
	}
	settings := make([]domain.Setting, 0, len(d.Settings))
	for _, s := range d.Settings {
		settings = append(settings, domain.Setting{Section: s.Section, Key: s.Key, Value: s.Value, Env: s.Env})
	}
	application := app.New(app.Deps{
		Audit:     pgadapter.NewAuditRepository(d.Pool),
		Users:     statsadapter.NewUsers(d.UserStats),
		Artefacts: statsadapter.NewArtefacts(d.ArtefactStats),
		DocDBs:    statsadapter.NewDocDBs(d.DocDBStats),
		Templates: templateadapter.New(d.Templates),
		Policy:    controladapter.NewPolicy(d.Instance),
		Quotas:    controladapter.NewQuotas(d.Instance),
		Directory: controladapter.NewDirectory(d.Users),
		Settings:  settings,
		Version:   buildinfo.Version(),
	})
	if d.Router != nil {
		adminhttp.SetupRouter(d.Router.PathPrefix("/api/v1").Subrouter(), d.RequireAdmin, application,
			adminhttp.Config{MaxVersionSizeBytes: d.MaxVersionSizeBytes})
	}
	return &Module{app: application}, nil
}
