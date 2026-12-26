package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeSlugAcceptsValidShapes(t *testing.T) {
	for raw, want := range map[string]string{
		"team-roadmap":          "team-roadmap",
		"  Q4-Plan ":            "q4-plan",
		"abc":                   "abc",
		"a1b":                   "a1b",
		"2026":                  "2026",
		strings.Repeat("x", 64): strings.Repeat("x", 64),
	} {
		got, err := domain.NormalizeSlug(raw)
		require.NoError(t, err, raw)
		assert.Equal(t, want, got)
	}
}

func TestNormalizeSlugRejectsBadShapes(t *testing.T) {
	for _, raw := range []string{
		"", "ab", strings.Repeat("x", 65), "-abc", "abc-", "a_b", "a.b", "a/b", "a b", "../x",
		"<img src=x onerror=alert(1)>", "javascript:alert(1)", "café", "Kanban", "ab%2F",
		"0b8f7e8a-1c2d-4e5f-8a9b-0c1d2e3f4a5b", "0B8F7E8A-1C2D-4E5F-8A9B-0C1D2E3F4A5B",
		"0b8f7e8a1c2d4e5f8a9b0c1d2e3f4a5b",
	} {
		_, err := domain.NormalizeSlug(raw)
		assert.ErrorIs(t, err, domain.ErrInvalidSlug, raw)
	}
}

func TestNormalizeSlugRejectsReservedNames(t *testing.T) {
	for _, raw := range []string{"new", "edit", "admin", "api", "auth", "oauth", "mcp", "static", "assets", "settings", "search", "inbox", "trash", "login", "logout", "cdn", "embed", "www", "Admin"} {
		_, err := domain.NormalizeSlug(raw)
		assert.ErrorIs(t, err, domain.ErrSlugReserved, raw)
	}
}

func TestCanResolveSlug(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	owner := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	reader := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	stranger := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	newArt := func(public domain.AccessLevel) *domain.Artefact {
		return domain.ReconstituteArtefact(domain.NewArtefactID(), owner.UserID, nil, "t", "", "index.html", 1, false, 0, public, domain.AccessNone, 1, now, now)
	}

	private := newArt(domain.AccessNone)
	shares := []*domain.Share{domain.ReconstituteShare(domain.ShareID(domain.NewID()), private.ID(), domain.PrincipalUser, string(reader.UserID), "r", domain.RoleRead, owner.UserID, now, now)}
	assert.False(t, domain.CanResolveSlug(nil, private, nil, now), "anonymous never resolves a private artefact")
	assert.False(t, domain.CanResolveSlug(stranger, private, shares, now))
	assert.True(t, domain.CanResolveSlug(reader, private, shares, now))
	assert.True(t, domain.CanResolveSlug(owner, private, nil, now))

	public := newArt(domain.AccessRead)
	assert.True(t, domain.CanResolveSlug(nil, public, nil, now))

	expired := newArt(domain.AccessRead)
	past := now.Add(-time.Minute)
	expired.RestorePublicAccessExpiry(&past)
	assert.False(t, domain.CanResolveSlug(nil, expired, nil, now), "expired public access is none")
	assert.False(t, domain.CanResolveSlug(stranger, expired, nil, now))

	protected := newArt(domain.AccessRead)
	protected.RestorePublicPassword(true)
	assert.True(t, domain.CanResolveSlug(nil, protected, nil, now), "the password prompt comes after resolution")

	assert.False(t, domain.CanResolveSlug(owner, nil, nil, now))
}
