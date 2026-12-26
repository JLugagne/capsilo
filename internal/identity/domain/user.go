package domain

import (
	"slices"
	"strings"
	"time"
)

// Actor represents the authenticated caller for identity use cases.
type Actor struct {
	UserID UserID
	Email  string
	Groups []string
}

// User is an authenticated principal synced from SSO (OIDC/SAML) or dev login.
type User struct {
	id          UserID
	provider    string
	externalSub string
	email       string
	displayName string
	groups      []string
	createdAt   time.Time
	updatedAt   time.Time
}

// NewUser validates and constructs a new User.
func NewUser(provider, externalSub, email, displayName string, groups []string, now time.Time) (*User, error) {
	u := &User{
		id:          UserID(NewID()),
		provider:    strings.TrimSpace(provider),
		externalSub: strings.TrimSpace(externalSub),
		createdAt:   now,
	}
	if u.provider == "" || u.externalSub == "" {
		return nil, ErrInvalidName
	}
	if err := u.SyncProfile(email, displayName, groups, now); err != nil {
		return nil, err
	}
	return u, nil
}

// ReconstituteUser rebuilds a User from trusted persistence.
func ReconstituteUser(id UserID, provider, externalSub, email, displayName string, groups []string, createdAt, updatedAt time.Time) *User {
	return &User{
		id:          id,
		provider:    provider,
		externalSub: externalSub,
		email:       email,
		displayName: displayName,
		groups:      normalizeGroups(groups),
		createdAt:   createdAt,
		updatedAt:   updatedAt,
	}
}

func (u *User) ID() UserID           { return u.id }
func (u *User) Provider() string     { return u.provider }
func (u *User) ExternalSub() string  { return u.externalSub }
func (u *User) Email() string        { return u.email }
func (u *User) DisplayName() string  { return u.displayName }
func (u *User) Groups() []string     { return slices.Clone(u.groups) }
func (u *User) CreatedAt() time.Time { return u.createdAt }
func (u *User) UpdatedAt() time.Time { return u.updatedAt }

// SyncProfile updates email, display name, and SSO/SAML groups on login.
func (u *User) SyncProfile(email, displayName string, groups []string, now time.Time) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || !strings.Contains(email, "@") {
		return ErrInvalidEmail
	}
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		displayName = email
	}
	u.email = email
	u.displayName = displayName
	u.groups = normalizeGroups(groups)
	u.updatedAt = now
	return nil
}

func normalizeGroups(groups []string) []string {
	if len(groups) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(groups))
	out := make([]string, 0, len(groups))
	for _, g := range groups {
		g = strings.TrimSpace(g)
		if g == "" {
			continue
		}
		if _, ok := seen[g]; ok {
			continue
		}
		seen[g] = struct{}{}
		out = append(out, g)
	}
	slices.Sort(out)
	return out
}
