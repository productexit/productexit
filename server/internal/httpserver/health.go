package httpserver

import (
	"context"
	"net/http"
	"time"

	"github.com/productexit/productexit/server/internal/apierr"
)

func (h *handlers) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *handlers) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if h.deps.DB == nil || h.deps.DB.Ping(ctx) != nil {
		apierr.Write(w, r, apierr.New(http.StatusServiceUnavailable, "NOT_READY", "Database unavailable."))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (h *handlers) openAPI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml")
	_, _ = w.Write(h.deps.OpenAPISpec)
}
