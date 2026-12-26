// Package shared holds HTTP helpers for the artefacts inbound adapter.
package shared

import (
	"errors"
	"net/http"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/pkg/authctx"
	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	"github.com/JLugagne/capsilo/internal/pkg/logger"
	"github.com/gorilla/mux"
)

func WriteDomainError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, httpjson.ErrBadRequest):
		httpjson.Error(w, r, http.StatusBadRequest, "BAD_REQUEST", "malformed request body")
		return
	case errors.Is(err, domain.ErrQuotaExceeded):
		status = http.StatusRequestEntityTooLarge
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
	logger.FromContext(r.Context()).Error("artefacts: unexpected error", "error", err)
	httpjson.Error(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
}

func ActorFromRequest(r *http.Request) (*domain.Actor, error) {
	p, ok := authctx.FromContext(r.Context())
	if !ok {
		return nil, domain.ErrUnauthorized
	}
	uid, err := domain.ParseUserID(p.UserID)
	if err != nil {
		return nil, domain.ErrUnauthorized
	}
	return &domain.Actor{UserID: uid, Email: p.Email, DisplayName: p.DisplayName, Groups: p.Groups}, nil
}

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

func PathID[T ~string](r *http.Request, name string, parse func(string) (T, error)) (T, error) {
	return parse(mux.Vars(r)[name])
}
