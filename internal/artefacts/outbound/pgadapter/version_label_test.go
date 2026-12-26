package pgadapter_test

import (
	"context"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/pgadapter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVersionLabelsAreStoredAndListed(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	repo := pgadapter.NewArtefactRepository(pool)
	art := newArtefact(t, pool)
	other := newArtefact(t, pool)
	seedVersion(t, pool, art, 1, map[string]string{"index.html": "<p>1</p>"})
	seedVersion(t, pool, art, 2, map[string]string{"index.html": "<p>2</p>"})
	seedVersion(t, pool, other, 1, map[string]string{"index.html": "<p>x</p>"})

	payload := `<img src=x onerror=alert(1)>`
	v, err := repo.SetVersionLabel(ctx, art.ID(), 1, payload)
	require.NoError(t, err)
	assert.Equal(t, payload, v.Label())
	assert.Equal(t, 1, v.VersionNum())

	list, err := repo.ListVersions(ctx, art.ID())
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, 2, list[0].VersionNum())
	assert.Empty(t, list[0].Label())
	assert.Equal(t, payload, list[1].Label())

	found, err := repo.FindVersion(ctx, art.ID(), 1)
	require.NoError(t, err)
	assert.Equal(t, payload, found.Label())

	otherV, err := repo.FindVersion(ctx, other.ID(), 1)
	require.NoError(t, err)
	assert.Empty(t, otherV.Label(), "labelling one artefact's v1 never touches another artefact")

	_, err = repo.SetVersionLabel(ctx, art.ID(), 9, "x")
	assert.ErrorIs(t, err, domain.ErrVersionNotFound)

	cleared, err := repo.SetVersionLabel(ctx, art.ID(), 1, "")
	require.NoError(t, err)
	assert.Empty(t, cleared.Label())

	_, err = repo.SetVersionLabel(ctx, art.ID(), 1, strings.Repeat("a", 81))
	assert.Error(t, err, "the CHECK constraint caps labels at 80 characters")
}
