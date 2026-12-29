package httpserver

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/service"
)

func (h *handlers) weeklyEmails() (*service.WeeklyEmailService, error) {
	if h.deps.WeeklyEmails == nil {
		return nil, apierr.Unavailable("Weekly emails are not configured.")
	}
	return h.deps.WeeklyEmails, nil
}

// adminWeeklyEmails serves GET /api/v1/admin/weekly-emails.
func (h *handlers) adminWeeklyEmails(w http.ResponseWriter, r *http.Request, _ uuid.UUID) error {
	svc, err := h.weeklyEmails()
	if err != nil {
		return err
	}
	out, err := svc.Overview(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// adminSetWeeklySchedule serves PUT /api/v1/admin/weekly-emails/{kind}/schedule.
func (h *handlers) adminSetWeeklySchedule(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	svc, err := h.weeklyEmails()
	if err != nil {
		return err
	}
	var in struct {
		Enabled *bool `json:"enabled"`
		Weekday *int  `json:"weekday"`
		Hour    *int  `json:"hour"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.Enabled == nil || in.Weekday == nil || in.Hour == nil {
		return apierr.Validation("Say whether it is on, and choose a day and an hour.")
	}
	out, err := svc.SetSchedule(r.Context(), actorID, chi.URLParam(r, "kind"), *in.Enabled, *in.Weekday, *in.Hour)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// adminScheduleEmail serves POST /api/v1/admin/weekly-emails/{kind}/sends.
func (h *handlers) adminScheduleEmail(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	svc, err := h.weeklyEmails()
	if err != nil {
		return err
	}
	var in struct {
		SendAt time.Time `json:"sendAt"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	out, err := svc.Schedule(r.Context(), actorID, chi.URLParam(r, "kind"), in.SendAt)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

// adminTestWeeklyEmail serves POST /api/v1/admin/weekly-emails/{kind}/test.
func (h *handlers) adminTestWeeklyEmail(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	svc, err := h.weeklyEmails()
	if err != nil {
		return err
	}
	out, err := svc.SendTest(r.Context(), actorID, chi.URLParam(r, "kind"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// adminCancelScheduledEmail serves DELETE /api/v1/admin/weekly-emails/sends/{sendId}.
func (h *handlers) adminCancelScheduledEmail(w http.ResponseWriter, r *http.Request, actorID uuid.UUID) error {
	svc, err := h.weeklyEmails()
	if err != nil {
		return err
	}
	id, err := uuidParam(r, "sendId")
	if err != nil {
		return err
	}
	if err := svc.Cancel(r.Context(), actorID, id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
