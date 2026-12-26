package domain_test

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	unlockMaster = bytes.Repeat([]byte{7}, 32)
	unlockNow    = time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
)

func signedUnlock(t *testing.T, k domain.UnlockKeys, art, binding string) string {
	t.Helper()
	tok := k.Sign(art, binding, unlockNow.Add(domain.PublicUnlockMaxAge))
	require.NotEmpty(t, tok)
	return tok
}

func verifies(k domain.UnlockKeys, raw, art, binding string, now time.Time) bool {
	tok, ok := k.Open(raw, art, now)
	return ok && k.Binds(tok, binding)
}

func TestUnlockTokenRoundTrip(t *testing.T) {
	k := domain.NewUnlockKeys(unlockMaster)
	art := uuid.NewString()
	raw := signedUnlock(t, k, art, "binding-1")

	tok, ok := k.Open(raw, art, unlockNow)
	require.True(t, ok)
	assert.True(t, k.Binds(tok, "binding-1"))
	assert.True(t, tok.Expires.Equal(unlockNow.Add(domain.PublicUnlockMaxAge)))
	assert.LessOrEqual(t, len(raw), 256)
	_, err := base64.RawURLEncoding.DecodeString(raw)
	require.NoError(t, err, "cookie-safe base64url")
	assert.NotContains(t, raw, "binding-1")
	assert.NotContains(t, raw, art, "the payload is encoded, not readable as is")
}

func TestUnlockTokenRefusesTampering(t *testing.T) {
	k := domain.NewUnlockKeys(unlockMaster)
	art := uuid.NewString()
	raw := signedUnlock(t, k, art, "binding-1")
	buf, err := base64.RawURLEncoding.DecodeString(raw)
	require.NoError(t, err)
	for _, i := range []int{0, 1, 20, 37, 44, 45, 60, len(buf) - 33, len(buf) - 1} {
		tampered := bytes.Clone(buf)
		tampered[i] ^= 0x01
		assert.False(t, verifies(k, base64.RawURLEncoding.EncodeToString(tampered), art, "binding-1", unlockNow), "byte %d", i)
	}
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	padBits := raw[:len(raw)-1] + string(alphabet[strings.IndexByte(alphabet, raw[len(raw)-1])^1])
	lenient, err := base64.RawURLEncoding.DecodeString(padBits)
	require.NoError(t, err)
	require.Equal(t, buf, lenient, "only unused trailing bits differ")
	for _, bad := range []string{"", "x", raw[:len(raw)-1], raw + "A", strings.Repeat("A", 300), "!!" + raw[2:], padBits} {
		assert.False(t, verifies(k, bad, art, "binding-1", unlockNow), bad)
	}
}

func TestUnlockTokenIsBoundToItsArtefact(t *testing.T) {
	k := domain.NewUnlockKeys(unlockMaster)
	a, b := uuid.NewString(), uuid.NewString()
	raw := signedUnlock(t, k, a, "binding-1")
	assert.False(t, verifies(k, raw, b, "binding-1", unlockNow))
	assert.False(t, verifies(k, raw, strings.ToUpper(a), "binding-1", unlockNow))
	assert.Empty(t, k.Sign(strings.ToUpper(a), "binding-1", unlockNow.Add(time.Hour)), "only canonical ids are signed")
	assert.Empty(t, k.Sign("not-a-uuid-but-exactly-36-characters", "binding-1", unlockNow.Add(time.Hour)))
}

func TestUnlockTokenExpires(t *testing.T) {
	k := domain.NewUnlockKeys(unlockMaster)
	art := uuid.NewString()
	raw := signedUnlock(t, k, art, "binding-1")
	exp := unlockNow.Add(domain.PublicUnlockMaxAge)
	assert.True(t, verifies(k, raw, art, "binding-1", exp.Add(-time.Second)))
	assert.False(t, verifies(k, raw, art, "binding-1", exp))
	assert.False(t, verifies(k, raw, art, "binding-1", exp.Add(time.Hour)))
}

func TestUnlockTokenEndsWithThePassword(t *testing.T) {
	k := domain.NewUnlockKeys(unlockMaster)
	art := uuid.NewString()
	raw := signedUnlock(t, k, art, "binding-1")
	assert.False(t, verifies(k, raw, art, "binding-2", unlockNow), "a new password changes the binding")
	assert.False(t, verifies(k, raw, art, "", unlockNow), "a removed password matches nothing")
	assert.Empty(t, k.Sign(art, "", unlockNow.Add(time.Hour)), "no token without a password")
}

func TestUnlockTokenNeedsTheSameKey(t *testing.T) {
	k := domain.NewUnlockKeys(unlockMaster)
	other := domain.NewUnlockKeys(bytes.Repeat([]byte{8}, 32))
	art := uuid.NewString()
	raw := signedUnlock(t, k, art, "binding-1")
	assert.False(t, verifies(other, raw, art, "binding-1", unlockNow))
	assert.NotEqual(t, raw, signedUnlock(t, other, art, "binding-1"))

	var disabled domain.UnlockKeys
	assert.False(t, disabled.Enabled())
	assert.Empty(t, disabled.Sign(art, "binding-1", unlockNow.Add(time.Hour)))
	assert.False(t, verifies(disabled, raw, art, "binding-1", unlockNow))
	assert.False(t, domain.NewUnlockKeys(nil).Enabled())
}

func TestUnlockCookiePath(t *testing.T) {
	art := uuid.NewString()
	assert.Equal(t, "/_r/"+art+"/_auth/exchange", domain.UnlockCookiePath(art))
	assert.True(t, strings.HasPrefix(domain.PublicUnlockCookie, "__Secure-"))
}
