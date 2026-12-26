package domain

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// SecurityAction names a security-relevant event of a user account.
type SecurityAction string

const (
	SecurityPATCreate      SecurityAction = "pat.create"
	SecurityPATRevoke      SecurityAction = "pat.revoke"
	SecurityLogin          SecurityAction = "login"
	SecurityOAuthAuthorize SecurityAction = "oauth.authorize"
)

const (
	// SecurityEventRetention is how long security events are kept before the backend
	// purge deletes them.
	SecurityEventRetention = 180 * 24 * time.Hour
	// SecurityEventDefaultLimit and SecurityEventMaxLimit bound one page of the list.
	SecurityEventDefaultLimit = 50
	SecurityEventMaxLimit     = 200

	securityMaxDetails    = 8
	securityMaxValueRunes = 200
)

type SecurityEventID string

func ParseSecurityEventID(raw string) (SecurityEventID, error) {
	id, err := parseUUID(raw)
	return SecurityEventID(id), err
}

// SecurityEvent is one entry of a user's own security activity, visible to that user
// only. Details carries small plain-text values: never IP addresses, secrets or tokens.
type SecurityEvent struct {
	ID        SecurityEventID
	UserID    UserID
	Action    SecurityAction
	Details   map[string]string
	CreatedAt time.Time
}

// NewSecurityEvent keeps at most 8 details with lowercase snake_case keys and plain-text
// values (control and bidi override characters dropped, capped at 200 characters).
func NewSecurityEvent(userID UserID, action SecurityAction, details map[string]string, now time.Time) SecurityEvent {
	clean := make(map[string]string, len(details))
	for k, v := range details {
		if len(clean) == securityMaxDetails {
			break
		}
		if !validSecurityDetailKey(k) {
			continue
		}
		clean[k] = sanitizeSecurityText(v)
	}
	return SecurityEvent{
		ID:        SecurityEventID(NewID()),
		UserID:    userID,
		Action:    action,
		Details:   clean,
		CreatedAt: now,
	}
}

func sanitizeSecurityText(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range strings.TrimSpace(s) {
		if r == utf8.RuneError || unicode.IsControl(r) || isBidiOverride(r) {
			continue
		}
		if n == securityMaxValueRunes {
			return strings.TrimSpace(b.String()) + "…"
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

func isBidiOverride(r rune) bool {
	return (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0x200E || r == 0x200F
}

func validSecurityDetailKey(k string) bool {
	if k == "" || len(k) > 32 {
		return false
	}
	for _, r := range k {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' {
			return false
		}
	}
	return true
}

// ClampSecurityEventLimit maps a requested page size to [1, SecurityEventMaxLimit],
// SecurityEventDefaultLimit when unset.
func ClampSecurityEventLimit(n int) int {
	switch {
	case n <= 0:
		return SecurityEventDefaultLimit
	case n > SecurityEventMaxLimit:
		return SecurityEventMaxLimit
	}
	return n
}
