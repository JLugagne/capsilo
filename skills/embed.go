// Package skills embeds the companion Claude skills distributed by the MCP server.
package skills

import "embed"

// Name is the directory (and skill) name of the capsilo companion skill.
const Name = "capsilo-mcp"

// FS holds the skill directory tree rooted at Name.
//
//go:embed capsilo-mcp
var FS embed.FS
