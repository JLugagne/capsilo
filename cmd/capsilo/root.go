// Package capsilo defines the Cobra CLI commands for Capsilo.
package capsilo

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/JLugagne/capsilo/internal/admin"
	"github.com/JLugagne/capsilo/internal/artefacts"
	"github.com/JLugagne/capsilo/internal/docdb"
	"github.com/JLugagne/capsilo/internal/identity"
	"github.com/JLugagne/capsilo/internal/mcp"
	"github.com/JLugagne/capsilo/internal/pkg/buildinfo"
	"github.com/JLugagne/capsilo/internal/pkg/config"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
	"github.com/JLugagne/capsilo/internal/pkg/httpserver"
	"github.com/JLugagne/capsilo/internal/pkg/logger"
	"github.com/JLugagne/capsilo/internal/pkg/metrics"
	"github.com/JLugagne/capsilo/internal/pkg/postgres"
	"github.com/JLugagne/capsilo/internal/renderer"
	"github.com/JLugagne/capsilo/web"
	"github.com/spf13/cobra"
	"golang.org/x/sync/errgroup"
)

var cfgPath string

// Execute runs the CLI.
func Execute() {
	artefacts.RunBuildWorkerIfRequested()
	root := newRootCmd()
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:     "capsilo",
		Version: buildinfo.Version(),
		Short:   "Secure self-hosted interactive artefacts platform with MCP, SSO/SAML, and isolated Postgres DocumentDBs",
	}
	root.PersistentFlags().StringVar(&cfgPath, "config", "", "path to YAML configuration file")

	root.AddCommand(newServeBackendCmd())
	root.AddCommand(newServeFrontendCmd())
	root.AddCommand(newServeAllCmd())
	root.AddCommand(newMigrateCmd())
	root.AddCommand(newRotateMasterKeyCmd())
	return root
}

func newServeBackendCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "serve-backend",
		Short: "Run the backend pod (Control Plane API, SSO/SAML, OAuth 2.1, DocDB Admin, and MCP server)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runBackend(cmd.Context())
		},
	}
}

func newServeFrontendCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "serve-frontend",
		Short: "Run the limited-privilege frontend pod (Isolated Renderer, WebSocket reload, /_db proxy, and SPA)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runFrontend(cmd.Context())
		},
	}
}

func newServeAllCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Run all-in-one server (backend + MCP + renderer + SPA) for local development",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runAllInOne(cmd.Context())
		},
	}
}

func newMigrateCmd() *cobra.Command {
	var frontendRole, frontendPassword string
	cmd := &cobra.Command{
		Use:   "migrate",
		Short: "Apply all PostgreSQL migrations and optionally provision the limited-privilege frontend role",
		RunE: func(cmd *cobra.Command, _ []string) error {
			log := logger.New(os.Stdout, slog.LevelInfo)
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

			if err := identity.Migrate(ctx, pool, log); err != nil {
				return err
			}
			if err := docdb.Migrate(ctx, pool, log); err != nil {
				return err
			}
			if err := artefacts.Migrate(ctx, pool, log); err != nil {
				return err
			}
			if err := admin.Migrate(ctx, pool, log); err != nil {
				return err
			}
			resolvedPassword := resolveFrontendPassword(frontendPassword)
			if frontendRole != "" && resolvedPassword != "" {
				if err := postgres.ProvisionFrontendRole(ctx, pool, frontendRole, resolvedPassword); err != nil {
					return err
				}
				log.Info("provisioned least-privilege frontend postgres role", "role", frontendRole)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&frontendRole, "frontend-role", "", "optional PostgreSQL role name to provision for the frontend pod")
	cmd.Flags().StringVar(&frontendPassword, "frontend-password", "", "password for the frontend PostgreSQL role (prefer CAPSILO_POSTGRES__FRONTEND_PASSWORD env var)")
	return cmd
}

func resolveFrontendPassword(flagVal string) string {
	if flagVal != "" {
		return flagVal
	}
	if v := os.Getenv("CAPSILO_POSTGRES__FRONTEND_PASSWORD"); v != "" {
		return v
	}
	return os.Getenv("FRONTEND_PG_PASSWORD")
}

func validateMasterKey(key []byte, devLoginEnabled bool) error {
	if !devLoginEnabled && crypto.IsExampleMasterKey(key) {
		return fmt.Errorf("refusing to start with the example security.master_key while auth.dev_login_enabled is false; generate a unique key with openssl rand -hex 32")
	}
	return nil
}

func validateFrontendDSN(adminDSN, frontendDSN string) error {
	f := strings.TrimSpace(frontendDSN)
	if f == "" {
		return fmt.Errorf("serve-frontend requires postgres.frontend_dsn (CAPSILO_POSTGRES__FRONTEND_DSN) pointing to a restricted PostgreSQL role")
	}
	if a := strings.TrimSpace(adminDSN); a != "" && f == a {
		return fmt.Errorf("serve-frontend refuses postgres.frontend_dsn identical to privileged postgres.dsn")
	}
	return nil
}

func runBackend(parentCtx context.Context) error {
	ctx, stop := signal.NotifyContext(parentCtx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log := logger.New(os.Stdout, slog.LevelInfo)
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	if cfg.Auth.DevLoginEnabled && cfg.Server.AppScheme == "https" {
		log.Warn("SECURITY WARNING: auth.dev_login_enabled is true on an HTTPS deployment; disable CAPSILO_AUTH__DEV_LOGIN_ENABLED in production")
	}
	masterKey, err := crypto.ParseMasterKey(cfg.Security.MasterKey)
	if err != nil {
		return fmt.Errorf("invalid security.master_key: %w", err)
	}
	if err := validateMasterKey(masterKey, cfg.Auth.DevLoginEnabled); err != nil {
		return err
	}

	pool, err := postgres.Connect(ctx, postgres.PoolConfig{
		DSN: cfg.Postgres.DSN, MaxConns: cfg.Postgres.MaxConns, MinConns: cfg.Postgres.MinConns,
	})
	if err != nil {
		return err
	}
	defer pool.Close()

	adminPool := pool
	if cfg.DocDB.AdminDSN != "" && cfg.DocDB.AdminDSN != cfg.Postgres.DSN {
		adminPool, err = postgres.Connect(ctx, postgres.PoolConfig{DSN: cfg.DocDB.AdminDSN, MaxConns: 5})
		if err != nil {
			return err
		}
		defer adminPool.Close()
	}

	metricsReg := metrics.NewRegistry(buildinfo.Version())
	postgres.RegisterPoolMetrics(metricsReg, "backend", pool)
	if adminPool != pool {
		postgres.RegisterPoolMetrics(metricsReg, "docdb_admin", adminPool)
	}

	srv := httpserver.New(httpserver.Options{
		Addr:         cfg.Server.Addr,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
		Log:          log,
		Metrics:      metricsReg,
		ReadyCheck:   func(c context.Context) error { return pool.Ping(c) },
	})

	renderHost, err := cfg.Server.RenderHost()
	if err != nil {
		return err
	}
	idMod, err := identity.New(identity.Deps{
		Ctx:              ctx,
		Router:           srv.Router(),
		Pool:             pool,
		AuthConfig:       cfg.Auth,
		AppOrigin:        cfg.Server.AppOrigin(),
		RenderHost:       renderHost,
		CookieSecure:     cfg.Server.CookieSecure,
		TrustedProxyHops: cfg.Server.TrustedProxyHops,
		MasterKey:        masterKey,
		Log:              log,
	})
	if err != nil {
		return err
	}

	docMod, err := docdb.New(docdb.Deps{
		Ctx:       ctx,
		Pool:      pool,
		AdminPool: adminPool,
		BaseDSN:   cfg.Postgres.DSN,
		MasterKey: masterKey,
		Config:    cfg.DocDB,
		Log:       log,
	})
	if err != nil {
		return err
	}

	artMod, err := artefacts.New(artefacts.Deps{
		Ctx:                 ctx,
		Router:              srv.Router(),
		Pool:                pool,
		RequireUser:         idMod.RequireUser,
		OptionalUser:        idMod.OptionalUser,
		AuthQueries:         idMod.AuthQueries(),
		RenderAuthCmds:      idMod.RenderAuthCommands(),
		DocDBSchemas:        docMod.SchemaCommands(),
		DocDBCommands:       docMod.DocumentCommands(),
		DocDBQueries:        docMod.DocumentQueries(),
		ServerConfig:        cfg.Server,
		ArtefactsConfig:     cfg.Artefacts,
		DocDBConfig:         cfg.DocDB,
		NotificationsConfig: cfg.Notifications,
		ListenDSN:           cfg.Postgres.DSN,
		Log:                 log,
	})
	if err != nil {
		return err
	}

	// Security invariant: MCP server is ALWAYS co-located on the backend pod.
	if _, err := mcp.New(mcp.Deps{
		Router:           srv.Router(),
		RequireBearer:    idMod.RequireBearer,
		FolderCmds:       artMod.FolderCommands(),
		FolderQrys:       artMod.FolderQueries(),
		ArtefactCmds:     artMod.ArtefactCommands(),
		ArtefactQrys:     artMod.ArtefactQueries(),
		ShareCmds:        artMod.ShareCommands(),
		ShareQrys:        artMod.ShareQueries(),
		CommentCmds:      artMod.CommentCommands(),
		CommentQrys:      artMod.CommentQueries(),
		NotifyCmds:       artMod.NotificationCommands(),
		NotifyQrys:       artMod.NotificationQueries(),
		DocDBCmds:        artMod.ArtefactDocDBCommands(),
		DocDBQrys:        artMod.ArtefactDocDBQueries(),
		UploadCmds:       artMod.UploadCommands(),
		PreviewCmds:      artMod.PreviewCommands(),
		TrashCmds:        artMod.TrashCommands(),
		TrashQrys:        artMod.TrashQueries(),
		TemplateCmds:     artMod.TemplateCommands(),
		TemplateQrys:     artMod.TemplateQueries(),
		PageCmds:         artMod.PageCommands(),
		ProjectQrys:      artMod.ProjectQueries(),
		TemplateUpgrades: artMod.TemplateUpgrades(),
		VisitorFileCmds:  artMod.VisitorFileCommands(),
		VisitorFileQrys:  artMod.VisitorFileQueries(),
		ServerConfig:     cfg.Server,
		ArtefactsConfig:  cfg.Artefacts,
		DocDBConfig:      cfg.DocDB,
	}); err != nil {
		return err
	}

	if _, err := admin.New(admin.Deps{
		Ctx: ctx, Router: srv.Router(), Pool: pool, RequireAdmin: idMod.RequireAdmin,
		UserStats: idMod.InstanceStatsQueries(), ArtefactStats: artMod.InstanceStatsQueries(),
		DocDBStats: docMod.InstanceStatsQueries(), Settings: cfg.PublicSettings(), Log: log,
		Templates: artMod.TemplateAdmin(), MaxVersionSizeBytes: cfg.Artefacts.MaxVersionSizeBytes,
		Instance: artMod.InstanceAdmin(), Users: idMod.UserDirectory(),
	}); err != nil {
		return err
	}

	log.Info("starting backend+MCP pod", "addr", cfg.Server.Addr)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error { return artMod.RunChangeFeed(gctx) })
	g.Go(func() error { return artMod.RunSearchBackfill(gctx) })
	g.Go(func() error { return artMod.RunTemplateOriginBackfill(gctx) })
	g.Go(func() error { return artMod.RunTrashPurger(gctx, time.Hour) })
	g.Go(func() error { return idMod.RunSecurityEventPurger(gctx, time.Hour, log) })
	g.Go(func() error { return artMod.RunNotificationWorker(gctx, 15*time.Second) })
	if cfg.Server.MetricsAddr != "" {
		g.Go(func() error { return httpserver.RunMetricsServer(gctx, cfg.Server.MetricsAddr, metricsReg, log) })
	}
	g.Go(func() error { return srv.Run(gctx) })
	return g.Wait()
}

func runFrontend(parentCtx context.Context) error {
	ctx, stop := signal.NotifyContext(parentCtx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log := logger.New(os.Stdout, slog.LevelInfo)
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	if cfg.Auth.DevLoginEnabled && cfg.Server.AppScheme == "https" {
		log.Warn("SECURITY WARNING: auth.dev_login_enabled is true on an HTTPS deployment; disable CAPSILO_AUTH__DEV_LOGIN_ENABLED in production")
	}
	masterKey, err := crypto.ParseMasterKey(cfg.Security.MasterKey)
	if err != nil {
		return fmt.Errorf("invalid security.master_key: %w", err)
	}
	if err := validateMasterKey(masterKey, cfg.Auth.DevLoginEnabled); err != nil {
		return err
	}

	// Frontend pod connects ONLY with the restricted frontend_dsn (least-privilege PG user).
	if err := validateFrontendDSN(cfg.Postgres.DSN, cfg.Postgres.FrontendDSN); err != nil {
		return err
	}
	pool, err := postgres.Connect(ctx, postgres.PoolConfig{
		DSN: cfg.Postgres.FrontendDSN, MaxConns: cfg.Postgres.MaxConns, MinConns: cfg.Postgres.MinConns,
	})
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := postgres.VerifyFrontendRoleLeastPrivilege(ctx, pool); err != nil {
		return err
	}

	idMod := identity.NewRenderOnlyModule(pool, cfg.Auth.RenderTokenTTL)
	docMod, err := docdb.NewFrontendModule(docdb.FrontendDeps{
		Pool:      pool,
		BaseDSN:   cfg.Postgres.FrontendDSN,
		MasterKey: masterKey,
		Config:    cfg.DocDB,
	})
	if err != nil {
		return err
	}
	artMod := artefacts.NewRenderOnlyModule(artefacts.FrontendDeps{
		Pool:            pool,
		DocDBCommands:   docMod.DocumentCommands(),
		DocDBQueries:    docMod.DocumentQueries(),
		ArtefactsConfig: cfg.Artefacts,
		DocDBConfig:     cfg.DocDB,
	})
	rendMod, err := renderer.New(renderer.Deps{
		RenderAuthCmds:      idMod.RenderAuthCommands(),
		RenderAuthQrys:      idMod.RenderAuthQueries(),
		ArtefactRender:      artMod.RenderQueries(),
		ListenDSN:           cfg.Postgres.FrontendDSN,
		ServerConfig:        cfg.Server,
		RendererConfig:      cfg.Renderer,
		RuntimeConfig:       cfg.Runtime,
		VisitorFileMaxBytes: cfg.Artefacts.VisitorFileMaxBytes,
		MasterKey:           masterKey,
		Log:                 log,
	})
	if err != nil {
		return fmt.Errorf("renderer: %w", err)
	}
	defer rendMod.Close()

	metricsReg := metrics.NewRegistry(buildinfo.Version())
	postgres.RegisterPoolMetrics(metricsReg, "frontend", pool)

	srv := httpserver.New(httpserver.Options{
		Addr:         cfg.Server.Addr,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
		Log:          log,
		Metrics:      metricsReg,
		ReadyCheck:   func(c context.Context) error { return pool.Ping(c) },
	})

	// Optional backend proxy for single-ingress deployments (Docker Compose);
	// MCP (/mcp) is NEVER proxied unless explicitly routed directly to the backend Service.
	if cfg.Server.BackendProxyURL != "" {
		target, err := url.Parse(cfg.Server.BackendProxyURL)
		if err != nil {
			return fmt.Errorf("invalid server.backend_proxy_url: %w", err)
		}
		proxy := &httputil.ReverseProxy{
			Rewrite: func(pr *httputil.ProxyRequest) {
				pr.SetURL(target)
				pr.Out.Host = pr.In.Host
				// Preserve incoming X-Forwarded-For without adding an extra internal hop
				// so backend and frontend observe the exact same trusted_proxy_hops depth.
				if xff := pr.In.Header.Values("X-Forwarded-For"); len(xff) > 0 {
					pr.Out.Header["X-Forwarded-For"] = append([]string(nil), xff...)
				}
			},
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				ResponseHeaderTimeout: cfg.Server.WriteTimeout,
				IdleConnTimeout:       cfg.Server.IdleTimeout,
			},
			ErrorHandler: func(w http.ResponseWriter, r *http.Request, proxyErr error) {
				log.ErrorContext(r.Context(), "frontend backend proxy error", "error", proxyErr)
				http.Error(w, "bad gateway", http.StatusBadGateway)
			},
		}
		srv.Router().PathPrefix("/api/").Handler(proxy)
		srv.Router().PathPrefix("/auth/").Handler(proxy)
		srv.Router().PathPrefix("/oauth/").Handler(proxy)
		srv.Router().PathPrefix("/.well-known/").Handler(proxy)
	}
	renderHost, err := cfg.Server.RenderHost()
	if err != nil {
		return err
	}
	srv.Router().PathPrefix("/").Handler(web.Handler(web.Options{ArtefactFrameSrc: renderHost.WildcardSource()}))

	// Artefact hosts (<uuid>.<artefact domain>) and app-host /_r/* render APIs go to the renderer.
	wrapped := rendMod.WrapRouter(srv.Handler())
	httpSrv := &http.Server{
		Addr:              cfg.Server.Addr,
		Handler:           wrapped,
		ReadHeaderTimeout: cfg.Server.ReadTimeout,
		ReadTimeout:       cfg.Server.ReadTimeout,
		WriteTimeout:      cfg.Server.WriteTimeout,
		IdleTimeout:       cfg.Server.IdleTimeout,
	}

	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error { return rendMod.RunEventListener(gctx) })
	g.Go(func() error { return rendMod.RunPresenceHeartbeat(gctx) })
	if cfg.Server.MetricsAddr != "" {
		g.Go(func() error { return httpserver.RunMetricsServer(gctx, cfg.Server.MetricsAddr, metricsReg, log) })
	}
	g.Go(func() error {
		log.Info("starting restricted frontend+renderer pod", "addr", cfg.Server.Addr)
		errCh := make(chan error, 1)
		go func() {
			if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				errCh <- err
			}
			close(errCh)
		}()
		select {
		case err := <-errCh:
			return err
		case <-gctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			return httpSrv.Shutdown(shutdownCtx)
		}
	})
	return g.Wait()
}

func runAllInOne(parentCtx context.Context) error {
	ctx, stop := signal.NotifyContext(parentCtx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log := logger.New(os.Stdout, slog.LevelInfo)
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	if cfg.Auth.DevLoginEnabled && cfg.Server.AppScheme == "https" {
		log.Warn("SECURITY WARNING: auth.dev_login_enabled is true on an HTTPS deployment; disable CAPSILO_AUTH__DEV_LOGIN_ENABLED in production")
	}
	masterKey, err := crypto.ParseMasterKey(cfg.Security.MasterKey)
	if err != nil {
		return fmt.Errorf("invalid security.master_key: %w", err)
	}
	if err := validateMasterKey(masterKey, cfg.Auth.DevLoginEnabled); err != nil {
		return err
	}

	pool, err := postgres.Connect(ctx, postgres.PoolConfig{
		DSN: cfg.Postgres.DSN, MaxConns: cfg.Postgres.MaxConns, MinConns: cfg.Postgres.MinConns,
	})
	if err != nil {
		return err
	}
	defer pool.Close()

	metricsReg := metrics.NewRegistry(buildinfo.Version())
	postgres.RegisterPoolMetrics(metricsReg, "all_in_one", pool)

	srv := httpserver.New(httpserver.Options{
		Addr:         cfg.Server.Addr,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
		Log:          log,
		Metrics:      metricsReg,
		ReadyCheck:   func(c context.Context) error { return pool.Ping(c) },
	})

	renderHost, err := cfg.Server.RenderHost()
	if err != nil {
		return err
	}
	idMod, err := identity.New(identity.Deps{
		Ctx:              ctx,
		Router:           srv.Router(),
		Pool:             pool,
		AuthConfig:       cfg.Auth,
		AppOrigin:        cfg.Server.AppOrigin(),
		RenderHost:       renderHost,
		CookieSecure:     cfg.Server.CookieSecure,
		TrustedProxyHops: cfg.Server.TrustedProxyHops,
		MasterKey:        masterKey,
		Log:              log,
	})
	if err != nil {
		return err
	}
	docMod, err := docdb.New(docdb.Deps{
		Ctx: ctx, Pool: pool, AdminPool: pool, BaseDSN: cfg.Postgres.DSN,
		MasterKey: masterKey, Config: cfg.DocDB, Log: log,
	})
	if err != nil {
		return err
	}
	artMod, err := artefacts.New(artefacts.Deps{
		Ctx: ctx, Router: srv.Router(), Pool: pool, RequireUser: idMod.RequireUser, OptionalUser: idMod.OptionalUser,
		AuthQueries: idMod.AuthQueries(), RenderAuthCmds: idMod.RenderAuthCommands(),
		DocDBSchemas: docMod.SchemaCommands(), DocDBCommands: docMod.DocumentCommands(), DocDBQueries: docMod.DocumentQueries(),
		ServerConfig: cfg.Server, ArtefactsConfig: cfg.Artefacts, DocDBConfig: cfg.DocDB, NotificationsConfig: cfg.Notifications,
		ListenDSN: cfg.Postgres.DSN, Log: log,
	})
	if err != nil {
		return err
	}
	if _, err := mcp.New(mcp.Deps{
		Router: srv.Router(), RequireBearer: idMod.RequireBearer,
		FolderCmds: artMod.FolderCommands(), FolderQrys: artMod.FolderQueries(),
		ArtefactCmds: artMod.ArtefactCommands(), ArtefactQrys: artMod.ArtefactQueries(),
		ShareCmds: artMod.ShareCommands(), ShareQrys: artMod.ShareQueries(),
		CommentCmds: artMod.CommentCommands(), CommentQrys: artMod.CommentQueries(),
		NotifyCmds: artMod.NotificationCommands(), NotifyQrys: artMod.NotificationQueries(),
		DocDBCmds: artMod.ArtefactDocDBCommands(), DocDBQrys: artMod.ArtefactDocDBQueries(),
		UploadCmds:       artMod.UploadCommands(),
		PreviewCmds:      artMod.PreviewCommands(),
		TrashCmds:        artMod.TrashCommands(),
		TrashQrys:        artMod.TrashQueries(),
		PageCmds:         artMod.PageCommands(),
		ProjectQrys:      artMod.ProjectQueries(),
		TemplateUpgrades: artMod.TemplateUpgrades(),
		VisitorFileCmds:  artMod.VisitorFileCommands(),
		VisitorFileQrys:  artMod.VisitorFileQueries(),
		TemplateCmds:     artMod.TemplateCommands(),
		TemplateQrys:     artMod.TemplateQueries(),
		ServerConfig:     cfg.Server, ArtefactsConfig: cfg.Artefacts, DocDBConfig: cfg.DocDB,
	}); err != nil {
		return err
	}
	if _, err := admin.New(admin.Deps{
		Ctx: ctx, Router: srv.Router(), Pool: pool, RequireAdmin: idMod.RequireAdmin,
		UserStats: idMod.InstanceStatsQueries(), ArtefactStats: artMod.InstanceStatsQueries(),
		DocDBStats: docMod.InstanceStatsQueries(), Settings: cfg.PublicSettings(), Log: log,
		Templates: artMod.TemplateAdmin(), MaxVersionSizeBytes: cfg.Artefacts.MaxVersionSizeBytes,
		Instance: artMod.InstanceAdmin(), Users: idMod.UserDirectory(),
	}); err != nil {
		return err
	}
	srv.Router().PathPrefix("/").Handler(web.Handler(web.Options{ArtefactFrameSrc: renderHost.WildcardSource()}))

	rendMod, err := renderer.New(renderer.Deps{
		RenderAuthCmds:      idMod.RenderAuthCommands(),
		RenderAuthQrys:      idMod.RenderAuthQueries(),
		ArtefactRender:      artMod.RenderQueries(),
		ListenDSN:           cfg.Postgres.DSN,
		ServerConfig:        cfg.Server,
		RendererConfig:      cfg.Renderer,
		RuntimeConfig:       cfg.Runtime,
		VisitorFileMaxBytes: cfg.Artefacts.VisitorFileMaxBytes,
		MasterKey:           masterKey,
		Log:                 log,
	})
	if err != nil {
		return fmt.Errorf("renderer: %w", err)
	}
	defer rendMod.Close()

	httpSrv := &http.Server{
		Addr:              cfg.Server.Addr,
		Handler:           rendMod.WrapRouter(srv.Handler()),
		ReadHeaderTimeout: cfg.Server.ReadTimeout,
		ReadTimeout:       cfg.Server.ReadTimeout,
		WriteTimeout:      cfg.Server.WriteTimeout,
		IdleTimeout:       cfg.Server.IdleTimeout,
	}

	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error { return rendMod.RunEventListener(gctx) })
	g.Go(func() error { return rendMod.RunPresenceHeartbeat(gctx) })
	g.Go(func() error { return artMod.RunChangeFeed(gctx) })
	g.Go(func() error { return artMod.RunSearchBackfill(gctx) })
	g.Go(func() error { return artMod.RunTemplateOriginBackfill(gctx) })
	g.Go(func() error { return artMod.RunTrashPurger(gctx, time.Hour) })
	g.Go(func() error { return idMod.RunSecurityEventPurger(gctx, time.Hour, log) })
	g.Go(func() error { return artMod.RunNotificationWorker(gctx, 15*time.Second) })
	if cfg.Server.MetricsAddr != "" {
		g.Go(func() error { return httpserver.RunMetricsServer(gctx, cfg.Server.MetricsAddr, metricsReg, log) })
	}
	g.Go(func() error {
		log.Info("starting all-in-one dev server", "addr", cfg.Server.Addr)
		errCh := make(chan error, 1)
		go func() {
			if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				errCh <- err
			}
			close(errCh)
		}()
		select {
		case err := <-errCh:
			return err
		case <-gctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			return httpSrv.Shutdown(shutdownCtx)
		}
	})
	return g.Wait()
}
