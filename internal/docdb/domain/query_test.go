package domain_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/docdb/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateFieldPath(t *testing.T) {
	segs, err := domain.ValidateFieldPath("author.email")
	require.NoError(t, err)
	assert.Equal(t, []string{"author", "email"}, segs)

	segs, err = domain.ValidateFieldPath("created_at")
	require.NoError(t, err)
	assert.Equal(t, []string{"created_at"}, segs)

	for _, bad := range []string{
		"",
		"$where",
		"a..b",
		".leading",
		"trailing.",
		"a.b.c.d.e.f.g", // > 6 segments
		"title'; DROP TABLE documents;--",
		"foo bar",
	} {
		_, err := domain.ValidateFieldPath(bad)
		assert.ErrorIs(t, err, domain.ErrInvalidQuery, "expected rejection for %q", bad)
	}
}

func TestNormalizeQuery(t *testing.T) {
	t.Run("defaults and valid complex query", func(t *testing.T) {
		q, err := domain.NormalizeQuery(domain.QuerySpec{
			Where: json.RawMessage(`{
				"status": "open",
				"votes": {"$gte": 5, "$lt": 100},
				"title": {"$icontains": "sso"},
				"$or": [{"pinned": true}, {"tags": {"$contains": "urgent"}}],
				"$not": {"archived": true}
			}`),
			Sort: []domain.SortField{
				{Field: "votes", Dir: "DESC", Type: "number"},
				{Field: "created_at"},
			},
		})
		require.NoError(t, err)
		assert.Equal(t, 50, q.Limit)
		assert.Equal(t, 0, q.Offset)
		require.Len(t, q.Sort, 2)
		assert.Equal(t, "desc", q.Sort[0].Dir)
		assert.Equal(t, "number", q.Sort[0].Type)
		assert.Equal(t, "asc", q.Sort[1].Dir)
		assert.Equal(t, "text", q.Sort[1].Type)
	})

	t.Run("caps limit and rejects bad offset/sort/operator", func(t *testing.T) {
		q, err := domain.NormalizeQuery(domain.QuerySpec{Limit: 9999, Offset: -5})
		require.NoError(t, err)
		assert.Equal(t, 200, q.Limit)
		assert.Equal(t, 0, q.Offset)

		_, err = domain.NormalizeQuery(domain.QuerySpec{
			Where: json.RawMessage(`{"x": {"$unknown": 1}}`),
		})
		assert.ErrorIs(t, err, domain.ErrInvalidQuery)

		_, err = domain.NormalizeQuery(domain.QuerySpec{
			Where: json.RawMessage(`{"$or": "not-an-array"}`),
		})
		assert.ErrorIs(t, err, domain.ErrInvalidQuery)

		_, err = domain.NormalizeQuery(domain.QuerySpec{
			Sort: []domain.SortField{{Field: "votes", Dir: "sideways"}},
		})
		assert.ErrorIs(t, err, domain.ErrInvalidQuery)

		_, err = domain.NormalizeQuery(domain.QuerySpec{
			Sort: []domain.SortField{{Field: "votes", Type: "float128"}},
		})
		assert.ErrorIs(t, err, domain.ErrInvalidQuery)

		_, err = domain.NormalizeQuery(domain.QuerySpec{
			Sort: []domain.SortField{
				{Field: "a"}, {Field: "b"}, {Field: "c"}, {Field: "d"}, {Field: "e"},
			},
		})
		assert.ErrorIs(t, err, domain.ErrInvalidQuery)
	})

	t.Run("rejects unbounded offset, huge json.Number exponents, deep/oversized operands", func(t *testing.T) {
		_, err := domain.NormalizeQuery(domain.QuerySpec{Offset: 10_001})
		assert.ErrorIs(t, err, domain.ErrInvalidQuery, "offset above cap must fail")

		_, err = domain.NormalizeQuery(domain.QuerySpec{
			Where: json.RawMessage(`{"x": {"$gt": 1e131000}}`),
		})
		assert.ErrorIs(t, err, domain.ErrInvalidQuery, "huge numeric exponent must fail")

		_, err = domain.NormalizeQuery(domain.QuerySpec{
			Where: json.RawMessage(`{"x": 1e131000}`),
		})
		assert.ErrorIs(t, err, domain.ErrInvalidQuery, "implicit huge numeric exponent must fail")

		_, err = domain.NormalizeQuery(domain.QuerySpec{
			Where: json.RawMessage(`{"x": {"$eq": "` + strings.Repeat("a", 5000) + `"}}`),
		})
		assert.ErrorIs(t, err, domain.ErrInvalidQuery, "oversized operand string must fail")

		_, err = domain.NormalizeQuery(domain.QuerySpec{
			Where: json.RawMessage(`{"x": {"$contains": {"a":{"b":{"c":{"d":{"e":{"f":{"g":1}}}}}}}}}`),
		})
		assert.ErrorIs(t, err, domain.ErrInvalidQuery, "deeply nested $contains must fail")

		_, err = domain.NormalizeQuery(domain.QuerySpec{
			Where: json.RawMessage(`{"x": "` + strings.Repeat("a", 33*1024) + `"}`),
		})
		assert.ErrorIs(t, err, domain.ErrInvalidQuery, "where payload above 32 KiB must fail")
	})
}
