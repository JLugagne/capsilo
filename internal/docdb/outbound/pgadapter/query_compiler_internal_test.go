package pgadapter

import (
	"encoding/json"
	"testing"

	"github.com/JLugagne/capsilo/internal/docdb/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompileQueryParameterized(t *testing.T) {
	spec, err := domain.NormalizeQuery(domain.QuerySpec{
		Where: json.RawMessage(`{
			"status": "open",
			"votes": {"$gte": 5},
			"title": {"$icontains": "100%_test"},
			"$or": [{"pinned": true}, {"author.role": {"$in": ["admin", "mod"]}}],
			"$not": {"archived": true}
		}`),
		Sort: []domain.SortField{
			{Field: "votes", Dir: "desc", Type: "number"},
			{Field: "created_at", Dir: "asc"},
		},
		Limit:  25,
		Offset: 10,
	})
	require.NoError(t, err)

	compiled, err := compileQuery("posts", "", spec)
	require.NoError(t, err)

	// No user literal or field name is ever interpolated directly into SQL.
	assert.NotContains(t, compiled.whereSQL, "open")
	assert.NotContains(t, compiled.whereSQL, "100%_test")
	assert.NotContains(t, compiled.whereSQL, "author")
	assert.NotContains(t, compiled.orderBySQL, "votes")
	assert.Contains(t, compiled.whereSQL, "collection = $1")
	assert.Contains(t, compiled.whereSQL, "ILIKE")
	assert.Contains(t, compiled.orderBySQL, "NULLS LAST")
	assert.Contains(t, compiled.orderBySQL, "created_at ASC")
	assert.Contains(t, compiled.orderBySQL, "updated_at DESC, id ASC")
	assert.Equal(t, "posts", compiled.whereArgs[0])
	assert.Contains(t, compiled.whereArgs, `%100\%\_test%`)
}

func TestEscapeLike(t *testing.T) {
	assert.Equal(t, `a\%b\_c\\d`, escapeLike(`a%b_c\d`))
}

func TestSafeJSONBCastsUseCaseWhenAndMapToInt64Errors(t *testing.T) {
	spec, err := domain.NormalizeQuery(domain.QuerySpec{
		Where: json.RawMessage(`{"votes": {"$gte": 5}, "pinned": true}`),
	})
	require.NoError(t, err)
	compiled, err := compileQuery("posts", "", spec)
	require.NoError(t, err)
	assert.Contains(t, compiled.whereSQL, "CASE WHEN jsonb_typeof(")

	_, err = toInt64(json.Number("1.5"))
	assert.ErrorIs(t, err, domain.ErrInvalidQuery)
}
