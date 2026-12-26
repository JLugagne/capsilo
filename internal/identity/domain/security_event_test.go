package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewSecurityEventSanitizesDetails(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	ev := domain.NewSecurityEvent("u", domain.SecurityPATCreate, map[string]string{
		"name":      "<script>alert(1)</script>\u202e\r\n",
		"Not-Valid": "dropped",
		"long":      strings.Repeat("x", 300),
	}, now)

	_, err := domain.ParseSecurityEventID(string(ev.ID))
	require.NoError(t, err)
	assert.Equal(t, domain.UserID("u"), ev.UserID)
	assert.Equal(t, "<script>alert(1)</script>", ev.Details["name"], "kept as text, control and bidi characters dropped")
	assert.NotContains(t, ev.Details, "Not-Valid")
	assert.Equal(t, strings.Repeat("x", 200)+"…", ev.Details["long"])
	assert.Equal(t, now, ev.CreatedAt)
}

func TestClampSecurityEventLimit(t *testing.T) {
	assert.Equal(t, domain.SecurityEventDefaultLimit, domain.ClampSecurityEventLimit(0))
	assert.Equal(t, 7, domain.ClampSecurityEventLimit(7))
	assert.Equal(t, domain.SecurityEventMaxLimit, domain.ClampSecurityEventLimit(999))
}
