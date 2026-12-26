// Package renderer is the composition root for isolated artefact rendering,
// WebSocket live-reload, and per-artefact /_db proxying.
package renderer

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
	"github.com/JLugagne/capsilo/internal/pkg/config"
	"github.com/JLugagne/capsilo/internal/renderer/app"
	"github.com/JLugagne/capsilo/internal/renderer/bridge/artefactadapter"
	"github.com/JLugagne/capsilo/internal/renderer/bridge/identityadapter"
	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/eventbus"
	renderhttp "github.com/JLugagne/capsilo/internal/renderer/inbound/http"
	"github.com/JLugagne/capsilo/internal/renderer/outbound/pglistener"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Deps struct {
	RenderAuthCmds authuc.RenderAuthCommands
	RenderAuthQrys authuc.RenderAuthQueries
	ArtefactRender artefactuc.RenderQueries
	ListenDSN      string
	ServerConfig   config.ServerConfig
	RendererConfig config.RendererConfig
	RuntimeConfig  config.RuntimeConfig
	// VisitorFileMaxBytes is artefacts.visitor_file_max_bytes, enforced before the body is read.
	VisitorFileMaxBytes int64
	// MasterKey is security.master_key (32 bytes); the unlock cookies of public link
	// passwords are signed with a key derived from it. Nil turns those cookies off.
	MasterKey []byte
	Log       *slog.Logger
}

type Module struct {
	handler    *renderhttp.Handler
	hub        *renderhttp.Hub
	subscriber eventbus.Subscriber
	pubPool    *pgxpool.Pool
	asyncPub   *pglistener.AsyncPublisher
}

func New(d Deps) (*Module, error) {
	renderHost, err := d.ServerConfig.RenderHost()
	if err != nil {
		return nil, err
	}
	application := app.New(app.Deps{
		Identity:  identityadapter.New(d.RenderAuthCmds, d.RenderAuthQrys),
		Artefacts: artefactadapter.New(d.ArtefactRender),
		Unlock:    domain.NewUnlockKeys(d.MasterKey),
	})
	hub := renderhttp.NewHub()
	var (
		pubPool  *pgxpool.Pool
		asyncPub *pglistener.AsyncPublisher
	)
	if d.ListenDSN != "" {
		poolCfg, err := pgxpool.ParseConfig(d.ListenDSN)
		if err != nil {
			return nil, err
		}
		poolCfg.MaxConns = 4
		pool, err := pgxpool.NewWithConfig(context.Background(), poolCfg)
		if err != nil {
			return nil, err
		}
		pubPool = pool
		asyncPub = pglistener.NewAsyncPublisher(pglistener.NewPublisher(pool), 0)
		hub.WithPublisher(asyncPub)
	}
	handler := renderhttp.NewHandler(application, hub, renderhttp.Config{
		AppOrigin:           d.ServerConfig.AppOrigin(),
		CookieSecure:        d.ServerConfig.CookieSecure,
		RenderHost:          renderHost,
		TrustedProxyHops:    d.ServerConfig.TrustedProxyHops,
		VisitorFileMaxBytes: d.VisitorFileMaxBytes,
		ExtraLibs:           openExtraLibs(d.RuntimeConfig.ExtraLibsDir, d.Log),
		ExtraCSP: domain.ExtraCSP{
			ScriptSrc:  d.RendererConfig.CSPExtraScriptSrc,
			StyleSrc:   d.RendererConfig.CSPExtraStyleSrc,
			ImgSrc:     d.RendererConfig.CSPExtraImgSrc,
			ConnectSrc: d.RendererConfig.CSPExtraConnectSrc,
			FontSrc:    d.RendererConfig.CSPExtraFontSrc,
		},
	})
	var sub eventbus.Subscriber
	if d.ListenDSN != "" {
		sub = pglistener.New(d.ListenDSN, d.Log)
	}
	return &Module{handler: handler, hub: hub, subscriber: sub, pubPool: pubPool, asyncPub: asyncPub}, nil
}

// Close stops the presence publisher worker and closes its PostgreSQL pool.
func (m *Module) Close() {
	if m.asyncPub != nil {
		m.asyncPub.Close()
	}
	if m.pubPool != nil {
		m.pubPool.Close()
	}
}

func openExtraLibs(dir string, log *slog.Logger) fs.FS {
	if dir == "" {
		return nil
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		if log != nil {
			log.Warn("runtime.extra_libs_dir is not readable: heavy libraries are not available", "dir", dir, "error", err)
		}
		return nil
	}
	return root.FS()
}

// Handler returns the sandboxed renderer HTTP handler.
func (m *Module) Handler() *renderhttp.Handler { return m.handler }

// WrapRouter dispatches every request addressed to the artefact domain, and the app-host
// /_r/* Host-Shell render APIs, to the renderer; everything else (dashboard, /a/<uuid>,
// /edit/a/<uuid>, SPA assets) goes to fallback. Artefact hosts never reach the SPA.
func (m *Module) WrapRouter(fallback http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if m.handler.MatchesRequest(r) {
			m.handler.ServeHTTP(w, r)
			return
		}
		fallback.ServeHTTP(w, r)
	})
}

// RunEventListener blocks listening to PostgreSQL LISTEN/NOTIFY and relays version
// updates, DocumentDB changes, presence and shared document updates to the connected WebSocket clients of this replica.
func (m *Module) RunEventListener(ctx context.Context) error {
	if m.subscriber == nil {
		<-ctx.Done()
		return ctx.Err()
	}
	return m.subscriber.Listen(ctx, eventbus.Handlers{
		Version: func(evt eventbus.VersionEvent) {
			m.hub.BroadcastVersion(evt.ArtefactID, evt.VersionNum)
		},
		DocChange: func(evt eventbus.DocChange) {
			cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			m.handler.BroadcastDocChange(cctx, evt)
		},
		Presence: m.hub.OnRemotePresence,
		CRDT: func(evt eventbus.CRDTEvent) {
			cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			m.handler.BroadcastCRDT(cctx, evt)
		},
	})
}

// RunPresenceHeartbeat periodically announces the peers connected to this replica so
// that clients expire the peers of replicas that died without saying goodbye.
func (m *Module) RunPresenceHeartbeat(ctx context.Context) error {
	t := time.NewTicker(domain.PresenceHeartbeat)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			m.hub.Heartbeat()
		}
	}
}
