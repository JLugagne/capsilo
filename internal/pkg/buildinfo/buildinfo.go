// Package buildinfo exposes the single version of the running server.
// The same semver is used as the MCP serverInfo version and as the version
// stamped into the distributed companion skill.
package buildinfo

import (
	"runtime/debug"
	"strings"
)

// version is set at build time with:
//
//	-ldflags "-X github.com/JLugagne/capsilo/internal/pkg/buildinfo.version=<v>"
var version = ""

const devVersion = "0.0.0-dev"

// Version returns the server version without a leading "v".
func Version() string {
	buildInfoVersion := ""
	if bi, ok := debug.ReadBuildInfo(); ok {
		buildInfoVersion = bi.Main.Version
	}
	return versionFrom(version, buildInfoVersion)
}

func versionFrom(ldflags, buildInfoVersion string) string {
	if v := strings.TrimPrefix(strings.TrimSpace(ldflags), "v"); v != "" {
		return v
	}
	bv := strings.TrimSpace(buildInfoVersion)
	if bv != "" && bv != "(devel)" {
		return strings.TrimPrefix(bv, "v")
	}
	return devVersion
}
