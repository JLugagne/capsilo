// Package mcpuc declares the inbound use-case port for the MCP context.
package mcpuc

import (
	"context"
	"encoding/json"

	"github.com/JLugagne/capsilo/internal/mcp/domain"
)

type Server interface {
	ListTools() []domain.ToolDefinition
	CallTool(ctx context.Context, actor domain.Actor, name string, args json.RawMessage) domain.ToolResult
	ListResources() []domain.ResourceDefinition
	ReadResource(uri string) (domain.ResourceContent, bool)
	// ServerInfo returns the MCP serverInfo name and version (the server semver).
	ServerInfo() (name, version string)
	// Instructions returns the MCP InitializeResult instructions string.
	Instructions() string
}

// SkillProvider exposes the companion skill distributed by the server.
type SkillProvider interface {
	Skill() domain.Skill
	// SkillDownloadURL is the absolute URL of the authenticated zip download.
	SkillDownloadURL() string
}
