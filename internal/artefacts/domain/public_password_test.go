package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidatePublicPassword(t *testing.T) {
	for _, ok := range []string{"0123456789", strings.Repeat("é", 128), "correct horse battery staple"} {
		assert.NoError(t, domain.ValidatePublicPassword(ok), ok)
	}
	for _, bad := range []string{"", "short", "123456789", strings.Repeat("a", 129), "tab\tinside!!", "nul\x00inside!!", "\xff\xfe invalid utf8"} {
		assert.ErrorIs(t, domain.ValidatePublicPassword(bad), domain.ErrInvalidPublicPassword, bad)
	}
}

func TestPublicPasswordBinding(t *testing.T) {
	assert.Empty(t, domain.PublicPasswordBinding(""))
	a := domain.PublicPasswordBinding("$argon2id$v=19$m=19456,t=2,p=1$salt1$key")
	b := domain.PublicPasswordBinding("$argon2id$v=19$m=19456,t=2,p=1$salt2$key")
	assert.Len(t, a, 32)
	assert.NotEqual(t, a, b)
	assert.NotContains(t, a, "argon2id")
}

// A password-protected public link grants nothing through EffectiveRole: signed-in
// users without their own access, like anonymous ones, must go through the password
// exchange, while owners and share holders keep their role.
func TestProtectedPublicAccessGrantsNoRole(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	owner := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	stranger := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	art := domain.ReconstituteArtefact(domain.NewArtefactID(), owner.UserID, nil, "t", "", "index.html", 1, false, 0, domain.AccessRead, domain.AccessNone, 1, now, now)

	assert.Equal(t, domain.RoleRead, domain.EffectiveRoleAt(stranger, art, nil, now))
	assert.Equal(t, domain.RoleRead, domain.EffectiveRoleAt(nil, art, nil, now))

	art.RestorePublicPassword(true)
	assert.True(t, art.HasPublicPassword())
	assert.Equal(t, domain.AccessRead, art.PublicAccessAt(now), "the configured access stays visible")
	assert.Equal(t, domain.AccessNone, art.OpenPublicAccessAt(now))
	assert.Equal(t, domain.RoleNone, domain.EffectiveRoleAt(stranger, art, nil, now))
	assert.Equal(t, domain.RoleNone, domain.EffectiveRoleAt(nil, art, nil, now))
	_, err := domain.AuthorizeAt(stranger, art, nil, domain.RoleRead, now)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	assert.Equal(t, domain.RoleOwner, domain.EffectiveRoleAt(owner, art, nil, now))

	share := domain.ReconstituteShare(domain.ShareID(domain.NewID()), art.ID(), domain.PrincipalUser, string(stranger.UserID), "s", domain.RoleRead, owner.UserID, now, now)
	assert.Equal(t, domain.RoleRead, domain.EffectiveRoleAt(stranger, art, []*domain.Share{share}, now))
}

func TestViewSeriesIsDenseAndOldestFirst(t *testing.T) {
	today := time.Date(2026, 12, 4, 23, 30, 0, 0, time.UTC)
	rows := []domain.DailyViews{
		{Day: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC), Views: 5},
		{Day: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), Views: 2},
		{Day: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), Views: 99},
	}
	series := domain.ViewSeries(rows, today, 3)
	require.Len(t, series, 3)
	assert.Equal(t, time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), series[0].Day)
	assert.Equal(t, []int64{2, 0, 5}, []int64{series[0].Views, series[1].Views, series[2].Views})

	assert.Equal(t, domain.DefaultViewDays, domain.ClampViewDays(0))
	assert.Equal(t, domain.MaxViewDays, domain.ClampViewDays(5000))
	assert.Equal(t, 7, domain.ClampViewDays(7))
}
