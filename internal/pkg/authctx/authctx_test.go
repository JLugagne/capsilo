package authctx_test

import (
	"context"
	"testing"

	"github.com/JLugagne/capsilo/internal/pkg/authctx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrincipalRoundTripAndDefensiveCopy(t *testing.T) {
	groups := []string{"eng", "admins"}
	ctx := authctx.WithPrincipal(context.Background(), authctx.Principal{
		UserID: "u1",
		Email:  "a@example.com",
		Groups: groups,
	})
	groups[0] = "mutated"

	got, ok := authctx.FromContext(ctx)
	require.True(t, ok)
	assert.Equal(t, "u1", got.UserID)
	assert.Equal(t, []string{"eng", "admins"}, got.Groups)

	_, ok = authctx.FromContext(context.Background())
	assert.False(t, ok)
}
