package httpserver

import (
	"net/http"

	"github.com/productexit/productexit/server/internal/apierr"
)

// publicSettings serves GET /api/v1/settings.
func (h *handlers) publicSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := h.deps.Settings.Public(r.Context())
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, publicSettingsBody{PublicSettings: settings, TurnstileSiteKey: h.turnstileSiteKey()})
}
