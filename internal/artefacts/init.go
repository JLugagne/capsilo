// Package artefacts is the composition root of the artefacts bounded context.
package artefacts

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/bridge/docdbadapter"
	"github.com/JLugagne/capsilo/internal/artefacts/bridge/identityadapter"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/changepub"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/webhookpub"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	httpinbound "github.com/JLugagne/capsilo/internal/artefacts/inbound/http"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/converters"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/events"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/examples"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/exports"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/slugs"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/uploads"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/changebus"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/pgadapter"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/templatefs"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/tsxbuild"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/webhook"
	"github.com/JLugagne/capsilo/internal/docdb/domain/usecases/docdbuc"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
	"github.com/JLugagne/capsilo/internal/pkg/cdnlibs"
	"github.com/JLugagne/capsilo/internal/pkg/config"
	"github.com/JLugagne/capsilo/internal/pkg/postgres"
	"github.com/JLugagne/capsilo/templates"
	"github.com/gorilla/mux"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Deps wires the full artefacts context on the backend pod.
type Deps struct {
	Ctx         context.Context
	Router      *mux.Router
	Pool        *pgxpool.Pool
	RequireUser func(http.Handler) http.Handler
	// OptionalUser guards routes also open to anonymous visitors (slug resolution).
	OptionalUser        func(http.Handler) http.Handler
	AuthQueries         authuc.AuthQueries
	RenderAuthCmds      authuc.RenderAuthCommands
	DocDBSchemas        docdbuc.SchemaCommands
	DocDBCommands       docdbuc.DocumentCommands
	DocDBQueries        docdbuc.DocumentQueries
	FileStoreOverride   filestore.FileStore
	ServerConfig        config.ServerConfig
	ArtefactsConfig     config.ArtefactsConfig
	DocDBConfig         config.DocDBConfig
	NotificationsConfig config.NotificationsConfig
	// ListenDSN overrides the PostgreSQL DSN used by the cross-pod change-event
	// listener (defaults to the pool's own connection string).
	ListenDSN string
	// WebhookSender overrides the SSRF-safe sender (tests only).
	WebhookSender webhookpub.Sender
	Log           *slog.Logger
}

// FrontendDeps wires ONLY read-only file lookup, isolated per-role DocDB queries and
// visitor file storage for the limited-privilege frontend pod.
type FrontendDeps struct {
	Pool            *pgxpool.Pool
	DocDBCommands   docdbuc.DocumentCommands
	DocDBQueries    docdbuc.DocumentQueries
	ArtefactsConfig config.ArtefactsConfig
	DocDBConfig     config.DocDBConfig
}

// Module exposes artefacts use-case ports to MCP and renderer.
type Module struct {
	app          *app.App
	log          *slog.Logger
	changeHub    *events.Hub
	changeSource changepub.Subscriber
}

// RunChangeFeed relays dashboard list-change invalidations from PostgreSQL
// LISTEN/NOTIFY to the authenticated SSE clients connected to this pod. Backend pod
// only (the restricted frontend role has nothing to write and no SSE route).
func (m *Module) RunChangeFeed(ctx context.Context) error {
	if m.changeHub == nil || m.changeSource == nil {
		<-ctx.Done()
		return ctx.Err()
	}
	return m.changeSource.Listen(ctx, m.changeHub.Publish)
}

func (m *Module) FolderCommands() artefactuc.FolderCommands               { return m.app }
func (m *Module) FolderQueries() artefactuc.FolderQueries                 { return m.app }
func (m *Module) ArtefactCommands() artefactuc.ArtefactCommands           { return m.app }
func (m *Module) ArtefactQueries() artefactuc.ArtefactQueries             { return m.app }
func (m *Module) ShareCommands() artefactuc.ShareCommands                 { return m.app }
func (m *Module) ShareQueries() artefactuc.ShareQueries                   { return m.app }
func (m *Module) CommentCommands() artefactuc.CommentCommands             { return m.app }
func (m *Module) CommentQueries() artefactuc.CommentQueries               { return m.app }
func (m *Module) ArtefactDocDBCommands() artefactuc.ArtefactDocDBCommands { return m.app }
func (m *Module) ArtefactDocDBQueries() artefactuc.ArtefactDocDBQueries   { return m.app }
func (m *Module) RenderQueries() artefactuc.RenderQueries                 { return m.app }
func (m *Module) UploadCommands() artefactuc.UploadCommands               { return m.app }
func (m *Module) PreviewCommands() artefactuc.PreviewCommands             { return m.app }
func (m *Module) TemplateCommands() artefactuc.TemplateCommands           { return m.app }
func (m *Module) TemplateQueries() artefactuc.TemplateQueries             { return m.app }

// InstanceStatsQueries serves instance aggregates to the admin context (backend only).
func (m *Module) InstanceStatsQueries() artefactuc.InstanceStatsQueries { return m.app }

// InstanceAdmin manages the public link policy and storage quotas for the admin context
// (backend only).
func (m *Module) InstanceAdmin() artefactuc.InstanceAdmin { return m.app }

// TemplateAdmin manages the template catalogue for the admin context (backend only).
func (m *Module) TemplateAdmin() artefactuc.TemplateAdmin               { return m.app }
func (m *Module) TrashCommands() artefactuc.TrashCommands               { return m.app }
func (m *Module) TrashQueries() artefactuc.TrashQueries                 { return m.app }
func (m *Module) NotificationCommands() artefactuc.NotificationCommands { return m.app }
func (m *Module) NotificationQueries() artefactuc.NotificationQueries   { return m.app }
func (m *Module) EventQueries() artefactuc.EventQueries                 { return m.app }
func (m *Module) ViewQueries() artefactuc.ViewQueries                   { return m.app }
func (m *Module) PageCommands() artefactuc.PageCommands                 { return m.app }
func (m *Module) ProjectQueries() artefactuc.ProjectQueries             { return m.app }
func (m *Module) TemplateUpgrades() artefactuc.TemplateUpgrades         { return m.app }
func (m *Module) VisitorFileCommands() artefactuc.VisitorFileCommands   { return m.app }
func (m *Module) VisitorFileQueries() artefactuc.VisitorFileQueries     { return m.app }

// RunTrashPurger deletes expired trash entries and events past their retention now and
// then every interval until ctx ends. It belongs on the backend pod only: the frontend
// role cannot delete rows.
func (m *Module) RunTrashPurger(ctx context.Context, every time.Duration) error {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		n, err := m.app.PurgeExpiredTrash(ctx)
		if err != nil && m.log != nil {
			m.log.ErrorContext(ctx, "trash purge failed", "error", err, "purged", n)
		} else if n > 0 && m.log != nil {
			m.log.InfoContext(ctx, "trash purged", "purged", n)
		}
		if gone, err := m.app.PurgeExpiredEvents(ctx); err != nil && m.log != nil {
			m.log.ErrorContext(ctx, "event purge failed", "error", err)
		} else if gone > 0 && m.log != nil {
			m.log.InfoContext(ctx, "events purged", "purged", gone)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// RunSearchBackfill indexes, once, the artefacts created before full-text search
// existed. It never fails the pod: errors are logged. Backend pod only.
func (m *Module) RunSearchBackfill(ctx context.Context) error {
	n, err := m.app.BackfillSearchIndex(ctx)
	if m.log == nil {
		return nil
	}
	if err != nil && ctx.Err() == nil {
		m.log.ErrorContext(ctx, "search backfill failed", "error", err, "indexed", n)
	} else if n > 0 {
		m.log.InfoContext(ctx, "search backfill done", "indexed", n)
	}
	return nil
}

// RunTemplateOriginBackfill records, once, the template origin of the examples created
// before template upgrades existed. It never fails the pod: errors are logged. Backend
// pod only; safe on every replica.
func (m *Module) RunTemplateOriginBackfill(ctx context.Context) error {
	n, err := m.app.BackfillExampleTemplateOrigins(ctx)
	if m.log == nil {
		return nil
	}
	if err != nil && ctx.Err() == nil {
		m.log.ErrorContext(ctx, "template origin backfill failed", "error", err, "created", n)
	} else if n > 0 {
		m.log.InfoContext(ctx, "template origin backfill done", "created", n)
	}
	return nil
}

// RunNotificationWorker delivers closed notification batches to webhooks every
// interval, and hourly warns owners about expiring anonymous write access and purges
// old read notifications. It belongs on the backend pod only.
func (m *Module) RunNotificationWorker(ctx context.Context, every time.Duration) error {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	var lastHousekeeping time.Time
	for {
		if _, err := m.app.DeliverWebhooks(ctx); err != nil && m.log != nil {
			m.log.ErrorContext(ctx, "webhook delivery failed", "error", err)
		}
		if time.Since(lastHousekeeping) >= time.Hour {
			lastHousekeeping = time.Now()
			if err := m.app.NotifyExpiringPublicWrites(ctx); err != nil && m.log != nil {
				m.log.ErrorContext(ctx, "public write expiry notices failed", "error", err)
			}
			if err := m.app.PurgeNotifications(ctx); err != nil && m.log != nil {
				m.log.ErrorContext(ctx, "notification purge failed", "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// Migrate applies artefacts SQL migrations idempotently.
func Migrate(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	return postgres.Migrate(ctx, pool, pgadapter.Migrations(), "artefacts", log)
}

func New(d Deps) (*Module, error) {
	if err := Migrate(d.Ctx, d.Pool, d.Log); err != nil {
		return nil, err
	}
	fs := d.FileStoreOverride
	if fs == nil {
		fs = pgadapter.NewFileStore(d.Pool)
	}
	var docBridge *docdbadapter.Adapter
	if d.DocDBSchemas != nil && d.DocDBCommands != nil && d.DocDBQueries != nil {
		docBridge = docdbadapter.New(d.DocDBSchemas, d.DocDBCommands, d.DocDBQueries)
	}
	catalog, err := templatefs.Load(templates.FS)
	if err != nil {
		return nil, err
	}
	sender := d.WebhookSender
	if sender == nil {
		sender = webhook.NewSender()
	}
	tsx, err := newBundler(d.ServerConfig)
	if err != nil {
		return nil, err
	}
	changeHub := events.NewHub()
	var changeSource changepub.Subscriber
	changeDSN := d.ListenDSN
	if changeDSN == "" && d.Pool != nil && d.Pool.Config() != nil && d.Pool.Config().ConnConfig != nil {
		changeDSN = d.Pool.Config().ConnConfig.ConnString()
	}
	if changeDSN != "" {
		changeSource = changebus.NewSubscriber(changeDSN, d.Log)
	}
	application := app.New(app.Deps{
		Templates:       catalog,
		TemplateStore:   pgadapter.NewTemplateRepository(d.Pool),
		Examples:        pgadapter.NewExampleRepository(d.Pool),
		Origins:         pgadapter.NewOriginRepository(d.Pool),
		TemplateOrigins: pgadapter.NewTemplateOriginRepository(d.Pool),
		Folders:         pgadapter.NewFolderRepository(d.Pool),
		Artefacts:       pgadapter.NewArtefactRepository(d.Pool),
		Shares:          pgadapter.NewShareRepository(d.Pool),
		Comments:        pgadapter.NewCommentRepository(d.Pool),
		CRDT:            pgadapter.NewCRDTRepository(d.Pool),
		UploadGrants:    pgadapter.NewUploadGrantRepository(d.Pool),
		Search:          pgadapter.NewSearchRepository(d.Pool),
		Events:          pgadapter.NewEventRepository(d.Pool),
		Views:           pgadapter.NewViewRepository(d.Pool),
		Files:           fs,
		UoW:             pgadapter.NewUnitOfWork(d.Pool),
		Publisher:       pgadapter.NewVersionPublisher(d.Pool),
		ChangePublisher: changebus.NewPublisher(d.Pool),
		Identity:        identityadapter.New(d.AuthQueries, d.RenderAuthCmds),
		DocDB:           docBridge,
		FileLimits: domain.FileLimits{
			MaxFileSizeBytes:    d.ArtefactsConfig.MaxFileSizeBytes,
			MaxVersionSizeBytes: d.ArtefactsConfig.MaxVersionSizeBytes,
		},
		Bundler:               tsx,
		Policy:                pgadapter.NewPolicyRepository(d.Pool),
		Quotas:                pgadapter.NewQuotaRepository(d.Pool),
		DefaultUserQuotaBytes: d.ArtefactsConfig.UserQuotaBytes,
		TrashRetention:        d.ArtefactsConfig.TrashRetention,
		Notifications:         pgadapter.NewNotificationRepository(d.Pool),
		Stats:                 pgadapter.NewStatsRepository(d.Pool),
		Webhooks:              sender,
		WebhookAllowlist:      domain.WebhookAllowlist(d.NotificationsConfig.WebhookHosts),
		AppOrigin:             d.ServerConfig.AppOrigin(),
		VisitorFiles:          pgadapter.NewVisitorFileRepository(d.Pool),
		VisitorFileMaxBytes:   d.ArtefactsConfig.VisitorFileMaxBytes,
		DefaultDataQuotaBytes: d.DocDBConfig.DefaultMaxSizeBytes,
		HardDataQuotaBytes:    d.DocDBConfig.HardMaxSizeBytes,
	})

	if d.Router != nil {
		api := d.Router.PathPrefix("/api/v1").Subrouter()
		httpinbound.SetupRouter(api, application, d.RequireUser, buildURLBuilder(d.ServerConfig))
		events.SetupRouter(api, events.Config{RequireUser: d.RequireUser, Hub: changeHub})
		// Presigned uploads authenticate with the single-use URL token, NOT RequireUser.
		rh, err := d.ServerConfig.RenderHost()
		if err != nil {
			return nil, err
		}
		if d.OptionalUser == nil {
			return nil, errors.New("artefacts: OptionalUser middleware is required")
		}
		slugs.SetupRouter(api, application, slugs.Config{
			RequireUser:      d.RequireUser,
			OptionalUser:     d.OptionalUser,
			TrustedProxyHops: d.ServerConfig.TrustedProxyHops,
			URLBuilder:       buildURLBuilder(d.ServerConfig),
		})
		examples.SetupRouter(api, application, examples.Config{RequireUser: d.RequireUser})
		exports.SetupRouter(api, application, exports.Config{RequireUser: d.RequireUser})
		uploads.SetupRouter(api, application, uploads.Config{
			AppOrigin:           d.ServerConfig.AppOrigin(),
			RenderHost:          rh,
			MaxFileSizeBytes:    d.ArtefactsConfig.MaxFileSizeBytes,
			MaxVersionSizeBytes: d.ArtefactsConfig.MaxVersionSizeBytes,
		})
	}
	return &Module{app: application, log: d.Log, changeHub: changeHub, changeSource: changeSource}, nil
}

// NewRenderOnlyModule wires only read-only artefact file queries + isolated per-role DocDB queries
// for the limited-privilege frontend pod.
func NewRenderOnlyModule(d FrontendDeps) *Module {
	var docBridge *docdbadapter.Adapter
	if d.DocDBCommands != nil && d.DocDBQueries != nil {
		docBridge = docdbadapter.New(nil, d.DocDBCommands, d.DocDBQueries)
	}
	application := app.New(app.Deps{
		Artefacts:             pgadapter.NewArtefactRepository(d.Pool),
		Files:                 pgadapter.NewFileStore(d.Pool),
		CRDT:                  pgadapter.NewCRDTRepository(d.Pool),
		Views:                 pgadapter.NewViewRepository(d.Pool),
		DocDB:                 docBridge,
		VisitorFiles:          pgadapter.NewVisitorFileRepository(d.Pool),
		VisitorFileMaxBytes:   d.ArtefactsConfig.VisitorFileMaxBytes,
		DefaultDataQuotaBytes: d.DocDBConfig.DefaultMaxSizeBytes,
		HardDataQuotaBytes:    d.DocDBConfig.HardMaxSizeBytes,
	})
	return &Module{app: application}
}

func newBundler(cfg config.ServerConfig) (*tsxbuild.Bundler, error) {
	imports := map[string]string{}
	if rh, err := cfg.RenderHost(); err == nil {
		if imports, err = cdnlibs.Imports(rh.CDNOrigin()); err != nil {
			return nil, err
		}
	}
	return tsxbuild.New(imports, tsxbuild.Options{}), nil
}

func buildURLBuilder(cfg config.ServerConfig) converters.RenderURLBuilder {
	return converters.RenderURLBuilder{
		AppOrigin: cfg.AppOrigin(),
	}
}
