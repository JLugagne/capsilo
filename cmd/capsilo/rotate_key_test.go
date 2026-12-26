package capsilo

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testExampleKeyHex = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	testOldKeyHex     = "1111111111111111111111111111111111111111111111111111111111111111"
	testNewKeyHex     = "2222222222222222222222222222222222222222222222222222222222222222"
)

func TestNewRotateMasterKeyCmd_FlagsAndMetadata(t *testing.T) {
	cmd := newRotateMasterKeyCmd()
	assert.Equal(t, "rotate-master-key", cmd.Use)
	assert.NotNil(t, cmd.Flags().Lookup("dry-run"))
	assert.NotNil(t, cmd.Flags().Lookup("allow-example-key"))

	// Keys must never be accepted via CLI flags.
	for _, forbidden := range []string{"old-master-key", "new-master-key", "old-key", "new-key", "master-key"} {
		assert.Nil(t, cmd.Flags().Lookup(forbidden), "unexpected key flag: %s", forbidden)
	}
}

func TestParseRotationKeys(t *testing.T) {
	t.Run("rejects missing old key", func(t *testing.T) {
		_, _, err := parseRotationKeys("", testNewKeyHex, false)
		require.Error(t, err)
		assert.Contains(t, err.Error(), envOldMasterKey)
	})

	t.Run("rejects missing new key", func(t *testing.T) {
		_, _, err := parseRotationKeys(testOldKeyHex, "   ", false)
		require.Error(t, err)
		assert.Contains(t, err.Error(), envNewMasterKey)
	})

	t.Run("rejects invalid key without leaking raw value", func(t *testing.T) {
		secret := "super-secret-invalid-value"
		_, _, err := parseRotationKeys(secret, testNewKeyHex, false)
		require.Error(t, err)
		assert.Contains(t, err.Error(), envOldMasterKey)
		assert.NotContains(t, err.Error(), secret)

		_, _, err = parseRotationKeys(testOldKeyHex, secret, false)
		require.Error(t, err)
		assert.Contains(t, err.Error(), envNewMasterKey)
		assert.NotContains(t, err.Error(), secret)
	})

	t.Run("rejects identical keys", func(t *testing.T) {
		_, _, err := parseRotationKeys(testOldKeyHex, testOldKeyHex, false)
		require.Error(t, err)
	})

	t.Run("refuses example new key by default", func(t *testing.T) {
		_, _, err := parseRotationKeys(testOldKeyHex, testExampleKeyHex, false)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "--allow-example-key")
	})

	t.Run("allows example new key when explicitly permitted", func(t *testing.T) {
		oldKey, newKey, err := parseRotationKeys(testOldKeyHex, testExampleKeyHex, true)
		require.NoError(t, err)
		assert.Len(t, oldKey, 32)
		assert.Len(t, newKey, 32)
	})

	t.Run("accepts distinct valid keys with surrounding whitespace", func(t *testing.T) {
		oldKey, newKey, err := parseRotationKeys(" "+testOldKeyHex+"\n", "\t"+testNewKeyHex+" ", false)
		require.NoError(t, err)
		assert.Len(t, oldKey, 32)
		assert.Len(t, newKey, 32)
		assert.NotEqual(t, oldKey, newKey)
	})
}

func TestRotateMasterKeyCmd_FailsFastOnEnvValidation(t *testing.T) {
	t.Run("missing env vars", func(t *testing.T) {
		t.Setenv(envOldMasterKey, "")
		t.Setenv(envNewMasterKey, "")
		cmd := newRotateMasterKeyCmd()
		var buf bytes.Buffer
		cmd.SetOut(&buf)
		cmd.SetErr(&buf)
		err := cmd.Execute()
		require.Error(t, err)
		assert.Contains(t, err.Error(), envOldMasterKey)
	})

	t.Run("example new key rejected without flag", func(t *testing.T) {
		t.Setenv(envOldMasterKey, testOldKeyHex)
		t.Setenv(envNewMasterKey, testExampleKeyHex)
		cmd := newRotateMasterKeyCmd()
		var buf bytes.Buffer
		cmd.SetOut(&buf)
		cmd.SetErr(&buf)
		err := cmd.Execute()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "--allow-example-key")
	})
}

func TestPrintRolloutReminder(t *testing.T) {
	for _, tc := range []struct {
		name   string
		dryRun bool
	}{
		{name: "commit", dryRun: false},
		{name: "dry-run", dryRun: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			printRolloutReminder(&buf, tc.dryRun)
			out := buf.String()
			assert.Contains(t, out, "CAPSILO_SECURITY__MASTER_KEY")
			assert.Contains(t, out, "backend")
			assert.Contains(t, out, "frontend")
			assert.Contains(t, out, "restart")
			assert.Contains(t, out, "__Secure-capsilo_unlock")
			assert.Contains(t, out, "in-flight auth flow cookies")
		})
	}
}
