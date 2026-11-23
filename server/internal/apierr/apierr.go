// Package apierr defines the JSON error envelope returned by the API:
//
//	{ "error": { "code": "FORBIDDEN", "message": "Human-readable text." } }
package apierr

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

// Error is an error that maps to an HTTP status and stable error code.
type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// New creates an API error.
func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

func BadRequest(msg string) *Error   { return New(http.StatusBadRequest, "BAD_REQUEST", msg) }
func Validation(msg string) *Error   { return New(http.StatusBadRequest, "VALIDATION_FAILED", msg) }
func Unauthorized(msg string) *Error { return New(http.StatusUnauthorized, "UNAUTHORIZED", msg) }
func Forbidden(msg string) *Error    { return New(http.StatusForbidden, "FORBIDDEN", msg) }
func NotFound(msg string) *Error     { return New(http.StatusNotFound, "NOT_FOUND", msg) }
func Conflict(msg string) *Error     { return New(http.StatusConflict, "CONFLICT", msg) }
func Unavailable(msg string) *Error  { return New(http.StatusServiceUnavailable, "UNAVAILABLE", msg) }

// Write sends err as a JSON envelope. Errors that are not *Error are logged
// and reported as a generic 500 so internals never leak to clients.
func Write(w http.ResponseWriter, r *http.Request, err error) {
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		slog.ErrorContext(r.Context(), "internal error", "err", err, "path", r.URL.Path)
		apiErr = New(http.StatusInternalServerError, "INTERNAL", "Something went wrong.")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(apiErr.Status)
	_ = json.NewEncoder(w).Encode(map[string]*Error{"error": apiErr})
}
