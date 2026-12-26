package capsilo

import (
	"testing"

	"github.com/JLugagne/capsilo/internal/pkg/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateFrontendDSN(t *testing.T) {
	t.Run("rejects empty frontend DSN", func(t *testing.T) {
		err := validateFrontendDSN("postgres://admin@db/capsilo", "")
		assert.Error(t, err)
	})

	t.Run("rejects frontend DSN identical to admin DSN", func(t *testing.T) {
		dsn := "postgres://capsilo_admin:pw@db:5432/capsilo"
		err := validateFrontendDSN(dsn, dsn)
		assert.Error(t, err)
	})

	t.Run("accepts distinct frontend DSN", func(t *testing.T) {
		err := validateFrontendDSN(
			"postgres://capsilo_admin:pw@db:5432/capsilo",
			"postgres://capsilo_renderer:limited@db:5432/capsilo",
		)
		require.NoError(t, err)
	})

	t.Run("accepts frontend DSN when admin DSN is empty", func(t *testing.T) {
		err := validateFrontendDSN("", "postgres://capsilo_renderer:limited@db:5432/capsilo")
		require.NoError(t, err)
	})
}

func TestResolveFrontendPassword(t *testing.T) {
	t.Run("prefers explicit flag over env", func(t *testing.T) {
		t.Setenv("CAPSILO_POSTGRES__FRONTEND_PASSWORD", "from-capsilo-env")
		t.Setenv("FRONTEND_PG_PASSWORD", "from-legacy-env")
		assert.Equal(t, "from-flag", resolveFrontendPassword("from-flag"))
	})

	t.Run("falls back to CAPSILO_POSTGRES__FRONTEND_PASSWORD", func(t *testing.T) {
		t.Setenv("CAPSILO_POSTGRES__FRONTEND_PASSWORD", "from-capsilo-env")
		t.Setenv("FRONTEND_PG_PASSWORD", "from-legacy-env")
		assert.Equal(t, "from-capsilo-env", resolveFrontendPassword(""))
	})

	t.Run("falls back to FRONTEND_PG_PASSWORD", func(t *testing.T) {
		t.Setenv("CAPSILO_POSTGRES__FRONTEND_PASSWORD", "")
		t.Setenv("FRONTEND_PG_PASSWORD", "from-legacy-env")
		assert.Equal(t, "from-legacy-env", resolveFrontendPassword(""))
	})

	t.Run("empty when none set", func(t *testing.T) {
		t.Setenv("CAPSILO_POSTGRES__FRONTEND_PASSWORD", "")
		t.Setenv("FRONTEND_PG_PASSWORD", "")
		assert.Empty(t, resolveFrontendPassword(""))
	})
}

func TestValidateMasterKey(t *testing.T) {
	example, err := crypto.ParseMasterKey("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	require.NoError(t, err)
	realKey, err := crypto.ParseMasterKey("fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210")
	require.NoError(t, err)

	assert.Error(t, validateMasterKey(example, false), "example master key must be refused when dev login is disabled")
	assert.NoError(t, validateMasterKey(example, true), "example master key is allowed in dev mode")
	assert.NoError(t, validateMasterKey(realKey, false))
}
