package domain_test

import (
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeOrigin(t *testing.T) {
	o, err := domain.NormalizeOrigin(domain.Origin{
		Source:     domain.OriginWeb,
		Repository: " https://user:ghp_token@github.com/acme/shop.git?x=1#frag ",
		Branch:     " feat-x ",
		Commit:     "DEADBEEF",
		Request:    "Make\tthree\x00 landing  variants",
		LocalPath:  "/home/dev/shop",
	}, domain.OriginMCP)
	require.NoError(t, err)
	assert.Equal(t, domain.OriginMCP, o.Source, "the server-side source always wins")
	assert.Equal(t, "https://github.com/acme/shop.git", o.Repository)
	assert.Equal(t, "shop", o.Project)
	assert.Equal(t, "feat-x", o.Branch)
	assert.Equal(t, "deadbeef", o.Commit)
	assert.Equal(t, "Make three landing variants", o.Request)
	assert.Equal(t, "/home/dev/shop", o.LocalPath)
	assert.True(t, o.HasDeclared())

	o, err = domain.NormalizeOrigin(domain.Origin{Repository: "git@github.com:acme/api.git", Project: "Platform"}, domain.OriginWeb)
	require.NoError(t, err)
	assert.Equal(t, "git@github.com:acme/api.git", o.Repository)
	assert.Equal(t, "Platform", o.Project, "an explicit project is kept")

	o, err = domain.NormalizeOrigin(domain.Origin{}, domain.OriginWeb)
	require.NoError(t, err)
	assert.False(t, o.HasDeclared())

	for _, bad := range []domain.Origin{
		{Commit: "xyz"},
		{Commit: "abc"},
		{Project: strings.Repeat("p", domain.MaxOriginProject+1)},
		{Request: strings.Repeat("r", domain.MaxOriginRequest+1)},
		{LocalPath: strings.Repeat("l", domain.MaxOriginLocalPath+1)},
	} {
		_, err := domain.NormalizeOrigin(bad, domain.OriginWeb)
		assert.ErrorIs(t, err, domain.ErrInvalidOrigin, bad)
	}
}

func TestProjectFromRepository(t *testing.T) {
	assert.Equal(t, "shop", domain.ProjectFromRepository("https://github.com/acme/shop.git/"))
	assert.Equal(t, "api", domain.ProjectFromRepository("git@github.com:acme/api"))
	assert.Equal(t, "local", domain.ProjectFromRepository("local"))
	assert.Empty(t, domain.ProjectFromRepository(""))
}
