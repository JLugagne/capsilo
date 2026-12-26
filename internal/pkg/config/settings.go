package config

import (
	"strconv"
	"strings"
	"time"
)

// Setting is one effective configuration value shown to administrators.
type Setting struct {
	Section string
	Key     string
	Value   string
	// Env is the environment variable overriding the value.
	Env string
}

// PublicSettings lists an explicit allowlist of non-secret settings for the admin
// console. DSNs, the master key, client secrets and key paths are never included: add
// a key here only after checking it cannot carry a credential.
func (c Config) PublicSettings() []Setting {
	b := strconv.FormatBool
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	d := func(v time.Duration) string { return v.String() }
	l := func(v []string) string { return strings.Join(v, ", ") }
	artefactScheme := c.Server.ArtefactScheme
	if artefactScheme == "" {
		artefactScheme = c.Server.AppScheme
	}
	rows := [][3]string{
		{"server", "metrics_addr", c.Server.MetricsAddr},
		{"server", "app_host", c.Server.AppHost},
		{"server", "app_scheme", c.Server.AppScheme},
		{"server", "artefact_host", c.Server.ArtefactHost},
		{"server", "artefact_scheme", artefactScheme},
		{"server", "cookie_secure", b(c.Server.CookieSecure)},
		{"server", "trusted_proxy_hops", strconv.Itoa(c.Server.TrustedProxyHops)},
		{"server", "read_timeout", d(c.Server.ReadTimeout)},
		{"server", "write_timeout", d(c.Server.WriteTimeout)},
		{"server", "idle_timeout", d(c.Server.IdleTimeout)},
		{"postgres", "max_conns", n(int64(c.Postgres.MaxConns))},
		{"postgres", "min_conns", n(int64(c.Postgres.MinConns))},
		{"auth", "admin_groups", l(c.Auth.AdminGroups)},
		{"auth", "dev_login_enabled", b(c.Auth.DevLoginEnabled)},
		{"auth", "session_ttl", d(c.Auth.SessionTTL)},
		{"auth", "render_token_ttl", d(c.Auth.RenderTokenTTL)},
		{"auth", "oauth_access_ttl", d(c.Auth.OAuthAccessTTL)},
		{"auth", "oidc.enabled", b(c.Auth.OIDC.Enabled)},
		{"auth", "oidc.issuer_url", c.Auth.OIDC.IssuerURL},
		{"auth", "oidc.groups_claim", c.Auth.OIDC.GroupsClaim},
		{"auth", "oidc.scopes", l(c.Auth.OIDC.Scopes)},
		{"auth", "saml.enabled", b(c.Auth.SAML.Enabled)},
		{"auth", "saml.idp_metadata_url", c.Auth.SAML.IDPMetadataURL},
		{"auth", "saml.groups_attribute", c.Auth.SAML.GroupsAttribute},
		{"artefacts", "max_file_size_bytes", n(c.Artefacts.MaxFileSizeBytes)},
		{"artefacts", "max_version_size_bytes", n(c.Artefacts.MaxVersionSizeBytes)},
		{"artefacts", "trash_retention", d(c.Artefacts.TrashRetention)},
		{"artefacts", "user_quota_bytes", n(c.Artefacts.UserQuotaBytes)},
		{"docdb", "default_max_size_bytes", n(c.DocDB.DefaultMaxSizeBytes)},
		{"docdb", "hard_max_size_bytes", n(c.DocDB.HardMaxSizeBytes)},
		{"docdb", "max_cached_pools", strconv.Itoa(c.DocDB.MaxCachedPools)},
		{"docdb", "pool_idle_ttl", d(c.DocDB.PoolIdleTTL)},
		{"renderer", "csp_extra_script_src", c.Renderer.CSPExtraScriptSrc},
		{"renderer", "csp_extra_style_src", c.Renderer.CSPExtraStyleSrc},
		{"renderer", "csp_extra_img_src", c.Renderer.CSPExtraImgSrc},
		{"renderer", "csp_extra_connect_src", c.Renderer.CSPExtraConnectSrc},
		{"renderer", "csp_extra_font_src", c.Renderer.CSPExtraFontSrc},
		{"runtime", "extra_libs_dir", c.Runtime.ExtraLibsDir},
		{"notifications", "webhook_hosts", l(c.Notifications.WebhookHosts)},
	}
	out := make([]Setting, 0, len(rows))
	for _, r := range rows {
		out = append(out, Setting{
			Section: r[0],
			Key:     r[1],
			Value:   r[2],
			Env:     "CAPSILO_" + strings.ToUpper(r[0]+"__"+strings.ReplaceAll(r[1], ".", "__")),
		})
	}
	return out
}
