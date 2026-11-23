package httpserver

import (
	"io"
	"net/http"

	"github.com/google/uuid"

	"github.com/sellbility/sellbility/server/internal/apierr"
	"github.com/sellbility/sellbility/server/internal/models"
	"github.com/sellbility/sellbility/server/internal/service"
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

func (h *handlers) stripeWebhook(w http.ResponseWriter, r *http.Request) {
	identity, err := h.identityService()
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		apierr.Write(w, r, apierr.BadRequest("Invalid Stripe event."))
		return
	}
	if err := identity.HandleWebhook(r.Context(), body, r.Header.Get("Stripe-Signature")); err != nil {
		apierr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}
