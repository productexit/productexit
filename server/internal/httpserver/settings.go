package httpserver

import (
	"log/slog"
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
	writeJSON(w, http.StatusOK, publicSettingsBody{
		PublicSettings:   settings,
		TurnstileSiteKey: h.turnstileSiteKey(),
		BackgroundChecks: h.backgroundChecksOffered(r),
		StripeConnect:    h.deps.Revenue != nil && h.deps.Revenue.StripeConnectOffered(),
	})
}

// backgroundChecksOffered is false (checks hidden) when it can't be read, so
// the settings still load.
func (h *handlers) backgroundChecksOffered(r *http.Request) bool {
	if h.deps.Profiles == nil {
		return false
	}
	ok, err := h.deps.Profiles.BackgroundChecksOffered(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "read background check availability", "err", err)
		return false
	}
	return ok
}
