// Package apierr defines the JSON error envelope returned by the API:
//
//	{ "error": { "code": "FORBIDDEN", "message": "Human-readable text." } }
package apierr

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/productexit/productexit/server/internal/errtrack"
)

// Error is an error that maps to an HTTP status and stable error code.
type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
	// Missing lists what is still needed: a buyer's requirements
	// (BUYER_REQUIREMENTS_NOT_MET) or a document's blanks
	// (DOCUMENT_HAS_PLACEHOLDERS, LEGAL_HAS_PLACEHOLDERS).
	Missing []string `json:"missing,omitempty"`
	// Reason is a machine-readable sub-code, such as why a listing can't be
	// boosted (BOOST_NOT_AVAILABLE: not_public, already_boosted, disabled).
	Reason string `json:"reason,omitempty"`
	// RetryAfter, when set, is sent as a Retry-After header.
	RetryAfter time.Duration `json:"-"`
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

// BuyerRequirements is a 403 listing the checks a buyer has not passed.
// missing holds stable codes such as "identity" and "proof_of_funds".
func BuyerRequirements(missing []string) *Error {
	e := New(http.StatusForbidden, "BUYER_REQUIREMENTS_NOT_MET", buyerRequirementsMessage(missing))
	e.Missing = missing
	return e
}

func buyerRequirementsMessage(missing []string) string {
	needIdentity, needProof := false, false
	for _, m := range missing {
		switch m {
		case "identity":
			needIdentity = true
		case "proof_of_funds":
			needProof = true
		}
	}
	switch {
	case needIdentity && needProof:
		return "This listing requires a verified identity and proof of funds that covers the asking price."
	case needIdentity:
		return "This listing requires a verified identity."
	case needProof:
		return "This listing requires proof of funds that covers the asking price."
	default:
		return "This listing's buyer requirements are not met."
	}
}

// RateLimited is a 429 telling the caller how long to wait.
func RateLimited(retryAfter time.Duration) *Error {
	secs := int((retryAfter + time.Second - 1) / time.Second)
	if secs < 1 {
		secs = 1
	}
	e := New(http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests. Try again in "+formatWait(secs)+".")
	e.RetryAfter = time.Duration(secs) * time.Second
	return e
}

func formatWait(secs int) string {
	switch {
	case secs < 90:
		return strconv.Itoa(secs) + " seconds"
	case secs < 5400:
		return strconv.Itoa((secs+30)/60) + " minutes"
	default:
		return strconv.Itoa((secs+1800)/3600) + " hours"
	}
}

// Write sends err as a JSON envelope. Errors that are not *Error are logged
// and reported as a generic 500 so internals never leak to clients.
func Write(w http.ResponseWriter, r *http.Request, err error) {
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		// The route pattern, not the path: some paths carry a credential.
		slog.ErrorContext(r.Context(), "internal error", "err", err,
			"method", r.Method, "route", errtrack.RequestTags(r)["route"])
		errtrack.CaptureRequest(r, err)
		apiErr = New(http.StatusInternalServerError, "INTERNAL", "Something went wrong.")
	}
	w.Header().Set("Content-Type", "application/json")
	if apiErr.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(apiErr.RetryAfter/time.Second)))
	}
	w.WriteHeader(apiErr.Status)
	_ = json.NewEncoder(w).Encode(map[string]*Error{"error": apiErr})
}
