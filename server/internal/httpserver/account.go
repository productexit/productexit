package httpserver

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/models"
)

func (h *handlers) getAccountSettings(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	settings, err := h.deps.Auth.AccountSettings(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, settings)
	return nil
}

func (h *handlers) updateAccountSettings(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var req models.AccountSettings
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	settings, err := h.deps.Auth.UpdateAccountSettings(r.Context(), userID, req)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, settings)
	return nil
}

func (h *handlers) changePassword(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	var req struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	if err := h.deps.Auth.ChangePassword(r.Context(), userID, req.CurrentPassword, req.NewPassword, refreshCookie(r)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
