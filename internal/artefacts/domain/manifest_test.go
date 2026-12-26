package domain_test

import (
	"testing"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFindManifest(t *testing.T) {
	files := []domain.ArtefactFile{
		{Path: "index.html", Content: []byte("<p>hi</p>")},
		{Path: "artefact.json", Content: []byte(`{"docdb":{"rules":{"default":"open","collections":{"votes":"append_only"}}}}`)},
	}
	m, found, err := domain.FindManifest(files)
	require.NoError(t, err)
	require.True(t, found)
	require.NotNil(t, m.DocDB)
	require.NotNil(t, m.DocDB.Rules)
	assert.Equal(t, "open", m.DocDB.Rules.Default)
	assert.Equal(t, "append_only", m.DocDB.Rules.Collections["votes"])
}

func TestFindManifestAbsentOrInvalid(t *testing.T) {
	_, found, err := domain.FindManifest([]domain.ArtefactFile{{Path: "index.html"}})
	require.NoError(t, err)
	assert.False(t, found)

	_, found, err = domain.FindManifest([]domain.ArtefactFile{{Path: "artefact.json", Content: []byte("{nope")}})
	assert.True(t, found)
	assert.ErrorIs(t, err, domain.ErrInvalidManifest)

	_, _, err = domain.FindManifest([]domain.ArtefactFile{{Path: "artefact.json", Content: []byte(`{"unknown":1}`)}})
	assert.ErrorIs(t, err, domain.ErrInvalidManifest, "unknown keys are rejected so typos are caught")
}
