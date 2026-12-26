// Package httpjson provides strict JSON decoding and standardized JSON HTTP responses.
package httpjson

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// DefaultMaxBodyBytes limits JSON request bodies to 25 MiB (accommodates multi-file artefact payloads).
const DefaultMaxBodyBytes = 25 << 20

// ErrBadRequest signals a malformed or oversized JSON body.
var ErrBadRequest = errors.New("httpjson: malformed request body")

// ErrorBody is the standard API error payload.
type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Decode reads JSON from r.Body into dst using DefaultMaxBodyBytes.
func Decode(w http.ResponseWriter, r *http.Request, dst any) error {
	return DecodeLimit(w, r, dst, DefaultMaxBodyBytes)
}

// DecodeLimit reads JSON from r.Body into dst enforcing maxBytes.
func DecodeLimit(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	if r.Body == nil {
		return ErrBadRequest
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return errors.Join(ErrBadRequest, err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return ErrBadRequest
	}
	return nil
}

// Respond writes a JSON payload with status.
func Respond(w http.ResponseWriter, _ *http.Request, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if payload == nil || status == http.StatusNoContent {
		return
	}
	_ = json.NewEncoder(w).Encode(payload)
}

// Error writes a standardized JSON error response.
func Error(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	Respond(w, r, status, ErrorBody{Code: code, Message: message})
}
