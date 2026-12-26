package crypto_test

import (
	"context"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/pkg/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHashAndVerifyPassword(t *testing.T) {
	ctx := context.Background()
	h1, err := crypto.HashPassword(ctx, "correct horse battery")
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(h1, "$argon2id$v=19$m=19456,t=2,p=1$"), h1)
	assert.NotContains(t, h1, "correct horse")

	h2, err := crypto.HashPassword(ctx, "correct horse battery")
	require.NoError(t, err)
	assert.NotEqual(t, h1, h2, "every hash has its own salt")

	ok, err := crypto.VerifyPassword(ctx, "correct horse battery", h1)
	require.NoError(t, err)
	assert.True(t, ok)

	ok, err = crypto.VerifyPassword(ctx, "correct horse batterY", h1)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestVerifyPasswordRejectsMalformedOrAbusiveHashes(t *testing.T) {
	ctx := context.Background()
	for _, enc := range []string{
		"",
		"plain",
		"$argon2i$v=19$m=19456,t=2,p=1$c2FsdHNhbHRzYWx0$a2V5a2V5a2V5a2V5a2V5a2V5",
		"$argon2id$v=18$m=19456,t=2,p=1$c2FsdHNhbHRzYWx0$a2V5a2V5a2V5a2V5a2V5a2V5",
		"$argon2id$v=19$m=4194304,t=2,p=1$c2FsdHNhbHRzYWx0$a2V5a2V5a2V5a2V5a2V5a2V5",
		"$argon2id$v=19$m=19456,t=1000,p=1$c2FsdHNhbHRzYWx0$a2V5a2V5a2V5a2V5a2V5a2V5",
		"$argon2id$v=19$m=19456,t=2,p=1$!!$a2V5a2V5a2V5a2V5a2V5a2V5",
		"$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHRzYWx0$a2V5",
	} {
		ok, err := crypto.VerifyPassword(ctx, "whatever-password", enc)
		assert.ErrorIs(t, err, crypto.ErrInvalidPasswordHash, enc)
		assert.False(t, ok, enc)
	}
}
