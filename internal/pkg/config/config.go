// Package config loads application configuration from YAML files and
// CAPSILO_-prefixed environment variables using koanf.
package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/pkg/renderhost"
	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/providers/env"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

// Config holds the complete runtime configuration for backend, frontend, or all-in-one modes.
type Config struct {
	Server    ServerConfig    `koanf:"server"`
	Postgres  PostgresConfig  `koanf:"postgres"`
	Security  SecurityConfig  `koanf:"security"`
	Auth      AuthConfig      `koanf:"auth"`
	Artefacts ArtefactsConfig `koanf:"artefacts"`
	DocDB     DocDBConfig     `koanf:"docdb"`
	Renderer  RendererConfig  `koanf:"renderer"`
	Runtime   RuntimeConfig   `koanf:"runtime"`
	// Notifications configures outbound webhooks (the in-app inbox needs nothing).
	Notifications NotificationsConfig `koanf:"notifications"`
}

// NotificationsConfig.WebhookHosts lists the hosts users may send webhooks to: exact
// hosts ("hooks.slack.com") or subdomain wildcards ("*.example.com"). Empty disables
// webhooks. Set CAPSILO_NOTIFICATIONS__WEBHOOK_HOSTS as a comma-separated list.
type NotificationsConfig struct {
	WebhookHosts []string `koanf:"webhook_hosts"`
}

type ServerConfig struct {
	Addr        string `koanf:"addr"`
	MetricsAddr string `koanf:"metrics_addr"`
	AppHost     string `koanf:"app_host"`
	AppScheme   string `koanf:"app_scheme"`
	// ArtefactHost is the artefact domain (host[:port]); artefact <id> is served from
	// <id>.<ArtefactHost>. It MUST be a different registrable domain than AppHost.
	ArtefactHost string `koanf:"artefact_host"`
	// ArtefactScheme defaults to AppScheme.
	ArtefactScheme  string        `koanf:"artefact_scheme"`
	BackendProxyURL string        `koanf:"backend_proxy_url"`
	CookieSecure    bool          `koanf:"cookie_secure"`
	ReadTimeout     time.Duration `koanf:"read_timeout"`
	WriteTimeout    time.Duration `koanf:"write_timeout"`
	IdleTimeout     time.Duration `koanf:"idle_timeout"`
	// TrustedProxyHops is how many reverse proxies in front of the app each append to
	// X-Forwarded-For (default 1, max 10). The visitor IP used for rate limiting is the
	// entry that many positions from the right. Set it to 2 when a tunnel or second
	// ingress sits between the visitor-facing proxy and the app.
	TrustedProxyHops int `koanf:"trusted_proxy_hops"`
}

// AppOrigin returns scheme://app_host without a trailing slash.
func (s ServerConfig) AppOrigin() string {
	return fmt.Sprintf("%s://%s", s.AppScheme, s.AppHost)
}

// RenderHost parses the artefact domain configuration.
func (s ServerConfig) RenderHost() (renderhost.Host, error) {
	scheme := s.ArtefactScheme
	if scheme == "" {
		scheme = s.AppScheme
	}
	return renderhost.Parse(scheme, s.ArtefactHost)
}

type PostgresConfig struct {
	DSN         string `koanf:"dsn"`
	FrontendDSN string `koanf:"frontend_dsn"`
	MaxConns    int32  `koanf:"max_conns"`
	MinConns    int32  `koanf:"min_conns"`
}

type SecurityConfig struct {
	MasterKey string `koanf:"master_key"`
}

type AuthConfig struct {
	SessionTTL      time.Duration `koanf:"session_ttl"`
	TicketTTL       time.Duration `koanf:"ticket_ttl"`
	RenderTokenTTL  time.Duration `koanf:"render_token_ttl"`
	OAuthAccessTTL  time.Duration `koanf:"oauth_access_ttl"`
	DevLoginEnabled bool          `koanf:"dev_login_enabled"`
	// AdminGroups are the SSO/SAML groups whose members get the admin console (stats,
	// templates, read-only config); set CAPSILO_AUTH__ADMIN_GROUPS as a comma-separated list.
	// Admins never get access to content they were not granted.
	AdminGroups []string   `koanf:"admin_groups"`
	OIDC        OIDCConfig `koanf:"oidc"`
	SAML        SAMLConfig `koanf:"saml"`
}

type OIDCConfig struct {
	Enabled      bool     `koanf:"enabled"`
	IssuerURL    string   `koanf:"issuer_url"`
	ClientID     string   `koanf:"client_id"`
	ClientSecret string   `koanf:"client_secret"`
	RedirectURL  string   `koanf:"redirect_url"`
	GroupsClaim  string   `koanf:"groups_claim"`
	Scopes       []string `koanf:"scopes"`
}

type SAMLConfig struct {
	Enabled         bool   `koanf:"enabled"`
	EntityID        string `koanf:"entity_id"`
	ACSURL          string `koanf:"acs_url"`
	IDPMetadataURL  string `koanf:"idp_metadata_url"`
	CertPath        string `koanf:"cert_path"`
	KeyPath         string `koanf:"key_path"`
	GroupsAttribute string `koanf:"groups_attribute"`
	EmailAttribute  string `koanf:"email_attribute"`
	NameAttribute   string `koanf:"name_attribute"`
}

type ArtefactsConfig struct {
	MaxFileSizeBytes    int64 `koanf:"max_file_size_bytes"`
	MaxVersionSizeBytes int64 `koanf:"max_version_size_bytes"`
	// TrashRetention keeps deleted artefacts restorable this long; 0 deletes immediately.
	TrashRetention time.Duration `koanf:"trash_retention"`
	// UserQuotaBytes is the default per-user storage quota (artefact files over all
	// versions, trash included, plus DocumentDBs); 0 is unlimited. Administrators set
	// per-user overrides in the admin console.
	UserQuotaBytes int64 `koanf:"user_quota_bytes"`
	// VisitorFileMaxBytes caps one file uploaded by a visitor (default 10 MiB, at most
	// 25 MiB so it fits the 30 MiB gateway body limit).
	VisitorFileMaxBytes int64 `koanf:"visitor_file_max_bytes"`
}

type DocDBConfig struct {
	AdminDSN            string        `koanf:"admin_dsn"`
	DefaultMaxSizeBytes int64         `koanf:"default_max_size_bytes"`
	HardMaxSizeBytes    int64         `koanf:"hard_max_size_bytes"`
	MaxCachedPools      int           `koanf:"max_cached_pools"`
	PoolIdleTTL         time.Duration `koanf:"pool_idle_ttl"`
}

type RendererConfig struct {
	CSPExtraScriptSrc  string `koanf:"csp_extra_script_src"`
	CSPExtraStyleSrc   string `koanf:"csp_extra_style_src"`
	CSPExtraImgSrc     string `koanf:"csp_extra_img_src"`
	CSPExtraConnectSrc string `koanf:"csp_extra_connect_src"`
	CSPExtraFontSrc    string `koanf:"csp_extra_font_src"`
}

// RuntimeConfig.ExtraLibsDir is the read-only directory of heavy runtime libraries baked
// into the Docker image (/usr/share/capsilo/libs: DuckDB-WASM, Pyodide), served from
// cdn.<artefact_host>/libs/ by the frontend pod. Empty or absent: those libraries answer 404
// ("not available"). Set CAPSILO_RUNTIME__EXTRA_LIBS_DIR.
type RuntimeConfig struct {
	ExtraLibsDir string `koanf:"extra_libs_dir"`
}

func defaults() map[string]any {
	return map[string]any{
		"server.addr":                      ":8080",
		"server.metrics_addr":              "",
		"server.app_host":                  "app.localhost:8080",
		"server.app_scheme":                "http",
		"server.artefact_host":             "usercontent.localhost:8080",
		"server.read_timeout":              "15s",
		"server.write_timeout":             "30s",
		"server.idle_timeout":              "120s",
		"server.trusted_proxy_hops":        1,
		"postgres.max_conns":               20,
		"postgres.min_conns":               2,
		"auth.session_ttl":                 "24h",
		"auth.ticket_ttl":                  "30s",
		"auth.render_token_ttl":            "2h",
		"auth.oauth_access_ttl":            "1h",
		"auth.dev_login_enabled":           false,
		"auth.oidc.groups_claim":           "groups",
		"auth.oidc.scopes":                 []string{"openid", "profile", "email"},
		"auth.saml.groups_attribute":       "groups",
		"auth.saml.email_attribute":        "email",
		"auth.saml.name_attribute":         "displayName",
		"artefacts.max_file_size_bytes":    int64(5 << 20),
		"artefacts.max_version_size_bytes": int64(20 << 20),
		"artefacts.trash_retention":        "720h",
		"artefacts.user_quota_bytes":       int64(0),
		"artefacts.visitor_file_max_bytes": int64(10 << 20),
		"docdb.default_max_size_bytes":     int64(10 << 20),
		"docdb.hard_max_size_bytes":        int64(100 << 20),
		"docdb.max_cached_pools":           64,
		"docdb.pool_idle_ttl":              "10m",
	}
}

// MaxVisitorFileBytes is the highest artefacts.visitor_file_max_bytes accepted.
const MaxVisitorFileBytes int64 = 25 << 20

// Load reads defaults, optional YAML configFile, and CAPSILO_-prefixed env vars.
func Load(configFile string) (Config, error) {
	k := koanf.New(".")
	if err := k.Load(confmap.Provider(defaults(), "."), nil); err != nil {
		return Config{}, fmt.Errorf("config: load defaults: %w", err)
	}
	if configFile != "" {
		if err := k.Load(file.Provider(configFile), yaml.Parser()); err != nil {
			return Config{}, fmt.Errorf("config: load file %q: %w", configFile, err)
		}
	}
	if err := k.Load(env.Provider("CAPSILO_", ".", func(s string) string {
		s = strings.TrimPrefix(s, "CAPSILO_")
		return strings.ToLower(strings.ReplaceAll(s, "__", "."))
	}), nil); err != nil {
		return Config{}, fmt.Errorf("config: load env: %w", err)
	}

	if raw, ok := k.Get("notifications.webhook_hosts").(string); ok {
		parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
		_ = k.Set("notifications.webhook_hosts", parts)
	}
	if raw, ok := k.Get("auth.admin_groups").(string); ok {
		var groups []string
		for g := range strings.SplitSeq(raw, ",") {
			if g = strings.TrimSpace(g); g != "" {
				groups = append(groups, g)
			}
		}
		_ = k.Set("auth.admin_groups", groups)
	}
	if rawScopes, ok := k.Get("auth.oidc.scopes").(string); ok {
		parts := strings.FieldsFunc(rawScopes, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
		_ = k.Set("auth.oidc.scopes", parts)
	}

	var cfg Config
	if err := k.Unmarshal("", &cfg); err != nil {
		return Config{}, fmt.Errorf("config: unmarshal: %w", err)
	}
	cfg.Server.AppScheme = strings.ToLower(strings.TrimSpace(cfg.Server.AppScheme))
	if cfg.Server.AppScheme != "http" && cfg.Server.AppScheme != "https" {
		return Config{}, fmt.Errorf("config: server.app_scheme must be http or https, got %q", cfg.Server.AppScheme)
	}
	cfg.Server.ArtefactScheme = strings.ToLower(strings.TrimSpace(cfg.Server.ArtefactScheme))
	if cfg.Server.ArtefactScheme != "" && cfg.Server.ArtefactScheme != "http" && cfg.Server.ArtefactScheme != "https" {
		return Config{}, fmt.Errorf("config: server.artefact_scheme must be http or https, got %q", cfg.Server.ArtefactScheme)
	}
	if cfg.Server.AppScheme == "https" && cfg.Server.ArtefactScheme == "http" {
		return Config{}, fmt.Errorf("config: server.artefact_scheme cannot be http when server.app_scheme is https")
	}
	if cfg.Server.ReadTimeout <= 0 || cfg.Server.WriteTimeout <= 0 || cfg.Server.IdleTimeout <= 0 {
		return Config{}, fmt.Errorf("config: server read_timeout, write_timeout and idle_timeout must be positive")
	}
	if !k.Exists("server.cookie_secure") {
		cfg.Server.CookieSecure = cfg.Server.AppScheme == "https"
	} else if cfg.Server.AppScheme == "https" && !cfg.Server.CookieSecure {
		return Config{}, fmt.Errorf("config: server.cookie_secure cannot be false when server.app_scheme is https")
	}
	if cfg.DocDB.AdminDSN == "" {
		cfg.DocDB.AdminDSN = cfg.Postgres.DSN
	}
	rh, err := cfg.Server.RenderHost()
	if err != nil {
		return Config{}, fmt.Errorf("config: server.artefact_host: %w", err)
	}
	if err := rh.ValidateSiteSeparation(cfg.Server.AppHost); err != nil {
		return Config{}, fmt.Errorf("config: server.artefact_host: %w", err)
	}
	if cfg.Server.TrustedProxyHops < 0 || cfg.Server.TrustedProxyHops > 10 {
		return Config{}, fmt.Errorf("config: server.trusted_proxy_hops must be between 0 and 10, got %d", cfg.Server.TrustedProxyHops)
	}
	if cfg.Artefacts.MaxFileSizeBytes <= 0 || cfg.Artefacts.MaxVersionSizeBytes <= 0 {
		return Config{}, fmt.Errorf("config: artefacts.max_file_size_bytes and max_version_size_bytes must be positive")
	}
	if cfg.Artefacts.TrashRetention < 0 {
		return Config{}, fmt.Errorf("config: artefacts.trash_retention must not be negative, got %s", cfg.Artefacts.TrashRetention)
	}
	if cfg.Artefacts.UserQuotaBytes < 0 {
		return Config{}, fmt.Errorf("config: artefacts.user_quota_bytes must be 0 (unlimited) or positive, got %d", cfg.Artefacts.UserQuotaBytes)
	}
	if cfg.Artefacts.VisitorFileMaxBytes < 1 || cfg.Artefacts.VisitorFileMaxBytes > MaxVisitorFileBytes {
		return Config{}, fmt.Errorf("config: artefacts.visitor_file_max_bytes must be between 1 and %d, got %d", MaxVisitorFileBytes, cfg.Artefacts.VisitorFileMaxBytes)
	}
	if cfg.DocDB.DefaultMaxSizeBytes <= 0 || cfg.DocDB.HardMaxSizeBytes <= 0 {
		return Config{}, fmt.Errorf("config: docdb.default_max_size_bytes and hard_max_size_bytes must be positive")
	}
	if cfg.DocDB.DefaultMaxSizeBytes > cfg.DocDB.HardMaxSizeBytes {
		return Config{}, fmt.Errorf("config: docdb.default_max_size_bytes (%d) exceeds hard_max_size_bytes (%d)",
			cfg.DocDB.DefaultMaxSizeBytes, cfg.DocDB.HardMaxSizeBytes)
	}
	for name, val := range map[string]string{
		"renderer.csp_extra_script_src":  cfg.Renderer.CSPExtraScriptSrc,
		"renderer.csp_extra_style_src":   cfg.Renderer.CSPExtraStyleSrc,
		"renderer.csp_extra_img_src":     cfg.Renderer.CSPExtraImgSrc,
		"renderer.csp_extra_connect_src": cfg.Renderer.CSPExtraConnectSrc,
		"renderer.csp_extra_font_src":    cfg.Renderer.CSPExtraFontSrc,
	} {
		if err := validateExtraCSP(name, val); err != nil {
			return Config{}, err
		}
	}
	return cfg, nil
}

func validateExtraCSP(name, val string) error {
	if strings.ContainsAny(val, ";\r\n") {
		return fmt.Errorf("config: %s must not contain ';', CR, or LF", name)
	}
	if strings.Contains(strings.ToLower(val), "unsafe-eval") {
		return fmt.Errorf("config: %s must never allow 'unsafe-eval'", name)
	}
	return nil
}
