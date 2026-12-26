package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/JLugagne/capsilo/internal/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadDefaultsAndEnvOverride(t *testing.T) {
	t.Setenv("CAPSILO_SERVER__APP_HOST", "artefacts.corp.io")
	t.Setenv("CAPSILO_SERVER__APP_SCHEME", "https")
	t.Setenv("CAPSILO_DOCDB__DEFAULT_MAX_SIZE_BYTES", "5242880")
	t.Setenv("CAPSILO_AUTH__OIDC__SCOPES", "openid,profile,email,groups")

	cfg, err := config.Load("")
	require.NoError(t, err)
	assert.Equal(t, "https://artefacts.corp.io", cfg.Server.AppOrigin())
	assert.Equal(t, int64(5242880), cfg.DocDB.DefaultMaxSizeBytes)
	assert.Equal(t, int64(100<<20), cfg.DocDB.HardMaxSizeBytes)
	assert.Equal(t, []string{"openid", "profile", "email", "groups"}, cfg.Auth.OIDC.Scopes)
	assert.False(t, cfg.Auth.DevLoginEnabled)
}

func TestLoadRejectsInvalidDocDBQuota(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cfg.yaml")
	require.NoError(t, os.WriteFile(path, []byte("docdb:\n  default_max_size_bytes: 200\n  hard_max_size_bytes: 100\n"), 0o600))

	_, err := config.Load(path)
	assert.Error(t, err)
}

func TestLoadArtefactRenderHost(t *testing.T) {
	t.Setenv("CAPSILO_SERVER__APP_HOST", "artefacts.corp.io")
	t.Setenv("CAPSILO_SERVER__APP_SCHEME", "https")
	t.Setenv("CAPSILO_SERVER__ARTEFACT_HOST", "u.corp-usercontent.net")

	cfg, err := config.Load("")
	require.NoError(t, err)
	rh, err := cfg.Server.RenderHost()
	require.NoError(t, err)
	assert.Equal(t, "https://abc.u.corp-usercontent.net", rh.Origin("abc"), "artefact scheme defaults to the app scheme")
}

func TestLoadDefaultArtefactHostIsSeparateSite(t *testing.T) {
	cfg, err := config.Load("")
	require.NoError(t, err)
	rh, err := cfg.Server.RenderHost()
	require.NoError(t, err)
	assert.Equal(t, "usercontent.localhost", rh.Domain())
}

func TestLoadRejectsSameSiteArtefactHost(t *testing.T) {
	t.Setenv("CAPSILO_SERVER__APP_HOST", "artefacts.corp.io")
	t.Setenv("CAPSILO_SERVER__APP_SCHEME", "https")
	t.Setenv("CAPSILO_SERVER__ARTEFACT_HOST", "usercontent.corp.io")

	_, err := config.Load("")
	assert.Error(t, err, "artefacts on the same registrable domain as the app must be refused")
}

func TestTrustedProxyHops(t *testing.T) {
	cfg, err := config.Load("")
	require.NoError(t, err)
	assert.Equal(t, 1, cfg.Server.TrustedProxyHops, "default: one reverse proxy")

	for _, good := range []string{"0", "2", "10"} {
		t.Setenv("CAPSILO_SERVER__TRUSTED_PROXY_HOPS", good)
		cfg, err = config.Load("")
		require.NoError(t, err, good)
	}

	for _, bad := range []string{"-1", "11"} {
		t.Setenv("CAPSILO_SERVER__TRUSTED_PROXY_HOPS", bad)
		_, err = config.Load("")
		assert.Error(t, err, bad)
	}
}

func TestLoadRejectsHTTPSAppWithHTTPArtefactsAndNegativeTimeouts(t *testing.T) {
	t.Run("https app with http artefact scheme", func(t *testing.T) {
		t.Setenv("CAPSILO_SERVER__APP_SCHEME", "https")
		t.Setenv("CAPSILO_SERVER__ARTEFACT_SCHEME", "http")
		_, err := config.Load("")
		assert.Error(t, err)
	})

	t.Run("negative timeout", func(t *testing.T) {
		t.Setenv("CAPSILO_SERVER__READ_TIMEOUT", "-5s")
		_, err := config.Load("")
		assert.Error(t, err)
	})

	t.Run("negative trash retention", func(t *testing.T) {
		t.Setenv("CAPSILO_ARTEFACTS__TRASH_RETENTION", "-1h")
		_, err := config.Load("")
		assert.Error(t, err)
	})
}

func TestAdminGroupsSplitOnCommasOnly(t *testing.T) {
	t.Setenv("CAPSILO_AUTH__ADMIN_GROUPS", "capsilo-admins, Platform Team ,,")
	cfg, err := config.Load("")
	require.NoError(t, err)
	assert.Equal(t, []string{"capsilo-admins", "Platform Team"}, cfg.Auth.AdminGroups)
}

func TestPublicSettingsNeverExposeSecrets(t *testing.T) {
	secrets := map[string]string{
		"CAPSILO_POSTGRES__DSN":                "postgres://u:dsn-secret@db/x",
		"CAPSILO_POSTGRES__FRONTEND_DSN":       "postgres://u:frontend-secret@db/x",
		"CAPSILO_DOCDB__ADMIN_DSN":             "postgres://u:admin-dsn-secret@db/x",
		"CAPSILO_SECURITY__MASTER_KEY":         "master-key-secret",
		"CAPSILO_AUTH__OIDC__CLIENT_SECRET":    "oidc-client-secret",
		"CAPSILO_AUTH__OIDC__CLIENT_ID":        "oidc-client-id",
		"CAPSILO_AUTH__SAML__KEY_PATH":         "/secret/saml.key",
		"CAPSILO_AUTH__SAML__CERT_PATH":        "/secret/saml.crt",
		"CAPSILO_SERVER__BACKEND_PROXY_URL":    "http://internal-proxy-secret:8081",
		"CAPSILO_AUTH__OIDC__ISSUER_URL":       "https://sso.corp.io",
		"CAPSILO_NOTIFICATIONS__WEBHOOK_HOSTS": "hooks.slack.com",
	}
	for k, v := range secrets {
		t.Setenv(k, v)
	}
	cfg, err := config.Load("")
	require.NoError(t, err)

	got := map[string]string{}
	for _, s := range cfg.PublicSettings() {
		got[s.Env] = s.Value
		for _, secret := range []string{"dsn-secret", "frontend-secret", "admin-dsn-secret", "master-key-secret", "oidc-client-secret", "oidc-client-id", "/secret/", "internal-proxy-secret"} {
			assert.NotContains(t, s.Value, secret, s.Env)
		}
	}
	assert.Equal(t, "https://sso.corp.io", got["CAPSILO_AUTH__OIDC__ISSUER_URL"])
	assert.Equal(t, "hooks.slack.com", got["CAPSILO_NOTIFICATIONS__WEBHOOK_HOSTS"])
	assert.Equal(t, "720h0m0s", got["CAPSILO_ARTEFACTS__TRASH_RETENTION"])
}

func TestLoadRuntimeExtraLibsDir(t *testing.T) {
	cfg, err := config.Load("")
	require.NoError(t, err)
	assert.Empty(t, cfg.Runtime.ExtraLibsDir)

	t.Setenv("CAPSILO_RUNTIME__EXTRA_LIBS_DIR", "/usr/share/capsilo/libs")
	cfg, err = config.Load("")
	require.NoError(t, err)
	assert.Equal(t, "/usr/share/capsilo/libs", cfg.Runtime.ExtraLibsDir)
	rh, err := cfg.Server.RenderHost()
	require.NoError(t, err)
	assert.Equal(t, "http://cdn.usercontent.localhost:8080", rh.CDNOrigin())
}

func TestUserQuotaDefaultsToUnlimitedAndRefusesNegatives(t *testing.T) {
	cfg, err := config.Load("")
	require.NoError(t, err)
	assert.Zero(t, cfg.Artefacts.UserQuotaBytes)

	t.Setenv("CAPSILO_ARTEFACTS__USER_QUOTA_BYTES", "1073741824")
	cfg, err = config.Load("")
	require.NoError(t, err)
	assert.Equal(t, int64(1<<30), cfg.Artefacts.UserQuotaBytes)
	found := false
	for _, s := range cfg.PublicSettings() {
		if s.Section == "artefacts" && s.Key == "user_quota_bytes" {
			found = true
		}
	}
	assert.True(t, found, "the admin console shows the default quota")

	t.Setenv("CAPSILO_ARTEFACTS__USER_QUOTA_BYTES", "-1")
	_, err = config.Load("")
	assert.Error(t, err)
}

func TestVisitorFileMaxBytes(t *testing.T) {
	cfg, err := config.Load("")
	require.NoError(t, err)
	assert.Equal(t, int64(10<<20), cfg.Artefacts.VisitorFileMaxBytes, "default: 10 MiB")

	t.Setenv("CAPSILO_ARTEFACTS__VISITOR_FILE_MAX_BYTES", "1048576")
	cfg, err = config.Load("")
	require.NoError(t, err)
	assert.Equal(t, int64(1<<20), cfg.Artefacts.VisitorFileMaxBytes)

	for _, bad := range []string{"0", "-1", "26214401"} {
		t.Setenv("CAPSILO_ARTEFACTS__VISITOR_FILE_MAX_BYTES", bad)
		_, err = config.Load("")
		assert.Error(t, err, "%s must stay within 1 byte and 25 MiB (the gateway body limit is 30 MiB)", bad)
	}
}

func TestFrontendDSNDoesNotFallBackToAdminDSN(t *testing.T) {
	t.Setenv("CAPSILO_POSTGRES__DSN", "postgres://capsilo_admin:secret@db:5432/capsilo")

	cfg, err := config.Load("")
	require.NoError(t, err)
	assert.Empty(t, cfg.Postgres.FrontendDSN, "frontend_dsn must never silently inherit the privileged admin DSN")
}

func TestCookieSecureDefaultsToTrueOnHTTPSAndRefusesExplicitFalse(t *testing.T) {
	t.Run("http defaults cookie_secure to false", func(t *testing.T) {
		cfg, err := config.Load("")
		require.NoError(t, err)
		assert.False(t, cfg.Server.CookieSecure)
	})

	t.Run("https defaults cookie_secure to true when omitted", func(t *testing.T) {
		t.Setenv("CAPSILO_SERVER__APP_SCHEME", "https")
		cfg, err := config.Load("")
		require.NoError(t, err)
		assert.True(t, cfg.Server.CookieSecure)
	})

	t.Run("https refuses explicit cookie_secure=false", func(t *testing.T) {
		t.Setenv("CAPSILO_SERVER__APP_SCHEME", "https")
		t.Setenv("CAPSILO_SERVER__COOKIE_SECURE", "false")
		_, err := config.Load("")
		assert.Error(t, err)
	})
}

func TestLoadRejectsInvalidScheme(t *testing.T) {
	t.Run("invalid app_scheme", func(t *testing.T) {
		t.Setenv("CAPSILO_SERVER__APP_SCHEME", "javascript")
		_, err := config.Load("")
		assert.Error(t, err)
	})

	t.Run("invalid artefact_scheme", func(t *testing.T) {
		t.Setenv("CAPSILO_SERVER__ARTEFACT_SCHEME", "ftp")
		_, err := config.Load("")
		assert.Error(t, err)
	})
}

func TestLoadRejectsDangerousExtraCSP(t *testing.T) {
	for _, tc := range []struct {
		env string
		val string
	}{
		{"CAPSILO_RENDERER__CSP_EXTRA_SCRIPT_SRC", "https://example.com; frame-ancestors *"},
		{"CAPSILO_RENDERER__CSP_EXTRA_SCRIPT_SRC", "'unsafe-eval'"},
		{"CAPSILO_RENDERER__CSP_EXTRA_SCRIPT_SRC", "'UNSAFE-EVAL'"},
		{"CAPSILO_RENDERER__CSP_EXTRA_STYLE_SRC", "https://example.com\r\nX-Evil: 1"},
		{"CAPSILO_RENDERER__CSP_EXTRA_IMG_SRC", "https://example.com\nfoo"},
		{"CAPSILO_RENDERER__CSP_EXTRA_CONNECT_SRC", "https://api.example.com; default-src *"},
		{"CAPSILO_RENDERER__CSP_EXTRA_FONT_SRC", "https://fonts.example.com;"},
	} {
		t.Run(tc.env+"="+tc.val, func(t *testing.T) {
			t.Setenv(tc.env, tc.val)
			_, err := config.Load("")
			assert.Error(t, err)
		})
	}

	t.Run("accepts safe extra CSP origin", func(t *testing.T) {
		t.Setenv("CAPSILO_RENDERER__CSP_EXTRA_CONNECT_SRC", "https://api.example.com")
		cfg, err := config.Load("")
		require.NoError(t, err)
		assert.Equal(t, "https://api.example.com", cfg.Renderer.CSPExtraConnectSrc)
	})
}

func TestServerMetricsAddr(t *testing.T) {
	cfg, err := config.Load("")
	require.NoError(t, err)
	assert.Empty(t, cfg.Server.MetricsAddr)

	t.Setenv("CAPSILO_SERVER__METRICS_ADDR", ":9090")
	cfg, err = config.Load("")
	require.NoError(t, err)
	assert.Equal(t, ":9090", cfg.Server.MetricsAddr)

	got := map[string]string{}
	for _, s := range cfg.PublicSettings() {
		got[s.Env] = s.Value
	}
	assert.Equal(t, ":9090", got["CAPSILO_SERVER__METRICS_ADDR"])
}
