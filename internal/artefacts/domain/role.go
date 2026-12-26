package domain

import (
	"slices"
	"strings"
	"time"
)

// Role defines the 4 hierarchical sharing levels plus RoleNone.
type Role string

const (
	RoleNone       Role = ""
	RoleRead       Role = "read"
	RoleContribute Role = "contribute"
	RoleEditor     Role = "editor"
	RoleOwner      Role = "owner"
)

func ParseRole(raw string) (Role, error) {
	switch Role(strings.ToLower(strings.TrimSpace(raw))) {
	case RoleRead:
		return RoleRead, nil
	case RoleContribute:
		return RoleContribute, nil
	case RoleEditor:
		return RoleEditor, nil
	case RoleOwner:
		return RoleOwner, nil
	default:
		return RoleNone, ErrInvalidRole
	}
}

func (r Role) Rank() int {
	switch r {
	case RoleRead:
		return 1
	case RoleContribute:
		return 2
	case RoleEditor:
		return 3
	case RoleOwner:
		return 4
	default:
		return 0
	}
}

func (r Role) AtLeast(required Role) bool {
	return r.Rank() > 0 && r.Rank() >= required.Rank()
}

func MaxRole(a, b Role) Role {
	if b.Rank() > a.Rank() {
		return b
	}
	return a
}

// AccessLevel defines broad-access levels for anonymous public links and
// organization-wide (all authenticated SSO users) sharing.
// It intentionally EXCLUDES editor and owner: broad access can NEVER grant code modification.
type AccessLevel string

const (
	AccessNone       AccessLevel = "none"
	AccessRead       AccessLevel = "read"
	AccessContribute AccessLevel = "contribute"
)

func ParseAccessLevel(raw string) (AccessLevel, error) {
	switch AccessLevel(strings.ToLower(strings.TrimSpace(raw))) {
	case "", AccessNone:
		return AccessNone, nil
	case AccessRead:
		return AccessRead, nil
	case AccessContribute:
		return AccessContribute, nil
	default:
		return "", ErrInvalidAccessLevel
	}
}

func (a AccessLevel) ToRole() Role {
	switch a {
	case AccessRead:
		return RoleRead
	case AccessContribute:
		return RoleContribute
	default:
		return RoleNone
	}
}

func (a AccessLevel) IsActive() bool {
	return a == AccessRead || a == AccessContribute
}

type PrincipalType string

const (
	PrincipalUser  PrincipalType = "user"
	PrincipalGroup PrincipalType = "group"
)

func ParsePrincipalType(raw string) (PrincipalType, error) {
	switch PrincipalType(strings.ToLower(strings.TrimSpace(raw))) {
	case PrincipalUser:
		return PrincipalUser, nil
	case PrincipalGroup:
		return PrincipalGroup, nil
	default:
		return "", ErrInvalidPrincipal
	}
}

// Share grants a Role on an Artefact to a single user or an SSO/SAML group.
type Share struct {
	id             ShareID
	artefactID     ArtefactID
	principalType  PrincipalType
	principalID    string
	principalLabel string
	role           Role
	createdBy      UserID
	createdAt      time.Time
	updatedAt      time.Time
}

func NewShare(artefactID ArtefactID, principalType PrincipalType, principalID, principalLabel string, role Role, createdBy UserID, now time.Time) (*Share, error) {
	if principalType != PrincipalUser && principalType != PrincipalGroup {
		return nil, ErrInvalidPrincipal
	}
	principalID = strings.TrimSpace(principalID)
	if principalID == "" {
		return nil, ErrInvalidPrincipal
	}
	if role.Rank() == 0 {
		return nil, ErrInvalidRole
	}
	if strings.TrimSpace(principalLabel) == "" {
		principalLabel = principalID
	}
	return &Share{
		id:             ShareID(NewID()),
		artefactID:     artefactID,
		principalType:  principalType,
		principalID:    principalID,
		principalLabel: strings.TrimSpace(principalLabel),
		role:           role,
		createdBy:      createdBy,
		createdAt:      now,
		updatedAt:      now,
	}, nil
}

func ReconstituteShare(id ShareID, artefactID ArtefactID, principalType PrincipalType, principalID, principalLabel string, role Role, createdBy UserID, createdAt, updatedAt time.Time) *Share {
	return &Share{
		id: id, artefactID: artefactID, principalType: principalType,
		principalID: principalID, principalLabel: principalLabel, role: role,
		createdBy: createdBy, createdAt: createdAt, updatedAt: updatedAt,
	}
}

// ShareCandidate is an autocomplete suggestion for sharing an artefact with a user or group.
type ShareCandidate struct {
	PrincipalType PrincipalType
	Principal     string
	Label         string
	Detail        string
}

func (s *Share) ID() ShareID                  { return s.id }
func (s *Share) ArtefactID() ArtefactID       { return s.artefactID }
func (s *Share) PrincipalType() PrincipalType { return s.principalType }
func (s *Share) PrincipalID() string          { return s.principalID }
func (s *Share) PrincipalLabel() string       { return s.principalLabel }
func (s *Share) Role() Role                   { return s.role }
func (s *Share) CreatedBy() UserID            { return s.createdBy }
func (s *Share) CreatedAt() time.Time         { return s.createdAt }
func (s *Share) UpdatedAt() time.Time         { return s.updatedAt }

// EffectiveRole computes the caller's highest role across public anonymous access,
// organization-wide SSO access, direct ownership, user shares, and SSO/SAML group shares.
func EffectiveRole(actor *Actor, artefact *Artefact, shares []*Share) Role {
	return EffectiveRoleAt(actor, artefact, shares, time.Now())
}

// EffectiveRoleAt is EffectiveRole with expired or password-protected public access
// ignored at now: a protected link is only opened by the renderer password exchange.
func EffectiveRoleAt(actor *Actor, artefact *Artefact, shares []*Share, now time.Time) Role {
	if artefact == nil {
		return RoleNone
	}
	return MaxRole(artefact.OpenPublicAccessAt(now).ToRole(), OwnRole(actor, artefact, shares))
}

// OwnRole is the caller's role WITHOUT public access (organization access, ownership,
// user and group shares). A render session whose role is above it only holds that role
// through the public link, so the renderer re-checks the link on every use.
func OwnRole(actor *Actor, artefact *Artefact, shares []*Share) Role {
	if artefact == nil || actor == nil {
		return RoleNone
	}
	best := artefact.OrgAccess().ToRole()
	if artefact.OwnerID() == actor.UserID {
		best = RoleOwner
	}
	for _, sh := range shares {
		if sh.ArtefactID() != artefact.ID() {
			continue
		}
		switch sh.PrincipalType() {
		case PrincipalUser:
			if sh.PrincipalID() == string(actor.UserID) {
				best = MaxRole(best, sh.Role())
			}
		case PrincipalGroup:
			if slices.Contains(actor.Groups, sh.PrincipalID()) {
				best = MaxRole(best, sh.Role())
			}
		}
	}
	return best
}

// Authorize enforces anti-IDOR rules:
// - If the actor has NO access at all (RoleNone), return ErrArtefactNotFound (404) so existence is never leaked.
// - If the actor has at least RoleRead but less than required, return ErrForbidden (403).
func Authorize(actor *Actor, artefact *Artefact, shares []*Share, required Role) (Role, error) {
	return AuthorizeAt(actor, artefact, shares, required, time.Now())
}

// AuthorizeAt is Authorize evaluated at now (expired public access grants nothing).
func AuthorizeAt(actor *Actor, artefact *Artefact, shares []*Share, required Role, now time.Time) (Role, error) {
	role := EffectiveRoleAt(actor, artefact, shares, now)
	if role == RoleNone {
		return RoleNone, ErrArtefactNotFound
	}
	if !role.AtLeast(required) {
		return role, ErrForbidden
	}
	return role, nil
}
