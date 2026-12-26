package domain

import (
	"regexp"
	"strings"
	"time"
)

// Slug length bounds, in characters (slugs are ASCII only).
const (
	MinSlugLen = 3
	MaxSlugLen = 64
)

var (
	ErrInvalidSlug = Wrap(ErrValidation, "INVALID_SLUG",
		"slugs are 3 to 64 lowercase letters, digits or '-', starting and ending with a letter or digit, and not shaped like an id")
	ErrSlugReserved = Wrap(ErrValidation, "SLUG_RESERVED", "this slug is reserved")
	ErrSlugTaken    = Wrap(ErrConflict, "SLUG_TAKEN", "this slug is already used by another artefact")
)

var (
	slugRe     = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$`)
	uuidLikeRe = regexp.MustCompile(`^(?:[0-9a-f]{8}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{4}-?[0-9a-f]{12})$`)
)

var reservedSlugs = func() map[string]struct{} {
	out := map[string]struct{}{}
	for _, s := range []string{
		"new", "edit", "admin", "api", "auth", "oauth", "mcp", "a", "t", "r", "_r",
		"static", "assets", "settings", "search", "inbox", "trash", "login", "logout",
		"cdn", "embed", "www", "app", "apps", "artefact", "artefacts", "slug", "slugs",
		"uploads", "upload", "templates", "template", "gallery", "notifications", "me",
		"pats", "tokens", "public", "shared", "preview", "runtime", "_runtime", "well-known",
		"favicon", "robots", "sitemap", "manifest", "health", "healthz", "readyz", "livez",
		"metrics", "status", "help", "docs", "about", "support", "security", "root",
		"system", "null", "undefined", "index", "home", "dashboard", "account", "profile",
		"signin", "signout", "signup", "register", "callback", "logo", "mail", "email",
		"ftp", "localhost", "files", "file", "download", "downloads", "export", "import",
		"versions", "version", "share", "shares", "comments", "views", "events", "folders",
	} {
		out[s] = struct{}{}
	}
	return out
}()

// NormalizeSlug trims and lowercases raw, then validates it: ErrInvalidSlug for a bad
// shape (including anything shaped like a UUID, so a slug never shadows an id) and
// ErrSlugReserved for app routes and well-known names.
func NormalizeSlug(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return "", ErrInvalidSlug
		}
	}
	s = strings.ToLower(s)
	if len(s) < MinSlugLen || len(s) > MaxSlugLen || !slugRe.MatchString(s) || uuidLikeRe.MatchString(s) {
		return "", ErrInvalidSlug
	}
	if _, ok := reservedSlugs[s]; ok {
		return "", ErrSlugReserved
	}
	return s, nil
}

// CanResolveSlug reports whether a slug lookup may reveal the artefact to the caller
// (nil for anonymous): readers resolve it, and so does anyone while its public link is
// active, password protected or not, since the link itself is public. Everything else
// must look exactly like an unknown slug.
func CanResolveSlug(actor *Actor, art *Artefact, shares []*Share, now time.Time) bool {
	if art == nil {
		return false
	}
	if art.PublicAccessAt(now).IsActive() {
		return true
	}
	return EffectiveRoleAt(actor, art, shares, now) != RoleNone
}
