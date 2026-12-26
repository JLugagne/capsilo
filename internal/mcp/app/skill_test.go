package app_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/JLugagne/capsilo/internal/mcp/app"
	"github.com/JLugagne/capsilo/internal/mcp/domain"
	"github.com/JLugagne/capsilo/internal/mcp/domain/artefactport/artefactporttest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testSkill() domain.Skill {
	return domain.Skill{
		Name:        "capsilo-mcp",
		Version:     "1.4.0",
		Description: "Build artefacts.",
		Files: []domain.SkillFile{
			{Path: "SKILL.md", Content: "---\nname: capsilo-mcp\nmetadata:\n  version: \"1.4.0\"\n---\n# Skill\n"},
			{Path: "references/runtime-and-docdb.md", Content: "# Runtime\n"},
		},
	}
}

func newSkillApp() *app.App {
	return app.New(app.Deps{
		Workspace: &artefactporttest.MockWorkspace{},
		Skill:     testSkill(),
		AppOrigin: "https://artefacts.corp.io",
	})
}

type skillResult struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	UpToDate    bool   `json:"up_to_date"`
	DownloadURL string `json:"download_url"`
	Install     struct {
		ClaudeCodeUser    string `json:"claude_code_user"`
		ClaudeCodeProject string `json:"claude_code_project"`
		OtherAgents       string `json:"other_agents"`
		ClaudeAI          string `json:"claude_ai"`
	} `json:"install"`
	Instructions string             `json:"instructions"`
	Files        []domain.SkillFile `json:"files"`
}

func callGetSkill(t *testing.T, args string) skillResult {
	t.Helper()
	res := newSkillApp().CallTool(context.Background(), domain.Actor{UserID: "u1"}, "get_skill", json.RawMessage(args))
	require.False(t, res.IsError, res.Content[0].Text)
	var out skillResult
	require.NoError(t, json.Unmarshal([]byte(res.Content[0].Text), &out))
	return out
}

func TestServerInfoAndInstructions(t *testing.T) {
	a := newSkillApp()
	name, version := a.ServerInfo()
	assert.Equal(t, "capsilo", name)
	assert.Equal(t, "1.4.0", version)
	ins := a.Instructions()
	assert.Contains(t, ins, "1.4.0")
	assert.Contains(t, ins, "get_skill")
	assert.Contains(t, ins, "capsilo-mcp")
}

func TestToolsListContainsGetSkill(t *testing.T) {
	var found *domain.ToolDefinition
	for _, tool := range newSkillApp().ListTools() {
		if tool.Name == "get_skill" {
			found = &tool
		}
	}
	require.NotNil(t, found)
	assert.Contains(t, found.Description, "installed_version")
	props := found.InputSchema["properties"].(map[string]any)
	assert.Contains(t, props, "installed_version")
}

func TestGetSkillWithoutInstalledVersionReturnsAllFiles(t *testing.T) {
	out := callGetSkill(t, `{}`)
	assert.Equal(t, "capsilo-mcp", out.Name)
	assert.Equal(t, "1.4.0", out.Version)
	assert.False(t, out.UpToDate)
	assert.Equal(t, "https://artefacts.corp.io/api/v1/skills/capsilo-mcp.zip", out.DownloadURL)
	assert.Equal(t, "~/.claude/skills/capsilo-mcp/", out.Install.ClaudeCodeUser)
	assert.Equal(t, ".claude/skills/capsilo-mcp/", out.Install.ClaudeCodeProject)
	assert.Equal(t, ".agents/skills/capsilo-mcp/", out.Install.OtherAgents)
	assert.Contains(t, out.Install.ClaudeAI, "download_url")
	assert.Contains(t, out.Instructions, "Replace the whole directory")
	require.Len(t, out.Files, 2)
	assert.Equal(t, "SKILL.md", out.Files[0].Path)
	assert.Contains(t, out.Files[0].Content, `version: "1.4.0"`)
}

func TestGetSkillSameVersionIsUpToDateWithoutFiles(t *testing.T) {
	for _, v := range []string{"1.4.0", "v1.4.0"} {
		out := callGetSkill(t, `{"installed_version":"`+v+`"}`)
		assert.True(t, out.UpToDate, v)
		assert.Empty(t, out.Files, v)
		assert.Equal(t, "1.4.0", out.Version)
		assert.NotEmpty(t, out.DownloadURL)
	}
}

func TestGetSkillOlderVersionReturnsFiles(t *testing.T) {
	out := callGetSkill(t, `{"installed_version":"1.3.9"}`)
	assert.False(t, out.UpToDate)
	assert.Len(t, out.Files, 2)
}

func TestGetSkillInvalidArgs(t *testing.T) {
	res := newSkillApp().CallTool(context.Background(), domain.Actor{UserID: "u1"}, "get_skill", json.RawMessage(`{"installed_version":42}`))
	assert.True(t, res.IsError)
}

func TestSkillResources(t *testing.T) {
	a := newSkillApp()
	byURI := map[string]domain.ResourceDefinition{}
	for _, r := range a.ListResources() {
		byURI[r.URI] = r
	}
	assert.Contains(t, byURI, "artefact://sdk-docs")
	skillMD, ok := byURI["skill://capsilo-mcp/SKILL.md"]
	require.True(t, ok)
	assert.Equal(t, "SKILL.md", skillMD.Name)
	assert.Equal(t, "text/markdown", skillMD.MIMEType)
	assert.Contains(t, skillMD.Description, "1.4.0")
	assert.Contains(t, byURI, "skill://capsilo-mcp/references/runtime-and-docdb.md")

	c, ok := a.ReadResource("skill://capsilo-mcp/SKILL.md")
	require.True(t, ok)
	assert.Equal(t, "text/markdown", c.MIMEType)
	assert.Contains(t, c.Text, `version: "1.4.0"`)

	_, ok = a.ReadResource("skill://capsilo-mcp/nope.md")
	assert.False(t, ok)
	_, ok = a.ReadResource("skill://other/SKILL.md")
	assert.False(t, ok)
}

func TestNoSkillConfigured(t *testing.T) {
	a := app.New(app.Deps{Workspace: &artefactporttest.MockWorkspace{}})
	res := a.CallTool(context.Background(), domain.Actor{UserID: "u1"}, "get_skill", nil)
	assert.True(t, res.IsError)
	for _, r := range a.ListResources() {
		assert.NotContains(t, r.URI, "skill://")
	}
}
