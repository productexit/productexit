package httpserver

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/service"
	"github.com/productexit/productexit/server/internal/turnstile"
)

func (h *handlers) waitlistPublicRoutes(r chi.Router) {
	r.With(h.limitIP("waitlist_ip")).Post("/waitlist", h.joinWaitlist)
}

func (h *handlers) waitlistAdminRoutes(r chi.Router) {
	r.Get("/waitlist", withUser(h.adminWaitlist))
	r.Put("/waitlist", withUser(h.adminSetWaitlist))
	r.Get("/waitlist/export.csv", h.withAdminStepUp(h.adminWaitlistCSV))
}

func (h *handlers) waitlistService() (*service.WaitlistService, error) {
	if h.deps.Waitlist == nil {
		return nil, apierr.Unavailable("The waitlist is not configured.")
	}
	return h.deps.Waitlist, nil
}

// joinWaitlist always answers 202 for a valid address, new or not.
func (h *handlers) joinWaitlist(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email          string `json:"email"`
		Role           string `json:"role"`
		Source         string `json:"source"`
		TurnstileToken string `json:"turnstileToken"`
	}
	err := decodeJSON(w, r, &in)
	if err == nil {
		err = h.verifyTurnstile(r, in.TurnstileToken, turnstile.ActionWaitlist)
	}
	var svc *service.WaitlistService
	if err == nil {
		svc, err = h.waitlistService()
	}
	var email string
	if err == nil {
		email, err = service.NormalizeNewsletterEmail(in.Email)
	}
	if err == nil {
		err = h.checkLimit(r, "waitlist_email", email)
	}
	if err == nil {
		err = svc.Join(r.Context(), email, in.Role, in.Source)
	}
	if err != nil {
		apierr.Write(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}

func (h *handlers) adminWaitlist(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	svc, err := h.waitlistService()
	if err != nil {
		return err
	}
	st, err := svc.Status(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, st)
	return nil
}

func (h *handlers) adminSetWaitlist(w http.ResponseWriter, r *http.Request, actor uuid.UUID) error {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	svc, err := h.waitlistService()
	if err != nil {
		return err
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := svc.SetEnabled(r.Context(), actor, in.Enabled); err != nil {
		return err
	}
	st, err := svc.Status(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, st)
	return nil
}

func (h *handlers) adminWaitlistCSV(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	svc, err := h.waitlistService()
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="waitlist.csv"`)
	return svc.ExportCSV(r.Context(), w)
}
