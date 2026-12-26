package crypto_test

import (
	"testing"

	"github.com/JLugagne/capsilo/internal/pkg/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSealAndOpen(t *testing.T) {
	key, err := crypto.ParseMasterKey("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	require.NoError(t, err)

	enc, err := crypto.Seal(key, []byte("super-secret-pg-password"))
	require.NoError(t, err)
	assert.NotEqual(t, "super-secret-pg-password", enc)

	dec, err := crypto.Open(key, enc)
	require.NoError(t, err)
	assert.Equal(t, "super-secret-pg-password", string(dec))

	// Wrong key must fail.
	otherKey, err := crypto.ParseMasterKey("fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210")
	require.NoError(t, err)
	_, err = crypto.Open(otherKey, enc)
	assert.ErrorIs(t, err, crypto.ErrInvalidCiphertext)
}

func TestParseMasterKeyInvalid(t *testing.T) {
	_, err := crypto.ParseMasterKey("too-short")
	assert.ErrorIs(t, err, crypto.ErrInvalidKey)
}

func TestRandomTokenAndHashing(t *testing.T) {
	t1, err := crypto.RandomToken(32)
	require.NoError(t, err)
	t2, err := crypto.RandomToken(32)
	require.NoError(t, err)
	assert.NotEqual(t, t1, t2)
	assert.Len(t, crypto.SHA256Hex(t1), 64)
	assert.True(t, crypto.ConstantTimeEqual(t1, t1))
	assert.False(t, crypto.ConstantTimeEqual(t1, t2))
	// RFC 7636 Appendix B test vector for PKCE S256
	assert.Equal(t, "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", crypto.SHA256Base64URL("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"))
}

func TestDeriveSubkeyAndSealWithAAD(t *testing.T) {
	master, err := crypto.ParseMasterKey("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	require.NoError(t, err)
	assert.True(t, crypto.IsExampleMasterKey(master))

	k1, err := crypto.DeriveSubkey(master, "capsilo-docdb-v1")
	require.NoError(t, err)
	k2, err := crypto.DeriveSubkey(master, "capsilo-public-unlock-v1")
	require.NoError(t, err)
	assert.Len(t, k1, 32)
	assert.NotEqual(t, k1, k2)
	assert.NotEqual(t, master, k1)
	assert.False(t, crypto.IsExampleMasterKey(k1))

	enc, err := crypto.SealWithAAD(k1, []byte("secret"), []byte("artefact-1"))
	require.NoError(t, err)

	dec, err := crypto.OpenWithAAD(k1, enc, []byte("artefact-1"))
	require.NoError(t, err)
	assert.Equal(t, "secret", string(dec))

	// Wrong AAD must fail authentication.
	_, err = crypto.OpenWithAAD(k1, enc, []byte("artefact-2"))
	assert.ErrorIs(t, err, crypto.ErrInvalidCiphertext)
}
