package e2eapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/admin"
	"github.com/JLugagne/capsilo/internal/artefacts"
	"github.com/JLugagne/capsilo/internal/docdb"
	"github.com/JLugagne/capsilo/internal/identity"
	"github.com/JLugagne/capsilo/internal/mcp"
	"github.com/JLugagne/capsilo/internal/pkg/config"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
	"github.com/JLugagne/capsilo/internal/pkg/httpserver"
	"github.com/JLugagne/capsilo/internal/pkg/postgres"
	"github.com/JLugagne/capsilo/internal/renderer"
	artv1 "github.com/JLugagne/capsilo/pkg/artefacts/http/v1"
	idv1 "github.com/JLugagne/capsilo/pkg/identity/http/v1"
	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testEnv struct {
	backendURL   string
	frontendURL  string
	frontendPool *pgxpool.Pool
	adminPool    *pgxpool.Pool
	cancel       context.CancelFunc
}

func startEnv(t *testing.T) *testEnv {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping e2e postgres test in -short mode")
	}
	ctx, cancel := context.WithCancel(context.Background())

	baseDSN := getSharedPostgres(t)

	dbName := fmt.Sprintf("test_%d", sharedDBSeq.Add(1))
	dbIdent := pgx.Identifier{dbName}.Sanitize()

	maintConn, err := pgx.Connect(ctx, baseDSN)
	require.NoError(t, err)
	_, err = maintConn.Exec(ctx, "CREATE DATABASE "+dbIdent)
	require.NoError(t, err)
	require.NoError(t, maintConn.Close(ctx))

	// Register drop FIRST (t.Cleanup runs LIFO) so pools and listeners close first.
	t.Cleanup(func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer dropCancel()
		conn, cerr := pgx.Connect(dropCtx, baseDSN)
		if cerr != nil {
			return
		}
		defer func() { _ = conn.Close(dropCtx) }()
		_, _ = conn.Exec(dropCtx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`, dbName)
		_, _ = conn.Exec(dropCtx, "DROP DATABASE IF EXISTS "+dbIdent)
	})
	t.Cleanup(cancel)

	parsedDSN, err := url.Parse(baseDSN)
	require.NoError(t, err)
	parsedDSN.Path = "/" + dbName
	dsn := parsedDSN.String()

	adminPool, err := postgres.Connect(ctx, postgres.PoolConfig{DSN: dsn, MaxConns: 10})
	require.NoError(t, err)
	t.Cleanup(adminPool.Close)

	key, err := crypto.ParseMasterKey("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	require.NoError(t, err)

	// --- 1. Backend + MCP Pod ---
	backendSrv := httpserver.New(httpserver.Options{})
	var backendHTTP *httptest.Server

	serverCfg := config.ServerConfig{
		AppHost:          "app.localhost",
		AppScheme:        "http",
		ArtefactHost:     "usercontent.localhost:8080",
		CookieSecure:     false,
		TrustedProxyHops: 1,
	}
	authCfg := config.AuthConfig{
		DevLoginEnabled: true,
		AdminGroups:     []string{"oa-admins"},
		SessionTTL:      time.Hour,
		TicketTTL:       30 * time.Second,
		RenderTokenTTL:  time.Hour,
		OAuthAccessTTL:  time.Hour,
	}
	docCfg := config.DocDBConfig{
		DefaultMaxSizeBytes: 512 << 10,
		HardMaxSizeBytes:    2 << 20,
		MaxCachedPools:      16,
		PoolIdleTTL:         time.Minute,
	}
	artCfg := config.ArtefactsConfig{
		MaxFileSizeBytes:    1 << 20,
		MaxVersionSizeBytes: 4 << 20,
		TrashRetention:      30 * 24 * time.Hour,
		VisitorFileMaxBytes: 256 << 10,
	}

	// Run migrations twice to verify idempotency.
	require.NoError(t, identity.Migrate(ctx, adminPool, nil))
	require.NoError(t, identity.Migrate(ctx, adminPool, nil))
	require.NoError(t, docdb.Migrate(ctx, adminPool, nil))
	require.NoError(t, artefacts.Migrate(ctx, adminPool, nil))

	// Provision least-privilege PostgreSQL role for the separate frontend pod!
	const feRole = "capsilo_renderer"
	const fePass = "fe_secret_pass_12345"
	require.NoError(t, postgres.ProvisionFrontendRole(ctx, adminPool, feRole, fePass))

	feCfg, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	feCfg.ConnConfig.User = feRole
	feCfg.ConnConfig.Password = fePass
	frontendPool, err := pgxpool.NewWithConfig(ctx, feCfg)
	require.NoError(t, err)
	t.Cleanup(frontendPool.Close)

	feDSN := fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable",
		feRole, fePass, feCfg.ConnConfig.Host, feCfg.ConnConfig.Port, feCfg.ConnConfig.Database)

	renderHost, err := serverCfg.RenderHost()
	require.NoError(t, err)

	idMod, err := identity.New(identity.Deps{
		Ctx: ctx, Router: backendSrv.Router(), Pool: adminPool, AuthConfig: authCfg,
		AppOrigin: serverCfg.AppOrigin(), RenderHost: renderHost, CookieSecure: false,
	})
	require.NoError(t, err)

	docMod, err := docdb.New(docdb.Deps{
		Ctx: ctx, Pool: adminPool, AdminPool: adminPool, BaseDSN: dsn, MasterKey: key, Config: docCfg,
	})
	require.NoError(t, err)

	artMod, err := artefacts.New(artefacts.Deps{
		Ctx: ctx, Router: backendSrv.Router(), Pool: adminPool, RequireUser: idMod.RequireUser, OptionalUser: idMod.OptionalUser,
		AuthQueries: idMod.AuthQueries(), RenderAuthCmds: idMod.RenderAuthCommands(),
		DocDBSchemas: docMod.SchemaCommands(), DocDBCommands: docMod.DocumentCommands(), DocDBQueries: docMod.DocumentQueries(),
		ServerConfig: serverCfg, ArtefactsConfig: artCfg, DocDBConfig: docCfg,
		NotificationsConfig: config.NotificationsConfig{WebhookHosts: []string{"hooks.slack.com"}},
		WebhookSender:       refusingSender{},
	})
	require.NoError(t, err)

	_, err = mcp.New(mcp.Deps{
		Router: backendSrv.Router(), RequireBearer: idMod.RequireBearer,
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
		TemplateCmds:     artMod.TemplateCommands(),
		TemplateQrys:     artMod.TemplateQueries(),
		PageCmds:         artMod.PageCommands(),
		ProjectQrys:      artMod.ProjectQueries(),
		TemplateUpgrades: artMod.TemplateUpgrades(),
		VisitorFileCmds:  artMod.VisitorFileCommands(),
		VisitorFileQrys:  artMod.VisitorFileQueries(),
		ServerConfig:     serverCfg, ArtefactsConfig: artCfg, DocDBConfig: docCfg,
	})
	require.NoError(t, err)

	_, err = admin.New(admin.Deps{
		Ctx: ctx, Router: backendSrv.Router(), Pool: adminPool, RequireAdmin: idMod.RequireAdmin,
		UserStats: idMod.InstanceStatsQueries(), ArtefactStats: artMod.InstanceStatsQueries(), DocDBStats: docMod.InstanceStatsQueries(),
		Settings:  config.Config{Server: serverCfg, Auth: authCfg, DocDB: docCfg, Artefacts: artCfg}.PublicSettings(),
		Templates: artMod.TemplateAdmin(), MaxVersionSizeBytes: artCfg.MaxVersionSizeBytes,
		Instance: artMod.InstanceAdmin(), Users: idMod.UserDirectory(),
	})
	require.NoError(t, err)

	backendHTTP = httptest.NewServer(backendSrv.Handler())
	t.Cleanup(backendHTTP.Close)

	// --- 2. Separate Restricted Frontend Pod (limited PG privileges, NO MCP, NO AdminDSN) ---
	feIDMod := identity.NewRenderOnlyModule(frontendPool, authCfg.RenderTokenTTL)
	feDocMod, err := docdb.NewFrontendModule(docdb.FrontendDeps{
		Pool: frontendPool, BaseDSN: feDSN, MasterKey: key, Config: docCfg,
	})
	require.NoError(t, err)
	feArtMod := artefacts.NewRenderOnlyModule(artefacts.FrontendDeps{
		Pool: frontendPool, DocDBCommands: feDocMod.DocumentCommands(), DocDBQueries: feDocMod.DocumentQueries(),
		ArtefactsConfig: artCfg, DocDBConfig: docCfg,
	})
	feRendMod, err := renderer.New(renderer.Deps{
		RenderAuthCmds:      feIDMod.RenderAuthCommands(),
		RenderAuthQrys:      feIDMod.RenderAuthQueries(),
		ArtefactRender:      feArtMod.RenderQueries(),
		ListenDSN:           feDSN,
		ServerConfig:        serverCfg,
		VisitorFileMaxBytes: artCfg.VisitorFileMaxBytes,
		MasterKey:           key,
	})
	require.NoError(t, err)
	go func() { _ = feRendMod.RunEventListener(ctx) }()
	go func() { _ = feRendMod.RunPresenceHeartbeat(ctx) }()
	go func() { _ = artMod.RunChangeFeed(ctx) }()

	frontendHTTP := httptest.NewServer(feRendMod.Handler())
	t.Cleanup(frontendHTTP.Close)

	// Wait briefly for PG LISTEN subscription to attach.
	time.Sleep(150 * time.Millisecond)

	return &testEnv{
		backendURL:   backendHTTP.URL,
		frontendURL:  frontendHTTP.URL,
		frontendPool: frontendPool,
		adminPool:    adminPool,
		cancel:       cancel,
	}
}

type refusingSender struct{}

func (refusingSender) Send(context.Context, string, []byte) error {
	return errors.New("e2e: outbound webhooks are never sent")
}

func newClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return &http.Client{Jar: jar}
}

type httpRes struct {
	StatusCode int
	Header     http.Header
	cookies    []*http.Cookie
}

func (r *httpRes) Cookies() []*http.Cookie { return r.cookies }

func doJSON(t *testing.T, c *http.Client, method, rawURL string, body any, headers map[string]string) (*httpRes, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(t, err)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, rawURL, r)
	require.NoError(t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		if strings.EqualFold(k, "Host") {
			req.Host = v
		} else {
			req.Header.Set(k, v)
		}
	}
	resp, err := c.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return &httpRes{StatusCode: resp.StatusCode, Header: resp.Header, cookies: resp.Cookies()}, raw
}

func TestFullSecurityAndWorkflowE2E(t *testing.T) {
	env := startEnv(t)
	ctx := context.Background()

	// === SECURITY CHECK 1: Frontend Postgres role CANNOT read sensitive backend tables or mutate artefacts ===
	var dummy int
	for _, forbiddenQuery := range []string{
		`SELECT COUNT(*) FROM identity_sessions`,
		`SELECT COUNT(*) FROM identity_pats`,
		`SELECT COUNT(*) FROM identity_oauth_tokens`,
		`SELECT COUNT(*) FROM identity_users`,
		`SELECT COUNT(*) FROM artefacts_shares`,
		`SELECT COUNT(*) FROM artefacts_folders`,
		`SELECT COUNT(*) FROM artefacts_comments`,
		`SELECT COUNT(*) FROM artefacts_upload_grants`,
		`SELECT COUNT(*) FROM artefacts_notifications`,
		`SELECT COUNT(*) FROM artefacts_webhooks`,
		`SELECT COUNT(*) FROM artefacts_watchers`,
		`SELECT COUNT(*) FROM artefacts_comment_reactions`,
		`SELECT COUNT(*) FROM admin_audit`,
		`SELECT COUNT(*) FROM artefacts_templates`,
		`SELECT COUNT(*) FROM artefacts_template_files`,
		`SELECT COUNT(*) FROM artefacts_template_state`,
		`SELECT COUNT(*) FROM artefacts_search`,
		`SELECT COUNT(*) FROM artefacts_events`,
		`SELECT COUNT(*) FROM artefacts_example_seeds`,
		`SELECT COUNT(*) FROM artefacts_examples`,
		`SELECT COUNT(*) FROM identity_security_events`,
		`SELECT COUNT(*) FROM artefacts_origins`,
		`SELECT COUNT(*) FROM artefacts_version_origins`,
	} {
		err := env.frontendPool.QueryRow(ctx, forbiddenQuery).Scan(&dummy)
		require.Error(t, err, "frontend PG role MUST NOT execute: %s", forbiddenQuery)
		assert.Contains(t, err.Error(), "permission denied")
	}
	_, err := env.frontendPool.Exec(ctx, `DELETE FROM artefacts_artefacts`)
	require.Error(t, err, "frontend PG role MUST NOT write to artefacts_artefacts")
	assert.Contains(t, err.Error(), "permission denied")

	// === 2. Login 3 users with different SSO groups ===
	alice := newClient(t)
	bob := newClient(t)
	eve := newClient(t)

	resp, _ := doJSON(t, alice, http.MethodPost, env.backendURL+"/auth/dev/login", idv1.DevLoginRequest{
		Email: "alice@corp.io", DisplayName: "Alice", Groups: []string{"platform", "engineering"},
	}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	for _, ck := range resp.Cookies() {
		assert.Empty(t, ck.Domain, "session cookie must be strictly host-only")
	}

	resp, _ = doJSON(t, bob, http.MethodPost, env.backendURL+"/auth/dev/login", idv1.DevLoginRequest{
		Email: "bob@corp.io", DisplayName: "Bob", Groups: []string{"engineering"},
	}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp, _ = doJSON(t, eve, http.MethodPost, env.backendURL+"/auth/dev/login", idv1.DevLoginRequest{
		Email: "eve@corp.io", DisplayName: "Eve", Groups: []string{"external"},
	}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// === 3. Folders & Anti-IDOR ===
	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/folders", artv1.CreateFolderRequest{Name: "Finance"}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var folder artv1.Folder
	require.NoError(t, json.Unmarshal(raw, &folder))

	// Bob cannot create an artefact inside Alice's folder -> 404.
	resp, _ = doJSON(t, bob, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title:    "Hijack",
		FolderID: &folder.ID,
		Files:    []artv1.FileInput{{Path: "index.html", Content: "<h1>hi</h1>"}},
	}, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	// === 4. Alice creates an artefact with DocumentDB enabled ===
	resp, raw = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title:     "Budget Tracker",
		FolderID:  &folder.ID,
		DBEnabled: true,
		Files: []artv1.FileInput{
			{Path: "index.html", Content: "<html><head><title>v1</title></head><body><form><input name='x'></form></body></html>"},
			{Path: "app.js", Content: "console.log('v1');"},
		},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &created))
	artID := created.Artefact.ID

	// === 5. Anti-IDOR + 4-level Sharing (read, contribute, editor, owner) via SSO Group ===
	// Eve (no share) gets 404 (not 403!).
	resp, _ = doJSON(t, eve, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+artID, nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	// Alice shares with SSO group "engineering" as "read" -> Bob sees it in Shared With Me, can read, CANNOT write DB.
	resp, _ = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/shares", artv1.SetShareRequest{
		PrincipalType: "group", Principal: "engineering", Role: "read",
	}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp, raw = doJSON(t, bob, http.MethodGet, env.backendURL+"/api/v1/artefacts/shared", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, string(raw), artID)
	assert.Contains(t, string(raw), `"role":"read"`)

	resp, _ = doJSON(t, bob, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/db/collections/expenses/documents/e1", artv1.PutDocumentRequest{
		Data: json.RawMessage(`{"amount":42}`),
	}, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// Upgrade group "engineering" to "contribute" -> Bob CAN write DB, CANNOT publish code.
	resp, _ = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/shares", artv1.SetShareRequest{
		PrincipalType: "group", Principal: "engineering", Role: "contribute",
	}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp, _ = doJSON(t, bob, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/db/collections/expenses/documents/e1", artv1.PutDocumentRequest{
		Data: json.RawMessage(`{"amount":42}`),
	}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp, _ = doJSON(t, bob, http.MethodPost, env.backendURL+"/api/v1/artefacts/"+artID+"/versions", artv1.PublishVersionRequest{
		Mode: "patch", Files: []artv1.FileInput{{Path: "index.html", Content: "<h1>v2</h1>"}},
	}, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// === 6. Per-artefact origins on a separate domain: Ticket Exchange + render_origin + /_db + WebSocket Live Reload ===
	// Bob gets a single-use render ticket from Backend pod.
	resp, raw = doJSON(t, bob, http.MethodPost, env.backendURL+"/api/v1/artefacts/"+artID+"/render-ticket", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var tkResp artv1.RenderTicketResponse
	require.NoError(t, json.Unmarshal(raw, &tkResp))
	assert.Equal(t, "http://app.localhost/a/"+artID, tkResp.RenderURL)

	// Bob exchanges the ticket on the APP host of the SEPARATE limited-privilege Frontend pod
	// under /_r/<artID>/_auth/exchange. Zero cookies are set: it returns
	// {asset_token, render_origin, tab_token, role}. The artefact itself is served from its own
	// dedicated, cross-site origin http://<artID>.usercontent.localhost:8080.
	appHost := "app.localhost"
	artBase := "/_r/" + artID
	artHost := artID + ".usercontent.localhost:8080"
	renderOrigin := "http://" + artHost
	feClient := &http.Client{}
	resp, raw = doJSON(t, feClient, http.MethodPost, env.frontendURL+artBase+"/_auth/exchange", map[string]string{
		"ticket": tkResp.Ticket,
	}, map[string]string{
		"Host":   appHost,
		"Origin": "http://" + appHost,
	})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Empty(t, resp.Cookies(), "renderer exchange MUST NOT set cookies")
	var exResp struct {
		AssetToken   string `json:"asset_token"`
		RenderOrigin string `json:"render_origin"`
		TabToken     string `json:"tab_token"`
		Role         string `json:"role"`
	}
	require.NoError(t, json.Unmarshal(raw, &exResp))
	require.NotEmpty(t, exResp.AssetToken)
	require.NotEmpty(t, exResp.TabToken)
	assert.Equal(t, renderOrigin, exResp.RenderOrigin, "exchange MUST return the artefact's dedicated render origin")
	tabToken := exResp.TabToken
	assetPrefix := "/t/" + exResp.AssetToken

	// Ticket replay MUST fail (single-use!).
	resp, _ = doJSON(t, feClient, http.MethodPost, env.frontendURL+artBase+"/_auth/exchange", map[string]string{
		"ticket": tkResp.Ticket,
	}, map[string]string{
		"Host":   appHost,
		"Origin": "http://" + appHost,
	})
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	// Render HTML on the ARTEFACT host -> runtime injected + per-artefact-origin sandbox CSP.
	// allow-same-origin is now safe: the origin is unique to this artefact and cross-site with the app.
	resp, raw = doJSON(t, feClient, http.MethodGet, env.frontendURL+assetPrefix+"/", nil, map[string]string{
		"Host":           artHost,
		"Sec-Fetch-Dest": "iframe",
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, string(raw), `/_runtime/artefact.js`)
	assert.Contains(t, string(raw), `<base href="`+assetPrefix+`/">`)
	assert.NotContains(t, string(raw), "/_r/")
	csp := resp.Header.Get("Content-Security-Policy")
	assert.Contains(t, csp, "sandbox allow-scripts allow-forms allow-popups allow-downloads allow-same-origin;")
	assert.Contains(t, csp, "default-src "+renderOrigin+assetPrefix+"/")
	assert.Contains(t, csp, "connect-src "+renderOrigin+assetPrefix+"/")
	assert.Contains(t, csp, "frame-src 'none'")
	assert.Contains(t, csp, "object-src 'none'")
	assert.Contains(t, csp, "form-action 'none'")
	assert.NotContains(t, csp, "allow-top-navigation")

	// Artefact content MUST NEVER be served from the app host; only /_r/<id>/_auth|_db|_ws exist there.
	resp, _ = doJSON(t, feClient, http.MethodGet, env.frontendURL+artBase+assetPrefix+"/", nil, map[string]string{
		"Host": appHost,
	})
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	// Opening the artefact document as a top-level page is bounced back to the app viewer (303).
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, _ = doJSON(t, noRedirect, http.MethodGet, env.frontendURL+assetPrefix+"/", nil, map[string]string{
		"Host":           artHost,
		"Sec-Fetch-Dest": "document",
	})
	assert.Equal(t, http.StatusSeeOther, resp.StatusCode)
	assert.Equal(t, "http://app.localhost/a/"+artID, resp.Header.Get("Location"))

	// Security invariant: backend MUST reject Origin: null with 403 even with Alice's valid session cookie!
	resp, _ = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/artefacts", nil, map[string]string{"Origin": "null"})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp, _ = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/pats", idv1.CreatePATRequest{Name: "Evil"}, map[string]string{"Origin": "null"})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// Frontend pod /_db PUT using tab-scoped token works via the isolated art_rw_<id> PG role!
	resp, raw = doJSON(t, feClient, http.MethodPut, env.frontendURL+artBase+"/_db/collections/expenses/documents/e2", map[string]any{
		"data": map[string]any{"amount": 99},
	}, map[string]string{
		"Host":          appHost,
		"Origin":        "http://" + appHost,
		"Authorization": "Bearer " + tabToken,
	})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

	// Frontend pod /_db MUST reject Origin: null (e.g. an opaque/sandboxed caller)!
	resp, _ = doJSON(t, feClient, http.MethodGet, env.frontendURL+artBase+"/_db/stats", nil, map[string]string{
		"Host":          appHost,
		"Origin":        "null",
		"Authorization": "Bearer " + tabToken,
	})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// Frontend pod /_auth/me returns Bob's verified SSO identity (email, display_name, groups, role)
	// WITHOUT the frontend PG role having any privilege on identity_users!
	resp, raw = doJSON(t, feClient, http.MethodGet, env.frontendURL+artBase+"/_auth/me", nil, map[string]string{
		"Host":          appHost,
		"Authorization": "Bearer " + tabToken,
	})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), `"authenticated":true`)
	assert.Contains(t, string(raw), `"email":"bob@corp.io"`)
	assert.Contains(t, string(raw), `"display_name":"Bob"`)
	assert.Contains(t, string(raw), `"engineering"`)
	assert.Contains(t, string(raw), `"role":"contribute"`)

	// Connect WebSocket to Frontend pod and authenticate with tab-scoped token.
	wsURL := "ws" + strings.TrimPrefix(env.frontendURL, "http") + artBase + "/_ws"
	wsHeader := http.Header{
		"Host":   []string{appHost},
		"Origin": []string{"http://" + appHost},
	}
	wsConn, wsResp, err := websocket.DefaultDialer.Dial(wsURL, wsHeader)
	require.NoError(t, err)
	if wsResp != nil && wsResp.Body != nil {
		_ = wsResp.Body.Close()
	}
	defer func() { _ = wsConn.Close() }()
	require.NoError(t, wsConn.WriteJSON(map[string]string{"type": "auth", "token": tabToken}))
	require.NoError(t, wsConn.SetReadDeadline(time.Now().Add(5*time.Second)))
	var readyMsg map[string]any
	require.NoError(t, wsConn.ReadJSON(&readyMsg))
	assert.Equal(t, "ready", readyMsg["type"])
	assert.Equal(t, "Bob", readyMsg["self"].(map[string]any)["name"], "presence exposes the display name, never the email")

	// === 7. MCP Server on Backend Pod (OAuth 2.1 + PKCE AND PAT) ===
	// Unauthenticated MCP call returns 401 with RFC 9728 WWW-Authenticate header.
	resp, _ = doJSON(t, feClient, http.MethodPost, env.backendURL+"/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}, nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("WWW-Authenticate"), "oauth-protected-resource")

	// Alice creates a PAT and calls MCP update_artefact_files -> publishes v2 -> Frontend pod pushes WS version_updated!
	resp, raw = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/pats", idv1.CreatePATRequest{Name: "MCP Test"}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var patResp idv1.CreatePATResponse
	require.NoError(t, json.Unmarshal(raw, &patResp))

	resp, raw = doJSON(t, feClient, http.MethodPost, env.backendURL+"/mcp", map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "update_artefact_files",
			"arguments": map[string]any{
				"artefact_id": artID,
				"mode":        "patch",
				"message":     "Updated via MCP",
				"files":       []map[string]any{{"path": "index.html", "content": "<html><head><title>v2</title></head><body>v2</body></html>"}},
			},
		},
	}, map[string]string{"Authorization": "Bearer " + patResp.Token})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var mcpResp struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(raw, &mcpResp))
	require.False(t, mcpResp.Result.IsError)
	require.NotEmpty(t, mcpResp.Result.Content)
	assert.Contains(t, mcpResp.Result.Content[0].Text, `"version":2`)

	// Verify WebSocket on the separate Frontend pod receives the real-time version_updated notification!
	assert.Equal(t, map[string]any{"type": "version_updated", "version": float64(2)}, readDocEvent(t, wsConn))

	// === 8. Public Anonymous & Organization (SSO) Sharing (read / contribute only, NEVER editor) ===
	// 8a. While private, anonymous access on Frontend pod is rejected with 401.
	resp, _ = doJSON(t, feClient, http.MethodGet, env.frontendURL+"/t/public/", nil, map[string]string{"Host": artHost, "Sec-Fetch-Dest": "iframe"})
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	// 8b. Owner CANNOT set editor or owner for public_access / org_access -> 400.
	resp, _ = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/public-access", artv1.SetPublicAccessRequest{
		PublicAccess: "editor", OrgAccess: "none",
	}, nil)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	// 8c. Enable org_access=read, public_access=none.
	resp, raw = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/public-access", artv1.SetPublicAccessRequest{
		PublicAccess: "none", OrgAccess: "read",
	}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))

	// Alice sees the artefact in her dedicated /artefacts/public dashboard list.
	resp, raw = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/artefacts/public", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, string(raw), artID)

	// Eve (SSO user, no explicit share) does NOT get spammed in /artefacts/shared,
	// CAN open via direct link with role=read, CANNOT write DocDB or edit code.
	resp, raw = doJSON(t, eve, http.MethodGet, env.backendURL+"/api/v1/artefacts/shared", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.NotContains(t, string(raw), artID)

	resp, raw = doJSON(t, eve, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+artID, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, string(raw), `"role":"read"`)

	resp, _ = doJSON(t, eve, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/db/collections/expenses/documents/e-eve", artv1.PutDocumentRequest{
		Data: json.RawMessage(`{"amount":1}`),
	}, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// Anonymous visitor is STILL rejected (401) because only org_access is set.
	resp, _ = doJSON(t, feClient, http.MethodGet, env.frontendURL+"/t/public/", nil, map[string]string{"Host": artHost, "Sec-Fetch-Dest": "iframe"})
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	// 8d. Enable public_access=read, org_access=contribute.
	resp, _ = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/public-access", artv1.SetPublicAccessRequest{
		PublicAccess: "read", OrgAccess: "contribute",
	}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// Anonymous visitor can view HTML & read DocDB without cookie/token, CANNOT write DocDB (403).
	resp, raw = doJSON(t, feClient, http.MethodGet, env.frontendURL+"/t/public/", nil, map[string]string{"Host": artHost, "Sec-Fetch-Dest": "iframe"})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, string(raw), "v2")

	resp, raw = doJSON(t, feClient, http.MethodGet, env.frontendURL+artBase+"/_db/collections/expenses/documents", nil, map[string]string{"Host": appHost})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, string(raw), `"amount":99`)

	resp, _ = doJSON(t, feClient, http.MethodPut, env.frontendURL+artBase+"/_db/collections/expenses/documents/anon1", map[string]any{
		"data": map[string]any{"x": 1},
	}, map[string]string{"Host": appHost, "Origin": "http://" + appHost})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// Eve (SSO user) gets org_access=contribute -> CAN write DocDB, CANNOT publish code (403).
	resp, _ = doJSON(t, eve, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/db/collections/expenses/documents/e-eve", artv1.PutDocumentRequest{
		Data: json.RawMessage(`{"amount":7}`),
	}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp, _ = doJSON(t, eve, http.MethodPost, env.backendURL+"/api/v1/artefacts/"+artID+"/versions", artv1.PublishVersionRequest{
		Mode: "patch", Files: []artv1.FileInput{{Path: "index.html", Content: "<h1>hijack</h1>"}},
	}, nil)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// 8e. Upgrade public_access=contribute -> anonymous visitor CAN write DocDB on same origin, blocked cross-origin.
	resp, _ = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/public-access", artv1.SetPublicAccessRequest{
		PublicAccess: "contribute", OrgAccess: "none", ConfirmAnonymousWrite: true,
	}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp, _ = doJSON(t, feClient, http.MethodPut, env.frontendURL+artBase+"/_db/collections/expenses/documents/anon1", map[string]any{
		"data": map[string]any{"from": "anon"},
	}, map[string]string{"Host": appHost, "Origin": "http://" + appHost})
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp, _ = doJSON(t, feClient, http.MethodPut, env.frontendURL+artBase+"/_db/collections/expenses/documents/anon2", map[string]any{
		"data": map[string]any{"from": "evil"},
	}, map[string]string{"Host": appHost, "Origin": "http://evil.example.com"})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// 8f. Revoke public_access & org_access back to none -> strict anti-IDOR restored!
	resp, _ = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/public-access", artv1.SetPublicAccessRequest{
		PublicAccess: "none", OrgAccess: "none",
	}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp, _ = doJSON(t, feClient, http.MethodGet, env.frontendURL+"/t/public/", nil, map[string]string{"Host": artHost, "Sec-Fetch-Dest": "iframe"})
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	resp, _ = doJSON(t, eve, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+artID, nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	resp, raw = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/artefacts/public", nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.NotContains(t, string(raw), artID)

	// === 9. Artefact Kinds (document & presentation) + Authenticated Comments + MCP list/resolve ===
	// 9a. Create a 'document' artefact with only document.html -> index.html is auto-generated.
	resp, raw = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Kind:  "document",
		Title: "Architecture Spec",
		Files: []artv1.FileInput{{Path: "document.html", Content: "<h1>Spec</h1><p>Details</p>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var docArt artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &docArt))
	assert.Equal(t, "document", docArt.Artefact.Kind)
	var hasAutoIndex bool
	for _, f := range docArt.Files {
		if f.Path == "index.html" {
			hasAutoIndex = true
			assert.Contains(t, f.Content, "<h1>Spec</h1>")
		}
	}
	assert.True(t, hasAutoIndex, "document artefact MUST auto-generate printable index.html")

	// 9b. Create a 'presentation' artefact with only slides.json -> interactive player index.html auto-generated.
	resp, raw = doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Kind:  "presentation",
		Title: "Q4 Keynote",
		Files: []artv1.FileInput{{Path: "slides.json", Content: `{"theme":"slate","slides":[{"id":"s1","layout":"title","title":"Q4 Keynote","subtitle":"2026"}]}`}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var presArt artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &presArt))
	assert.Equal(t, "presentation", presArt.Artefact.Kind)
	assert.Contains(t, string(raw), "deck-data")

	// 9c. Anonymous user CANNOT post comments even when public_access=contribute (401!).
	resp, _ = doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+docArt.Artefact.ID+"/public-access", artv1.SetPublicAccessRequest{
		PublicAccess: "contribute", OrgAccess: "none", ConfirmAnonymousWrite: true,
	}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	resp, _ = doJSON(t, feClient, http.MethodPost, env.backendURL+"/api/v1/artefacts/"+docArt.Artefact.ID+"/comments", artv1.CreateCommentRequest{
		Body: "Anonymous spam",
	}, nil)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	// 9d. Authenticated Bob posts a localized comment (word quote + HTML selector) bound to his SSO profile -> Alice lists & resolves via MCP!
	xPct, yPct := 48.5, 22.0
	resp, raw = doJSON(t, bob, http.MethodPost, env.backendURL+"/api/v1/artefacts/"+docArt.Artefact.ID+"/comments", artv1.CreateCommentRequest{
		Body: "Add the network diagram — naïve version",
		AnchorData: &artv1.CommentAnchor{
			Kind:     "text",
			Quote:    "Details",
			Prefix:   "Spec ",
			Selector: "body > p:nth-of-type(1)",
			Tag:      "p",
			XPct:     &xPct,
			YPct:     &yPct,
		},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var createdComment artv1.Comment
	require.NoError(t, json.Unmarshal(raw, &createdComment))
	assert.Equal(t, "bob@corp.io", createdComment.AuthorEmail)
	assert.Equal(t, "Bob", createdComment.AuthorName)
	assert.Contains(t, createdComment.Anchor, "Details")
	require.NotNil(t, createdComment.AnchorData)
	assert.Equal(t, "body > p:nth-of-type(1)", createdComment.AnchorData.Selector)

	resp, raw = doJSON(t, feClient, http.MethodPost, env.backendURL+"/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{
			"name":      "list_comments",
			"arguments": map[string]any{"artefact_id": docArt.Artefact.ID},
		},
	}, map[string]string{"Authorization": "Bearer " + patResp.Token})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), "Add the network diagram — naïve version")
	assert.Contains(t, string(raw), "bob@corp.io")
	assert.Contains(t, string(raw), "p:nth-of-type(1)")
	assert.Contains(t, string(raw), "anchor_data")

	resp, raw = doJSON(t, feClient, http.MethodPost, env.backendURL+"/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 4, "method": "tools/call",
		"params": map[string]any{
			"name": "resolve_comment",
			"arguments": map[string]any{
				"artefact_id": docArt.Artefact.ID,
				"comment_id":  createdComment.ID,
				"resolved":    true,
			},
		},
	}, map[string]string{"Authorization": "Bearer " + patResp.Token})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), `\"resolved\":true`)

	// === 10. Advanced DocumentDB Query via Isolated Frontend /_db/.../query + Backend API + MCP ===
	resp, _ = doJSON(t, bob, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/db/collections/expenses/documents/e2", artv1.PutDocumentRequest{
		Data: json.RawMessage(`{"amount":120,"label":"Cloud Hosting","tags":["infra","urgent"]}`),
	}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp, _ = doJSON(t, bob, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/db/collections/expenses/documents/e3", artv1.PutDocumentRequest{
		Data: json.RawMessage(`{"amount":15,"label":"Coffee Beans","tags":["office"]}`),
	}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// Query via isolated Frontend pod /_db/.../query using tab Bearer token
	resp, raw = doJSON(t, feClient, http.MethodPost, env.frontendURL+artBase+"/_db/collections/expenses/query", map[string]any{
		"where": map[string]any{
			"amount": map[string]any{"$gte": 20},
		},
		"sort": []map[string]any{
			{"field": "amount", "dir": "desc", "type": "number"},
		},
		"limit": 10,
	}, map[string]string{
		"Host":          appHost,
		"Origin":        "http://" + appHost,
		"Authorization": "Bearer " + tabToken,
	})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var feQRes artv1.QueryDocumentsResponse
	require.NoError(t, json.Unmarshal(raw, &feQRes))
	assert.Equal(t, int64(2), feQRes.Total)
	require.Len(t, feQRes.Items, 2)
	assert.Equal(t, "e2", feQRes.Items[0].ID)
	assert.Equal(t, "e1", feQRes.Items[1].ID)

	// Query via MCP docdb_query_documents
	resp, raw = doJSON(t, feClient, http.MethodPost, env.backendURL+"/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 5, "method": "tools/call",
		"params": map[string]any{
			"name": "docdb_query_documents",
			"arguments": map[string]any{
				"artefact_id": artID,
				"collection":  "expenses",
				"where":       map[string]any{"label": map[string]any{"$icontains": "hosting"}},
			},
		},
	}, map[string]string{"Authorization": "Bearer " + patResp.Token})
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	assert.Contains(t, string(raw), "Cloud Hosting")
	assert.Contains(t, string(raw), `\"total\":1`)
}

// TestPresignedUploadE2E covers the MCP create_upload_url -> curl multipart flow end to
// end against real PostgreSQL: browser/artefact origins are refused, the grant is
// single-use, only editors can mint one, and no file contents are echoed.
func TestPresignedUploadE2E(t *testing.T) {
	env := startEnv(t)

	alice, bob := newClient(t), newClient(t)
	for c, u := range map[*http.Client]idv1.DevLoginRequest{
		alice: {Email: "alice@corp.io", DisplayName: "Alice", Groups: []string{"platform"}},
		bob:   {Email: "bob@corp.io", DisplayName: "Bob", Groups: []string{"engineering"}},
	} {
		resp, _ := doJSON(t, c, http.MethodPost, env.backendURL+"/auth/dev/login", u, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode)
	}
	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Upload target",
		Files: []artv1.FileInput{{Path: "index.html", Content: "<h1>v1</h1>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &created))
	artID := created.Artefact.ID

	mintPAT := func(c *http.Client) string {
		resp, raw := doJSON(t, c, http.MethodPost, env.backendURL+"/api/v1/pats", idv1.CreatePATRequest{Name: "upload"}, nil)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
		var pat idv1.CreatePATResponse
		require.NoError(t, json.Unmarshal(raw, &pat))
		return pat.Token
	}
	callTool := func(token string, args map[string]any) (bool, string) {
		resp, raw := doJSON(t, newClient(t), http.MethodPost, env.backendURL+"/mcp", map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "create_upload_url", "arguments": args},
		}, map[string]string{"Authorization": "Bearer " + token})
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var out struct {
			Result struct {
				IsError bool `json:"isError"`
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"result"`
		}
		require.NoError(t, json.Unmarshal(raw, &out))
		require.NotEmpty(t, out.Result.Content)
		return out.Result.IsError, out.Result.Content[0].Text
	}
	upload := func(path string, headers map[string]string, files map[string]string) (int, []byte) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		for name, body := range files {
			w, err := mw.CreateFormFile(name, name)
			require.NoError(t, err)
			_, _ = w.Write([]byte(body))
		}
		require.NoError(t, mw.Close())
		req, err := http.NewRequest(http.MethodPost, env.backendURL+path, &buf)
		require.NoError(t, err)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()
		assert.Equal(t, "same-origin", res.Header.Get("Cross-Origin-Resource-Policy"))
		assert.Empty(t, res.Header.Values("Set-Cookie"), "uploads must never set cookies")
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, b
	}

	// Bob has no access: anti-IDOR 404 surfaces as a tool error, no grant minted.
	isErr, text := callTool(mintPAT(bob), map[string]any{"artefact_id": artID})
	assert.True(t, isErr, text)

	// Alice (owner) mints a grant.
	isErr, text = callTool(mintPAT(alice), map[string]any{"artefact_id": artID, "message": "via curl"})
	require.False(t, isErr, text)
	var grant struct {
		UploadURL string `json:"upload_url"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &grant))
	u, err := url.Parse(grant.UploadURL)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(u.Path, "/api/v1/uploads/"))
	tok := strings.TrimPrefix(u.Path, "/api/v1/uploads/")

	// Only the hash is stored.
	var n int
	require.NoError(t, env.adminPool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM artefacts_upload_grants WHERE token_hash = $1`, tok).Scan(&n))
	assert.Zero(t, n, "raw token must never be stored")
	require.NoError(t, env.adminPool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM artefacts_upload_grants WHERE token_hash = $1`, crypto.SHA256Hex(tok)).Scan(&n))
	assert.Equal(t, 1, n)

	files := map[string]string{"index.html": "<h1>v2 MARKER</h1>", "css/app.css": "body{color:red}"}
	// Browsers (artefacts, sandboxed frames, any site) can never use the URL, and are refused
	// before the grant is touched.
	for _, h := range []map[string]string{
		{"Origin": "null"},
		{"Origin": "http://" + artID + ".usercontent.localhost:8080"},
		{"Origin": "https://evil.example.org"},
		{"Sec-Fetch-Site": "cross-site"},
	} {
		code, body := upload(u.Path, h, files)
		assert.Equal(t, http.StatusForbidden, code, "%v: %s", h, body)
	}

	// curl-style request succeeds once.
	code, body := upload(u.Path, nil, files)
	require.Equal(t, http.StatusCreated, code, string(body))
	assert.NotContains(t, string(body), "MARKER", "contents must never be echoed")
	var up artv1.UploadResponse
	require.NoError(t, json.Unmarshal(body, &up))
	assert.Equal(t, artID, up.ArtefactID)
	assert.Equal(t, 2, up.Version)
	assert.Equal(t, "via curl", up.Message)
	assert.Len(t, up.Files, 2)

	// Replay is refused, as is a forged token.
	code, _ = upload(u.Path, nil, files)
	assert.Equal(t, http.StatusNotFound, code)
	code, _ = upload("/api/v1/uploads/forged", nil, files)
	assert.Equal(t, http.StatusNotFound, code)

	// Upsert: without artefact_id the upload CREATES the artefact, files as v1.
	isErr, text = callTool(mintPAT(alice), map[string]any{"title": "Created by upload", "message": "initial upload"})
	require.False(t, isErr, text)
	require.NoError(t, json.Unmarshal([]byte(text), &grant))
	cu, err := url.Parse(grant.UploadURL)
	require.NoError(t, err)
	code, body = upload(cu.Path, nil, map[string]string{"index.html": "<h1>CREATED</h1>"})
	require.Equal(t, http.StatusCreated, code, string(body))
	var cup artv1.UploadResponse
	require.NoError(t, json.Unmarshal(body, &cup))
	assert.NotEqual(t, artID, cup.ArtefactID)
	assert.Equal(t, 1, cup.Version, "no placeholder version")
	assert.Equal(t, "initial upload", cup.Message)
	resp, raw = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+cup.ArtefactID, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, string(raw), "Created by upload")
	code, _ = upload(cu.Path, nil, map[string]string{"index.html": "x"})
	assert.Equal(t, http.StatusNotFound, code, "creating grants are single-use too")
	// Bob cannot see what Alice created through the upload (anti-IDOR).
	resp, _ = doJSON(t, bob, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+cup.ArtefactID, nil, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	// The published version really contains the uploaded files.
	resp, raw = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+artID, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, string(raw), "v2 MARKER")
	assert.Contains(t, string(raw), "css/app.css")
}

// TestPreviewLinkE2E: create_preview_url mints a single-use, read-only render ticket in
// the URL fragment that the frontend pod exchanges exactly like a viewer ticket.
func TestPreviewLinkE2E(t *testing.T) {
	env := startEnv(t)
	alice, bob := newClient(t), newClient(t)
	for c, u := range map[*http.Client]idv1.DevLoginRequest{
		alice: {Email: "alice@corp.io", DisplayName: "Alice", Groups: []string{"platform"}},
		bob:   {Email: "bob@corp.io", DisplayName: "Bob", Groups: []string{"engineering"}},
	} {
		resp, _ := doJSON(t, c, http.MethodPost, env.backendURL+"/auth/dev/login", u, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode)
	}
	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Preview target", DBEnabled: true,
		Files: []artv1.FileInput{{Path: "index.html", Content: "<h1>preview</h1>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &created))
	artID := created.Artefact.ID

	callPreview := func(c *http.Client, ref string) (bool, string) {
		resp, raw := doJSON(t, c, http.MethodPost, env.backendURL+"/api/v1/pats", idv1.CreatePATRequest{Name: "preview"}, nil)
		require.Equal(t, http.StatusCreated, resp.StatusCode)
		var pat idv1.CreatePATResponse
		require.NoError(t, json.Unmarshal(raw, &pat))
		resp, raw = doJSON(t, newClient(t), http.MethodPost, env.backendURL+"/mcp", map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": "create_preview_url", "arguments": map[string]any{"artefact_id": ref}},
		}, map[string]string{"Authorization": "Bearer " + pat.Token})
		require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
		var out struct {
			Result struct {
				IsError bool `json:"isError"`
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"result"`
		}
		require.NoError(t, json.Unmarshal(raw, &out))
		return out.Result.IsError, out.Result.Content[0].Text
	}

	// Strangers cannot mint a preview (anti-IDOR).
	isErr, _ := callPreview(bob, artID)
	assert.True(t, isErr)

	// The owner mints one from a link; the ticket travels in the fragment.
	isErr, text := callPreview(alice, "http://app.localhost:8080/edit/a/"+artID)
	require.False(t, isErr, text)
	var pv struct {
		PreviewURL string `json:"preview_url"`
		Role       string `json:"role"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &pv))
	assert.Equal(t, "read", pv.Role)
	u, err := url.Parse(pv.PreviewURL)
	require.NoError(t, err)
	assert.Equal(t, "/a/"+artID, u.Path)
	assert.Empty(t, u.RawQuery, "the ticket must never be in the path or query")
	require.True(t, strings.HasPrefix(u.Fragment, "capsilo-preview="))
	ticket := strings.TrimPrefix(u.Fragment, "capsilo-preview=")

	exchange := func(id string) (int, []byte) {
		resp, raw := doJSON(t, &http.Client{}, http.MethodPost, env.frontendURL+"/_r/"+id+"/_auth/exchange",
			map[string]string{"ticket": ticket},
			map[string]string{"Host": "app.localhost", "Origin": "http://app.localhost"})
		return resp.StatusCode, raw
	}
	// Bound to its artefact: another artefact ID is refused (and does not burn it).
	other := "0b6f1c1e-9a43-4f5e-8f2a-1c2d3e4f5a6b"
	code, _ := exchange(other)
	assert.NotEqual(t, http.StatusOK, code)

	code, body := exchange(artID)
	require.Equal(t, http.StatusOK, code, string(body))
	var sess struct {
		Role     string `json:"role"`
		TabToken string `json:"tab_token"`
	}
	require.NoError(t, json.Unmarshal(body, &sess))
	assert.Equal(t, "read", sess.Role, "previews are read-only even for the owner")

	// Read-only: the preview session cannot write to the artefact's DocumentDB.
	resp, _ = doJSON(t, &http.Client{}, http.MethodPut, env.frontendURL+"/_r/"+artID+"/_db/collections/c/documents/d1",
		map[string]any{"data": map[string]any{"x": 1}},
		map[string]string{"Host": "app.localhost", "Origin": "http://app.localhost", "Authorization": "Bearer " + sess.TabToken})
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// Single use.
	code, _ = exchange(artID)
	assert.NotEqual(t, http.StatusOK, code)
}

// TestPublicAccessGuardrailsE2E: public contribute needs explicit confirmation, expires
// (24h by default, enforced on both pods), anonymous writes are rate limited, and the
// renderer never lets search engines index artefacts.
func TestPublicAccessGuardrailsE2E(t *testing.T) {
	env := startEnv(t)
	ctx := context.Background()
	alice := newClient(t)
	resp, _ := doJSON(t, alice, http.MethodPost, env.backendURL+"/auth/dev/login", idv1.DevLoginRequest{
		Email: "alice@corp.io", DisplayName: "Alice", Groups: []string{"platform"},
	}, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	resp, raw := doJSON(t, alice, http.MethodPost, env.backendURL+"/api/v1/artefacts", artv1.CreateArtefactRequest{
		Title: "Open poll", DBEnabled: true,
		Files: []artv1.FileInput{{Path: "index.html", Content: "<h1>poll</h1>"}},
	}, nil)
	require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
	var created artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &created))
	artID := created.Artefact.ID
	setPublic := func(body map[string]any) (int, []byte) {
		resp, raw := doJSON(t, alice, http.MethodPut, env.backendURL+"/api/v1/artefacts/"+artID+"/public-access", body, nil)
		return resp.StatusCode, raw
	}

	// Without confirmation: refused, nothing changes.
	code, body := setPublic(map[string]any{"public_access": "contribute", "org_access": "none"})
	require.Equal(t, http.StatusBadRequest, code, string(body))
	assert.Contains(t, string(body), "ANONYMOUS_WRITE_NOT_CONFIRMED")

	// Confirmed: open for 24h by default, with explicit warnings.
	before := time.Now()
	code, body = setPublic(map[string]any{"public_access": "contribute", "org_access": "none", "confirm_anonymous_write": true})
	require.Equal(t, http.StatusOK, code, string(body))
	var set artv1.SetPublicAccessResponse
	require.NoError(t, json.Unmarshal(body, &set))
	assert.Equal(t, "contribute", set.PublicAccess)
	require.NotNil(t, set.PublicAccessExpiresAt)
	exp, err := time.Parse(time.RFC3339, *set.PublicAccessExpiresAt)
	require.NoError(t, err)
	assert.WithinDuration(t, before.Add(24*time.Hour), exp, time.Minute)
	assert.Len(t, set.Warnings, 2, "DocumentDB readable and writable by anyone with the link")

	// Changing only org access keeps the expiry and needs no new confirmation.
	code, body = setPublic(map[string]any{"public_access": "contribute", "org_access": "read"})
	require.Equal(t, http.StatusOK, code, string(body))
	var set2 artv1.SetPublicAccessResponse
	require.NoError(t, json.Unmarshal(body, &set2))
	assert.Equal(t, *set.PublicAccessExpiresAt, *set2.PublicAccessExpiresAt)

	// Anonymous writes through the frontend pod: 20 per client per minute, then 429.
	fe := &http.Client{}
	anonPut := func(i int) int {
		resp, _ := doJSON(t, fe, http.MethodPut, fmt.Sprintf("%s/_r/%s/_db/collections/votes/documents/v%d", env.frontendURL, artID, i),
			map[string]any{"data": map[string]any{"choice": "a"}},
			map[string]string{"Host": "app.localhost", "Origin": "http://app.localhost"})
		return resp.StatusCode
	}
	for i := 0; i < 20; i++ {
		require.Equal(t, http.StatusOK, anonPut(i), "anonymous write %d", i)
	}
	assert.Equal(t, http.StatusTooManyRequests, anonPut(99))

	// Artefact host responses are not indexable.
	req, err := http.NewRequest(http.MethodGet, env.frontendURL+"/t/public/", nil)
	require.NoError(t, err)
	req.Host = artID + ".usercontent.localhost:8080"
	req.Header.Set("Sec-Fetch-Dest", "iframe")
	res, err := fe.Do(req)
	require.NoError(t, err)
	_ = res.Body.Close()
	require.Equal(t, http.StatusOK, res.StatusCode)
	assert.Contains(t, res.Header.Get("X-Robots-Tag"), "noindex")

	// Once expired, anonymous access is gone on the frontend pod (which reads the expiry
	// with the restricted renderer role) and the backend reports it as none.
	_, err = env.adminPool.Exec(ctx, `UPDATE artefacts_artefacts SET public_access_expires_at = now() - interval '1 minute' WHERE id = $1`, artID)
	require.NoError(t, err)
	res, err = fe.Do(req)
	require.NoError(t, err)
	_ = res.Body.Close()
	assert.NotEqual(t, http.StatusOK, res.StatusCode, "expired public link must not serve the artefact")
	resp, raw = doJSON(t, alice, http.MethodGet, env.backendURL+"/api/v1/artefacts/"+artID, nil, nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var after artv1.ArtefactDetail
	require.NoError(t, json.Unmarshal(raw, &after))
	assert.Equal(t, "none", after.Artefact.PublicAccess)
	assert.Nil(t, after.Artefact.PublicAccessExpiresAt)

	// Re-opening an expired grant is a new grant: confirmation required again.
	code, _ = setPublic(map[string]any{"public_access": "contribute", "org_access": "read"})
	assert.Equal(t, http.StatusBadRequest, code)
}
