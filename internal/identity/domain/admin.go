package domain

import (
	"slices"
	"strings"
)

// AdminGroups are the SSO/SAML groups whose members administer the instance. Being an
// admin grants aggregate statistics and catalogue management only: it never widens
// access to artefacts, DocumentDBs, comments or shares.
type AdminGroups []string

// NewAdminGroups trims names and drops empty and duplicate entries. An empty result
// makes nobody an admin.
func NewAdminGroups(groups []string) AdminGroups {
	var out AdminGroups
	for _, g := range groups {
		g = strings.TrimSpace(g)
		if g != "" && !slices.Contains(out, g) {
			out = append(out, g)
		}
	}
	return out
}

// UserCounts are instance-wide user aggregates for administrators. Active counts users
// who signed in, opened a session or used a token since the requested time.
type UserCounts struct {
	Total  int64
	Active int64
}

// Grants reports whether one of groups (as stored at the user's last login) is an
// admin group. Names match exactly, as the identity provider sends them.
func (a AdminGroups) Grants(groups []string) bool {
	for _, g := range groups {
		if slices.Contains(a, strings.TrimSpace(g)) {
			return true
		}
	}
	return false
}
