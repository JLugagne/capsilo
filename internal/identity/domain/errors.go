// Package domain holds the identity context's entities, value objects, errors,
// and port definitions.
package domain

// Error is a domain error with a stable machine Code and a human Message,
// optionally filed under a category sentinel.
type Error struct {
	Code    string
	Message string
	parent  error
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }
func (e *Error) Unwrap() error { return e.parent }

// NewError creates a category sentinel.
func NewError(code, message string) *Error { return &Error{Code: code, Message: message} }

// Wrap creates a concrete error filed under category.
func Wrap(category *Error, code, message string) *Error {
	return &Error{Code: code, Message: message, parent: category}
}

var (
	ErrNotFound     = NewError("NOT_FOUND", "resource not found")
	ErrValidation   = NewError("VALIDATION_FAILED", "validation failed")
	ErrConflict     = NewError("CONFLICT", "conflicting state")
	ErrForbidden    = NewError("FORBIDDEN", "operation not permitted")
	ErrUnauthorized = NewError("UNAUTHORIZED", "authentication required")
)

var (
	ErrInvalidID           = Wrap(ErrValidation, "INVALID_ID", "invalid identifier")
	ErrInvalidEmail        = Wrap(ErrValidation, "INVALID_EMAIL", "valid email is required")
	ErrInvalidName         = Wrap(ErrValidation, "INVALID_NAME", "name is required")
	ErrInvalidRedirectURI  = Wrap(ErrValidation, "INVALID_REDIRECT_URI", "redirect URI is invalid or not registered")
	ErrInvalidPKCE         = Wrap(ErrValidation, "INVALID_PKCE", "PKCE S256 challenge or verifier is invalid")
	ErrInvalidScope        = Wrap(ErrValidation, "INVALID_SCOPE", "requested token scope is not supported")
	ErrInvalidRole         = Wrap(ErrValidation, "INVALID_ROLE", "invalid artefact role")
	ErrInvalidExpiry       = Wrap(ErrValidation, "INVALID_EXPIRY", "token expiry must be between 1 and 3650 days")
	ErrUserNotFound        = Wrap(ErrNotFound, "USER_NOT_FOUND", "user not found")
	ErrPATNotFound         = Wrap(ErrNotFound, "PAT_NOT_FOUND", "personal access token not found")
	ErrOAuthClientNotFound = Wrap(ErrNotFound, "OAUTH_CLIENT_NOT_FOUND", "oauth client not found")
	ErrSessionNotFound     = Wrap(ErrUnauthorized, "SESSION_NOT_FOUND", "session not found")
	ErrSessionExpired      = Wrap(ErrUnauthorized, "SESSION_EXPIRED", "session expired")
	ErrInvalidToken        = Wrap(ErrUnauthorized, "INVALID_TOKEN", "invalid or expired token")
	ErrInvalidAuthCode     = Wrap(ErrUnauthorized, "INVALID_AUTH_CODE", "invalid, used, or expired authorization code")
	ErrTicketInvalid       = Wrap(ErrUnauthorized, "TICKET_INVALID", "render ticket is invalid, used, or expired")
	ErrActorRequired       = Wrap(ErrUnauthorized, "ACTOR_REQUIRED", "authenticated actor required")
	ErrProviderDisabled    = Wrap(ErrForbidden, "PROVIDER_DISABLED", "authentication provider is disabled")
)
