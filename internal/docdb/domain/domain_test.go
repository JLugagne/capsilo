package domain_test

import (
	"encoding/json"
	"testing"

	"github.com/JLugagne/capsilo/internal/docdb/domain"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeriveIdentifiers(t *testing.T) {
	id := uuid.NewString()
	schema, role, err := domain.DeriveIdentifiers(id)
	require.NoError(t, err)
	assert.Regexp(t, `^art_[0-9a-f]{32}$`, schema)
	assert.Regexp(t, `^art_rw_[0-9a-f]{32}$`, role)

	_, _, err = domain.DeriveIdentifiers("'; DROP TABLE users; --")
	assert.ErrorIs(t, err, domain.ErrInvalidArtefactID)
}

func TestValidationRules(t *testing.T) {
	assert.NoError(t, domain.ValidateCollection("tasks"))
	assert.NoError(t, domain.ValidateCollection("user_prefs-2"))
	assert.ErrorIs(t, domain.ValidateCollection("_quota"), domain.ErrInvalidCollection)
	assert.ErrorIs(t, domain.ValidateCollection("a; DROP TABLE"), domain.ErrInvalidCollection)

	assert.NoError(t, domain.ValidateDocumentID("item-1:v2"))
	assert.ErrorIs(t, domain.ValidateDocumentID("../etc/passwd"), domain.ErrInvalidDocumentID)

	assert.NoError(t, domain.ValidateJSONObject(json.RawMessage(`{"title":"hello"}`)))
	assert.ErrorIs(t, domain.ValidateJSONObject(json.RawMessage(`[1,2,3]`)), domain.ErrInvalidJSON)
	assert.ErrorIs(t, domain.ValidateJSONObject(json.RawMessage(`not json`)), domain.ErrInvalidJSON)

	assert.NoError(t, domain.ValidateQuota(1<<20, 10<<20))
	assert.ErrorIs(t, domain.ValidateQuota(100, 10<<20), domain.ErrInvalidQuota)
	assert.ErrorIs(t, domain.ValidateQuota(20<<20, 10<<20), domain.ErrInvalidQuota)
}
