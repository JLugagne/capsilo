package pgadapter_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/outbound/pgadapter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserListPageSearchesAndPagesByEmail(t *testing.T) {
	pool := startIdentityPostgres(t)
	ctx := context.Background()
	now := time.Now().UTC()
	users := pgadapter.NewUserRepository(pool)
	for _, u := range []struct{ sub, email, name string }{
		{"c", "carol@corp.io", "Carol"},
		{"a", "alice@corp.io", "Alice"},
		{"b", "bob@corp.io", "Bob 100%"},
		{"d", "dave@corp.io", "Dave"},
	} {
		usr, err := domain.NewUser("dev", u.sub, u.email, u.name, nil, now)
		require.NoError(t, err)
		require.NoError(t, users.Upsert(ctx, usr))
	}
	emails := func(list []*domain.User) []string {
		out := make([]string, len(list))
		for i, u := range list {
			out[i] = u.Email()
		}
		return out
	}

	first, err := users.ListPage(ctx, "", "", "", 2)
	require.NoError(t, err)
	assert.Equal(t, []string{"alice@corp.io", "bob@corp.io"}, emails(first))
	next, err := users.ListPage(ctx, "", first[1].Email(), first[1].ID(), 2)
	require.NoError(t, err)
	assert.Equal(t, []string{"carol@corp.io", "dave@corp.io"}, emails(next))

	byName, err := users.ListPage(ctx, "CAR", "", "", 10)
	require.NoError(t, err)
	assert.Equal(t, []string{"carol@corp.io"}, emails(byName))
	literal, err := users.ListPage(ctx, "100%", "", "", 10)
	require.NoError(t, err)
	assert.Equal(t, []string{"bob@corp.io"}, emails(literal))
	wildcard, err := users.ListPage(ctx, "%", "", "", 10)
	require.NoError(t, err)
	assert.Equal(t, []string{"bob@corp.io"}, emails(wildcard), "LIKE metacharacters match literally")
}
