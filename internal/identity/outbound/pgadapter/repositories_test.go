package pgadapter

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLikeContainsEscapesMetaCharacters(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "abc", "%abc%"},
		{"percent", "a%b", `%a\%b%`},
		{"underscore", "a_b", `%a\_b%`},
		{"backslash", `a\b`, `%a\\b%`},
		{"combined", "50%_off", `%50\%\_off%`},
		{"empty", "", "%%"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, likeContains(tc.in))
		})
	}
}
