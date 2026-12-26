package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
	"unicode"
	"unicode/utf8"
)

// Public link password bounds, in characters.
const (
	MinPublicPasswordLen = 10
	MaxPublicPasswordLen = 128
)

var (
	ErrInvalidPublicPassword = Wrap(ErrValidation, "INVALID_PUBLIC_PASSWORD",
		"the public link password must be 10 to 128 characters, without control characters")
	// ErrPublicPasswordRequired and ErrPublicPasswordInvalid are only returned for an
	// artefact whose public link is active and password protected: private and unknown
	// artefacts always give ErrArtefactNotFound.
	ErrPublicPasswordRequired = Wrap(ErrUnauthorized, "PASSWORD_REQUIRED", "this public link is protected by a password")
	ErrPublicPasswordInvalid  = Wrap(ErrUnauthorized, "PASSWORD_INVALID", "wrong password for this public link")
)

// ValidatePublicPassword enforces the length bounds on valid UTF-8 without control
// characters. The password itself is never stored, only its argon2id hash.
func ValidatePublicPassword(password string) error {
	if !utf8.ValidString(password) {
		return ErrInvalidPublicPassword
	}
	n := utf8.RuneCountInString(password)
	if n < MinPublicPasswordLen || n > MaxPublicPasswordLen {
		return ErrInvalidPublicPassword
	}
	for _, r := range password {
		if unicode.IsControl(r) {
			return ErrInvalidPublicPassword
		}
	}
	return nil
}

// PublicRenderGate is what the renderer needs to admit an anonymous visitor: the public
// access in force and, for a password-protected link, a binding that changes with every
// new password (empty when the link has none). Anonymous render sessions carry the
// binding they were opened with, so changing or re-setting the password ends them.
// ExpiresAt is when the public link lapses (zero: never); it caps how long a browser may
// stay unlocked.
type PublicRenderGate struct {
	Level     AccessLevel
	Binding   string
	ExpiresAt time.Time
}

// PublicPasswordBinding derives the session binding of a stored hash: a truncated
// SHA-256 of the salted hash, which reveals nothing about the password.
func PublicPasswordBinding(hash string) string {
	if hash == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("capsilo-public-password-binding\x00" + hash))
	return hex.EncodeToString(sum[:16])
}

// Bounds of the owner view-count window, in days.
const (
	DefaultViewDays = 30
	MaxViewDays     = 365
)

// DailyViews counts the successful render exchanges of one artefact on one UTC day.
// Nothing identifies the viewers.
type DailyViews struct {
	Day   time.Time
	Views int64
}

// ClampViewDays bounds a requested window: non-positive values give DefaultViewDays.
func ClampViewDays(days int) int {
	switch {
	case days <= 0:
		return DefaultViewDays
	case days > MaxViewDays:
		return MaxViewDays
	default:
		return days
	}
}

// ViewDay truncates t to its UTC calendar day.
func ViewDay(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// ViewSeries returns one entry per day of the window ending today, oldest first, with
// zero for the days absent from rows.
func ViewSeries(rows []DailyViews, today time.Time, days int) []DailyViews {
	byDay := make(map[time.Time]int64, len(rows))
	for _, r := range rows {
		byDay[ViewDay(r.Day)] += r.Views
	}
	end := ViewDay(today)
	out := make([]DailyViews, 0, days)
	for i := days - 1; i >= 0; i-- {
		d := end.AddDate(0, 0, -i)
		out = append(out, DailyViews{Day: d, Views: byDay[d]})
	}
	return out
}
