package domain_test

import (
	"testing"

	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/stretchr/testify/assert"
)

func TestChangeVisibility(t *testing.T) {
	cases := []struct {
		name               string
		readOwn            bool
		createdBy, role    string
		principal          string
		wantVisible, wantM bool
	}{
		{"open collection, other author", false, "u1", "read", "u2", true, false},
		{"open collection, own document", false, "u1", "contribute", "u1", true, true},
		{"read_own hides other authors", true, "u1", "contribute", "u2", false, false},
		{"read_own shows own documents", true, "anon:x", "contribute", "anon:x", true, true},
		{"read_own never matches an empty principal", true, "", "read", "", false, false},
		{"editors bypass read_own", true, "u1", "editor", "u3", true, false},
		{"owners bypass read_own", true, "u1", "owner", "u1", true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v, m := domain.ChangeVisibility(c.readOwn, c.createdBy, c.role, c.principal)
			assert.Equal(t, c.wantVisible, v)
			assert.Equal(t, c.wantM, m)
		})
	}
}

func TestValidCollection(t *testing.T) {
	assert.True(t, domain.ValidCollection("votes_2026"))
	assert.False(t, domain.ValidCollection(""))
	assert.False(t, domain.ValidCollection("_hidden"))
	assert.False(t, domain.ValidCollection("a/b"))
}
