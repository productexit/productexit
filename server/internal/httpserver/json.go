package httpserver

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/productexit/productexit/server/internal/apierr"
)

const maxBodyBytes = 1 << 20

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// decodeJSON decodes a single JSON object, rejecting unknown fields.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return apierr.BadRequest("Request body is required.")
		}
		// The decoder's text names Go types and fields, so log it and
		// return a stable message instead.
		slog.WarnContext(r.Context(), "request body decode failed", "err", err)
		return apierr.BadRequest("Request body is not valid.")
	}
	if dec.More() {
		return apierr.BadRequest("Request body must contain a single JSON object.")
	}
	return nil
}
