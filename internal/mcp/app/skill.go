package app

import (
	"encoding/json"
	"fmt"

	"github.com/JLugagne/capsilo/internal/mcp/domain"
)

const serverName = "capsilo"

func (a *App) hasSkill() bool { return a.skill.Name != "" }

// ServerInfo returns the MCP serverInfo; the version is the server (and skill) semver.
func (a *App) ServerInfo() (string, string) {
	return serverName, a.skill.Version
}

// Instructions returns the MCP initialize instructions.
func (a *App) Instructions() string {
	if !a.hasSkill() {
		return "Capsilo MCP server."
	}
	v := a.skill.Version
	return fmt.Sprintf("Capsilo server %s. The companion skill `%s` %s explains how to build artefacts with this server. "+
		"If that skill is not installed, or its frontmatter metadata.version is not %s, call the `get_skill` tool and offer the user to install or update it.",
		v, a.skill.Name, v, v)
}

// Skill returns the distributed companion skill.
func (a *App) Skill() domain.Skill { return a.skill }

// SkillDownloadURL returns the absolute URL of the authenticated zip download.
func (a *App) SkillDownloadURL() string {
	return a.appOrigin + "/api/v1/skills/" + a.skill.Name + ".zip"
}

func (a *App) getSkill(rawArgs json.RawMessage) domain.ToolResult {
	var in struct {
		InstalledVersion string `json:"installed_version"`
	}
	if err := json.Unmarshal(rawArgs, &in); err != nil {
		return domain.ErrorResult("invalid arguments: " + err.Error())
	}
	if !a.hasSkill() {
		return domain.ErrorResult("no skill is available on this server")
	}
	upToDate := domain.SameVersion(in.InstalledVersion, a.skill.Version)
	out := map[string]any{
		"name":         a.skill.Name,
		"version":      a.skill.Version,
		"up_to_date":   upToDate,
		"download_url": a.SkillDownloadURL(),
		"install": map[string]any{
			"claude_code_user":    "~/.claude/skills/" + a.skill.Name + "/",
			"claude_code_project": ".claude/skills/" + a.skill.Name + "/",
			"other_agents":        ".agents/skills/" + a.skill.Name + "/",
			"claude_ai":           "Download the zip from download_url (public, no authentication) and upload it under Settings > Capabilities > Skills",
		},
	}
	if upToDate {
		out["instructions"] = "The installed skill is already up to date; nothing to do."
	} else {
		out["instructions"] = "Replace the whole directory with these files (delete files that are not listed). Ask the user before writing outside the current project."
		out["files"] = a.skill.Files
	}
	return domain.JSONResult(out)
}
