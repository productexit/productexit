package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h *handlers) pushRoutes(r chi.Router) {
	r.With(h.limitUser("push_device_user")).Put("/me/push-devices", withUser(h.registerPushDevice))
	r.With(h.limitUser("push_device_remove_user")).Delete("/me/push-devices/{token}", withUser(h.unregisterPushDevice))
}

func (h *handlers) registerPushDevice(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var body struct {
		Token       string `json:"token"`
		Environment string `json:"environment"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return err
	}
	if err := h.deps.Push.Register(r.Context(), userID, body.Token, body.Environment); err != nil {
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
