package domain_test

import (
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserValidationAndGroupNormalization(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

	u, err := domain.NewUser("oidc", "sub-1", "  Alice@Example.COM ", "Alice", []string{"team-b", "team-a", "team-b", " "}, now)
	require.NoError(t, err)
	assert.Equal(t, "alice@example.com", u.Email())
	assert.Equal(t, []string{"team-a", "team-b"}, u.Groups())

	_, err = domain.NewUser("oidc", "sub-2", "not-an-email", "Bob", nil, now)
	assert.ErrorIs(t, err, domain.ErrInvalidEmail)
}

func TestPATLifecycle(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	exp := now.Add(time.Hour)

	pat, err := domain.NewPersonalAccessToken(domain.UserID(domain.NewID()), "Claude Desktop", "oat_abcd", "hash", nil, &exp, now)
	require.NoError(t, err)
	assert.True(t, pat.IsActive(now.Add(30*time.Minute)))
	assert.False(t, pat.IsActive(now.Add(time.Hour)))

	pat.Revoke(now.Add(5 * time.Minute))
	assert.False(t, pat.IsActive(now.Add(10*time.Minute)))
}

func TestRenderTicketAndSessionBinding(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	uid := domain.UserID(domain.NewID())

	ticket, err := domain.NewRenderTicket("thash", uid, "art-1", "contribute", now.Add(30*time.Second), now)
	require.NoError(t, err)
	assert.True(t, ticket.IsValidFor("art-1", now.Add(10*time.Second)))
	assert.False(t, ticket.IsValidFor("art-2", now.Add(10*time.Second)))
	assert.False(t, ticket.IsValidFor("art-1", now.Add(31*time.Second)))

	_, err = domain.NewRenderTicket("thash", uid, "art-1", "superadmin", now.Add(30*time.Second), now)
	assert.ErrorIs(t, err, domain.ErrInvalidRole)
}

func TestOAuthClientRejectsUnsafeRedirectURI(t *testing.T) {
	now := time.Now().UTC()
	_, err := domain.NewOAuthClient("c1", "evil", []string{"javascript:alert(1)"}, now)
	assert.ErrorIs(t, err, domain.ErrInvalidRedirectURI)

	_, err = domain.NewOAuthClient("c2", "http-remote", []string{"http://evil.com/cb"}, now)
	assert.ErrorIs(t, err, domain.ErrInvalidRedirectURI)

	c, err := domain.NewOAuthClient("c3", "local-mcp", []string{"http://127.0.0.1:4200/callback", "https://claude.ai/api/mcp/auth_callback"}, now)
	require.NoError(t, err)
	assert.True(t, c.AllowsRedirectURI("http://127.0.0.1:4200/callback"))
	assert.False(t, c.AllowsRedirectURI("https://evil.com/cb"))
}

func TestNewAnonymousRenderSessionIsPublicRoleAndBound(t *testing.T) {
	now := time.Now()
	s, err := domain.NewAnonymousRenderSession("art", "read", "b1", "c", "t", now.Add(time.Hour), now)
	require.NoError(t, err)
	assert.Empty(t, string(s.UserID()))
	assert.Equal(t, "b1", s.AnonBinding())
	assert.Equal(t, 0, s.VersionNum())
	for _, role := range []string{"editor", "owner", ""} {
		_, err := domain.NewAnonymousRenderSession("art", role, "b1", "c", "t", now.Add(time.Hour), now)
		assert.ErrorIs(t, err, domain.ErrInvalidRole, role)
	}
	_, err = domain.NewAnonymousRenderSession("art", "contribute", " ", "c", "t", now.Add(time.Hour), now)
	assert.ErrorIs(t, err, domain.ErrInvalidID)
}
