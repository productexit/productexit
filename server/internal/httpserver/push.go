package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/repos"
	"github.com/productexit/productexit/server/internal/service"
)

func (h *handlers) pushRoutes(r chi.Router) {
	r.With(h.limitUser("push_device_user")).Put("/me/push-devices", withUser(h.registerPushDevice))
	// Not under /admin, whose writes ask for a fresh code: a switch shouldn't.
	r.Get("/me/staff-alerts", h.withStaffTwoFactor(h.staffAlerts))
	r.Put("/me/staff-alerts", h.withStaffTwoFactor(h.setStaffAlerts))
	r.With(h.limitUser("push_device_remove_user")).Delete("/me/push-devices/{token}", withUser(h.unregisterPushDevice))
}

func (h *handlers) registerPushDevice(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var body struct {
		Token       string `json:"token"`
		Environment string `json:"environment"`
		App         string `json:"app"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if body.App == repos.AppAdmin {
		if err := h.staffTwoFactor(r.Context(), userID); err != nil {
			return err
		}
	}
	if err := h.deps.Push.RegisterFor(r.Context(), userID, body.Token, body.Environment, body.App); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) unregisterPushDevice(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	if err := h.deps.Push.Unregister(r.Context(), userID, chi.URLParam(r, "token")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handlers) staffAlerts(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	settings, err := h.deps.Push.StaffAlerts(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, settings)
	return nil
}

func (h *handlers) setStaffAlerts(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var body service.StaffAlertChange
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	settings, err := h.deps.Push.SetStaffAlerts(r.Context(), userID, body)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, settings)
	return nil
}
