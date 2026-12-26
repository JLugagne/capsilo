package http

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	"github.com/JLugagne/capsilo/internal/pkg/renderhost"
	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/eventbus"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/usecases/renderuc"
	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"
)

//go:embed runtime.js
var runtimeJS []byte

//go:embed libs/* libs/fonts/*
var runtimeLibsFS embed.FS

var safeAssetTokenRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{4,128}$`)

type Config struct {
	AppOrigin    string
	CookieSecure bool
	// RenderHost is the artefact domain: artefact <id> is served from <id>.<domain>.
	RenderHost renderhost.Host
	ExtraCSP   domain.ExtraCSP
	// Anonymous DocumentDB write budgets per minute (0 = defaults: 20 per client, 120 per artefact).
	AnonWritesPerClientPerMinute   int
	AnonWritesPerArtefactPerMinute int
	// TrustedProxyHops is how many reverse proxies in front of the app append to
	// X-Forwarded-For (default 1). The client IP is the entry that many positions from
	// the right; entries further left are client-controlled and never trusted.
	TrustedProxyHops int
	// ExtraLibs holds the operator-provided heavy libraries (DuckDB-WASM, Pyodide) served
	// from cdn.<artefact domain>/libs/ after the embedded ones; nil serves embedded only.
	// It must be confined to its directory (os.Root.FS), never user-writable.
	ExtraLibs fs.FS
	// VisitorFileMaxBytes caps one visitor upload (0 = 10 MiB); bodies are cut past it
	// before they are read.
	VisitorFileMaxBytes int64
}

// Handler serves three disjoint surfaces, selected by the request Host:
//
//   - On the CDN host (cdn.<artefact domain>): ONLY GET/HEAD of the platform's static
//     runtime libraries under /libs/<name>@<version>/. Never artefact content, documents,
//     cookies or APIs.
//   - On an ARTEFACT host (<artefact-uuid>.<artefact domain>): ONLY the artefact's static files
//     (/t/<asset-token>/...), its visitor files (/t/<asset-token>/_files/<file-id>, sandboxed
//     by their own CSP) and the runtime SDK/libraries (/_runtime/...), GET/HEAD only, each
//     artefact in its own dedicated origin. No API, no cookies, no SPA.
//   - On the APP host: ONLY the Host-Shell render APIs (/_r/<id>/_auth/exchange, /_auth/me,
//     /_ws, /_db/*, /_files/*). Artefact content and visitor file bytes are NEVER served
//     from the app host, where they would run with the app's origin.
type Handler struct {
	svc       renderuc.RenderService
	hub       *Hub
	cfg       Config
	appRouter *mux.Router
	artRouter *mux.Router
	// anonLimiter bounds anonymous DocumentDB writes (public contribute artefacts).
	anonLimiter     *anonWriteLimiter
	anonReadLimiter *anonWriteLimiter
	crdtLimiter     *anonWriteLimiter
	// exchangeLimiter bounds anonymous exchanges (view inflation); passwordLimiter bounds
	// public link password guesses per client and per artefact.
	exchangeLimiter  *anonWriteLimiter
	passwordLimiter  *anonWriteLimiter
	wsUpgradeLimiter *anonWriteLimiter
	uploads          uploadLimiter
	cdn              *cdnServer
	importMap        []byte
}

type ctxKey struct{}

func NewHandler(svc renderuc.RenderService, hub *Hub, cfg Config) *Handler {
	h := &Handler{svc: svc, hub: hub, cfg: cfg, appRouter: mux.NewRouter().SkipClean(true), artRouter: mux.NewRouter().SkipClean(true),
		anonLimiter:      newAnonWriteLimiter(cfg.AnonWritesPerClientPerMinute, cfg.AnonWritesPerArtefactPerMinute),
		anonReadLimiter:  newAnonWriteLimiter(anonDBReadsPerClient, anonDBReadsPerArtefact),
		crdtLimiter:      newAnonWriteLimiter(anonCRDTWritesPerClient, anonCRDTWritesPerArtefact),
		exchangeLimiter:  newAnonWriteLimiter(anonExchangesPerClient, anonExchangesPerArtefact),
		passwordLimiter:  newAnonWriteLimiter(passwordTriesPerClient, passwordTriesPerArtefact),
		wsUpgradeLimiter: newAnonWriteLimiter(wsUpgradesPerClient, wsUpgradesPerArtefact),
		uploads:          newUploadLimiter(),
		cdn:              newCDNServer(cfg.ExtraLibs)}
	if im, err := buildImportMap(cfg.RenderHost.CDNOrigin()); err == nil {
		h.importMap = im
	}

	ar := h.appRouter
	ar.HandleFunc("/_r/{id}/_auth/exchange", h.authExchange).Methods(http.MethodPost)
	ar.HandleFunc("/_r/{id}/_auth/me", h.authMe).Methods(http.MethodGet)
	ar.HandleFunc("/_r/{id}/_ws", h.handleWS).Methods(http.MethodGet)
	ar.HandleFunc("/_r/{id}/_db/stats", h.dbStats).Methods(http.MethodGet)
	ar.HandleFunc("/_r/{id}/_db/collections/{collection}/documents", h.dbList).Methods(http.MethodGet)
	ar.HandleFunc("/_r/{id}/_db/collections/{collection}/query", h.dbQuery).Methods(http.MethodPost)
	ar.HandleFunc("/_r/{id}/_db/collections/{collection}/documents/{doc_id}", h.dbGet).Methods(http.MethodGet)
	ar.HandleFunc("/_r/{id}/_db/collections/{collection}/documents/{doc_id}", h.dbPut).Methods(http.MethodPut)
	ar.HandleFunc("/_r/{id}/_db/collections/{collection}/documents/{doc_id}", h.dbDelete).Methods(http.MethodDelete)
	ar.HandleFunc("/_r/{id}/_db/crdt/{doc}", h.crdtLoad).Methods(http.MethodGet)
	ar.HandleFunc("/_r/{id}/_db/crdt/{doc}/updates", h.crdtAppend).Methods(http.MethodPost)
	ar.HandleFunc("/_r/{id}/_db/crdt/{doc}/snapshot", h.crdtCompact).Methods(http.MethodPut)
	ar.HandleFunc("/_r/{id}/_files/{bucket}", h.filesUpload).Methods(http.MethodPost)
	ar.HandleFunc("/_r/{id}/_files/{bucket}", h.filesList).Methods(http.MethodGet)
	ar.HandleFunc("/_r/{id}/_files/{bucket}/{fileId}", h.filesGet).Methods(http.MethodGet)
	ar.HandleFunc("/_r/{id}/_files/{bucket}/{fileId}", h.filesDelete).Methods(http.MethodDelete)

	rr := h.artRouter
	get := []string{http.MethodGet, http.MethodHead}
	rr.HandleFunc("/_runtime/artefact.js", h.serveRuntime).Methods(get...)
	rr.HandleFunc("/_runtime/libs/{path:.*}", h.serveRuntimeLib).Methods(get...)
	rr.HandleFunc("/t/{token}", h.redirectTrailingSlash).Methods(get...)
	rr.HandleFunc("/t/{token}/", h.serveFile).Methods(get...)
	rr.HandleFunc("/t/{token}/_files/{fileId}", h.serveVisitorFile).Methods(get...)
	rr.HandleFunc("/t/{token}/_files/{rest:.*}", reservedFilesPath)
	rr.HandleFunc("/t/{token}/_files", reservedFilesPath)
	rr.HandleFunc("/t/{token}/{path:.*}", h.serveFile).Methods(get...)
	return h
}

// MatchesRequest reports whether the renderer owns this request: anything addressed to the
// artefact domain (so artefact hosts can never fall through to the SPA) and the app-host
// Host-Shell render APIs under /_r/.
func (h *Handler) MatchesRequest(r *http.Request) bool {
	return h.cfg.RenderHost.IsUnderDomain(r.Host) || strings.HasPrefix(r.URL.Path, "/_r/")
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Artefacts (public ones included) and the render APIs are never meant for search engines.
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	if h.cfg.RenderHost.IsCDNHost(r.Host) {
		h.cdn.ServeHTTP(w, r)
		return
	}
	if !isCleanRequestPath(r) {
		w.Header().Set("Cache-Control", "no-store")
		httpjson.Error(w, r, http.StatusNotFound, "NOT_FOUND", "not found")
		return
	}
	if h.cfg.RenderHost.IsUnderDomain(r.Host) {
		artID, ok := h.cfg.RenderHost.ArtefactID(r.Host)
		if !ok {
			http.NotFound(w, r)
			return
		}
		h.artRouter.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, artID)))
		return
	}
	if !h.isAllowedAppHost(r.Host) {
		http.NotFound(w, r)
		return
	}
	h.appRouter.ServeHTTP(w, r)
}

// isCleanRequestPath refuses dot segments, empty segments and encoded separators. The
// Host Shell builds /_r/<id>/ URLs from names chosen by the artefact: such a path must be
// refused outright, never cleaned and redirected (the browser would follow the redirect to
// another artefact or to the control plane).
func isCleanRequestPath(r *http.Request) bool {
	p := r.URL.Path
	if p == "" || p[0] != '/' {
		return false
	}
	cleaned := path.Clean(p)
	if strings.HasSuffix(p, "/") && cleaned != "/" {
		cleaned += "/"
	}
	if cleaned != p {
		return false
	}
	escaped := strings.ToLower(r.URL.EscapedPath())
	return !strings.Contains(escaped, "%2f") && !strings.Contains(escaped, "%5c") && !strings.Contains(p, "\\")
}

// artefactID returns the artefact bound to the request: from the Host on artefact hosts,
// from the /_r/{id}/ path on the app host.
func (h *Handler) artefactID(r *http.Request) (string, bool) {
	if id, ok := r.Context().Value(ctxKey{}).(string); ok {
		return id, true
	}
	return domain.ParseArtefactID(mux.Vars(r)["id"])
}

func (h *Handler) appOrigin() string {
	return strings.TrimRight(h.cfg.AppOrigin, "/")
}

func (h *Handler) redirectTrailingSlash(w http.ResponseWriter, r *http.Request) {
	artID, ok := h.artefactID(r)
	if !ok {
		httpjson.Error(w, r, http.StatusNotFound, "NOT_FOUND", "artefact not found")
		return
	}
	tok := mux.Vars(r)["token"]
	if !safeAssetTokenRe.MatchString(tok) {
		httpjson.Error(w, r, http.StatusNotFound, "NOT_FOUND", "artefact not found")
		return
	}
	_ = artID
	http.Redirect(w, r, "/t/"+tok+"/", http.StatusPermanentRedirect) // #nosec G710 -- regex-validated token, origin-relative path
}

// authExchange opens a render session for the trusted Host Shell (same-origin) and returns
// the artefact's dedicated render_origin, an artefact-scoped capability asset_token (for
// <render_origin>/t/<token>/*) plus a tab_token (for /_r/<id>/_db/*, /_auth/me and /_ws).
// It counts one view. With a ticket, it consumes the one-time render ticket of a
// signed-in viewer. Without one, it admits an anonymous visitor through the public link:
// rate limited per client and artefact, it needs the password of a protected link
// (PASSWORD_REQUIRED / PASSWORD_INVALID) and opens an anonymous session; an open link
// answers the "public" asset token and no tab token. Private and unknown artefacts
// always answer the same generic 401. The password is read from the body only and never
// logged or echoed. version is the pinned version of a read-only pinned session, 0 for
// the current one.
//
// The ONLY cookie of /_r/*: a correct password sets the unlock cookie
// (domain.PublicUnlockCookie, HttpOnly, Secure, SameSite=Strict, no Domain, Path of this
// very route, at most 7 days and never past the link's expiry). An exchange without a
// password nor ticket that carries it opens the same session without a password try; a
// refused one is cleared, counts as a password try and answers the generic 401. No other
// cookie is ever read, and the origin checks run before the cookie is.
func (h *Handler) authExchange(w http.ResponseWriter, r *http.Request) {
	setDBIsolationHeaders(w)
	if !h.checkAppOrigin(r) || !sameOriginFetch(r) {
		writeRenderError(w, r, domain.ErrInvalidOrigin)
		return
	}
	artID, ok := h.artefactID(r)
	if !ok {
		httpjson.Error(w, r, http.StatusBadRequest, "INVALID_HOST", "invalid artefact render URL")
		return
	}
	var req struct {
		Ticket   string `json:"ticket"`
		Password string `json:"password"`
	}
	if err := httpjson.DecodeLimit(w, r, &req, 4096); err != nil {
		writeRenderError(w, r, err)
		return
	}
	var (
		exchanged identityport.ExchangedTokens
		unlock    domain.PublicUnlock
		err       error
	)
	if req.Ticket != "" {
		exchanged, err = h.svc.ExchangeTicket(r.Context(), req.Ticket, artID)
	} else {
		if !h.limit(h.exchangeLimiter, w, r, artID, "too many anonymous sessions, retry later") {
			return
		}
		cookie := ""
		if req.Password == "" {
			cookie = unlockCookieValue(r)
		}
		switch {
		case cookie != "":
			exchanged, err = h.svc.ExchangeUnlock(r.Context(), artID, cookie)
			if errors.Is(err, domain.ErrUnlockInvalid) {
				http.SetCookie(w, unlockCookie(artID, "", -1))
				if !h.limit(h.passwordLimiter, w, r, artID, "too many password attempts, retry later") {
					return
				}
			}
		case req.Password != "":
			if !h.limit(h.passwordLimiter, w, r, artID, "too many password attempts, retry later") {
				return
			}
			exchanged, unlock, err = h.svc.ExchangeAnonymous(r.Context(), artID, req.Password)
		default:
			exchanged, _, err = h.svc.ExchangeAnonymous(r.Context(), artID, "")
		}
	}
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	if unlock.Token != "" {
		http.SetCookie(w, unlockCookie(artID, unlock.Token, int(unlock.MaxAge/time.Second)))
	}
	assetToken := exchanged.CookieToken
	if assetToken == "" {
		assetToken = "public"
	}
	res := map[string]any{
		"asset_token":    assetToken,
		"render_origin":  h.cfg.RenderHost.Origin(artID),
		"tab_token":      exchanged.TabToken,
		"role":           exchanged.Session.Role,
		"version":        exchanged.Session.VersionNum,
		"anonymous":      exchanged.Session.UserID == "",
		"file_max_bytes": h.visitorFileMaxBytes(),
	}
	if !exchanged.Session.ExpiresAt.IsZero() {
		res["expires_at"] = exchanged.Session.ExpiresAt.UTC().Format(time.RFC3339)
	}
	if pages := h.sessionPages(r, exchanged.Session, artID); pages != nil {
		res["pages"] = pages
	}
	if title := h.sessionTitle(r, exchanged.Session, artID); title != "" {
		res["title"] = title
	}
	httpjson.Respond(w, r, http.StatusOK, res)
}

func unlockCookieValue(r *http.Request) string {
	c, err := r.Cookie(domain.PublicUnlockCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

func unlockCookie(artID, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     domain.PublicUnlockCookie,
		Value:    value,
		Path:     domain.UnlockCookiePath(artID),
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	}
}

func sameOriginFetch(r *http.Request) bool {
	site := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")))
	return site == "" || site == "same-origin"
}

type pageView struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
	Dir   string `json:"dir"`
}

func (h *Handler) sessionPages(r *http.Request, sess identityport.Session, artID string) []pageView {
	pages, err := h.svc.SessionPages(r.Context(), sess, artID)
	if err != nil || len(pages) == 0 {
		return nil
	}
	out := make([]pageView, len(pages))
	for i, p := range pages {
		out[i] = pageView{Slug: p.Slug, Title: p.Title, Dir: p.Dir}
	}
	return out
}

func (h *Handler) sessionTitle(r *http.Request, sess identityport.Session, artID string) string {
	title, err := h.svc.SessionTitle(r.Context(), sess, artID)
	if err != nil {
		return ""
	}
	return title
}

func (h *Handler) authMe(w http.ResponseWriter, r *http.Request) {
	setDBIsolationHeaders(w)
	artID, tok, err := h.extractTabAuth(r, false)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	if !h.limitAnonymousRead(w, r, artID, tok) {
		return
	}
	sess, err := h.svc.ValidateTabToken(r.Context(), tok, artID)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	res := map[string]any{
		"authenticated": false,
		"role":          sess.Role,
		"render_origin": h.cfg.RenderHost.Origin(artID),
	}
	if sess.UserID != "" {
		groups := sess.Groups
		if groups == nil {
			groups = []string{}
		}
		res["authenticated"] = true
		res["id"] = sess.UserID
		res["email"] = sess.Email
		res["display_name"] = sess.DisplayName
		res["groups"] = groups
		res["version"] = sess.VersionNum
	}
	if pages := h.sessionPages(r, sess, artID); pages != nil {
		res["pages"] = pages
	}
	if title := h.sessionTitle(r, sess, artID); title != "" {
		res["title"] = title
	}
	httpjson.Respond(w, r, http.StatusOK, res)
}

func (h *Handler) serveRuntime(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.artefactID(r); !ok {
		httpjson.Error(w, r, http.StatusNotFound, "NOT_FOUND", "not found")
		return
	}
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Loaded same-origin by the artefact document of this very host only.
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(runtimeJS)
}

func (h *Handler) serveRuntimeLib(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.artefactID(r); !ok {
		httpjson.Error(w, r, http.StatusNotFound, "NOT_FOUND", "not found")
		return
	}
	rawPath := mux.Vars(r)["path"]
	clean := strings.TrimPrefix(path.Clean("/"+rawPath), "/")
	if clean == "" || strings.Contains(clean, "..") {
		httpjson.Error(w, r, http.StatusNotFound, "NOT_FOUND", "library not found")
		return
	}
	data, err := fs.ReadFile(runtimeLibsFS, "libs/"+clean)
	if err != nil {
		httpjson.Error(w, r, http.StatusNotFound, "NOT_FOUND", "library not found")
		return
	}
	ct := "application/octet-stream"
	switch {
	case strings.HasSuffix(clean, ".js"):
		ct = "application/javascript; charset=utf-8"
	case strings.HasSuffix(clean, ".css"):
		ct = "text/css; charset=utf-8"
	case strings.HasSuffix(clean, ".woff2"):
		ct = "font/woff2"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Cache-Control", "public, max-age=86400, immutable")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data) // #nosec G705 -- static embedded JS/CSS/font library bytes served with nosniff
}

func (h *Handler) serveFile(w http.ResponseWriter, r *http.Request) {
	artID, ok := h.artefactID(r)
	if !ok {
		httpjson.Error(w, r, http.StatusBadRequest, "INVALID_HOST", "invalid artefact render URL")
		return
	}
	token := mux.Vars(r)["token"]
	if !safeAssetTokenRe.MatchString(token) {
		httpjson.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "invalid render token")
		return
	}
	// An artefact document opened as a top-level page is sent back to the app viewer: artefacts
	// only ever run framed by the Host Shell (and frame-ancestors enforces who may frame them).
	if strings.EqualFold(r.Header.Get("Sec-Fetch-Dest"), "document") {
		w.Header().Set("Cache-Control", "no-store")
		// #nosec G710 -- fixed destination: configured app origin + canonical UUID validated from the Host.
		http.Redirect(w, r, h.appOrigin()+"/a/"+artID, http.StatusSeeOther)
		return
	}
	rawAssetToken := token
	if token == "public" {
		rawAssetToken = ""
	}

	filePath := mux.Vars(r)["path"]
	file, err := h.svc.ServeFile(r.Context(), rawAssetToken, artID, filePath)
	if err != nil {
		if errors.Is(err, domain.ErrUnauthorized) {
			httpjson.Error(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "open this artefact from the dashboard to establish a sandboxed session")
			return
		}
		writeRenderError(w, r, err)
		return
	}

	body := file.Content
	rewritten := strings.HasPrefix(file.MIMEType, "text/html")
	if rewritten {
		body = domain.InjectRuntimeScript(body, domain.RuntimeInjection{
			ArtefactID: artID, AssetToken: token, Version: file.VersionNum, AppOrigin: h.cfg.AppOrigin,
			CDNOrigin: h.cfg.RenderHost.CDNOrigin(), ImportMap: h.importMap,
			PageDir: file.PageDir, PageSlug: file.PageSlug, DataPrefix: file.DataPrefix,
		})
	}
	etag := weakETag(file.SHA256, body, rewritten)

	w.Header().Set("Content-Type", file.MIMEType)
	// CRITICAL: every served file carries the sandbox CSP bound to THIS artefact's dedicated
	// origin (artID comes from the Host, never from the path).
	w.Header().Set("Content-Security-Policy", domain.BuildArtefactCSP(h.cfg.RenderHost.Origin(artID), token, h.cfg.AppOrigin, h.cfg.RenderHost.CDNOrigin(), h.cfg.ExtraCSP))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", etag)
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	writeMaybeGzipped(w, r, file.MIMEType, body)
}

const (
	wsReadLimit       = 16 << 10
	wsRevalidateEvery = 30 * time.Second
)

// BroadcastDocChange relays a committed DocumentDB change to the WebSocket tabs of
// this replica that subscribed to its collection.
func (h *Handler) BroadcastDocChange(ctx context.Context, evt eventbus.DocChange) {
	h.hub.BroadcastDocChange(ctx, h.svc, evt)
}

type wsInbound struct {
	Type       string          `json:"type"`
	Token      string          `json:"token"`
	AnonKey    string          `json:"anon_key"`
	Collection string          `json:"collection"`
	Doc        string          `json:"doc"`
	State      json.RawMessage `json:"state"`
	Data       json.RawMessage `json:"data"`
}

// BroadcastCRDT relays an appended shared document update to the subscribed tabs of
// this replica.
func (h *Handler) BroadcastCRDT(ctx context.Context, evt eventbus.CRDTEvent) {
	h.hub.BroadcastCRDT(ctx, h.svc, evt)
}

func (h *Handler) handleWS(w http.ResponseWriter, r *http.Request) {
	setDBIsolationHeaders(w)
	artID, ok := h.artefactID(r)
	if !ok {
		http.Error(w, "invalid artefact id", http.StatusBadRequest)
		return
	}
	if !sameOriginFetch(r) {
		writeRenderError(w, r, domain.ErrInvalidOrigin)
		return
	}
	if !h.limit(h.wsUpgradeLimiter, w, r, artID, "too many websocket connections, retry later") {
		return
	}
	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin: func(req *http.Request) bool {
			return h.checkAppOrigin(req)
		},
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	conn.SetReadLimit(wsReadLimit)

	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	var authMsg wsInbound
	if err := conn.ReadJSON(&authMsg); err != nil || authMsg.Type != "auth" {
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "auth required"))
		return
	}
	auth := renderuc.TabAuth{Token: authMsg.Token, AnonKey: authMsg.AnonKey}
	viewer, err := h.svc.ResolveViewer(r.Context(), auth, artID)
	if err != nil {
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "unauthorized"))
		return
	}

	_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	})

	client := &wsClient{
		artefactID: artID,
		clientIP:   clientIP(r, h.cfg.TrustedProxyHops),
		conn:       conn,
		send:       make(chan []byte, 256),
		peer:       domain.NewPeer(artID, viewer, randomID()),
		bucket:     domain.NewTokenBucket(domain.PresenceTabRate, domain.PresenceTabBurst, time.Now()),
		viewer:     viewer,
		subs:       make(map[string]struct{}),
	}
	if !h.hub.tryJoin(client) {
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseTryAgainLater, "connection limit reached"))
		return
	}
	defer h.hub.leave(client)
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := conn.WriteJSON(map[string]any{"type": "ready", "self": client.peer}); err != nil {
		return
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			var msg wsInbound
			if err := conn.ReadJSON(&msg); err != nil {
				return
			}
			h.handleWSMessage(client, msg)
		}
	}()

	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	revalidate := time.NewTicker(wsRevalidateEvery)
	defer revalidate.Stop()

	for {
		select {
		case <-done:
			return
		case payload, open := <-client.send:
			if !open {
				return
			}
			client.pendingBytes.Add(-int64(len(payload)))
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteMessage(websocket.TextMessage, payload); err != nil {
				return
			}
		case <-ping.C:
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		case <-revalidate.C:
			v, err := h.svc.ResolveViewer(r.Context(), auth, artID)
			if err != nil {
				_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "unauthorized"))
				return
			}
			client.setViewer(v)
		}
	}
}

func (h *Handler) handleWSMessage(c *wsClient, msg wsInbound) {
	switch msg.Type {
	case "subscribe":
		if !domain.ValidCollection(msg.Collection) {
			h.wsError(c, "INVALID_COLLECTION")
			return
		}
		if !c.subscribe(msg.Collection) {
			h.wsError(c, "TOO_MANY_SUBSCRIPTIONS")
		}
	case "unsubscribe":
		c.unsubscribe(msg.Collection)
	case "crdt_subscribe":
		switch {
		case !domain.ValidCRDTDoc(msg.Doc):
			h.wsError(c, "INVALID_CRDT_DOC")
		case !c.crdtSubscribe(msg.Doc):
			h.wsError(c, "TOO_MANY_CRDT_DOCS")
		default:
			h.hub.deliver(c, marshal(map[string]string{"type": "crdt_subscribed", "doc": msg.Doc}))
		}
	case "crdt_unsubscribe":
		c.crdtUnsubscribe(msg.Doc)
	case "presence":
		if !h.hub.updateState(c, msg.State) {
			h.wsError(c, "PRESENCE_REJECTED")
		}
	case "broadcast":
		if !h.hub.broadcast(c, msg.Data) {
			h.wsError(c, "BROADCAST_REJECTED")
		}
	}
}

func (h *Handler) wsError(c *wsClient, code string) {
	payload, err := json.Marshal(map[string]string{"type": "error", "code": code})
	if err == nil {
		h.hub.deliver(c, payload)
	}
}

// extractTabAuth enforces Host-Shell-only access on /_r/{id}/_db/* and /_r/{id}/_auth/me:
// strictly rejects Origin: null (sandboxed iframe), Sec-Fetch-Site: cross-site, and foreign origins.
func (h *Handler) extractTabAuth(r *http.Request, requireOrigin bool) (artID, tabToken string, err error) {
	artID, ok := h.artefactID(r)
	if !ok {
		return "", "", domain.ErrInvalidHost
	}
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if strings.EqualFold(origin, "null") {
		return "", "", domain.ErrInvalidOrigin
	}
	if !sameOriginFetch(r) {
		return "", "", domain.ErrInvalidOrigin
	}
	if requireOrigin || origin != "" {
		if !h.checkAppOrigin(r) {
			return "", "", domain.ErrInvalidOrigin
		}
	}
	hdr := strings.TrimSpace(r.Header.Get("Authorization"))
	if hdr == "" {
		// Anonymous request: renderer app will validate whether the artefact has public access.
		return artID, "", nil
	}
	if len(hdr) < 8 || !strings.EqualFold(hdr[:7], "Bearer ") {
		return "", "", domain.ErrUnauthorized
	}
	tok := strings.TrimSpace(hdr[7:])
	if tok == "" {
		return "", "", domain.ErrUnauthorized
	}
	return artID, tok, nil
}

func tabAuth(r *http.Request, tok string) renderuc.TabAuth {
	return renderuc.TabAuth{Token: tok, AnonKey: strings.TrimSpace(r.Header.Get(domain.AnonKeyHeader))}
}

func setDBIsolationHeaders(w http.ResponseWriter) {
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func (h *Handler) dbStats(w http.ResponseWriter, r *http.Request) {
	setDBIsolationHeaders(w)
	artID, tok, err := h.extractTabAuth(r, false)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	if !h.limitAnonymousRead(w, r, artID, tok) {
		return
	}
	st, err := h.svc.DocDBStats(r.Context(), tok, artID)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, st)
}

func (h *Handler) dbList(w http.ResponseWriter, r *http.Request) {
	setDBIsolationHeaders(w)
	artID, tok, err := h.extractTabAuth(r, false)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	if !h.limitAnonymousRead(w, r, artID, tok) {
		return
	}
	q := r.URL.Query()
	opts := artefactport.ListOptions{}
	if f := q.Get("filter"); f != "" {
		if len(f) > 4096 {
			httpjson.Error(w, r, http.StatusBadRequest, "INVALID_FILTER", "filter exceeds maximum length")
			return
		}
		opts.Filter = json.RawMessage(f)
	}
	if l := q.Get("limit"); l != "" {
		opts.Limit, _ = strconv.Atoi(l)
	}
	if o := q.Get("offset"); o != "" {
		opts.Offset, _ = strconv.Atoi(o)
	}
	docs, err := h.svc.ListDocuments(r.Context(), tabAuth(r, tok), artID, mux.Vars(r)["collection"], opts)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, docs)
}

func (h *Handler) dbQuery(w http.ResponseWriter, r *http.Request) {
	setDBIsolationHeaders(w)
	artID, tok, err := h.extractTabAuth(r, true)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	if !h.limitAnonymousRead(w, r, artID, tok) {
		return
	}
	var req artefactport.QuerySpec
	if err := httpjson.DecodeLimit(w, r, &req, 64<<10); err != nil {
		writeRenderError(w, r, err)
		return
	}
	res, err := h.svc.QueryDocuments(r.Context(), tabAuth(r, tok), artID, mux.Vars(r)["collection"], req)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, res)
}

func (h *Handler) dbGet(w http.ResponseWriter, r *http.Request) {
	setDBIsolationHeaders(w)
	artID, tok, err := h.extractTabAuth(r, false)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	if !h.limitAnonymousRead(w, r, artID, tok) {
		return
	}
	vars := mux.Vars(r)
	doc, err := h.svc.GetDocument(r.Context(), tabAuth(r, tok), artID, vars["collection"], vars["doc_id"])
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, doc)
}

func (h *Handler) dbPut(w http.ResponseWriter, r *http.Request) {
	setDBIsolationHeaders(w)
	artID, tok, err := h.extractTabAuth(r, true)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	if !h.limitAnonymousWrite(w, r, artID, tok) {
		return
	}
	if err := h.svc.AuthorizeWrite(r.Context(), tabAuth(r, tok), artID); err != nil {
		writeRenderError(w, r, err)
		return
	}
	var req struct {
		Data            json.RawMessage `json:"data"`
		ExpectedVersion *int            `json:"expected_version,omitempty"`
	}
	if err := httpjson.DecodeLimit(w, r, &req, 2<<20+4096); err != nil {
		writeRenderError(w, r, err)
		return
	}
	vars := mux.Vars(r)
	doc, err := h.svc.PutDocument(r.Context(), tabAuth(r, tok), artID, vars["collection"], vars["doc_id"], req.Data, req.ExpectedVersion)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, doc)
}

func (h *Handler) dbDelete(w http.ResponseWriter, r *http.Request) {
	setDBIsolationHeaders(w)
	artID, tok, err := h.extractTabAuth(r, true)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	if !h.limitAnonymousWrite(w, r, artID, tok) {
		return
	}
	vars := mux.Vars(r)
	if err := h.svc.DeleteDocument(r.Context(), tabAuth(r, tok), artID, vars["collection"], vars["doc_id"]); err != nil {
		writeRenderError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) crdtLoad(w http.ResponseWriter, r *http.Request) {
	setDBIsolationHeaders(w)
	artID, tok, err := h.extractTabAuth(r, false)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	if !h.limitAnonymousRead(w, r, artID, tok) {
		return
	}
	var since int64
	if v := r.URL.Query().Get("since"); v != "" {
		if since, err = strconv.ParseInt(v, 10, 64); err != nil || since < 0 {
			writeRenderError(w, r, domain.ErrValidation)
			return
		}
	}
	st, err := h.svc.LoadCRDT(r.Context(), tabAuth(r, tok), artID, mux.Vars(r)["doc"], since)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, st)
}

func base64Limit(raw int) int64 { return int64(raw/3*4) + 4096 }

func crdtBodyError(err error) error {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return domain.ErrCRDTTooLarge
	}
	return domain.ErrValidation
}

func (h *Handler) crdtAppend(w http.ResponseWriter, r *http.Request) {
	setDBIsolationHeaders(w)
	artID, tok, err := h.extractTabAuth(r, true)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	if !h.limitAnonymous(h.crdtLimiter, w, r, artID, tok, "too many anonymous writes, retry later") {
		return
	}
	if err := h.svc.AuthorizeWrite(r.Context(), tabAuth(r, tok), artID); err != nil {
		writeRenderError(w, r, err)
		return
	}
	var req struct {
		Update []byte `json:"update"`
	}
	if err := httpjson.DecodeLimit(w, r, &req, base64Limit(domain.MaxCRDTUpdateBytes)); err != nil {
		writeRenderError(w, r, crdtBodyError(err))
		return
	}
	res, err := h.svc.AppendCRDT(r.Context(), tabAuth(r, tok), artID, mux.Vars(r)["doc"], req.Update)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	httpjson.Respond(w, r, http.StatusOK, res)
}

func (h *Handler) crdtCompact(w http.ResponseWriter, r *http.Request) {
	setDBIsolationHeaders(w)
	artID, tok, err := h.extractTabAuth(r, true)
	if err != nil {
		writeRenderError(w, r, err)
		return
	}
	if !h.limitAnonymous(h.crdtLimiter, w, r, artID, tok, "too many anonymous writes, retry later") {
		return
	}
	if err := h.svc.AuthorizeWrite(r.Context(), tabAuth(r, tok), artID); err != nil {
		writeRenderError(w, r, err)
		return
	}
	var req struct {
		Snapshot []byte `json:"snapshot"`
		UptoSeq  int64  `json:"upto_seq"`
	}
	if err := httpjson.DecodeLimit(w, r, &req, base64Limit(domain.MaxCRDTSnapshotBytes)); err != nil {
		writeRenderError(w, r, crdtBodyError(err))
		return
	}
	if err := h.svc.CompactCRDT(r.Context(), tabAuth(r, tok), artID, mux.Vars(r)["doc"], req.Snapshot, req.UptoSeq); err != nil {
		writeRenderError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) isAllowedAppHost(host string) bool {
	base := strings.TrimRight(strings.TrimSpace(h.cfg.AppOrigin), "/")
	if base == "" {
		return true
	}
	bu, err := url.Parse(base)
	if err != nil || bu.Host == "" {
		return false
	}
	if strings.EqualFold(host, bu.Host) {
		return true
	}
	if strings.HasSuffix(strings.ToLower(bu.Hostname()), ".localhost") {
		alt := "localhost"
		if p := bu.Port(); p != "" {
			alt += ":" + p
		}
		if strings.EqualFold(host, alt) {
			return true
		}
	}
	return false
}

func (h *Handler) checkAppOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" || strings.EqualFold(origin, "null") {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
		return false
	}
	base := strings.TrimRight(strings.TrimSpace(h.cfg.AppOrigin), "/")
	if base == "" {
		return strings.EqualFold(u.Host, r.Host)
	}
	if !h.isAllowedAppHost(r.Host) {
		return false
	}
	if strings.EqualFold(origin, base) {
		return true
	}
	if bu, err := url.Parse(base); err == nil && strings.HasSuffix(strings.ToLower(bu.Hostname()), ".localhost") {
		alt := bu.Scheme + "://localhost"
		if p := bu.Port(); p != "" {
			alt += ":" + p
		}
		if strings.EqualFold(origin, alt) {
			return true
		}
	}
	return false
}

func writeRenderError(w http.ResponseWriter, r *http.Request, err error) {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		httpjson.Error(w, r, http.StatusRequestEntityTooLarge, "REQUEST_TOO_LARGE", "request body exceeds maximum allowed size")
		return
	}
	if errors.Is(err, httpjson.ErrBadRequest) {
		httpjson.Error(w, r, http.StatusBadRequest, "BAD_REQUEST", "malformed request body")
		return
	}
	var de *domain.Error
	if errors.As(err, &de) {
		switch {
		case errors.Is(err, domain.ErrUnauthorized):
			httpjson.Error(w, r, http.StatusUnauthorized, de.Code, de.Message)
		case errors.Is(err, domain.ErrForbidden), errors.Is(err, domain.ErrInvalidOrigin):
			httpjson.Error(w, r, http.StatusForbidden, de.Code, de.Message)
		case errors.Is(err, domain.ErrNotFound):
			httpjson.Error(w, r, http.StatusNotFound, de.Code, de.Message)
		case errors.Is(err, domain.ErrQuotaExceeded):
			httpjson.Error(w, r, http.StatusRequestEntityTooLarge, de.Code, de.Message)
		case errors.Is(err, domain.ErrConflict):
			httpjson.Error(w, r, http.StatusConflict, de.Code, de.Message)
		case errors.Is(err, domain.ErrUnsupportedFileType):
			httpjson.Error(w, r, http.StatusUnsupportedMediaType, de.Code, de.Message)
		case errors.Is(err, domain.ErrValidation), errors.Is(err, domain.ErrInvalidHost):
			httpjson.Error(w, r, http.StatusBadRequest, de.Code, de.Message)
		default:
			httpjson.Error(w, r, http.StatusInternalServerError, de.Code, de.Message)
		}
		return
	}
	httpjson.Error(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal error")
}
