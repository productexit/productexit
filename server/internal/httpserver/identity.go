package httpserver

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/service"
)

func (h *handlers) identityService() (*service.IdentityService, error) {
	if h.deps.Identity == nil {
		return nil, apierr.Unavailable("Identity verification is not configured.")
	}
	return h.deps.Identity, nil
}

func (h *handlers) startIdentityVerification(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	identity, err := h.identityService()
	if err != nil {
		return err
	}
	user, link, err := identity.Start(r.Context(), userID)
	if err != nil {
		return err
	}
	// The link is a single-use credential for this user's session.
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, struct {
		User            models.User `json:"user"`
		VerificationURL string      `json:"verificationUrl"`
	}{User: user, VerificationURL: link})
	return nil
}

func (h *handlers) refreshIdentityVerification(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	identity, err := h.identityService()
	if err != nil {
		return err
	}
	user, err := identity.Refresh(r.Context(), userID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]models.User{"user": user})
	return nil
}
