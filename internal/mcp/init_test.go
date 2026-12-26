package mcp

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/JLugagne/capsilo/internal/pkg/buildinfo"
	"github.com/JLugagne/capsilo/internal/pkg/config"
	"github.com/JLugagne/capsilo/skills"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildSkillFromEmbeddedFS(t *testing.T) {
	s, err := buildSkill(skills.FS, skills.Name, "3.2.1")
	require.NoError(t, err)
	assert.Equal(t, "capsilo-mcp", s.Name)
	assert.Equal(t, "3.2.1", s.Version)
	assert.NotEmpty(t, s.Description)

	paths := map[string]string{}
	for _, f := range s.Files {
		paths[f.Path] = f.Content
	}
	require.Contains(t, paths, "SKILL.md")
	assert.Contains(t, paths["SKILL.md"], "metadata:\n  version: \"3.2.1\"")
	assert.Contains(t, paths, "references/runtime-and-docdb.md")
	assert.Equal(t, "SKILL.md", s.Files[0].Path, "SKILL.md first, then sorted")
}

func TestBuildSkillErrors(t *testing.T) {
	_, err := buildSkill(fstest.MapFS{"s/other.md": {Data: []byte("x")}}, "s", "1.0.0")
	assert.Error(t, err, "missing SKILL.md")
	_, err = buildSkill(fstest.MapFS{"s/SKILL.md": {Data: []byte("no frontmatter")}}, "s", "1.0.0")
	assert.Error(t, err, "no frontmatter")
	_, err = buildSkill(fstest.MapFS{}, "s", "1.0.0")
	assert.Error(t, err, "missing dir")
	var _ fs.FS = skills.FS
}

func TestNewMountsPublicSkillRoutes(t *testing.T) {
	router := mux.NewRouter()
	m, err := New(Deps{
		Router:        router,
		ServerConfig:  config.ServerConfig{AppScheme: "https", AppHost: "a.example.com", ArtefactHost: "u.example.net"},
		RequireBearer: func(h http.Handler) http.Handler { return h },
	})
	require.NoError(t, err)
	require.NotNil(t, m)

	// The skill is public documentation: no session, PAT or cookie required.
	for _, p := range []string{"/api/v1/skills/capsilo-mcp.zip", "/api/v1/skills"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("GET", p, nil))
		assert.Equal(t, http.StatusOK, rec.Code, p)
		assert.Equal(t, "same-origin", rec.Header().Get("Cross-Origin-Resource-Policy"), p)
		assert.Empty(t, rec.Header().Values("Set-Cookie"), p)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/skills/capsilo-mcp.zip", nil))
	assert.Equal(t, "application/zip", rec.Header().Get("Content-Type"))

	// Like every /api/v1 route, sandboxed and artefact origins are refused.
	for _, origin := range []string{"null", "https://0b6f1c1e-9a43-4f5e-8f2a-1c2d3e4f5a6b.u.example.net", "https://u.example.net"} {
		req := httptest.NewRequest("GET", "/api/v1/skills/capsilo-mcp.zip", nil)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusForbidden, rec.Code, origin)
		assert.Equal(t, "same-origin", rec.Header().Get("Cross-Origin-Resource-Policy"), origin)
	}

	name, version := m.app.ServerInfo()
	assert.Equal(t, "capsilo", name)
	assert.Equal(t, buildinfo.Version(), version)
}
