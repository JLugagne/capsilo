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

func TestAnonymousRenderSessionsHaveNoUserAndKeepTheirBinding(t *testing.T) {
	pool := startIdentityPostgres(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	tickets := pgadapter.NewTicketRepository(pool)

	sess, err := domain.NewAnonymousRenderSession("art-1", "contribute", "binding-1", "anon-cookie", "anon-tab", now.Add(time.Hour), now)
	require.NoError(t, err)
	require.NoError(t, tickets.CreateRenderSession(ctx, sess))

	byTab, err := tickets.FindRenderSessionByTabTokenHash(ctx, "anon-tab", "art-1")
	require.NoError(t, err)
	assert.Empty(t, string(byTab.UserID()))
	assert.Equal(t, "binding-1", byTab.AnonBinding())
	assert.Equal(t, "contribute", byTab.Role())
	byCookie, err := tickets.FindRenderSessionByCookieHash(ctx, "anon-cookie", "art-1")
	require.NoError(t, err)
	assert.Equal(t, "binding-1", byCookie.AnonBinding())
	_, err = tickets.FindRenderSessionByTabTokenHash(ctx, "anon-tab", "art-2")
	assert.Error(t, err, "bound to its artefact")

	user, err := domain.NewUser("oidc", "sub-anon", "a@corp.io", "A", nil, now)
	require.NoError(t, err)
	require.NoError(t, pgadapter.NewUserRepository(pool).Upsert(ctx, user))
	signed, err := domain.NewRenderSession(user.ID(), "art-1", "editor", "c-user", "t-user", now.Add(time.Hour), now)
	require.NoError(t, err)
	require.NoError(t, tickets.CreateRenderSession(ctx, signed))
	got, err := tickets.FindRenderSessionByTabTokenHash(ctx, "t-user", "art-1")
	require.NoError(t, err)
	assert.Equal(t, user.ID(), got.UserID())
	assert.Empty(t, got.AnonBinding())

	for _, q := range []string{
		`INSERT INTO identity_render_sessions (id, artefact_id, role, cookie_hash, tab_token_hash, expires_at, created_at, anon_binding)
			VALUES (gen_random_uuid(), 'art-1', 'editor', 'c3', 't3', now(), now(), 'b')`,
		`INSERT INTO identity_render_sessions (id, artefact_id, role, cookie_hash, tab_token_hash, expires_at, created_at, anon_binding, version_num)
			VALUES (gen_random_uuid(), 'art-1', 'read', 'c4', 't4', now(), now(), 'b', 2)`,
		`INSERT INTO identity_render_sessions (id, artefact_id, role, cookie_hash, tab_token_hash, expires_at, created_at)
			VALUES (gen_random_uuid(), 'art-1', 'read', 'c5', 't5', now(), now())`,
	} {
		_, err := pool.Exec(ctx, q)
		assert.Error(t, err, "the database refuses anonymous sessions above contribute, pinned or unbound: %s", q)
	}
}
