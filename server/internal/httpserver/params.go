package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/auth"
)

// currentUser returns the authenticated user's ID. Use behind RequireAuth.
func currentUser(r *http.Request) (uuid.UUID, error) {
	claims, ok := auth.ClaimsFrom(r.Context())
	if !ok {
		return uuid.Nil, apierr.Unauthorized("Authentication required.")
	}
	id, err := claims.UserID()
	if err != nil {
		return uuid.Nil, apierr.Unauthorized("Invalid access token.")
	}
	return id, nil
}

// optionalUser returns the user ID when the request carries valid claims.
func optionalUser(r *http.Request) *uuid.UUID {
	id, err := currentUser(r)
	if err != nil {
		return nil
	}
	return &id
}

// uuidParam parses a UUID path parameter. A malformed ID is a 404, like an unknown one.
func uuidParam(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, apierr.NotFound("Not found.")
	}
	return id, nil
}

// withUser runs fn with the authenticated user ID, writing any error.
func withUser(fn func(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, err := currentUser(r)
		if err == nil {
			err = fn(w, r, userID)
		}
		if err != nil {
			apierr.Write(w, r, err)
		}
	}
}

// ids parses several UUID path parameters in order.
func ids(r *http.Request, names ...string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, len(names))
	for i, n := range names {
		id, err := uuidParam(r, n)
		if err != nil {
			return nil, err
		}
		out[i] = id
	}
	return out, nil
}
