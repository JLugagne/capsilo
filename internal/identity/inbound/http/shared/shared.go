// Package shared holds HTTP helpers for the identity inbound adapter.
package shared

import (
	"errors"
	"net/http"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/pkg/authctx"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	"github.com/JLugagne/capsilo/internal/pkg/logger"
)

const SessionCookieName = "capsilo_session"

// WriteDomainError maps identity domain error families to HTTP statuses.
func WriteDomainError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, httpjson.ErrBadRequest):
		httpjson.Error(w, r, http.StatusBadRequest, "BAD_REQUEST", "malformed request body")
		return
	case errors.Is(err, domain.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, domain.ErrValidation):
		status = http.StatusBadRequest
	case errors.Is(err, domain.ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, domain.ErrUnauthorized):
		status = http.StatusUnauthorized
	case errors.Is(err, domain.ErrForbidden):
		status = http.StatusForbidden
	}
	var derr *domain.Error
	if status != http.StatusInternalServerError && errors.As(err, &derr) {
		httpjson.Error(w, r, status, derr.Code, derr.Message)
		return
	}
	logger.FromContext(r.Context()).Error("identity: unexpected error", "error", err)
	httpjson.Error(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
}

// ActorFromRequest extracts the identity domain.Actor from authctx.
func ActorFromRequest(r *http.Request) (*domain.Actor, error) {
	p, ok := authctx.FromContext(r.Context())
	if !ok {
		return nil, domain.ErrUnauthorized
	}
	uid, err := domain.ParseUserID(p.UserID)
	if err != nil {
		return nil, domain.ErrUnauthorized
	}
	return &domain.Actor{UserID: uid, Email: p.Email, Groups: p.Groups}, nil
}

// WithActor resolves the authenticated actor before calling fn.
func WithActor(fn func(w http.ResponseWriter, r *http.Request, actor *domain.Actor)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, err := ActorFromRequest(r)
		if err != nil {
			WriteDomainError(w, r, err)
			return
		}
		fn(w, r, actor)
	}
}

// SetSessionCookie writes a strictly host-only (no Domain attribute) HttpOnly session cookie.
func SetSessionCookie(w http.ResponseWriter, token string, maxAgeSeconds int, secure bool) {
	http.SetCookie(w, &http.Cookie{ // #nosec G124 -- Secure flag is true in HTTPS production and configurable for local HTTP dev
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAgeSeconds,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearSessionCookie removes the session cookie.
func ClearSessionCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{ // #nosec G124 -- Secure flag is true in HTTPS production and configurable for local HTTP dev
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}
