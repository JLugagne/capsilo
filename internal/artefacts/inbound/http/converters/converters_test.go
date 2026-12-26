package converters_test

import (
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/artefacts/inbound/http/converters"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func cappedArtefact(t *testing.T, mode domain.PublicAccessMode) *domain.Artefact {
	t.Helper()
	art, err := domain.NewArtefact(domain.UserID(domain.NewID()), nil, "t", "", "index.html", false, 0, time.Now())
	require.NoError(t, err)
	require.NoError(t, art.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessContribute, ConfirmAnonymousWrite: true}, time.Now()))
	art.RestorePublicAccessMode(mode)
	return art
}

func TestSummaryShowsTheConfiguredPublicLevelToOwnersOnly(t *testing.T) {
	b := converters.RenderURLBuilder{AppOrigin: "https://app.example.com"}

	capped := cappedArtefact(t, domain.PublicAccessModeReadOnly)
	owner := converters.ToPublicSummary(artefactuc.ArtefactSummary{Artefact: capped, Role: domain.RoleOwner}, b)
	assert.Equal(t, "read", owner.PublicAccess)
	assert.Equal(t, "contribute", owner.PublicAccessConfigured)
	assert.NotNil(t, owner.PublicAccessExpiresAt)

	for _, role := range []domain.Role{domain.RoleEditor, domain.RoleContribute, domain.RoleRead} {
		other := converters.ToPublicSummary(artefactuc.ArtefactSummary{Artefact: capped, Role: role}, b)
		assert.Equal(t, "read", other.PublicAccess, role)
		assert.Empty(t, other.PublicAccessConfigured, role)
	}

	cut := cappedArtefact(t, domain.PublicAccessModeOff)
	owner = converters.ToPublicSummary(artefactuc.ArtefactSummary{Artefact: cut, Role: domain.RoleOwner}, b)
	assert.Equal(t, "none", owner.PublicAccess)
	assert.Equal(t, "contribute", owner.PublicAccessConfigured)
	assert.NotNil(t, owner.PublicAccessExpiresAt, "owners still see when their cut link lapses")
	reader := converters.ToPublicSummary(artefactuc.ArtefactSummary{Artefact: cut, Role: domain.RoleRead}, b)
	assert.Nil(t, reader.PublicAccessExpiresAt)
}
