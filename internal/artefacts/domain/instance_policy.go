package domain

import (
	"slices"
	"strings"
)

// PublicAccessMode is the instance-wide cap administrators put on public links. It
// never rewrites the level owners configured: the cap applies when the level is read,
// so raising the mode again restores every link as it was.
type PublicAccessMode string

const (
	PublicAccessModeAll      PublicAccessMode = "all"
	PublicAccessModeReadOnly PublicAccessMode = "read_only"
	PublicAccessModeOff      PublicAccessMode = "off"
)

// Bounds of the public access group list.
const (
	MaxPublicAccessGroups   = 50
	MaxPublicAccessGroupLen = 200
)

var (
	ErrInvalidPublicAccessMode = Wrap(ErrValidation, "INVALID_PUBLIC_ACCESS_MODE",
		"public access mode must be all, read_only or off")
	ErrInvalidPublicAccessGroups = Wrap(ErrValidation, "INVALID_PUBLIC_ACCESS_GROUPS",
		"public access groups are at most 50 SSO group names of 1 to 200 characters")
	ErrPublicAccessDisabled = Wrap(ErrValidation, "PUBLIC_ACCESS_DISABLED",
		"the administrator restricted public links on this instance: this public access level is not available")
	ErrPublicAccessNotAllowed = Wrap(ErrForbidden, "PUBLIC_ACCESS_NOT_ALLOWED",
		"the administrator restricted public links to some groups: you can keep, lower or remove public access, not create or raise it")
)

// ParsePublicAccessMode accepts all, read_only and off (case-insensitive); an empty
// value is all.
func ParsePublicAccessMode(raw string) (PublicAccessMode, error) {
	switch PublicAccessMode(strings.ToLower(strings.TrimSpace(raw))) {
	case "", PublicAccessModeAll:
		return PublicAccessModeAll, nil
	case PublicAccessModeReadOnly:
		return PublicAccessModeReadOnly, nil
	case PublicAccessModeOff:
		return PublicAccessModeOff, nil
	default:
		return "", ErrInvalidPublicAccessMode
	}
}

// MaxLevel is the highest public level the mode lets anonymous visitors hold. The
// empty mode (an artefact never loaded from the store) is all; an unknown mode allows
// nothing.
func (m PublicAccessMode) MaxLevel() AccessLevel {
	switch m {
	case "", PublicAccessModeAll:
		return AccessContribute
	case PublicAccessModeReadOnly:
		return AccessRead
	default:
		return AccessNone
	}
}

// Cap lowers level to the mode's MaxLevel.
func (m PublicAccessMode) Cap(level AccessLevel) AccessLevel {
	if level.ToRole().Rank() > m.MaxLevel().ToRole().Rank() {
		return m.MaxLevel()
	}
	return level
}

// PublicAccessPolicy is the instance policy on public links. Groups gate NEW grants
// only: owners outside every listed group keep, lower or remove their links but cannot
// create or raise one. An empty list lets everyone grant.
type PublicAccessPolicy struct {
	Mode   PublicAccessMode
	Groups []string
}

// DefaultPublicAccessPolicy is the policy of an instance whose administrators changed
// nothing.
func DefaultPublicAccessPolicy() PublicAccessPolicy {
	return PublicAccessPolicy{Mode: PublicAccessModeAll, Groups: []string{}}
}

// NewPublicAccessPolicy validates a policy: ErrInvalidPublicAccessMode or
// ErrInvalidPublicAccessGroups. Group names are trimmed, empty and duplicate ones
// dropped.
func NewPublicAccessPolicy(mode string, groups []string) (PublicAccessPolicy, error) {
	m, err := ParsePublicAccessMode(mode)
	if err != nil {
		return PublicAccessPolicy{}, err
	}
	out := []string{}
	for _, g := range groups {
		g = strings.TrimSpace(g)
		if g == "" || slices.Contains(out, g) {
			continue
		}
		if len(g) > MaxPublicAccessGroupLen || strings.ContainsRune(g, 0) {
			return PublicAccessPolicy{}, ErrInvalidPublicAccessGroups
		}
		out = append(out, g)
	}
	if len(out) > MaxPublicAccessGroups {
		return PublicAccessPolicy{}, ErrInvalidPublicAccessGroups
	}
	return PublicAccessPolicy{Mode: m, Groups: out}, nil
}

// MayGrant reports whether a user holding groups may create or raise public links.
// Names match exactly, as the identity provider sends them.
func (p PublicAccessPolicy) MayGrant(groups []string) bool {
	if len(p.Groups) == 0 {
		return true
	}
	for _, g := range groups {
		if slices.Contains(p.Groups, strings.TrimSpace(g)) {
			return true
		}
	}
	return false
}

// PublicAccessGrant tells a user what the instance lets them do with public links now.
type PublicAccessGrant struct {
	Mode     PublicAccessMode
	MaxLevel AccessLevel
	MayGrant bool
}

// PublicAccessImpact counts the public links a mode would cut (no access left) or cap
// (a lower level) among non-trashed artefacts whose configured link has not expired.
type PublicAccessImpact struct {
	Cut    int64
	Capped int64
}

// ImpactOf derives the impact of mode from the number of live links per configured
// level.
func ImpactOf(mode PublicAccessMode, links map[AccessLevel]int64) PublicAccessImpact {
	var out PublicAccessImpact
	for level, n := range links {
		switch capped := mode.Cap(level); {
		case level == AccessNone || capped == level:
		case capped == AccessNone:
			out.Cut += n
		default:
			out.Capped += n
		}
	}
	return out
}
