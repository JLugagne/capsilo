package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParsePublicAccessMode(t *testing.T) {
	for raw, want := range map[string]domain.PublicAccessMode{
		"": domain.PublicAccessModeAll, "all": domain.PublicAccessModeAll, " READ_ONLY ": domain.PublicAccessModeReadOnly, "off": domain.PublicAccessModeOff,
	} {
		got, err := domain.ParsePublicAccessMode(raw)
		require.NoError(t, err, raw)
		assert.Equal(t, want, got, raw)
	}
	_, err := domain.ParsePublicAccessMode("everyone")
	assert.ErrorIs(t, err, domain.ErrInvalidPublicAccessMode)
	assert.ErrorIs(t, err, domain.ErrValidation)
}

func TestPublicAccessModeCapsLevels(t *testing.T) {
	cases := []struct {
		mode  domain.PublicAccessMode
		level domain.AccessLevel
		want  domain.AccessLevel
	}{
		{domain.PublicAccessModeAll, domain.AccessContribute, domain.AccessContribute},
		{domain.PublicAccessModeAll, domain.AccessRead, domain.AccessRead},
		{domain.PublicAccessModeAll, domain.AccessNone, domain.AccessNone},
		{"", domain.AccessContribute, domain.AccessContribute},
		{domain.PublicAccessModeReadOnly, domain.AccessContribute, domain.AccessRead},
		{domain.PublicAccessModeReadOnly, domain.AccessRead, domain.AccessRead},
		{domain.PublicAccessModeReadOnly, domain.AccessNone, domain.AccessNone},
		{domain.PublicAccessModeOff, domain.AccessContribute, domain.AccessNone},
		{domain.PublicAccessModeOff, domain.AccessRead, domain.AccessNone},
		{"unknown", domain.AccessRead, domain.AccessNone},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, c.mode.Cap(c.level), "%s caps %s", c.mode, c.level)
	}
}

func TestNewPublicAccessPolicyNormalisesGroups(t *testing.T) {
	p, err := domain.NewPublicAccessPolicy("read_only", []string{" team-a ", "", "team-b", "team-a"})
	require.NoError(t, err)
	assert.Equal(t, domain.PublicAccessModeReadOnly, p.Mode)
	assert.Equal(t, []string{"team-a", "team-b"}, p.Groups)

	empty, err := domain.NewPublicAccessPolicy("all", nil)
	require.NoError(t, err)
	assert.Equal(t, []string{}, empty.Groups)

	_, err = domain.NewPublicAccessPolicy("nope", nil)
	assert.ErrorIs(t, err, domain.ErrInvalidPublicAccessMode)
	_, err = domain.NewPublicAccessPolicy("all", []string{strings.Repeat("g", domain.MaxPublicAccessGroupLen+1)})
	assert.ErrorIs(t, err, domain.ErrInvalidPublicAccessGroups)
	many := make([]string, domain.MaxPublicAccessGroups+1)
	for i := range many {
		many[i] = "g" + strings.Repeat("x", i)
	}
	_, err = domain.NewPublicAccessPolicy("all", many)
	assert.ErrorIs(t, err, domain.ErrInvalidPublicAccessGroups)
}

func TestPublicAccessPolicyMayGrant(t *testing.T) {
	open := domain.DefaultPublicAccessPolicy()
	assert.True(t, open.MayGrant(nil), "an empty group list lets everyone grant")

	gated := domain.PublicAccessPolicy{Mode: domain.PublicAccessModeAll, Groups: []string{"publishers"}}
	assert.True(t, gated.MayGrant([]string{"staff", "publishers"}))
	assert.False(t, gated.MayGrant([]string{"staff"}))
	assert.False(t, gated.MayGrant(nil))
	assert.False(t, gated.MayGrant([]string{"Publishers"}), "group names match exactly")
}

func configuredArt(t *testing.T, now time.Time, level domain.AccessLevel, expires *time.Time, password bool, mode domain.PublicAccessMode) *domain.Artefact {
	t.Helper()
	a := domain.ReconstituteArtefact(domain.NewArtefactID(), domain.UserID(domain.NewID()), nil, "t", "", "index.html", 1, true, 0, level, domain.AccessNone, 1, now, now)
	a.RestorePublicAccessExpiry(expires)
	a.RestorePublicPassword(password)
	a.RestorePublicAccessMode(mode)
	return a
}

func TestPublicAccessAtAppliesTheInstanceModeOnTopOfExpiryAndPassword(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	later := now.Add(time.Hour)
	past := now.Add(-time.Hour)
	levels := []domain.AccessLevel{domain.AccessNone, domain.AccessRead, domain.AccessContribute}
	modes := []domain.PublicAccessMode{domain.PublicAccessModeAll, domain.PublicAccessModeReadOnly, domain.PublicAccessModeOff}
	for _, mode := range modes {
		for _, level := range levels {
			for _, expires := range []*time.Time{nil, &later, &past} {
				for _, password := range []bool{false, true} {
					a := configuredArt(t, now, level, expires, password, mode)
					want := mode.Cap(level)
					if expires == &past {
						want = domain.AccessNone
					}
					assert.Equal(t, want, a.PublicAccessAt(now), "mode=%s level=%s expires=%v password=%v", mode, level, expires, password)
					open := want
					if password {
						open = domain.AccessNone
					}
					assert.Equal(t, open, a.OpenPublicAccessAt(now), "open: mode=%s level=%s expires=%v password=%v", mode, level, expires, password)
					assert.Equal(t, level, a.PublicAccess(), "the configured level is never rewritten")
				}
			}
		}
	}
}

func TestInstanceModeCapsRolesAndExposure(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	exp := now.Add(time.Hour)
	stranger := &domain.Actor{UserID: domain.UserID(domain.NewID())}

	capped := configuredArt(t, now, domain.AccessContribute, &exp, false, domain.PublicAccessModeReadOnly)
	assert.Equal(t, domain.RoleRead, domain.EffectiveRoleAt(stranger, capped, nil, now))
	assert.Len(t, domain.PublicExposureWarnings(capped, now), 1, "no anonymous write warning while capped to read")

	off := configuredArt(t, now, domain.AccessRead, nil, false, domain.PublicAccessModeOff)
	assert.Equal(t, domain.RoleNone, domain.EffectiveRoleAt(stranger, off, nil, now))
	_, err := domain.AuthorizeAt(stranger, off, nil, domain.RoleRead, now)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	assert.False(t, domain.CanResolveSlug(nil, off, nil, now), "slugs of a link cut by the mode look unknown")
	assert.Empty(t, domain.PublicExposureWarnings(off, now))
}

func TestSetPublicAccessRefusesLevelsAboveTheMode(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

	off := configuredArt(t, now, domain.AccessNone, nil, false, domain.PublicAccessModeOff)
	err := off.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessRead}, now)
	assert.ErrorIs(t, err, domain.ErrPublicAccessDisabled)
	assert.ErrorIs(t, err, domain.ErrValidation)
	require.NoError(t, off.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessNone, Org: domain.AccessRead}, now),
		"org access is unaffected by the public link mode")
	assert.Equal(t, domain.AccessRead, off.OrgAccess())

	ro := configuredArt(t, now, domain.AccessNone, nil, false, domain.PublicAccessModeReadOnly)
	err = ro.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessContribute, ConfirmAnonymousWrite: true}, now)
	assert.ErrorIs(t, err, domain.ErrPublicAccessDisabled)
	assert.Equal(t, domain.AccessNone, ro.PublicAccess(), "a refused change does not apply")
	require.NoError(t, ro.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessRead}, now))
	assert.Equal(t, domain.AccessRead, ro.PublicAccessAt(now))
}

func TestResendingTheConfiguredLevelKeepsACappedLink(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	exp := now.Add(48 * time.Hour)
	a := configuredArt(t, now, domain.AccessContribute, &exp, false, domain.PublicAccessModeReadOnly)
	assert.Equal(t, domain.AccessContribute, a.ConfiguredPublicAccessAt(now))
	assert.Equal(t, domain.AccessRead, a.PublicAccessAt(now))

	require.NoError(t, a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessContribute, Org: domain.AccessRead}, now),
		"re-sending the configured level is not a grant, even above the mode")
	assert.Equal(t, domain.AccessContribute, a.PublicAccess())
	require.NotNil(t, a.PublicAccessExpiresAt())
	assert.True(t, a.PublicAccessExpiresAt().Equal(exp), "the expiry is kept")
	assert.Equal(t, domain.AccessRead, a.OrgAccess())

	later := now.Add(72 * time.Hour)
	assert.ErrorIs(t, a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessContribute, ConfirmAnonymousWrite: true, ExpiresAt: &later}, now),
		domain.ErrPublicAccessDisabled, "changing a capped level's expiry is a new grant above the mode")

	a.RestorePublicAccessMode(domain.PublicAccessModeAll)
	assert.Equal(t, domain.AccessContribute, a.PublicAccessAt(now), "raising the mode restores the link")
}

func TestChoosingTheCappedLevelExplicitlyStoresIt(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	exp := now.Add(48 * time.Hour)
	a := configuredArt(t, now, domain.AccessContribute, &exp, false, domain.PublicAccessModeReadOnly)

	require.NoError(t, a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessRead}, now))
	assert.Equal(t, domain.AccessRead, a.PublicAccess(), "the owner's explicit choice is stored")
	assert.Nil(t, a.PublicAccessExpiresAt(), "read never expires unless asked, as when lowering an uncapped link")
	a.RestorePublicAccessMode(domain.PublicAccessModeAll)
	assert.Equal(t, domain.AccessRead, a.PublicAccessAt(now), "raising the mode does not bring contribute back")

	off := configuredArt(t, now, domain.AccessRead, nil, false, domain.PublicAccessModeOff)
	require.NoError(t, off.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessRead}, now), "keeping a link cut by the mode")
	assert.Equal(t, domain.AccessRead, off.PublicAccess())
	require.NoError(t, off.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessNone}, now))
	assert.Equal(t, domain.AccessNone, off.PublicAccess(), "removing the link always works")
}

func TestResendingAnUncappedLevelStillKeepsItsExpiry(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	exp := now.Add(48 * time.Hour)
	a := configuredArt(t, now, domain.AccessRead, &exp, false, domain.PublicAccessModeAll)
	require.NoError(t, a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessRead}, now))
	require.NotNil(t, a.PublicAccessExpiresAt())
	assert.True(t, a.PublicAccessExpiresAt().Equal(exp))

	expired := configuredArt(t, now, domain.AccessRead, new(now.Add(-time.Hour)), false, domain.PublicAccessModeReadOnly)
	assert.Equal(t, domain.AccessNone, expired.ConfiguredPublicAccessAt(now))
	assert.ErrorIs(t, expired.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessContribute, ConfirmAnonymousWrite: true}, now),
		domain.ErrPublicAccessDisabled)
}

func TestRestrictedOwnerMayKeepACappedLink(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	exp := now.Add(48 * time.Hour)
	a := configuredArt(t, now, domain.AccessContribute, &exp, false, domain.PublicAccessModeReadOnly)
	require.NoError(t, a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessContribute, GrantRestricted: true}, now))
	assert.Equal(t, domain.AccessContribute, a.PublicAccess())
	require.NoError(t, a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessRead, GrantRestricted: true}, now))
	assert.Equal(t, domain.AccessRead, a.PublicAccess())
	require.NotNil(t, a.PublicAccessExpiresAt(), "a restricted owner lowering a link keeps its expiry")
	assert.ErrorIs(t, a.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessContribute, ConfirmAnonymousWrite: true, GrantRestricted: true}, now),
		domain.ErrPublicAccessDisabled)
}

func TestRestrictedOwnersKeepLowerOrRemoveButNeverRaise(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	exp := now.Add(48 * time.Hour)
	longer := now.Add(72 * time.Hour)
	shorter := now.Add(24 * time.Hour)
	restricted := func(c domain.PublicAccessChange) domain.PublicAccessChange {
		c.GrantRestricted = true
		return c
	}

	none := configuredArt(t, now, domain.AccessNone, nil, false, domain.PublicAccessModeAll)
	err := none.SetPublicAccess(restricted(domain.PublicAccessChange{Public: domain.AccessRead}), now)
	assert.ErrorIs(t, err, domain.ErrPublicAccessNotAllowed)
	assert.ErrorIs(t, err, domain.ErrForbidden)
	require.NoError(t, none.SetPublicAccess(restricted(domain.PublicAccessChange{Public: domain.AccessNone, Org: domain.AccessContribute}), now),
		"org access is not gated by the public link groups")

	read := configuredArt(t, now, domain.AccessRead, nil, false, domain.PublicAccessModeAll)
	assert.ErrorIs(t, read.SetPublicAccess(restricted(domain.PublicAccessChange{Public: domain.AccessContribute, ConfirmAnonymousWrite: true}), now),
		domain.ErrPublicAccessNotAllowed)
	require.NoError(t, read.SetPublicAccess(restricted(domain.PublicAccessChange{Public: domain.AccessRead}), now), "keeping the level works")
	require.NoError(t, read.SetPublicAccess(restricted(domain.PublicAccessChange{Public: domain.AccessRead, ExpiresAt: &shorter}), now),
		"adding an expiry shortens the link")

	contrib := configuredArt(t, now, domain.AccessContribute, &exp, false, domain.PublicAccessModeAll)
	assert.ErrorIs(t, contrib.SetPublicAccess(restricted(domain.PublicAccessChange{Public: domain.AccessContribute, ConfirmAnonymousWrite: true, ExpiresAt: &longer}), now),
		domain.ErrPublicAccessNotAllowed, "pushing the expiry later is a new grant")
	require.NoError(t, contrib.SetPublicAccess(restricted(domain.PublicAccessChange{Public: domain.AccessRead}), now), "lowering works")
	assert.Equal(t, domain.AccessRead, contrib.PublicAccess())
	require.NotNil(t, contrib.PublicAccessExpiresAt(), "lowering keeps the expiry in force")
	assert.True(t, contrib.PublicAccessExpiresAt().Equal(exp))
	require.NoError(t, contrib.SetPublicAccess(restricted(domain.PublicAccessChange{Public: domain.AccessNone}), now), "removing works")
	assert.Equal(t, domain.AccessNone, contrib.PublicAccessAt(now))
}

func TestImpactOfCountsCutAndCappedLinks(t *testing.T) {
	links := map[domain.AccessLevel]int64{domain.AccessRead: 3, domain.AccessContribute: 2}
	assert.Equal(t, domain.PublicAccessImpact{}, domain.ImpactOf(domain.PublicAccessModeAll, links))
	assert.Equal(t, domain.PublicAccessImpact{Capped: 2}, domain.ImpactOf(domain.PublicAccessModeReadOnly, links))
	assert.Equal(t, domain.PublicAccessImpact{Cut: 5}, domain.ImpactOf(domain.PublicAccessModeOff, links))
	assert.Equal(t, domain.PublicAccessImpact{}, domain.ImpactOf(domain.PublicAccessModeOff, nil))
}
