package domain_test

import (
	"testing"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
)

func TestEffectiveQuotaPrefersTheOverride(t *testing.T) {
	zero, limit := int64(0), int64(500)
	assert.Equal(t, int64(1000), domain.EffectiveQuota(1000, nil))
	assert.Equal(t, int64(500), domain.EffectiveQuota(1000, &limit))
	assert.Equal(t, int64(0), domain.EffectiveQuota(1000, &zero), "a zero override is unlimited for that user")
	assert.Equal(t, int64(0), domain.EffectiveQuota(0, nil), "a zero default is unlimited")
	assert.Equal(t, int64(500), domain.EffectiveQuota(0, &limit))
}

func TestQuotaExceedsAndValidation(t *testing.T) {
	assert.False(t, domain.Exceeds(0, 1<<40), "unlimited never exceeds")
	assert.False(t, domain.Exceeds(100, 100))
	assert.True(t, domain.Exceeds(100, 101))
	assert.NoError(t, domain.ValidateUserQuota(0))
	assert.NoError(t, domain.ValidateUserQuota(1))
	assert.ErrorIs(t, domain.ValidateUserQuota(-1), domain.ErrInvalidUserQuota)
	assert.Equal(t, int64(30), domain.StorageUsage{Files: 10, DocDB: 20}.Total())
	assert.ErrorIs(t, domain.ErrStorageQuotaExceeded, domain.ErrConflict, "the user quota answers 409")
	assert.NotErrorIs(t, domain.ErrStorageQuotaExceeded, domain.ErrQuotaExceeded)
}
