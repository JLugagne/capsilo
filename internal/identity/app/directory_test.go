package app_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/app"
	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/repositories/userrepo/userrepotest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListUsersPagesWithAnOpaqueCursor(t *testing.T) {
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	all := make([]*domain.User, 5)
	for i := range all {
		all[i] = domain.ReconstituteUser(domain.UserID(fmt.Sprintf("0190f1f2-0000-7000-8000-00000000000%d", i)), "oidc", "s", fmt.Sprintf("u%d@example.com", i), "U", nil, now, now)
	}
	type call struct {
		query, afterEmail string
		afterID           domain.UserID
		limit             int
	}
	var calls []call
	a := app.New(app.Deps{Users: &userrepotest.MockUserRepository{
		ListPageFn: func(_ context.Context, query, afterEmail string, afterID domain.UserID, limit int) ([]*domain.User, error) {
			calls = append(calls, call{query, afterEmail, afterID, limit})
			start := 0
			for i, u := range all {
				if afterEmail != "" && u.Email() == afterEmail && u.ID() == afterID {
					start = i + 1
				}
			}
			return all[start:min(start+limit, len(all))], nil
		},
	}})
	ctx := context.Background()

	first, err := a.ListUsers(ctx, "  ", "", 3)
	require.NoError(t, err)
	assert.Len(t, first.Users, 3)
	require.NotEmpty(t, first.NextCursor)
	assert.NotContains(t, first.NextCursor, "@", "the cursor is opaque")

	second, err := a.ListUsers(ctx, "", first.NextCursor, 3)
	require.NoError(t, err)
	assert.Len(t, second.Users, 2)
	assert.Empty(t, second.NextCursor, "the last page has no cursor")
	assert.Equal(t, call{"", "u2@example.com", all[2].ID(), 4}, calls[1])

	_, err = a.ListUsers(ctx, "", "%%%", 3)
	assert.ErrorIs(t, err, domain.ErrInvalidID)

	_, err = a.ListUsers(ctx, strings.Repeat("q", 500), "", 0)
	require.NoError(t, err)
	assert.Len(t, calls[2].query, 200, "the query is bounded")
	assert.Equal(t, 51, calls[2].limit, "the default page is 50")
	_, err = a.ListUsers(ctx, "", "", 10_000)
	require.NoError(t, err)
	assert.Equal(t, 101, calls[3].limit, "pages are capped at 100")
}
