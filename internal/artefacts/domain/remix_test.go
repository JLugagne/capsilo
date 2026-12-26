package domain_test

import (
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCanForkRequiresEditorUnlessRemixIsAllowed(t *testing.T) {
	now := time.Now()
	art, err := domain.NewArtefact(domain.UserID(domain.NewID()), nil, "Source", "", "index.html", false, 0, now)
	require.NoError(t, err)

	assert.True(t, art.CanFork(domain.RoleOwner))
	assert.True(t, art.CanFork(domain.RoleEditor))
	assert.False(t, art.CanFork(domain.RoleContribute))
	assert.False(t, art.CanFork(domain.RoleRead))
	assert.False(t, art.CanFork(domain.RoleNone))

	art.SetAllowRemix(true, now)
	assert.True(t, art.AllowRemix())
	assert.True(t, art.CanFork(domain.RoleRead))
	assert.True(t, art.CanFork(domain.RoleContribute))
	assert.False(t, art.CanFork(domain.RoleNone), "remix never opens the artefact to strangers")
}
