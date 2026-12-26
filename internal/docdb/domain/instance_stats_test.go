package domain_test

import (
	"testing"

	"github.com/JLugagne/capsilo/internal/docdb/domain"
	"github.com/stretchr/testify/assert"
)

func TestNewInstanceStats(t *testing.T) {
	s := domain.NewInstanceStats([]domain.SchemaUsage{
		{UsedBytes: 10, MaxBytes: 100},
		{UsedBytes: 50, MaxBytes: 100},
		{UsedBytes: 80, MaxBytes: 100},
		{UsedBytes: 99, MaxBytes: 100},
		{UsedBytes: 120, MaxBytes: 100},
		{UsedBytes: 5, MaxBytes: 0},
	})
	assert.Equal(t, int64(6), s.Databases)
	assert.Equal(t, int64(364), s.UsedBytes)
	assert.Equal(t, int64(500), s.QuotaBytes)
	assert.Equal(t, [4]int64{2, 1, 1, 2}, s.UsageBuckets)
	assert.InDelta(t, 120.0, s.MaxUsagePercent, 0.001)
	assert.Equal(t, domain.InstanceStats{}, domain.NewInstanceStats(nil))
}
